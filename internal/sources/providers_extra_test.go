package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestParseAtomFeedAndTorznab(t *testing.T) {
	atomXML := `<?xml version="1.0" encoding="utf-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <entry>
    <id>urn:se:1</id>
    <title>Frankenstein</title>
    <author><name>Mary Shelley</name></author>
    <link rel="http://opds-spec.org/acquisition" type="application/epub+zip" href="/ebooks/frankenstein.epub"/>
    <link rel="http://opds-spec.org/image/thumbnail" href="/images/frankenstein.jpg"/>
  </entry>
</feed>`

	res, err := parseAtomFeedResults("standardebooks", "https://standardebooks.org", []byte(atomXML), 10)
	if err != nil || len(res) != 1 {
		t.Fatalf("esperado 1 resultado Atom, obteve %d (err=%v)", len(res), err)
	}
	if res[0].Title != "Frankenstein" || res[0].Author != "Mary Shelley" || res[0].ID != "https://standardebooks.org/ebooks/frankenstein.epub" {
		t.Fatalf("resultado inesperado: %+v", res[0])
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(`<rss><channel><item>
			<title>Dune EPUB</title>
			<enclosure url="https://indexer.local/dl/1.torrent" length="2048000" type="application/x-bittorrent"/>
		</item></channel></rss>`))
	}))
	defer srv.Close()

	tz := torznab{}
	tRes, err := tz.Search(context.Background(), srv.Client(), map[string]string{"base_url": srv.URL, "api_key": "k"}, "Dune")
	if err != nil || len(tRes) != 1 || tRes[0].Format != "EPUB" {
		t.Fatalf("Torznab search inesperado: %+v (err=%v)", tRes, err)
	}
}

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
	if err := mgr.ZLibraryLogin(context.Background(), srv.URL, "user@example.com", "pass"); err != nil {
		t.Fatalf("ZLibraryLogin falhou: %v", err)
	}
	q, err := mgr.GetZLibraryQuota(context.Background())
	if err != nil || !q.Configured || q.DownloadsLeft != 7 {
		t.Fatalf("GetZLibraryQuota inesperado: %+v (err=%v)", q, err)
	}
}
