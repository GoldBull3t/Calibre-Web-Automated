package handlers_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/crocodilestick/calibre-web-go/internal/auth"
)

func TestCheckPasswordRejectsEmptyAndPlaintext(t *testing.T) {
	if auth.CheckPassword("", "") {
		t.Fatal("CheckPassword não deve aceitar hash vazio mesmo com senha vazia")
	}
	if auth.CheckPassword("admin123", "admin123") {
		t.Fatal("CheckPassword não deve aceitar senha em texto claro")
	}
	if auth.CheckPassword("pbkdf2:sha256:1$salt$", "anything") {
		t.Fatal("CheckPassword não deve aceitar segmento de hash vazio")
	}
}

func TestSecurityEndpointsRequireAuth(t *testing.T) {
	_, h, cleanup := setupTestDB(t)
	defer cleanup()

	// 1. OIDC Callback deve falhar quando OIDC está desativado
	reqOIDC := httptest.NewRequest(http.MethodGet, "/auth/oidc/callback?state=x&code=y", nil)
	reqOIDC.AddCookie(&http.Cookie{Name: "cwa_oidc_state", Value: "x"})
	wOIDC := httptest.NewRecorder()
	h.OIDCCallback(wOIDC, reqOIDC)
	if wOIDC.Code != http.StatusForbidden {
		t.Fatalf("OIDCCallback deveria retornar 403 quando desativado, obteve %d", wOIDC.Code)
	}

	// 2. Passkey Login Verify sem assinatura/desafio válido deve falhar
	reqPK := httptest.NewRequest(http.MethodPost, "/api/auth/passkey/login/verify", strings.NewReader(`{"credential_id":"fake"}`))
	wPK := httptest.NewRecorder()
	h.APIPasskeyLoginVerify(wPK, reqPK)
	if wPK.Code != http.StatusBadRequest && wPK.Code != http.StatusUnauthorized {
		t.Fatalf("APIPasskeyLoginVerify deveria rejeitar credencial sem assinatura, obteve %d", wPK.Code)
	}

	// 3. KoboSync e KoboProfile sem token válido devem retornar 401
	reqKobo := httptest.NewRequest(http.MethodGet, "/kobo/invalid-token/v1/library/sync", nil)
	reqKobo.SetPathValue("token", "invalid-token")
	wKobo := httptest.NewRecorder()
	h.KoboSync(wKobo, reqKobo)
	if wKobo.Code != http.StatusUnauthorized {
		t.Fatalf("KoboSync sem token válido deveria retornar 401, obteve %d", wKobo.Code)
	}

	reqKoboProf := httptest.NewRequest(http.MethodGet, "/kobo/invalid-token/v1/user/profile", nil)
	reqKoboProf.SetPathValue("token", "invalid-token")
	wKoboProf := httptest.NewRecorder()
	h.KoboProfile(wKoboProf, reqKoboProf)
	if wKoboProf.Code != http.StatusUnauthorized {
		t.Fatalf("KoboProfile sem token válido deveria retornar 401, obteve %d", wKoboProf.Code)
	}

	// 4. Endpoints NextGen / Admin protegidos
	reqCWA := httptest.NewRequest(http.MethodGet, "/api/cwa/settings", nil)
	wCWA := httptest.NewRecorder()
	h.APIGetCWASettings(wCWA, reqCWA)
	if wCWA.Code != http.StatusForbidden {
		t.Fatalf("APIGetCWASettings sem admin deveria retornar 403, obteve %d", wCWA.Code)
	}

	reqQuar := httptest.NewRequest(http.MethodGet, "/api/quarantine", nil)
	wQuar := httptest.NewRecorder()
	h.APIQuarantine(wQuar, reqQuar)
	if wQuar.Code != http.StatusForbidden {
		t.Fatalf("APIQuarantine sem admin deveria retornar 403, obteve %d", wQuar.Code)
	}

	reqShelf := httptest.NewRequest(http.MethodPost, "/api/shelves", strings.NewReader(`{"name":"hack"}`))
	wShelf := httptest.NewRecorder()
	h.APICreateShelf(wShelf, reqShelf)
	if wShelf.Code != http.StatusUnauthorized {
		t.Fatalf("APICreateShelf sem auth deveria retornar 401, obteve %d", wShelf.Code)
	}
}

func TestServeStaticBlocksPathTraversal(t *testing.T) {
	_, h, cleanup := setupTestDB(t)
	defer cleanup()

	req := httptest.NewRequest(http.MethodGet, `/static/..\..\go.mod`, nil)
	w := httptest.NewRecorder()
	h.ServeStatic(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("ServeStatic deveria bloquear path traversal com 404, obteve %d", w.Code)
	}
}

func TestRecoveryMiddlewareCatchesPanics(t *testing.T) {
	_, h, cleanup := setupTestDB(t)
	defer cleanup()

	panicking := h.RecoveryMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom")
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/test-panic", nil)
	w := httptest.NewRecorder()
	panicking.ServeHTTP(w, req)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("RecoveryMiddleware deveria retornar 500, obteve %d", w.Code)
	}
	if !strings.Contains(w.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("Esperado Content-Type JSON em /api/ panic, obteve %q", w.Header().Get("Content-Type"))
	}
}

func TestCSRFMiddlewareBlocksCrossOriginPost(t *testing.T) {
	_, h, cleanup := setupTestDB(t)
	defer cleanup()

	protected := h.CSRFMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Cross-origin POST deve ser bloqueado
	reqBad := httptest.NewRequest(http.MethodPost, "/api/shelves", nil)
	reqBad.Host = "library.local"
	reqBad.Header.Set("Origin", "https://evil.example")
	wBad := httptest.NewRecorder()
	protected.ServeHTTP(wBad, reqBad)
	if wBad.Code != http.StatusForbidden {
		t.Fatalf("CSRFMiddleware deveria bloquear POST cross-origin com 403, obteve %d", wBad.Code)
	}

	// Same-origin POST deve passar
	reqOK := httptest.NewRequest(http.MethodPost, "/api/shelves", nil)
	reqOK.Host = "library.local"
	reqOK.Header.Set("Origin", "https://library.local")
	wOK := httptest.NewRecorder()
	protected.ServeHTTP(wOK, reqOK)
	if wOK.Code != http.StatusOK {
		t.Fatalf("CSRFMiddleware deveria permitir POST same-origin com 200, obteve %d", wOK.Code)
	}
}
