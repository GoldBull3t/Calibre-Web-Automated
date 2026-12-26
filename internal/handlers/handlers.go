package handlers

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/crocodilestick/calibre-web-go/internal/auth"
	"github.com/crocodilestick/calibre-web-go/internal/backup"
	"github.com/crocodilestick/calibre-web-go/internal/cache"
	"github.com/crocodilestick/calibre-web-go/internal/database"
	"github.com/crocodilestick/calibre-web-go/internal/mam"
	"github.com/crocodilestick/calibre-web-go/internal/plugins"
	"github.com/crocodilestick/calibre-web-go/internal/search"
	"github.com/crocodilestick/calibre-web-go/internal/sources"
	"github.com/crocodilestick/calibre-web-go/internal/spa"
	"github.com/flosch/pongo2/v6"
)

func init() {
	_ = pongo2.RegisterFilter("filesizeformat", func(in *pongo2.Value, param *pongo2.Value) (*pongo2.Value, *pongo2.Error) {
		size := in.Integer()
		if size < 1024 {
			return pongo2.AsValue(fmt.Sprintf("%d B", size)), nil
		} else if size < 1024*1024 {
			return pongo2.AsValue(fmt.Sprintf("%.1f KB", float64(size)/1024)), nil
		} else {
			return pongo2.AsValue(fmt.Sprintf("%.1f MB", float64(size)/(1024*1024))), nil
		}
	})

	_ = pongo2.RegisterFilter("shortentitle", func(in *pongo2.Value, param *pongo2.Value) (*pongo2.Value, *pongo2.Error) {
		s := in.String()
		maxLen := 40
		if param != nil && param.Integer() > 0 {
			maxLen = param.Integer()
		}
		if len(s) > maxLen {
			return pongo2.AsValue(s[:maxLen] + "..."), nil
		}
		return pongo2.AsValue(s), nil
	})

	_ = pongo2.RegisterFilter("urlencode", func(in *pongo2.Value, param *pongo2.Value) (*pongo2.Value, *pongo2.Error) {
		return pongo2.AsValue(url.QueryEscape(in.String())), nil
	})
}

type Handler struct {
	db             *database.DB
	libraryDir     string // metadata.db, app.db, backups
	booksDir       string // books storage (Split Libraries)
	staticDir      string
	ingestDir      string
	pluginsDir     string
	searchIdx      *search.Indexer
	mamClient      *mam.Client
	pluginMgr      *plugins.Manager
	sourcesMgr     *sources.Manager
	dlQueue        *sources.DownloadQueue
	telegram       *sources.TelegramBridge
	coverCache     *cache.ByteLRUCache
	spa            *spa.Handler
	gridTpl        *pongo2.Template
	detailTpl      *pongo2.Template
	modalTpl       *pongo2.Template
	readerTpl      *pongo2.Template
	entitiesTpl    *pongo2.Template
	searchFormTpl  *pongo2.Template
	adminTpl       *pongo2.Template
	tasksTpl       *pongo2.Template
	statsTpl       *pongo2.Template
	duplicatesTpl  *pongo2.Template
	loginTpl       *pongo2.Template
	bookEditTpl    *pongo2.Template
	shelfEditTpl   *pongo2.Template
	cwaSettingsTpl *pongo2.Template
	cwaConvertTpl  *pongo2.Template
	cwaFixerTpl    *pongo2.Template
	cwaBackupTpl   *pongo2.Template
	cwaSourcesTpl  *pongo2.Template
}

