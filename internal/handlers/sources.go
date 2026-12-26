package handlers

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/crocodilestick/calibre-web-go/internal/auth"
	"github.com/crocodilestick/calibre-web-go/internal/sources"
	"github.com/flosch/pongo2/v6"
)

func jsonErr(w http.ResponseWriter, msg string, code int) {
	http.Error(w, `{"error":`+strconv.Quote(msg)+`}`, code)
}

// SourcesList devolve as fontes de livros e o seu estado (segredos mascarados).
// Permite que qualquer utilizador veja os provedores disponíveis; sinaliza is_admin para a UI.
func (h *Handler) SourcesList(w http.ResponseWriter, r *http.Request) {
	u := h.CurrentUser(r)
	isAdmin := auth.HasPermission(u, auth.RoleAdmin)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"sources":  h.sourcesMgr.List(),
		"is_admin": isAdmin,
	})
}

// SourcesConfig guarda a configuração (chaves/URLs) de uma fonte. Só administradores.
func (h *Handler) SourcesConfig(w http.ResponseWriter, r *http.Request) {
	if !auth.HasPermission(h.CurrentUser(r), auth.RoleAdmin) {
		jsonErr(w, "Acesso reservado ao Administrador", http.StatusForbidden)
		return
	}
	var req struct {
		Values  map[string]string `json:"values"`
		Enabled *bool             `json:"enabled"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		jsonErr(w, "pedido inválido", http.StatusBadRequest)
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	if err := h.sourcesMgr.Configure(r.PathValue("id"), req.Values, enabled); err != nil {
		jsonErr(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":   "success",
		"message":  "Configuração atualizada com sucesso.",
		"sources":  h.sourcesMgr.List(),
		"is_admin": true,
	})
}

// SourcesTest valida a conectividade e chaves de um provedor em tempo real. Só administradores.
func (h *Handler) SourcesTest(w http.ResponseWriter, r *http.Request) {
	if !auth.HasPermission(h.CurrentUser(r), auth.RoleAdmin) {
		jsonErr(w, "Acesso reservado ao Administrador", http.StatusForbidden)
		return
	}
	var req struct {
		Values map[string]string `json:"values"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req)

	id := r.PathValue("id")
	if err := h.sourcesMgr.TestProvider(r.Context(), id, req.Values); err != nil {
		jsonErr(w, err.Error(), http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "success",
		"message": "Ligação ao provedor bem-sucedida! API e credenciais operacionais.",
	})
}

