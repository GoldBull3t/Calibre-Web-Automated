// Package sources define um sistema de fontes de livros (providers) pesquisáveis e descarregáveis.
// Cada fonte implementa Provider; as credenciais/chaves são fornecidas pelo utilizador e
// guardadas em disco (ficheiro JSON com permissões restritas).
package sources

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Result é um resultado de pesquisa normalizado.
type Result struct {
	Source      string `json:"source"`
	ID          string `json:"id"`
	Title       string `json:"title"`
	Author      string `json:"author,omitempty"`
	Year        string `json:"year,omitempty"`
	Format      string `json:"format,omitempty"`
	Size        string `json:"size,omitempty"`
	Language    string `json:"language,omitempty"`
	Description string `json:"description,omitempty"`
	Cover       string `json:"cover,omitempty"`
	URL         string `json:"url,omitempty"`
	InLibrary   bool   `json:"in_library,omitempty"`
}

// Download descreve onde obter o ficheiro de um resultado.
type Download struct {
	URL      string
	Filename string // opcional; se vazio é deduzido dos cabeçalhos/URL
	Header   http.Header
}

// Field descreve um campo de configuração apresentado na UI.
type Field struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Secret   bool   `json:"secret"`
	Optional bool   `json:"optional"`
	Default  string `json:"default,omitempty"`
}

// Provider é uma fonte de livros.
type Provider interface {
	ID() string
	Name() string
	Description() string
	Fields() []Field
	Configured(cfg map[string]string) bool
	Search(ctx context.Context, c *http.Client, cfg map[string]string, query string) ([]Result, error)
	Resolve(ctx context.Context, c *http.Client, cfg map[string]string, id string) (*Download, error)
	Test(ctx context.Context, c *http.Client, cfg map[string]string) error
}

// Info é o estado público de uma fonte (sem segredos).
type Info struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Fields      []Field           `json:"fields"`
	Configured  bool              `json:"configured"`
	Enabled     bool              `json:"enabled"`
	Values      map[string]string `json:"values"` // segredos mascarados
}

// Manager guarda a configuração e coordena pesquisas/downloads.
type cachedSearch struct {
	res       SearchResult
	expiresAt time.Time
}

type Manager struct {
	mu          sync.RWMutex
	path        string
	providers   map[string]Provider
	cfg         map[string]map[string]string
	client      *http.Client
	searchCache map[string]cachedSearch
}

// NewManager cria o gestor; configPath é o ficheiro JSON onde a configuração é guardada.
func NewManager(configPath string) *Manager {
	jar, _ := cookiejar.New(nil)
	m := &Manager{
		path:      configPath,
		providers: map[string]Provider{},
		cfg:       map[string]map[string]string{},
		client:    &http.Client{Timeout: 60 * time.Second, Jar: jar},
	}
	for _, p := range []Provider{zLibrary{}} {
		m.providers[p.ID()] = p
	}
	if b, err := os.ReadFile(configPath); err == nil {
		_ = json.Unmarshal(b, &m.cfg)
	}
	return m
}

func (m *Manager) sortedProviders() []Provider {
	out := make([]Provider, 0, len(m.providers))
	for _, p := range m.providers {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID() < out[j].ID() })
	return out
}

func (m *Manager) values(p Provider) map[string]string {
	v := map[string]string{}
	for _, f := range p.Fields() {
		if f.Default != "" {
			v[f.Key] = f.Default
		}
	}
	for k, s := range m.cfg[p.ID()] {
		v[k] = s
	}
	return v
}

func (m *Manager) enabled(p Provider) bool {
	return m.cfg[p.ID()]["enabled"] != "false" && p.Configured(m.values(p))
}

// List devolve o estado de todas as fontes, com segredos mascarados.
func (m *Manager) List() []Info {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []Info
	for _, p := range m.sortedProviders() {
		vals := m.values(p)
		masked := map[string]string{}
		for _, f := range p.Fields() {
			if f.Secret && vals[f.Key] != "" {
				masked[f.Key] = "********"
			} else {
				masked[f.Key] = vals[f.Key]
			}
		}
		out = append(out, Info{
			ID: p.ID(), Name: p.Name(), Description: p.Description(), Fields: p.Fields(),
			Configured: p.Configured(vals), Enabled: m.enabled(p), Values: masked,
		})
	}
	return out
}

