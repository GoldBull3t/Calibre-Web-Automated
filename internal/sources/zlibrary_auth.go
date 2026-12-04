package sources

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ZLibraryQuotaInfo representa o estado de quota diária da conta Z-Library.
type ZLibraryQuotaInfo struct {
	Configured     bool `json:"configured"`
	DownloadsToday int  `json:"downloads_today"`
	DownloadsLimit int  `json:"downloads_limit"`
	DownloadsLeft  int  `json:"downloads_left"`
}

// ZLibraryLogin autentica na API do Z-Library por email e senha e guarda os cookies automaticamente.
func (m *Manager) ZLibraryLogin(ctx context.Context, baseURL, email, password string) error {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = "https://z-lib.gd"
	}
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return errors.New("base_url inválido")
	}
	base = u.Scheme + "://" + u.Host
	if strings.TrimSpace(email) == "" || password == "" {
		return errors.New("email e palavra-passe são obrigatórios")
	}

	form := url.Values{
		"email":    {strings.TrimSpace(email)},
		"password": {password},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/eapi/user/login", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", userAgent)

	resp, err := m.client.Do(req)
	if err != nil {
		if strings.Contains(err.Error(), "stopped after 10 redirects") {
			return fmt.Errorf("o domínio %s está em loop de redirecionamento anti-bot (DiamWall). Faz login no browser e usa o teu domínio pessoal + cookies remix_userid / remix_userkey", base)
		}
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if err := checkAntiBotHTML(body, base); err != nil {
		return err
	}

	var parsed struct {
		Success int    `json:"success"`
		Error   string `json:"error"`
		User    struct {
			ID            any    `json:"id"`
			RemixUserkey  string `json:"remix_userkey"`
			RemixUserid   string `json:"remix_userid"`
		} `json:"user"`
	}
	_ = json.Unmarshal(body, &parsed)

	userID := parsed.User.RemixUserid
	if userID == "" && parsed.User.ID != nil {
		switch v := parsed.User.ID.(type) {
		case float64:
			userID = strconv.FormatInt(int64(v), 10)
		case string:
			userID = v
		}
	}
	userKey := parsed.User.RemixUserkey

	// Fallback: extrai dos headers Set-Cookie se não vieram no JSON
	for _, c := range resp.Cookies() {
		if c.Name == "remix_userid" && c.Value != "" {
			userID = c.Value
		}
		if c.Name == "remix_userkey" && c.Value != "" {
			userKey = c.Value
		}
	}

	if resp.StatusCode == 513 {
		return errors.New("bloqueio anti-bot DiamWall (HTTP 513): este domínio bloqueia login direto do servidor; usa um domínio pessoal sem DiamWall ou usa o Anna's Archive / Project Gutenberg")
	}
	if resp.StatusCode != http.StatusOK || userID == "" || userKey == "" {
		if parsed.Error != "" {
			return errors.New(parsed.Error)
		}
		return fmt.Errorf("falha no login Z-Library (HTTP %d): verifique as credenciais e o domínio", resp.StatusCode)
	}

	return m.Configure("zlibrary", map[string]string{
		"base_url": base,
		"user_id":  userID,
		"user_key": userKey,
	}, true)
}

// GetZLibraryQuota consulta a quota diária restante na conta Z-Library configurada.
func (m *Manager) GetZLibraryQuota(ctx context.Context) (*ZLibraryQuotaInfo, error) {
	m.mu.RLock()
	p, ok := m.providers["zlibrary"]
	var cfg map[string]string
	if ok {
		cfg = m.values(p)
	}
	m.mu.RUnlock()

	if !ok || !p.Configured(cfg) {
		return &ZLibraryQuotaInfo{Configured: false}, nil
	}

	base := strings.TrimRight(cfg["base_url"], "/")
	b, err := doReq(ctx, m.client, http.MethodGet, base+"/eapi/user/profile", nil, zHeaders(cfg))
	if err != nil {
		return nil, err
	}

	var prof struct {
		Success int `json:"success"`
		User    struct {
			DownloadsToday int `json:"downloads_today"`
			DownloadsLimit int `json:"downloads_limit"`
		} `json:"user"`
	}
	if err := json.Unmarshal(b, &prof); err != nil {
		return nil, err
	}
	left := prof.User.DownloadsLimit - prof.User.DownloadsToday
	if left < 0 {
		left = 0
	}
	return &ZLibraryQuotaInfo{
		Configured:     true,
		DownloadsToday: prof.User.DownloadsToday,
		DownloadsLimit: prof.User.DownloadsLimit,
		DownloadsLeft:  left,
	}, nil
}

