package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/crocodilestick/calibre-web-go/internal/auth"
	"github.com/crocodilestick/calibre-web-go/internal/events"
)

// APIListWishlist devolve a lista de desejos do utilizador (ou todas se admin).
func (h *Handler) APIListWishlist(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	u := h.AuthenticatedUser(r)
	if u == nil {
		writeJSONError(w, http.StatusUnauthorized, "Autenticação necessária")
		return
	}
	uid := u.ID
	if u.IsAdmin {
		uid = 0
	}
	items, err := h.db.ListWishlistItems(r.Context(), uid)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"items": items,
		"count": len(items),
	})
}

// APIAddWishlist adiciona um livro à lista de desejos para monitorização/auto-grab.
func (h *Handler) APIAddWishlist(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	u := h.AuthenticatedUser(r)
	if u == nil {
		writeJSONError(w, http.StatusUnauthorized, "Autenticação necessária")
		return
	}
	var req struct {
		Title           string `json:"title"`
		Author          string `json:"author"`
		PreferredFormat string `json:"preferred_format"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil || strings.TrimSpace(req.Title) == "" {
		writeJSONError(w, http.StatusBadRequest, "título é obrigatório")
		return
	}
	id, err := h.db.AddWishlistItem(r.Context(), u.ID, req.Title, req.Author, req.PreferredFormat)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status": "success",
		"id":     id,
	})
}

// APIDeleteWishlist remove um item da lista de desejos.
func (h *Handler) APIDeleteWishlist(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	u := h.AuthenticatedUser(r)
	if u == nil {
		writeJSONError(w, http.StatusUnauthorized, "Autenticação necessária")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "ID inválido")
		return
	}
	if err := h.db.DeleteWishlistItem(r.Context(), u.ID, id, u.IsAdmin); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "success"})
}

// ProcessWishlistOnce verifica todos os itens 'wanted' nas fontes ativas e agenda downloads correspondentes.
func (h *Handler) ProcessWishlistOnce(ctx context.Context) int {
	items, err := h.db.ListWishlistItems(ctx, 0)
	if err != nil {
		return 0
	}
	grabbed := 0
	for _, it := range items {
		if it.Status != "wanted" {
			continue
		}
		if h.db.HasBookTitle(ctx, it.Title) {
			_ = h.db.MarkWishlistGrabbed(ctx, it.ID)
			continue
		}
		q := strings.TrimSpace(it.Title + " " + it.Author)
		res := h.sourcesMgr.Search(ctx, q, "")
		if len(res.Results) == 0 {
			continue
		}
		chosen := res.Results[0]
		for _, cand := range res.Results {
			if strings.EqualFold(cand.Format, it.PreferredFormat) {
				chosen = cand
				break
			}
		}
		if h.dlQueue != nil {
			h.dlQueue.Enqueue(chosen.Source, chosen.ID, chosen.Title, chosen.Format)
		}
		_ = h.db.MarkWishlistGrabbed(ctx, it.ID)
		events.GetBroker().Broadcast("wishlist.grabbed", fmt.Sprintf("'%s' encontrado e em download", it.Title), map[string]any{
			"id":     it.ID,
			"title":  it.Title,
			"source": chosen.Source,
		})
		grabbed++
	}
	return grabbed
}

// APICheckWishlist dispara verificação imediata da lista de desejos nas fontes configuradas.
func (h *Handler) APICheckWishlist(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	u := h.AuthenticatedUser(r)
	if !auth.HasPermission(u, auth.RoleDownload) {
		writeJSONError(w, http.StatusForbidden, "Sem permissão para verificar downloads")
		return
	}
	grabbed := h.ProcessWishlistOnce(r.Context())
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "success",
		"grabbed": grabbed,
	})
}