// SourcesSearch pesquisa em todas as fontes ativas (ou numa só, com ?source=).
func (h *Handler) SourcesSearch(w http.ResponseWriter, r *http.Request) {
	if !auth.HasPermission(h.CurrentUser(r), auth.RoleDownload) {
		jsonErr(w, "Sem permissão de download", http.StatusForbidden)
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(q) < 2 {
		jsonErr(w, "pesquisa demasiado curta", http.StatusBadRequest)
		return
	}
	ctx := sources.WithLang(r.Context(), r.URL.Query().Get("lang"))
	res := h.sourcesMgr.Search(ctx, q, r.URL.Query().Get("source"))
	for i := range res.Results {
		res.Results[i].InLibrary = h.db.HasBookTitle(r.Context(), res.Results[i].Title)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}

// SourcesSearchStream transmite resultados por SSE assim que cada provedor responde.
func (h *Handler) SourcesSearchStream(w http.ResponseWriter, r *http.Request) {
	if !auth.HasPermission(h.CurrentUser(r), auth.RoleDownload) {
		jsonErr(w, "Sem permissão de download", http.StatusForbidden)
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(q) < 2 {
		jsonErr(w, "pesquisa demasiado curta", http.StatusBadRequest)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		h.SourcesSearch(w, r)
		return
	}

	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	ctx := sources.WithLang(r.Context(), r.URL.Query().Get("lang"))
	h.sourcesMgr.SearchStream(ctx, q, r.URL.Query().Get("source"), func(providerID string, results []sources.Result, err error) {
		for i := range results {
			results[i].InLibrary = h.db.HasBookTitle(r.Context(), results[i].Title)
		}
		payload := map[string]any{
			"provider": providerID,
			"results":  results,
		}
		if err != nil {
			payload["error"] = err.Error()
		}
		b, _ := json.Marshal(payload)
		_, _ = fmt.Fprintf(w, "event: results\ndata: %s\n\n", b)
		flusher.Flush()
	})
	_, _ = fmt.Fprint(w, "event: done\ndata: {}\n\n")
	flusher.Flush()
}

// SourcesDownload descarrega um livro de uma fonte para a pasta de ingestão (síncrono ou em fila assíncrona).
func (h *Handler) SourcesDownload(w http.ResponseWriter, r *http.Request) {
	if !auth.HasPermission(h.CurrentUser(r), auth.RoleDownload) {
		jsonErr(w, "Sem permissão de download", http.StatusForbidden)
		return
	}
	var req struct {
		Source string `json:"source"`
		ID     string `json:"id"`
		Title  string `json:"title"`
		Format string `json:"format"`
		Async  bool   `json:"async"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil || req.Source == "" || req.ID == "" {
		jsonErr(w, "source e id são obrigatórios", http.StatusBadRequest)
		return
	}
	if req.Async && h.dlQueue != nil {
		job := h.dlQueue.Enqueue(req.Source, req.ID, req.Title, req.Format)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":  "queued",
			"message": "Livro adicionado à fila de download.",
			"job":     job,
		})
		return
	}
	path, err := h.sourcesMgr.DownloadToDir(r.Context(), req.Source, req.ID, h.ingestDir)
	if err != nil {
		jsonErr(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "success",
		"message": "Livro descarregado para a pasta de ingestão contínua com sucesso.",
		"file":    path,
	})
}

// SourcesQueue devolve o estado atual da fila de downloads assíncrona.
func (h *Handler) SourcesQueue(w http.ResponseWriter, r *http.Request) {
	if !auth.HasPermission(h.CurrentUser(r), auth.RoleDownload) {
		jsonErr(w, "Sem permissão", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"jobs": h.dlQueue.List(),
	})
}

// SourcesZLibLogin autentica diretamente no Z-Library via email e password e guarda os cookies.
func (h *Handler) SourcesZLibLogin(w http.ResponseWriter, r *http.Request) {
	if !auth.HasPermission(h.AuthenticatedUser(r), auth.RoleAdmin) {
		jsonErr(w, "Acesso reservado ao Administrador", http.StatusForbidden)
		return
	}
	var req struct {
		BaseURL  string `json:"base_url"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		jsonErr(w, "pedido inválido", http.StatusBadRequest)
		return
	}
	if err := h.sourcesMgr.ZLibraryLogin(r.Context(), req.BaseURL, req.Email, req.Password); err != nil {
		jsonErr(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "success",
		"message": "Autenticado no Z-Library com sucesso! Cookies guardados.",
		"sources": h.sourcesMgr.List(),
	})
}

// SourcesZLibQuota devolve a quota diária restante da conta Z-Library configurada.
func (h *Handler) SourcesZLibQuota(w http.ResponseWriter, r *http.Request) {
	if !auth.HasPermission(h.CurrentUser(r), auth.RoleDownload) {
		jsonErr(w, "Sem permissão", http.StatusForbidden)
		return
	}
	q, err := h.sourcesMgr.GetZLibraryQuota(r.Context())
	if err != nil {
		jsonErr(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(q)
}

// SourcesZLibBrowse devolve a vitrine automática do Z-Library (populares, recentes ou por tema).
func (h *Handler) SourcesZLibBrowse(w http.ResponseWriter, r *http.Request) {
	if !auth.HasPermission(h.CurrentUser(r), auth.RoleDownload) {
		jsonErr(w, "Sem permissão", http.StatusForbidden)
		return
	}
	feed := r.URL.Query().Get("feed")
	lang := r.URL.Query().Get("lang")
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	results, configured, err := h.sourcesMgr.ZLibraryBrowse(r.Context(), feed, lang, page)
	if err != nil {
		jsonErr(w, err.Error(), http.StatusBadGateway)
		return
	}
	for i := range results {
		results[i].InLibrary = h.db.HasBookTitle(r.Context(), results[i].Title)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"configured": configured,
		"feed":       feed,
		"page":       page,
		"results":    results,
	})
}

// APIGetTelegramConfig devolve o estado e configuração da ponte Telegram -> Ingestão.
func (h *Handler) APIGetTelegramConfig(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if h.telegram == nil {
		_ = json.NewEncoder(w).Encode(map[string]any{"enabled": false})
		return
	}
	_ = json.NewEncoder(w).Encode(h.telegram.PublicStatus())
}

// APISaveTelegramConfig guarda o token/chat_id e ativa ou pausa a ponte Telegram.
func (h *Handler) APISaveTelegramConfig(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	var req struct {
		Enabled       bool   `json:"enabled"`
		BotToken      string `json:"bot_token"`
		AllowedChatID int64  `json:"allowed_chat_id"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
		jsonErr(w, "JSON inválido", http.StatusBadRequest)
		return
	}
	if h.telegram != nil {
		if err := h.telegram.SaveConfig(req.Enabled, req.BotToken, req.AllowedChatID); err != nil {
			jsonErr(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(h.telegram.PublicStatus())
}

// CWASources renderiza o Centro de Fontes de Livros nativo com o design CWA 2026.
func (h *Handler) CWASources(w http.ResponseWriter, r *http.Request) {
	u := h.CurrentUser(r)
	if u == nil {
		http.Redirect(w, r, "/login?next=/cwa-sources", http.StatusFound)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = h.cwaSourcesTpl.ExecuteWriter(pongo2.Context{
		"title":        "Fontes & Aquisição de Livros (CWA)",
		"current_user": u,
		"is_admin":     auth.HasPermission(u, auth.RoleAdmin),
	}, w)
}