// ZLibraryBrowse carrega a vitrine do Z-Library (populares, recentes ou por tema/idioma) sem exigir pesquisa.
func (m *Manager) ZLibraryBrowse(ctx context.Context, feed, lang string, page int) ([]Result, bool, error) {
	if page < 1 {
		page = 1
	}
	feed = strings.ToLower(strings.TrimSpace(feed))
	if feed == "" {
		feed = "popular"
	}

	m.mu.RLock()
	p, ok := m.providers["zlibrary"]
	var cfg map[string]string
	if ok {
		cfg = m.values(p)
	}
	m.mu.RUnlock()

	if !ok || !p.Configured(cfg) {
		return nil, false, nil
	}

	cacheKey := fmt.Sprintf("zlib_browse|%s|%s|%d", feed, strings.ToLower(lang), page)
	m.mu.RLock()
	if entry, found := m.searchCache[cacheKey]; found && time.Now().Before(entry.expiresAt) {
		m.mu.RUnlock()
		return entry.res.Results, true, nil
	}
	m.mu.RUnlock()

	mirrors := splitMirrors(cfg["base_url"])
	if len(mirrors) == 0 {
		return nil, false, errors.New("base_url do Z-Library não configurado")
	}

	var b []byte
	var usedBase string
	var lastErr error
	for _, base := range mirrors {
		if feed == "popular" || feed == "recent" {
			ep := "/eapi/book/most-popular"
			if feed == "recent" {
				ep = "/eapi/book/recently"
			}
			u := fmt.Sprintf("%s%s?page=%d", base, ep, page)
			b, lastErr = doReq(ctx, m.client, http.MethodGet, u, nil, zHeaders(cfg))
		} else {
			msg := feed
			form := url.Values{
				"limit": {"24"},
				"page":  {strconv.Itoa(page)},
				"order": {"popular"},
			}
			if feed == "portuguese" {
				form.Set("message", "a")
				form.Add("languages[]", "portuguese")
			} else {
				form.Set("message", msg)
			}
			if lang != "" && feed != "portuguese" {
				form.Add("languages[]", lang)
			}
			h := zHeaders(cfg)
			h["Content-Type"] = "application/x-www-form-urlencoded"
			b, lastErr = doReq(ctx, m.client, http.MethodPost, base+"/eapi/book/search", strings.NewReader(form.Encode()), h)
		}
		if lastErr == nil {
			usedBase = base
			break
		}
	}
	if lastErr != nil {
		return nil, true, lastErr
	}
	if err := checkAntiBotHTML(b, mirrors[0]); err != nil {
		return nil, true, err
	}

	var r struct {
		Success int    `json:"success"`
		Error   string `json:"error"`
		Message string `json:"message"`
		Books   []struct {
			ID       json.Number `json:"id"`
			Hash     string      `json:"hash"`
			Title    string      `json:"title"`
			Author   string      `json:"author"`
			Year     json.Number `json:"year"`
			Ext      string      `json:"extension"`
			Size     string      `json:"filesizeString"`
			Language string      `json:"language"`
			Cover    string      `json:"cover"`
			Href     string      `json:"href"`
		} `json:"books"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, true, err
	}
	if r.Error != "" || r.Message != "" {
		msg := r.Error
		if msg == "" {
			msg = r.Message
		}
		return nil, true, errors.New("Z-Library: " + msg)
	}

	out := make([]Result, 0, len(r.Books))
	for _, bk := range r.Books {
		bookURL := ""
		if bk.Href != "" && usedBase != "" {
			if strings.HasPrefix(bk.Href, "http") {
				bookURL = bk.Href
			} else {
				bookURL = usedBase + bk.Href
			}
		}
		out = append(out, Result{
			Source: "zlibrary", ID: bk.ID.String() + "/" + bk.Hash, Title: bk.Title, Author: bk.Author,
			Year: bk.Year.String(), Format: strings.ToUpper(bk.Ext), Size: bk.Size,
			Language: strings.ToUpper(bk.Language), Cover: bk.Cover, URL: bookURL,
		})
	}

	if len(out) > 0 {
		m.mu.Lock()
		if m.searchCache == nil {
			m.searchCache = make(map[string]cachedSearch)
		}
		m.searchCache[cacheKey] = cachedSearch{
			res:       SearchResult{Results: out},
			expiresAt: time.Now().Add(5 * time.Minute),
		}
		m.mu.Unlock()
	}
	return out, true, nil
}