func New(db *database.DB, libraryDir, booksDir, staticDir, ingestDir, pluginsDir string) (*Handler, error) {
	if booksDir == "" {
		booksDir = libraryDir
	}
	if pluginsDir == "" {
		pluginsDir = filepath.Join(libraryDir, "plugins")
	}

	h := &Handler{
		db:         db,
		libraryDir: libraryDir,
		booksDir:   booksDir,
		staticDir:  staticDir,
		ingestDir:  ingestDir,
		pluginsDir: pluginsDir,
		coverCache: cache.NewByteLRUCache(8 * 1024 * 1024), // 8 MB LRU em memória para capas
	}

	if db.AppDB() != nil {
		var idxErr error
		h.searchIdx, idxErr = search.NewIndexer(db.AppDB(), booksDir)
		if idxErr != nil {
			log.Printf("[WARN] Falha ao inicializar índice FTS5: %v", idxErr)
		}
	}
	h.mamClient = mam.NewClient(os.Getenv("MAM_ID"))
	h.telegram = sources.NewTelegramBridge(filepath.Join(libraryDir, "telegram_ingest.json"), ingestDir)
	var pmErr error
	h.pluginMgr, pmErr = plugins.NewManager(pluginsDir)
	if pmErr != nil {
		log.Printf("[WARN] Falha ao inicializar gestor de plugins: %v", pmErr)
	}
	h.sourcesMgr = sources.NewManager(filepath.Join(libraryDir, "book_sources.json"))
	h.dlQueue = sources.NewDownloadQueue(h.sourcesMgr, ingestDir, 3)

	var err error
	h.gridTpl, err = pongo2.FromString(gridHTML)
	if err != nil {
		return nil, fmt.Errorf("erro ao compilar grid template: %w", err)
	}

	h.detailTpl, err = pongo2.FromString(detailHTML)
	if err != nil {
		return nil, fmt.Errorf("erro ao compilar detail template: %w", err)
	}

	h.modalTpl, err = pongo2.FromString(modalHTML)
	if err != nil {
		return nil, fmt.Errorf("erro ao compilar modal template: %w", err)
	}

	h.readerTpl, err = pongo2.FromString(readerHTML)
	if err != nil {
		return nil, fmt.Errorf("erro ao compilar reader template: %w", err)
	}

	h.entitiesTpl, err = pongo2.FromString(entitiesHTML)
	if err != nil {
		return nil, fmt.Errorf("erro ao compilar entities template: %w", err)
	}

	h.searchFormTpl, err = pongo2.FromString(searchFormHTML)
	if err != nil {
		return nil, fmt.Errorf("erro ao compilar searchForm template: %w", err)
	}

	h.adminTpl, err = pongo2.FromString(adminHTML)
	if err != nil {
		return nil, fmt.Errorf("erro ao compilar admin template: %w", err)
	}

	h.tasksTpl, err = pongo2.FromString(tasksHTML)
	if err != nil {
		return nil, fmt.Errorf("erro ao compilar tasks template: %w", err)
	}

	h.statsTpl, err = pongo2.FromString(statsHTML)
	if err != nil {
		return nil, fmt.Errorf("erro ao compilar stats template: %w", err)
	}

	h.duplicatesTpl, err = pongo2.FromString(duplicatesHTML)
	if err != nil {
		return nil, fmt.Errorf("erro ao compilar duplicates template: %w", err)
	}

	h.loginTpl, err = pongo2.FromString(loginHTML)
	if err != nil {
		return nil, fmt.Errorf("erro ao compilar login template: %w", err)
	}

	h.bookEditTpl, err = pongo2.FromString(bookEditHTML)
	if err != nil {
		return nil, fmt.Errorf("erro ao compilar bookEdit template: %w", err)
	}

	h.shelfEditTpl, err = pongo2.FromString(shelfEditHTML)
	if err != nil {
		return nil, fmt.Errorf("erro ao compilar shelfEdit template: %w", err)
	}

	h.cwaSettingsTpl, err = pongo2.FromString(cwaSettingsHTML)
	if err != nil {
		return nil, fmt.Errorf("erro ao compilar cwaSettings template: %w", err)
	}

	h.cwaConvertTpl, err = pongo2.FromString(cwaConvertHTML)
	if err != nil {
		return nil, fmt.Errorf("erro ao compilar cwaConvert template: %w", err)
	}

	h.cwaFixerTpl, err = pongo2.FromString(cwaFixerHTML)
	if err != nil {
		return nil, fmt.Errorf("erro ao compilar cwaFixer template: %w", err)
	}

	h.cwaBackupTpl, err = pongo2.FromString(cwaBackupHTML)
	if err != nil {
		return nil, fmt.Errorf("erro ao compilar cwaBackup template: %w", err)
	}

	h.cwaSourcesTpl, err = pongo2.FromString(cwaSourcesHTML)
	if err != nil {
		return nil, fmt.Errorf("erro ao compilar cwaSources template: %w", err)
	}

	return h, nil
}

