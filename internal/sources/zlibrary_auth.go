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
		return errors.New("base_url do Z-Library é obrigatório")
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
