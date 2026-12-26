package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/crocodilestick/calibre-web-go/internal/auth"
	"github.com/crocodilestick/calibre-web-go/internal/database"
)

func TestPhase2CrossFormatProgressIsolation_BUG05(t *testing.T) {
	db, h, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()
	u := &database.User{ID: 1, Name: "admin", Role: auth.RoleAdmin, IsAdmin: true}

	if err := db.SaveBookmark(ctx, u.ID, 42, "EPUB", "epubcfi(/6/4!/4/2)"); err != nil {
		t.Fatalf("SaveBookmark EPUB: %v", err)
	}

	body, _ := json.Marshal(map[string]any{
		"progress":   "page:12",
		"percentage": 40,
		"device":     "Web Reader (PDF)",
		"format":     "pdf",
	})
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/reader/progress/{id}", h.ReaderSaveProgress)
	req := httptest.NewRequest(http.MethodPost, "/api/reader/progress/42", bytes.NewReader(body))
	req = req.WithContext(auth.WithUser(req.Context(), u))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("ReaderSaveProgress status %d: %s", w.Code, w.Body.String())
	}

	epubBm, err := db.GetBookmark(ctx, u.ID, 42, "EPUB")
	if err != nil || epubBm != "epubcfi(/6/4!/4/2)" {
		t.Fatalf("BUG-05 regressão: marcador EPUB foi sobrescrito para %q (err=%v)", epubBm, err)
	}
	pdfBm, err := db.GetBookmark(ctx, u.ID, 42, "PDF")
	if err != nil || pdfBm != "page:12" {
		t.Fatalf("esperava marcador PDF 'page:12', obteve %q (err=%v)", pdfBm, err)
	}
}

func TestPhase2MagicShelfCurrentlyReading_BUG01(t *testing.T) {
	db, _, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()
	// Garante que Currently Reading (id 3) executa sem erro de coluna "book"
	res, err := db.GetMagicShelfBooks(ctx, 3, 1, 1, 20)
	if err != nil {
		t.Fatalf("BUG-01 regressão: GetMagicShelfBooks falhou: %v", err)
	}
	if res == nil {
		t.Fatal("esperava PageResult não nulo")
	}
}
