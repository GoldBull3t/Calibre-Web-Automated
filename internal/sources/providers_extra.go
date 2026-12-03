package sources

import (
	"context"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// --- Atom / OPDS XML structures ---

type atomFeed struct {
	Entries []atomEntry `xml:"entry"`
}

type atomEntry struct {
	ID      string       `xml:"id"`
	Title   string       `xml:"title"`
	Updated string       `xml:"updated"`
	Authors []atomAuthor `xml:"author"`
	Links   []atomLink   `xml:"link"`
}

type atomAuthor struct {
	Name string `xml:"name"`
}

type atomLink struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr"`
	Type string `xml:"type,attr"`
}

func parseAtomFeedResults(sourceID, baseURL string, body []byte, maxItems int) ([]Result, error) {
	var feed atomFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		return nil, fmt.Errorf("falha ao interpretar feed OPDS: %w", err)
	}
	base, _ := url.Parse(baseURL)
	resolveHref := func(href string) string {
		if href == "" || base == nil {
			return href
		}
		if u, err := url.Parse(href); err == nil {
			return base.ResolveReference(u).String()
		}
		return href
	}

	var out []Result
	for _, e := range feed.Entries {
		var dlHref, coverHref, fmtName string
		for _, l := range e.Links {
			if strings.Contains(l.Rel, "acquisition") {
				if dlHref == "" || strings.Contains(l.Type, "epub") {
					dlHref = resolveHref(l.Href)
					switch {
					case strings.Contains(l.Type, "epub"):
						fmtName = "EPUB"
					case strings.Contains(l.Type, "pdf"):
						fmtName = "PDF"
					case strings.Contains(l.Type, "mobi"):
						fmtName = "MOBI"
					}
				}
			} else if strings.Contains(l.Rel, "image") && coverHref == "" {
				coverHref = resolveHref(l.Href)
			}
		}
		if dlHref == "" {
			continue
		}
		var authors []string
		for _, a := range e.Authors {
			if strings.TrimSpace(a.Name) != "" {
				authors = append(authors, strings.TrimSpace(a.Name))
			}
		}
		if fmtName == "" {
			fmtName = "EPUB"
		}
		out = append(out, Result{
			Source: sourceID,
			ID:     dlHref,
			Title:  strings.TrimSpace(e.Title),
			Author: strings.Join(authors, ", "),
			Format: fmtName,
			Cover:  coverHref,
		})
		if len(out) >= maxItems {
			break
		}
	}
	return out, nil
}

// --- 5. Standard Ebooks (Domínio Público de Alta Qualidade) ---

type standardEbooks struct{}

func (standardEbooks) ID() string   { return "standardebooks" }
func (standardEbooks) Name() string { return "Standard Ebooks" }
func (standardEbooks) Description() string {
	return "Edições de domínio público com tipografia e formatação de excelência (EPUB). Não requer chave."
}
func (standardEbooks) Fields() []Field               { return nil }
func (standardEbooks) Configured(map[string]string) bool { return true }

func (standardEbooks) Test(ctx context.Context, c *http.Client, _ map[string]string) error {
	_, err := doReq(ctx, c, http.MethodGet, "https://standardebooks.org/opds/all", nil, nil)
	return err
}

func (standardEbooks) Search(ctx context.Context, c *http.Client, _ map[string]string, q string) ([]Result, error) {
	u := "https://standardebooks.org/opds/all?query=" + url.QueryEscape(q)
	b, err := doReq(ctx, c, http.MethodGet, u, nil, nil)
	if err != nil {
		return nil, err
	}
	return parseAtomFeedResults("standardebooks", "https://standardebooks.org", b, 25)
}

func (standardEbooks) Resolve(_ context.Context, _ *http.Client, _ map[string]string, id string) (*Download, error) {
	u, err := url.Parse(id)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("URL Standard Ebooks inválido")
	}
	return &Download{URL: id}, nil
}

// --- 6. Catálogo OPDS Externo Genérico ---

type opdsCatalog struct{}

func (opdsCatalog) ID() string   { return "opds_ext" }
func (opdsCatalog) Name() string { return "Catálogo OPDS Externo" }
func (opdsCatalog) Description() string {
	return "Ligue qualquer servidor ou biblioteca OPDS 1.2 externa (Calibre, Kavita, Komga, etc.)."
}
func (opdsCatalog) Fields() []Field {
	return []Field{
		{Key: "base_url", Label: "URL do Feed OPDS (ex: https://exemplo.org/opds)"},
		{Key: "username", Label: "Utilizador (opcional)", Optional: true},
		{Key: "password", Label: "Palavra-passe (opcional)", Secret: true, Optional: true},
	}
}
func (opdsCatalog) Configured(cfg map[string]string) bool { return cfg["base_url"] != "" }

func opdsAuthHeader(cfg map[string]string) http.Header {
	if cfg["username"] == "" && cfg["password"] == "" {
		return nil
	}
	h := http.Header{}
	token := base64.StdEncoding.EncodeToString([]byte(cfg["username"] + ":" + cfg["password"]))
	h.Set("Authorization", "Basic "+token)
	return h
}

func opdsAuthMap(cfg map[string]string) map[string]string {
	if cfg["username"] == "" && cfg["password"] == "" {
		return nil
	}
	token := base64.StdEncoding.EncodeToString([]byte(cfg["username"] + ":" + cfg["password"]))
	return map[string]string{"Authorization": "Basic " + token}
}

