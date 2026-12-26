package handlers_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/crocodilestick/calibre-web-go/internal/auth"
	"github.com/crocodilestick/calibre-web-go/internal/database"
	"github.com/crocodilestick/calibre-web-go/internal/mail"
)

func TestPhase1RegisteredUserNotAdmin_SEC01(t *testing.T) {
	db, h, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()
	if err := db.SetBoolSetting(ctx, "config_public_reg", true); err != nil {
		t.Fatalf("SetBoolSetting: %v", err)
	}

	form := url.Values{
		"username": {"normaluser"},
		"email":    {"normal@example.com"},
		"password": {"StrongPass123!"},
	}
	req := httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	h.Register(w, req)
	if w.Code != http.StatusFound {
		t.Fatalf("esperava 302 no registo, obteve %d (%s)", w.Code, w.Body.String())
	}

	u, err := db.GetUserByName(ctx, "normaluser")
	if err != nil {
		t.Fatalf("GetUserByName: %v", err)
	}
	if u.IsAdmin {
		t.Fatalf("SEC-01 regressão: utilizador registado recebeu IsAdmin=true (role=%d)", u.Role)
	}
	if auth.HasPermission(u, auth.RoleAdmin) {
		t.Fatalf("SEC-01 regressão: HasPermission(RoleAdmin) devolveu true para role=%d", u.Role)
	}

	// Verifica que /api/admin/users devolve 403
	reqAdmin := httptest.NewRequest(http.MethodGet, "/api/admin/users", nil)
	reqAdmin = reqAdmin.WithContext(auth.WithUser(reqAdmin.Context(), u))
	wAdmin := httptest.NewRecorder()
	h.APIAdminUsers(wAdmin, reqAdmin)
	if wAdmin.Code != http.StatusForbidden {
		t.Fatalf("esperava 403 em APIAdminUsers para utilizador normal, obteve %d", wAdmin.Code)
	}
}

func TestPhase1KoboAndPublicReg_SEC03_SEC04(t *testing.T) {
	_, h, cleanup := setupTestDB(t)
	defer cleanup()

	// config_public_reg = 0 por defeito -> Register e KOSyncCreateUser devem devolver 403
	regForm := url.Values{"username": {"x"}, "email": {"x@example.com"}, "password": {"Pass1234!"}}
	reqReg := httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(regForm.Encode()))
	reqReg.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	wReg := httptest.NewRecorder()
	h.Register(wReg, reqReg)
	if wReg.Code != http.StatusForbidden {
		t.Fatalf("SEC-04 regressão: Register sem config_public_reg devia devolver 403, obteve %d", wReg.Code)
	}

	reqKO := httptest.NewRequest(http.MethodPost, "/users/create", strings.NewReader(`{"username":"ko","password":"secret"}`))
	wKO := httptest.NewRecorder()
	h.KOSyncCreateUser(wKO, reqKO)
	if wKO.Code != http.StatusForbidden {
		t.Fatalf("SEC-04 regressão: KOSyncCreateUser sem config_public_reg devia devolver 403, obteve %d", wKO.Code)
	}

	// SEC-03: Token Kobo inválido através de AuthMiddleware não pode cair para Guest
	mux := http.NewServeMux()
	mux.HandleFunc("GET /kobo/{token}/v1/user/profile", h.KoboProfile)
	wrapped := h.AuthMiddleware(mux)

	reqKobo := httptest.NewRequest(http.MethodGet, "/kobo/invalid-token-999/v1/user/profile", nil)
	wKobo := httptest.NewRecorder()
	wrapped.ServeHTTP(wKobo, reqKobo)
	if wKobo.Code != http.StatusUnauthorized {
		t.Fatalf("SEC-03 regressão: Kobo com token inválido devia devolver 401, obteve %d", wKobo.Code)
	}
}

func TestPhase1CSRFNullOriginAndMailCRLF_SEC07_SEC09(t *testing.T) {
	_, h, cleanup := setupTestDB(t)
	defer cleanup()

	// SEC-09: Origin: null deve ser bloqueado
	called := false
	csrf := h.CSRFMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))
	req := httptest.NewRequest(http.MethodPost, "http://example.com/api/shelves", nil)
	req.Host = "example.com"
	req.Header.Set("Origin", "null")
	w := httptest.NewRecorder()
	csrf.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden || called {
		t.Fatalf("SEC-09 regressão: Origin: null devia ser bloqueado com 403, obteve %d", w.Code)
	}

	// SEC-07: CRLF em destinatário SMTP deve ser rejeitado
	err := mail.SendTestEmail(mail.SMTPSettings{Server: "127.0.0.1", Port: 2525, From: "app@example.com"}, "a@b.com\r\nBcc: evil@example.com")
	if err == nil {
		t.Fatal("SEC-07 regressão: SendTestEmail devia rejeitar CRLF")
	}
}

func TestPhase1QuarantineUUID_BUG03(t *testing.T) {
	db, h, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()
	uuidID := "550e8400-e29b-41d4-a716-446655440000"
	if err := db.AddQuarantineItem(ctx, database.QuarantineItem{
		ID:       uuidID,
		Filename: "bad.epub",
		FilePath: "/tmp/bad.epub",
		Reason:   "corrupted",
	}); err != nil {
		t.Fatalf("AddQuarantineItem: %v", err)
	}

	adminUser := &database.User{ID: 1, Name: "admin", Role: auth.RoleAdmin, IsAdmin: true}
	mux := http.NewServeMux()
	mux.HandleFunc("DELETE /api/quarantine/{id}", h.APIDeleteQuarantine)
	req := httptest.NewRequest(http.MethodDelete, "/api/quarantine/"+uuidID, nil)
	req = req.WithContext(auth.WithUser(req.Context(), adminUser))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("BUG-03 regressão: APIDeleteQuarantine com UUID devia devolver 200, obteve %d (%s)", w.Code, w.Body.String())
	}

	items, _ := db.ListQuarantineItems(ctx, "")
	if len(items) != 0 {
		t.Fatalf("esperava 0 itens em quarentena após eliminação, obteve %d", len(items))
	}
}
