package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestZLibraryLoginAndQuotaMock(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/eapi/user/login":
			_, _ = w.Write([]byte(`{"success":1,"user":{"id":42,"remix_userid":"42","remix_userkey":"secretkey"}}`))
		case "/eapi/user/profile":
			_, _ = w.Write([]byte(`{"success":1,"user":{"downloads_today":3,"downloads_limit":10}}`))
		}
	}))
	defer srv.Close()

	mgr := NewManager(filepath.Join(t.TempDir(), "sources.json"))
	mgr.providers["zlibrary"] = zLibrary{}
	if err := mgr.ZLibraryLogin(context.Background(), srv.URL, "user@example.com", "pass"); err != nil {
		t.Fatalf("ZLibraryLogin falhou: %v", err)
	}
	q, err := mgr.GetZLibraryQuota(context.Background())
	if err != nil || !q.Configured || q.DownloadsLeft != 7 {
		t.Fatalf("GetZLibraryQuota inesperado: %+v (err=%v)", q, err)
	}
}

func TestZLibraryTrailingSlashAndAnnasFormatExtraction(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/eapi/book/search":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":1,"books":[{"id":10,"hash":"AbCd1234","title":"Test Book","author":"Author","extension":"epub","filesizeString":"1.5 MB"}]}`))
		case "/eapi/book/10/AbCd1234/file":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"file":{"downloadLink":"https://cdn.example/book.epub","extension":"epub"}}`))
		case "/search":
			_, _ = w.Write([]byte(`<a href="/md5/0123456789abcdef0123456789abcdef">Foundation Isaac Asimov EPUB 2.4MB</a>`))
		}
	}))
	defer srv.Close()

	z := zLibrary{}
	zCfg := map[string]string{"base_url": srv.URL + "///", "user_id": "1", "user_key": "k"}
	zRes, err := z.Search(context.Background(), srv.Client(), zCfg, "test")
	if err != nil || len(zRes) != 1 || zRes[0].ID != "10/AbCd1234" {
		t.Fatalf("ZLibrary search falhou: %+v (err=%v)", zRes, err)
	}
	if dl, err := z.Resolve(context.Background(), srv.Client(), zCfg, "10/AbCd1234"); err != nil || dl.URL == "" {
		t.Fatalf("ZLibrary resolve com hash alfanumérico falhou: %+v (err=%v)", dl, err)
	}

	a := annasArchive{}
	aCfg := map[string]string{"base_url": "http://127.0.0.1:1," + srv.URL + "/", "api_key": "k"}
	aRes, err := a.Search(context.Background(), srv.Client(), aCfg, "foundation")
	if err != nil || len(aRes) != 1 || aRes[0].Format != "EPUB" || aRes[0].Size != "2.4MB" {
		t.Fatalf("Annas fallback/extraction falhou: %+v (err=%v)", aRes, err)
	}
}