// ServeStatic serve ficheiros estáticos diretamente do disco com cacheamento seguro.
func (h *Handler) ServeStatic(w http.ResponseWriter, r *http.Request) {
	relPath := strings.TrimPrefix(r.URL.Path, "/static/")
	cleanStaticDir := filepath.Clean(h.staticDir)
	fullPath := filepath.Clean(filepath.Join(cleanStaticDir, filepath.FromSlash(relPath)))
	relToBase, relErr := filepath.Rel(cleanStaticDir, fullPath)
	if relErr != nil || relToBase == ".." || strings.HasPrefix(relToBase, ".."+string(filepath.Separator)) {
		http.NotFound(w, r)
		return
	}

	fi, err := os.Stat(fullPath)
	if err != nil || fi.IsDir() {
		// Aliases de compatibilidade para capas genéricas e leitores EPUB
		if relPath == "images/cover_placeholder.svg" || relPath == "cover_placeholder.svg" {
			fallbackCover := filepath.Join(h.staticDir, "generic_cover.svg")
			if fiC, errC := os.Stat(fallbackCover); errC == nil && !fiC.IsDir() {
				w.Header().Set("Cache-Control", "public, max-age=86400")
				w.Header().Set("Content-Type", "image/svg+xml")
				http.ServeFile(w, r, fallbackCover)
				return
			}
		}
		// Aliases comuns de compatibilidade para leitores EPUB
		if relPath == "js/libs/jszip.min.js" || relPath == "js/libs/jszip.js" {
			fallbackZip := filepath.Join(h.staticDir, "js", "compress", "jszip_epub.min.js")
			if fiZ, errZ := os.Stat(fallbackZip); errZ == nil && !fiZ.IsDir() {
				w.Header().Set("Cache-Control", "public, max-age=86400")
				w.Header().Set("Content-Type", "application/javascript")
				http.ServeFile(w, r, fallbackZip)
				return
			}
		}
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Cache-Control", "no-cache, must-revalidate")
	http.ServeFile(w, r, fullPath)
}

// RobotsTxt entrega robots.txt padrão.
func (h *Handler) RobotsTxt(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("User-agent: *\nDisallow: /admin/\nDisallow: /download/\n"))
}

// CurrentUser recupera o utilizador autenticado a partir do contexto da requisição ou cookie de sessão.
func (h *Handler) CurrentUser(r *http.Request) *database.User {
	if u := auth.UserFromContext(r.Context()); u != nil {
		return u
	}
	var token string
	if c, err := r.Cookie("session"); err == nil && c.Value != "" {
		token = c.Value
	} else if c, err := r.Cookie("session_key"); err == nil && c.Value != "" {
		token = c.Value
	}
	if token != "" {
		if u, err := h.db.GetUserBySessionKey(r.Context(), token); err == nil && u != nil {
			return u
		}
	}
	return nil
}

// AuthenticatedUser retorna o utilizador autenticado real (exclui utilizador anónimo Guest).
func (h *Handler) AuthenticatedUser(r *http.Request) *database.User {
	u := h.CurrentUser(r)
	if u == nil || strings.EqualFold(u.Name, "Guest") {
		return nil
	}
	return u
}