// Configure atualiza a configuração de uma fonte. Valores "********" mantêm o segredo atual.
func (m *Manager) Configure(id string, values map[string]string, enabled bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.providers[id]
	if !ok {
		return fmt.Errorf("fonte desconhecida: %s", id)
	}
	cur := m.cfg[id]
	if cur == nil {
		cur = map[string]string{}
	}
	for _, f := range p.Fields() {
		v, present := values[f.Key]
		if !present || v == "********" {
			continue
		}
		v = strings.TrimSpace(v)
		if f.Key == "base_url" && v != "" {
			u, err := url.Parse(v)
			if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
				return errors.New("base_url inválido")
			}
			v = strings.TrimRight(v, "/")
		}
		cur[f.Key] = v
	}
	cur["enabled"] = fmt.Sprint(enabled)
	m.cfg[id] = cur
	b, err := json.MarshalIndent(m.cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(m.path, b, 0o600)
}

// TestProvider testa a conectividade e credenciais de uma fonte com valores atuais ou novos.
func (m *Manager) TestProvider(ctx context.Context, id string, overrideVals map[string]string) error {
	m.mu.RLock()
	p, ok := m.providers[id]
	if !ok {
		m.mu.RUnlock()
		return fmt.Errorf("fonte desconhecida: %s", id)
	}
	cfg := m.values(p)
	m.mu.RUnlock()

	for k, v := range overrideVals {
		if v != "" && v != "********" {
			cfg[k] = strings.TrimSpace(v)
		}
	}

	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return p.Test(cctx, m.client, cfg)
}

// SearchResult agrega resultados e erros por fonte.
type SearchResult struct {
	Results []Result          `json:"results"`
	Errors  map[string]string `json:"errors,omitempty"`
}

type ctxLangKey struct{}

// WithLang associa um filtro de idioma ao contexto da pesquisa.
func WithLang(ctx context.Context, lang string) context.Context {
	lang = strings.TrimSpace(strings.ToLower(lang))
	if lang == "" {
		return ctx
	}
	return context.WithValue(ctx, ctxLangKey{}, lang)
}

func langFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(ctxLangKey{}).(string); ok {
		return v
	}
	return ""
}

// Search pesquisa em paralelo nas fontes ativas (ou apenas em onlySource, se indicado).
func (m *Manager) Search(ctx context.Context, query, onlySource string) SearchResult {
	if strings.EqualFold(onlySource, "all") {
		onlySource = ""
	}
	cacheKey := onlySource + "|" + langFromContext(ctx) + "|" + strings.ToLower(strings.TrimSpace(query))
	if strings.TrimSpace(query) != "" {
		m.mu.RLock()
		if entry, ok := m.searchCache[cacheKey]; ok && time.Now().Before(entry.expiresAt) {
			m.mu.RUnlock()
			return entry.res
		}
		m.mu.RUnlock()
	}

	m.mu.RLock()
	type job struct {
		p   Provider
		cfg map[string]string
	}
	var jobs []job
	for _, p := range m.sortedProviders() {
		if onlySource != "" && onlySource != p.ID() {
			continue
		}
		if m.enabled(p) {
			jobs = append(jobs, job{p, m.values(p)})
		}
	}
	m.mu.RUnlock()

	res := SearchResult{Results: []Result{}, Errors: map[string]string{}}
	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, j := range jobs {
		wg.Add(1)
		go func(j job) {
			defer wg.Done()
			cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			r, err := j.p.Search(cctx, m.client, j.cfg, query)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				res.Errors[j.p.ID()] = err.Error()
				return
			}
			res.Results = append(res.Results, r...)
		}(j)
	}
	wg.Wait()
	sortResults(res.Results, query)
	if strings.TrimSpace(query) != "" && (len(res.Results) > 0 || len(res.Errors) == 0) {
		m.mu.Lock()
		if m.searchCache == nil {
			m.searchCache = make(map[string]cachedSearch)
		}
		if len(m.searchCache) > 100 {
			now := time.Now()
			for k, v := range m.searchCache {
				if now.After(v.expiresAt) {
					delete(m.searchCache, k)
				}
			}
		}
		m.searchCache[cacheKey] = cachedSearch{
			res:       res,
			expiresAt: time.Now().Add(5 * time.Minute),
		}
		m.mu.Unlock()
	}
	return res
}