func (opdsCatalog) Test(ctx context.Context, c *http.Client, cfg map[string]string) error {
	base := strings.TrimRight(cfg["base_url"], "/")
	if base == "" {
		return errors.New("base_url obrigatório")
	}
	b, err := doReq(ctx, c, http.MethodGet, base, nil, opdsAuthMap(cfg))
	if err != nil {
		return err
	}
	if !strings.Contains(string(b), "<feed") {
		return errors.New("o URL não devolveu um feed Atom/OPDS válido")
	}
	return nil
}

func (opdsCatalog) Search(ctx context.Context, c *http.Client, cfg map[string]string, q string) ([]Result, error) {
	base := strings.TrimRight(cfg["base_url"], "/")
	if base == "" {
		return nil, errors.New("base_url não configurado")
	}
	searchURL := base + "?query=" + url.QueryEscape(q)
	if strings.Contains(base, "?") {
		searchURL = base + "&query=" + url.QueryEscape(q)
	}
	b, err := doReq(ctx, c, http.MethodGet, searchURL, nil, opdsAuthMap(cfg))
	if err != nil {
		return nil, err
	}
	return parseAtomFeedResults("opds_ext", base, b, 25)
}

func (opdsCatalog) Resolve(_ context.Context, _ *http.Client, cfg map[string]string, id string) (*Download, error) {
	u, err := url.Parse(id)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("URL de aquisição OPDS inválido")
	}
	return &Download{URL: id, Header: opdsAuthHeader(cfg)}, nil
}

// --- 7. Torznab (Prowlarr / Jackett) ---

type torznabRSS struct {
	Channel struct {
		Items []struct {
			Title     string `xml:"title"`
			Link      string `xml:"link"`
			Size      int64  `xml:"size"`
			Enclosure struct {
				URL    string `xml:"url,attr"`
				Length int64  `xml:"length,attr"`
				Type   string `xml:"type,attr"`
			} `xml:"enclosure"`
		} `xml:"item"`
	} `xml:"channel"`
}

type torznab struct{}

func (torznab) ID() string   { return "torznab" }
func (torznab) Name() string { return "Prowlarr / Jackett (Torznab)" }
func (torznab) Description() string {
	return "Integração universal com Prowlarr ou Jackett via protocolo Torznab para pesquisa em indexers."
}
func (torznab) Fields() []Field {
	return []Field{
		{Key: "base_url", Label: "Endpoint Torznab (ex: http://prowlarr:9696/1/api)"},
		{Key: "api_key", Label: "API Key", Secret: true},
	}
}
func (torznab) Configured(cfg map[string]string) bool {
	return cfg["base_url"] != "" && cfg["api_key"] != ""
}

func (torznab) Test(ctx context.Context, c *http.Client, cfg map[string]string) error {
	base := strings.TrimRight(cfg["base_url"], "/")
	if base == "" || cfg["api_key"] == "" {
		return errors.New("base_url e api_key são obrigatórios")
	}
	u := base + "?t=caps&apikey=" + url.QueryEscape(cfg["api_key"])
	b, err := doReq(ctx, c, http.MethodGet, u, nil, nil)
	if err != nil {
		return err
	}
	if !strings.Contains(string(b), "<caps") && !strings.Contains(string(b), "<rss") {
		return errors.New("resposta Torznab inválida (verifique URL e API key)")
	}
	return nil
}

func (torznab) Search(ctx context.Context, c *http.Client, cfg map[string]string, q string) ([]Result, error) {
	base := strings.TrimRight(cfg["base_url"], "/")
	u := fmt.Sprintf("%s?t=book&q=%s&apikey=%s", base, url.QueryEscape(q), url.QueryEscape(cfg["api_key"]))
	b, err := doReq(ctx, c, http.MethodGet, u, nil, nil)
	if err != nil {
		return nil, err
	}
	var rss torznabRSS
	if err := xml.Unmarshal(b, &rss); err != nil {
		return nil, fmt.Errorf("erro ao interpretar XML Torznab: %w", err)
	}
	if len(rss.Channel.Items) == 0 {
		uFallback := fmt.Sprintf("%s?t=search&q=%s&apikey=%s", base, url.QueryEscape(q), url.QueryEscape(cfg["api_key"]))
		if b2, err2 := doReq(ctx, c, http.MethodGet, uFallback, nil, nil); err2 == nil {
			_ = xml.Unmarshal(b2, &rss)
		}
	}

	var out []Result
	for _, it := range rss.Channel.Items {
		dlURL := it.Enclosure.URL
		if dlURL == "" {
			dlURL = it.Link
		}
		if dlURL == "" {
			continue
		}
		sz := it.Size
		if sz == 0 {
			sz = it.Enclosure.Length
		}
		sizeStr := ""
		if sz > 0 {
			sizeStr = strconv.FormatInt(sz/(1024*1024), 10) + " MB"
			if sz < 1024*1024 {
				sizeStr = strconv.FormatInt(sz/1024, 10) + " KB"
			}
		}
		fmtGuess := "TORRENT"
		lowerTitle := strings.ToLower(it.Title)
		switch {
		case strings.Contains(lowerTitle, "epub"):
			fmtGuess = "EPUB"
		case strings.Contains(lowerTitle, "pdf"):
			fmtGuess = "PDF"
		case strings.Contains(lowerTitle, "cbz"):
			fmtGuess = "CBZ"
		}
		out = append(out, Result{
			Source: "torznab",
			ID:     dlURL,
			Title:  strings.TrimSpace(it.Title),
			Format: fmtGuess,
			Size:   sizeStr,
		})
		if len(out) >= 25 {
			break
		}
	}
	return out, nil
}

func (torznab) Resolve(_ context.Context, _ *http.Client, _ map[string]string, id string) (*Download, error) {
	u, err := url.Parse(id)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("URL Torznab inválido")
	}
	return &Download{URL: id}, nil
}