// AuthMiddleware injeta o utilizador na requisição através da validação da sessão no cookie.
func (h *Handler) AuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var currentUser *database.User
		var token string
		if c, err := r.Cookie("session"); err == nil && c.Value != "" {
			token = c.Value
		} else if c, err := r.Cookie("session_key"); err == nil && c.Value != "" {
			token = c.Value
		}
		if token != "" {
			if u, err := h.db.GetUserBySessionKey(r.Context(), token); err == nil && u != nil {
				currentUser = u
			}
		}

		if currentUser == nil && strings.HasPrefix(r.URL.Path, "/opds") {
			if username, password, ok := r.BasicAuth(); ok && username != "" {
				if u, err := h.db.GetUserByName(r.Context(), username); err == nil && u != nil && auth.CheckPassword(u.PasswordHash, password) {
					currentUser = u
				}
			}
		}

		if currentUser == nil && h.db.GetBoolSetting(r.Context(), "config_anonbrowse", false) {
			if guest, err := h.db.GetUserByName(r.Context(), "Guest"); err == nil && guest != nil {
				currentUser = guest
			}
		}

		ctx := r.Context()
		if currentUser != nil {
			ctx = auth.WithUser(ctx, currentUser)
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RecoveryMiddleware protege o servidor em produção contra panics em handlers HTTP.
func (h *Handler) RecoveryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("[PANIC RECOVERED] %s %s: %v\n%s", r.Method, r.URL.Path, rec, debug.Stack())
				if strings.HasPrefix(r.URL.Path, "/api/") {
					writeJSONError(w, http.StatusInternalServerError, "Erro interno do servidor")
				} else {
					http.Error(w, "Erro interno do servidor", http.StatusInternalServerError)
				}
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// SetSPA regista o handler SPA para servir leitores modernos em Svelte diretamente nas rotas /read/*.
// CSRFMiddleware valida Origin/Referer/Sec-Fetch-Site em pedidos mutáveis (POST/PUT/DELETE/PATCH).
func (h *Handler) CSRFMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch:
			if sfs := r.Header.Get("Sec-Fetch-Site"); sfs != "" && sfs != "same-origin" && sfs != "none" {
				http.Error(w, "CSRF protection: cross-site request blocked", http.StatusForbidden)
				return
			}
			if origin := r.Header.Get("Origin"); origin != "" {
				if origin == "null" {
					http.Error(w, "CSRF protection: null origin blocked", http.StatusForbidden)
					return
				}
				if u, err := url.Parse(origin); err != nil || !strings.EqualFold(u.Host, r.Host) {
					http.Error(w, "CSRF protection: origin mismatch", http.StatusForbidden)
					return
				}
			} else if ref := r.Header.Get("Referer"); ref != "" {
				if u, err := url.Parse(ref); err != nil || !strings.EqualFold(u.Host, r.Host) {
					http.Error(w, "CSRF protection: referer mismatch", http.StatusForbidden)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// SetSPA regista o handler SPA para servir leitores modernos em Svelte diretamente nas rotas /read/*.
func (h *Handler) SetSPA(s *spa.Handler) {
	h.spa = s
}

// StartBackgroundAutomations inicia a ponte Telegram, wishlist automática e backups diários.
func (h *Handler) StartBackgroundAutomations(ctx context.Context) {
	if h.telegram != nil {
		h.telegram.Start(ctx)
	}
	go func() {
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				bDir := filepath.Join(h.libraryDir, "backups")
				if name, err := backup.CreateBackup(h.libraryDir, bDir); err == nil {
					log.Printf("[Backup] Backup automático criado: %s", name)
					if list, lErr := backup.ListBackups(bDir); lErr == nil && len(list) > 7 {
						for _, old := range list[7:] {
							_ = os.Remove(filepath.Join(bDir, old.Filename))
						}
					}
				}
			}
		}
	}()
	go func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Minute):
		}
		h.ProcessWishlistOnce(ctx)
		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				h.ProcessWishlistOnce(ctx)
			}
		}
	}()
}
