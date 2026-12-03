package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/crocodilestick/calibre-web-go/internal/auth"
	"github.com/crocodilestick/calibre-web-go/internal/database"
)

// Healthz é a sonda de liveness simples (HTTP 200).
func (h *Handler) Healthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":    "ok",
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	})
}

// Ready é a sonda de prontidão profunda que valida a integridade ativa do SQLite.
func (h *Handler) Ready(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	status := h.db.HealthCheck(r.Context())

	if status.Status == "unhealthy" {
		w.WriteHeader(http.StatusServiceUnavailable)
	} else {
		w.WriteHeader(http.StatusOK)
	}
	_ = json.NewEncoder(w).Encode(status)
}

// APIQuarantine lista ou gere itens em quarentena.
func (h *Handler) APIQuarantine(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	u := h.AuthenticatedUser(r)
	if !auth.HasPermission(u, auth.RoleAdmin) {
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Acesso reservado ao Administrador"})
		return
	}
	filter := r.URL.Query().Get("status")
	items, err := h.db.ListQuarantineItems(r.Context(), filter)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	if items == nil {
		items = make([]database.QuarantineItem, 0)
	}
	_ = json.NewEncoder(w).Encode(items)
}

// APIDeleteQuarantine remove um item da lista de quarentena.
func (h *Handler) APIDeleteQuarantine(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	var id int64
	if _, err := fmt.Sscanf(r.PathValue("id"), "%d", &id); err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "ID inválido")
		return
	}
	if err := h.db.DeleteQuarantineItem(r.Context(), id); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"success": true})
}

