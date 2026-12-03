package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWishlistLifecycle(t *testing.T) {
	db, h, cleanup := setupTestDB(t)
	defer cleanup()

	sess := "test-wishlist-sess"
	_ = db.CreateUserSession(context.Background(), 1, sess)
	cookie := &http.Cookie{Name: "session", Value: sess}

	// 1. Adicionar item
	reqAdd := httptest.NewRequest(http.MethodPost, "/api/wishlist", strings.NewReader(`{"title":"Project Hail Mary","author":"Andy Weir","preferred_format":"EPUB"}`))
	reqAdd.AddCookie(cookie)
	wAdd := httptest.NewRecorder()
	h.APIAddWishlist(wAdd, reqAdd)
	if wAdd.Code != http.StatusOK {
		t.Fatalf("APIAddWishlist falhou: %d %s", wAdd.Code, wAdd.Body.String())
	}

	// 2. Listar itens
	reqList := httptest.NewRequest(http.MethodGet, "/api/wishlist", nil)
	reqList.AddCookie(cookie)
	wList := httptest.NewRecorder()
	h.APIListWishlist(wList, reqList)
	if wList.Code != http.StatusOK {
		t.Fatalf("APIListWishlist falhou: %d", wList.Code)
	}
	var listResp struct {
		Count int `json:"count"`
	}
	_ = json.Unmarshal(wList.Body.Bytes(), &listResp)
	if listResp.Count != 1 {
		t.Fatalf("esperado count=1, obteve %d", listResp.Count)
	}
}