// SearchStream executa a pesquisa em paralelo e invoca onProvider assim que cada fonte termina.
func (m *Manager) SearchStream(ctx context.Context, query, onlySource string, onProvider func(providerID string, results []Result, err error)) {
	if strings.EqualFold(onlySource, "all") {
		onlySource = ""
	}
	cacheKey := onlySource + "|" + langFromContext(ctx) + "|" + strings.ToLower(strings.TrimSpace(query))
	if strings.TrimSpace(query) != "" {
		m.mu.RLock()
		if entry, ok := m.searchCache[cacheKey]; ok && time.Now().Before(entry.expiresAt) {
			m.mu.RUnlock()
			onProvider("cache", entry.res.Results, nil)
			return
		}
		m.mu.RUnlock()
	}

	m.mu.RLock()
	type job struct {
		p   Provider
		cfg map[string]string
	}
	var jobs []job
	for _, p := range m.sortedProviders() {
		if onlySource != "" && onlySource != p.ID() {
			continue
		}
		if m.enabled(p) {
			jobs = append(jobs, job{p, m.values(p)})
		}
	}
	m.mu.RUnlock()

	res := SearchResult{Results: []Result{}, Errors: map[string]string{}}
	var wg sync.WaitGroup
	var mu sync.Mutex
	var cbMu sync.Mutex
	for _, j := range jobs {
		wg.Add(1)
		go func(j job) {
			defer wg.Done()
			cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			r, err := j.p.Search(cctx, m.client, j.cfg, query)
			cbMu.Lock()
			onProvider(j.p.ID(), r, err)
			cbMu.Unlock()
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				res.Errors[j.p.ID()] = err.Error()
				return
			}
			res.Results = append(res.Results, r...)
		}(j)
	}
	wg.Wait()

	sortResults(res.Results, query)
	if strings.TrimSpace(query) != "" && (len(res.Results) > 0 || len(res.Errors) == 0) {
		m.cacheSearchResult(cacheKey, res)
	}
}

func (m *Manager) cacheSearchResult(cacheKey string, res SearchResult) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.searchCache == nil {
		m.searchCache = make(map[string]cachedSearch)
	}
	if len(m.searchCache) >= 100 {
		now := time.Now()
		for k, v := range m.searchCache {
			if now.After(v.expiresAt) {
				delete(m.searchCache, k)
			}
		}
		if len(m.searchCache) >= 100 {
			for k := range m.searchCache {
				delete(m.searchCache, k)
				if len(m.searchCache) < 80 {
					break
				}
			}
		}
	}
	m.searchCache[cacheKey] = cachedSearch{
		res:       res,
		expiresAt: time.Now().Add(5 * time.Minute),
	}
}

func sortResults(results []Result, query string) {
	qLower := strings.ToLower(strings.TrimSpace(query))
	var wordRe *regexp.Regexp
	if qLower != "" {
		wordRe = regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(qLower) + `\b`)
	}
	tokens := strings.Fields(qLower)
	numericQuery := qLower != "" && regexp.MustCompile(`^\d+$`).MatchString(qLower)
	if numericQuery {
		// número isolado: não pode estar colado a outros dígitos (ex.: "1950")
		wordRe = regexp.MustCompile(`(^|[^0-9])` + regexp.QuoteMeta(qLower) + `([^0-9]|$)`)
	}

	scoreResult := func(r Result) int {
		sc := 0
		titleLower := strings.ToLower(r.Title)
		authorLower := strings.ToLower(r.Author)

		if qLower != "" {
			if titleLower == qLower {
				sc += 120
			} else if strings.HasPrefix(titleLower, qLower) && !(numericQuery && len(titleLower) > len(qLower) && titleLower[len(qLower)] >= '0' && titleLower[len(qLower)] <= '9') {
				sc += 90
			} else if wordRe != nil && wordRe.MatchString(titleLower) {
				sc += 65
			} else if strings.Contains(titleLower, qLower) {
				// "50" dentro de "1950" não é uma correspondência real
				if numericQuery {
					sc -= 40
				} else {
					sc += 25
				}
			} else if strings.Contains(authorLower, qLower) {
				sc += 15
			} else {
				matched := false
				for _, tok := range tokens {
					if len(tok) >= 2 && (strings.Contains(titleLower, tok) || strings.Contains(authorLower, tok)) {
						sc += 10
						matched = true
					}
				}
				if !matched {
					sc -= 50
				}
			}
		}

		fmtLower := strings.ToLower(r.Format)
		if strings.Contains(fmtLower, "epub") {
			sc += 10
		} else if strings.Contains(fmtLower, "azw") || strings.Contains(fmtLower, "mobi") {
			sc += 6
		} else if strings.Contains(fmtLower, "pdf") {
			sc += 3
		}
		if r.Cover != "" {
			sc += 3
		}
		if r.Author != "" {
			sc += 2
		}
		if r.Size != "" {
			sc += 1
		}
		if r.Source == "zlibrary" {
			sc += 2
		}
		return sc
	}

	sort.SliceStable(results, func(i, k int) bool {
		si, sk := scoreResult(results[i]), scoreResult(results[k])
		if si != sk {
			return si > sk
		}
		return results[i].Source < results[k].Source
	})
}

var unsafeName = regexp.MustCompile(`[^\w.\- ()\[\]]+`)

// DownloadToDir descarrega o livro para destDir e devolve o caminho final.
func (m *Manager) DownloadToDir(ctx context.Context, source, id, destDir string) (string, error) {
	m.mu.RLock()
	p, ok := m.providers[source]
	var cfg map[string]string
	if ok {
		cfg = m.values(p)
	}
	enabled := ok && m.enabled(p)
	m.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("fonte desconhecida: %s", source)
	}
	if !enabled {
		return "", fmt.Errorf("fonte %s não está configurada/ativa", p.Name())
	}

	d, err := p.Resolve(ctx, m.client, cfg, id)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(d.URL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return "", errors.New("URL de download inválido")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.URL, nil)
	if err != nil {
		return "", err
	}
	for k, vs := range d.Header {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	isPublicDownloadIP := func(ip net.IP) bool {
		if ip == nil {
			return false
		}
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
			return false
		}
		return ip.String() != "169.254.169.254"
	}

	req.Header.Set("User-Agent", userAgent)
	origHost := u.Hostname()
	configuredHost := ""
	if bu, bErr := url.Parse(cfg["base_url"]); bErr == nil {
		configuredHost = bu.Hostname()
	}
	dl := &http.Client{
		Timeout: 15 * time.Minute,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				host, port, err := net.SplitHostPort(addr)
				if err != nil {
					return nil, err
				}
				ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
				if err != nil || len(ips) == 0 {
					return nil, fmt.Errorf("falha na resolução DNS para %s", host)
				}
				if configuredHost == "" || host != configuredHost {
					for _, ipAddr := range ips {
						if !isPublicDownloadIP(ipAddr.IP) {
							return nil, fmt.Errorf("SSRF bloqueado: IP não público")
						}
					}
				}
				dialer := &net.Dialer{Timeout: 10 * time.Second}
				return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
			},
		},
		CheckRedirect: func(rReq *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("demasiados redirecionamentos")
			}
			if rReq.URL.Scheme != "https" && rReq.URL.Scheme != "http" {
				return errors.New("esquema de redirecionamento inválido")
			}
			if rReq.URL.Hostname() != origHost {
				rReq.Header.Del("Cookie")
				rReq.Header.Del("Authorization")
			}
			return nil
		},
	}
	resp, err := dl.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download falhou: HTTP %d", resp.StatusCode)
	}
	if strings.Contains(resp.Header.Get("Content-Type"), "text/html") {
		return "", errors.New("a fonte devolveu uma página HTML em vez de um ficheiro (chave inválida, limite diário ou captcha)")
	}

	name := d.Filename
	if _, params, err := mime.ParseMediaType(resp.Header.Get("Content-Disposition")); err == nil && params["filename"] != "" {
		name = params["filename"]
	}
	if name == "" {
		name = filepath.Base(u.Path)
	}
	name = strings.TrimSpace(unsafeName.ReplaceAllString(filepath.Base(name), "_"))
	if name == "" || name == "." || name == ".." || name == "_" {
		name = "book_" + id
	}

	tmp, err := os.CreateTemp("", "cwa-dl-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, io.LimitReader(resp.Body, 2<<30)); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	name = ensureBookExt(name, tmp.Name(), resp.Header.Get("Content-Type"))
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(destDir, name)
	// Copia para o destino com nome temporário e renomeia no fim (o watcher só vê o ficheiro completo).
	part := dest + ".part"
	if err := copyFile(tmp.Name(), part); err != nil {
		return "", err
	}
	if err := os.Rename(part, dest); err != nil {
		_ = os.Remove(part)
		return "", err
	}
	return dest, nil
}

var bookExts = map[string]bool{".epub": true, ".pdf": true, ".mobi": true, ".azw3": true, ".azw": true, ".fb2": true, ".cbz": true, ".cbr": true, ".djvu": true, ".txt": true}

// ensureBookExt garante que o nome tem uma extensão de livro reconhecida, deduzida do
// Content-Type ou dos primeiros bytes do ficheiro quando necessário.
func ensureBookExt(name, path, contentType string) string {
	if bookExts[strings.ToLower(filepath.Ext(name))] {
		return name
	}
	ext := ""
	switch {
	case strings.Contains(contentType, "epub"):
		ext = ".epub"
	case strings.Contains(contentType, "pdf"):
		ext = ".pdf"
	case strings.Contains(contentType, "mobipocket"):
		ext = ".mobi"
	}
	if ext == "" {
		if f, err := os.Open(path); err == nil {
			head := make([]byte, 68)
			n, _ := f.Read(head)
			f.Close()
			head = head[:n]
			switch {
			case strings.HasPrefix(string(head), "%PDF"):
				ext = ".pdf"
			case strings.HasPrefix(string(head), "PK"):
				ext = ".epub"
			case n >= 68 && string(head[60:68]) == "BOOKMOBI":
				ext = ".mobi"
			}
		}
	}
	if ext == "" {
		return name
	}
	return strings.TrimSuffix(name, filepath.Ext(name)) + ext
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
