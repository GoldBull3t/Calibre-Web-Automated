package handlers

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/crocodilestick/calibre-web-go/internal/auth"
	"github.com/crocodilestick/calibre-web-go/internal/database"
)

var (
	challengesMu sync.Mutex
	challenges   = make(map[string]time.Time) // challenge -> expiry
)

func storeChallenge(c string) {
	challengesMu.Lock()
	defer challengesMu.Unlock()
	now := time.Now()
	for k, exp := range challenges {
		if now.After(exp) {
			delete(challenges, k)
		}
	}
	challenges[c] = now.Add(5 * time.Minute)
}

func validateAndConsumeChallenge(c string) bool {
	if c == "" {
		return false
	}
	challengesMu.Lock()
	defer challengesMu.Unlock()
	exp, exists := challenges[c]
	if !exists {
		return false
	}
	delete(challenges, c)
	return time.Now().Before(exp)
}

func extractRPID(r *http.Request) string {
	host := r.Host
	if host == "" {
		host = r.URL.Hostname()
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if host == "" || host == "::1" || host == "127.0.0.1" {
		return "localhost"
	}
	return host
}

func isHTTPSRequest(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func isValidWebAuthnOrigin(r *http.Request, origin string) bool {
	u, err := url.Parse(strings.TrimSpace(origin))
	if err != nil || u.Host == "" {
		return false
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return false
	}
	reqHost := r.Host
	if reqHost == "" {
		return strings.EqualFold(u.Hostname(), extractRPID(r))
	}
	return strings.EqualFold(u.Host, reqHost) || strings.EqualFold(u.Hostname(), extractRPID(r))
}

// APIPasskeyRegisterOptions devolve as opções de criação de uma nova Passkey para o utilizador atual.
func (h *Handler) APIPasskeyRegisterOptions(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	u := h.AuthenticatedUser(r)
	if u == nil {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Autenticação necessária"})
		return
	}

	challenge, err := auth.GenerateWebAuthnChallenge()
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "falha ao gerar desafio"})
		return
	}
	storeChallenge(challenge)

	rpID := extractRPID(r)

	opts := auth.BuildRegistrationOptions(rpID, "Calibre-Web Automated", u, challenge)
	_ = json.NewEncoder(w).Encode(opts)
}

// APIPasskeyRegisterVerify valida a resposta do autenticador e guarda a Passkey na base de dados.
func (h *Handler) APIPasskeyRegisterVerify(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	u := h.AuthenticatedUser(r)
	if u == nil {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Autenticação necessária"})
		return
	}

	var req struct {
		CredentialID string `json:"credential_id"`
		PublicKey    string `json:"public_key"`
		Name         string `json:"name"`
		ClientData   string `json:"client_data_json"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil || req.CredentialID == "" || req.PublicKey == "" || req.ClientData == "" {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "dados de registo de passkey inválidos"})
		return
	}

	typ, challenge, origin, _, err := auth.DecodeClientDataJSON(req.ClientData)
	if err != nil || typ != "webauthn.create" || !validateAndConsumeChallenge(challenge) {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "desafio WebAuthn inválido ou expirado"})
		return
	}
	if !isValidWebAuthnOrigin(r, origin) {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "origem WebAuthn inválida"})
		return
	}

	if req.Name == "" {
		req.Name = "Dispositivo FIDO2 / Passkey"
	}

	if err := h.db.AddPasskey(r.Context(), u.ID, req.CredentialID, req.PublicKey, req.Name); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "success",
		"message": "Passkey registada com sucesso neste dispositivo.",
	})
}

// APIPasskeyLoginOptions devolve os parâmetros para autenticação sem senha com Passkeys.
func (h *Handler) APIPasskeyLoginOptions(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	challenge, err := auth.GenerateWebAuthnChallenge()
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "falha ao gerar desafio"})
		return
	}
	storeChallenge(challenge)

	rpID := extractRPID(r)

	opts := auth.BuildLoginOptions(rpID, challenge, nil)
	_ = json.NewEncoder(w).Encode(opts)
}

// APIPasskeyLoginVerify valida a credencial do utilizador e inicia sessão segura.
func (h *Handler) APIPasskeyLoginVerify(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	var req struct {
		CredentialID      string `json:"credential_id"`
		Signature         string `json:"signature"`
		ClientData        string `json:"client_data_json"`
		AuthenticatorData string `json:"authenticator_data"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil || req.CredentialID == "" || req.Signature == "" || req.ClientData == "" || req.AuthenticatorData == "" {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "dados de autenticação WebAuthn incompletos"})
		return
	}

	typ, challenge, origin, _, err := auth.DecodeClientDataJSON(req.ClientData)
	if err != nil || typ != "webauthn.get" || !validateAndConsumeChallenge(challenge) {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "desafio WebAuthn inválido ou expirado"})
		return
	}
	if !isValidWebAuthnOrigin(r, origin) {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "origem WebAuthn inválida"})
		return
	}

	pk, user, err := h.db.GetPasskeyByCredentialID(r.Context(), req.CredentialID)
	if err != nil || pk == nil || user == nil {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "chave de acesso não reconhecida"})
		return
	}

	rpID := extractRPID(r)
	signCount, err := auth.VerifyAssertion(pk.PublicKey, rpID, req.ClientData, req.AuthenticatorData, req.Signature)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "assinatura WebAuthn inválida"})
		return
	}
	if pk.SignCount > 0 && int(signCount) <= pk.SignCount {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "contador de assinatura WebAuthn inválido (possível clonagem)"})
		return
	}
	_ = h.db.UpdatePasskeySignCount(r.Context(), pk.ID, signCount)

	// Cria e atribui a sessão de utilizador
	sessionKey, err := auth.GenerateSessionKey()
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "falha ao gerar sessão"})
		return
	}
	if err := h.db.CreateUserSession(r.Context(), user.ID, sessionKey); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "falha ao persistir sessão"})
		return
	}

	secureCookie := isHTTPSRequest(r)
	http.SetCookie(w, &http.Cookie{
		Name:     "session",
		Value:    sessionKey,
		Path:     "/",
		HttpOnly: true,
		Secure:   secureCookie,
		MaxAge:   86400 * 30,
		SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     "session_key",
		Value:    sessionKey,
		Path:     "/",
		HttpOnly: true,
		Secure:   secureCookie,
		MaxAge:   86400 * 30,
		SameSite: http.SameSiteLaxMode,
	})

	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "success",
		"message": "Autenticado com sucesso via Passkey.",
		"user": map[string]any{
			"id":       user.ID,
			"name":     user.Name,
			"is_admin": user.IsAdmin,
		},
	})
}

// APIListPasskeys devolve a lista de passkeys registadas pelo utilizador.
func (h *Handler) APIListPasskeys(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	u := h.AuthenticatedUser(r)
	if u == nil {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Autenticação necessária"})
		return
	}
	userID := u.ID

	list, err := h.db.ListPasskeys(r.Context(), userID)
	if err != nil {
		list = []database.Passkey{}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"passkeys": list,
		"count":    len(list),
	})
}

// APIDeletePasskey remove uma passkey do utilizador.
func (h *Handler) APIDeletePasskey(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "ID de passkey inválido"})
		return
	}

	u := h.AuthenticatedUser(r)
	if u == nil {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Autenticação necessária"})
		return
	}

	if err := h.db.DeletePasskey(r.Context(), u.ID, id); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "success"})
}

// APIGetOIDCConfig devolve a configuração atual de SSO / OIDC.
func (h *Handler) APIGetOIDCConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	u := h.AuthenticatedUser(r)
	if !auth.HasPermission(u, auth.RoleAdmin) {
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Acesso reservado ao Administrador"})
		return
	}
	cfg, err := h.db.GetOIDCConfig(r.Context())
	if err != nil || cfg == nil {
		cfg = &database.OIDCConfig{DisplayName: "Single Sign-On"}
	}
	// Oculta client_secret parcialmente se configurado
	maskedSecret := ""
	if len(cfg.ClientSecret) > 4 {
		maskedSecret = "••••••••" + cfg.ClientSecret[len(cfg.ClientSecret)-4:]
	} else if len(cfg.ClientSecret) > 0 {
		maskedSecret = "••••••••"
	}

	_ = json.NewEncoder(w).Encode(map[string]any{
		"issuer_url":    cfg.IssuerURL,
		"client_id":     cfg.ClientID,
		"client_secret": maskedSecret,
		"redirect_url":  cfg.RedirectURL,
		"display_name":  cfg.DisplayName,
		"enabled":       cfg.Enabled,
	})
}

// APISaveOIDCConfig guarda novas definições de SSO / OIDC.
func (h *Handler) APISaveOIDCConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	u := h.AuthenticatedUser(r)
	if !auth.HasPermission(u, auth.RoleAdmin) {
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Acesso reservado ao Administrador"})
		return
	}
	var req database.OIDCConfig
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "dados inválidos"})
		return
	}

	if req.ClientSecret == "" || strings.HasPrefix(req.ClientSecret, "••••") {
		if existing, err := h.db.GetOIDCConfig(r.Context()); err == nil && existing != nil {
			req.ClientSecret = existing.ClientSecret
		}
	}

	if req.RedirectURL == "" {
		scheme := "http"
		if isHTTPSRequest(r) {
			scheme = "https"
		}
		req.RedirectURL = fmt.Sprintf("%s://%s/auth/oidc/callback", scheme, r.Host)
	}

	if err := h.db.SaveOIDCConfig(r.Context(), &req); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "success",
		"message": "Configuração OIDC / SSO guardada com sucesso.",
	})
}

// OIDCLogin inicia o fluxo de redirecionamento para o fornecedor OIDC.
func (h *Handler) OIDCLogin(w http.ResponseWriter, r *http.Request) {
	cfg, err := h.db.GetOIDCConfig(r.Context())
	if err != nil || !cfg.Enabled || cfg.IssuerURL == "" {
		http.Error(w, "OIDC / SSO não está configurado ou ativo neste servidor.", http.StatusForbidden)
		return
	}

	stateToken, err := auth.GenerateSessionKey()
	if err != nil {
		http.Error(w, "Falha ao gerar estado OIDC", http.StatusInternalServerError)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "cwa_oidc_state",
		Value:    stateToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   isHTTPSRequest(r),
		MaxAge:   600,
		SameSite: http.SameSiteLaxMode,
	})

	authEndpoint := strings.TrimSuffix(cfg.IssuerURL, "/") + "/protocol/openid-connect/auth"
	if disc, dErr := DiscoverOIDC(r.Context(), cfg.IssuerURL); dErr == nil && disc.AuthorizationEndpoint != "" {
		authEndpoint = disc.AuthorizationEndpoint
	}

	params := url.Values{
		"client_id":     {cfg.ClientID},
		"redirect_uri":  {cfg.RedirectURL},
		"response_type": {"code"},
		"scope":         {"openid profile email"},
		"state":         {stateToken},
	}
	http.Redirect(w, r, authEndpoint+"?"+params.Encode(), http.StatusFound)
}

// OIDCCallback recebe o código de autorização do fornecedor OIDC, troca por token e inicia sessão.
func (h *Handler) OIDCCallback(w http.ResponseWriter, r *http.Request) {
	cfg, err := h.db.GetOIDCConfig(r.Context())
	if err != nil || cfg == nil || !cfg.Enabled || cfg.IssuerURL == "" {
		http.Error(w, "OIDC / SSO não está configurado ou ativo neste servidor.", http.StatusForbidden)
		return
	}

	state := r.URL.Query().Get("state")
	stateCookie, sErr := r.Cookie("cwa_oidc_state")
	if sErr != nil || stateCookie.Value == "" || stateCookie.Value != state {
		http.Error(w, "Validação de estado OIDC falhou (CSRF protection)", http.StatusBadRequest)
		return
	}

	// Limpa o cookie de estado após utilização
	http.SetCookie(w, &http.Cookie{
		Name:     "cwa_oidc_state",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   isHTTPSRequest(r),
		MaxAge:   -1,
		SameSite: http.SameSiteLaxMode,
	})

	code := r.URL.Query().Get("code")
	if code == "" {
		http.Error(w, "Código de autorização OIDC ausente", http.StatusBadRequest)
		return
	}

	tokenEndpoint := strings.TrimSuffix(cfg.IssuerURL, "/") + "/protocol/openid-connect/token"
	userinfoEndpoint := strings.TrimSuffix(cfg.IssuerURL, "/") + "/protocol/openid-connect/userinfo"
	if disc, dErr := DiscoverOIDC(r.Context(), cfg.IssuerURL); dErr == nil {
		if disc.TokenEndpoint != "" {
			tokenEndpoint = disc.TokenEndpoint
		}
		if disc.UserinfoEndpoint != "" {
			userinfoEndpoint = disc.UserinfoEndpoint
		}
	}

	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {cfg.RedirectURL},
		"client_id":     {cfg.ClientID},
		"client_secret": {cfg.ClientSecret},
	}
	client := &http.Client{Timeout: 15 * time.Second}
	tokenReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, tokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		http.Error(w, "Erro ao preparar troca de token OIDC", http.StatusInternalServerError)
		return
	}
	tokenReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	tokenReq.Header.Set("Accept", "application/json")

	tokenResp, err := client.Do(tokenReq)
	if err != nil || tokenResp.StatusCode != http.StatusOK {
		if tokenResp != nil {
			tokenResp.Body.Close()
		}
		http.Error(w, "Falha ao validar código no fornecedor OIDC", http.StatusUnauthorized)
		return
	}
	var tokenData struct {
		AccessToken string `json:"access_token"`
	}
	err = json.NewDecoder(io.LimitReader(tokenResp.Body, 1024*1024)).Decode(&tokenData)
	tokenResp.Body.Close()
	if err != nil || tokenData.AccessToken == "" {
		http.Error(w, "Token de acesso OIDC inválido", http.StatusUnauthorized)
		return
	}

	uiReq, err := http.NewRequestWithContext(r.Context(), http.MethodGet, userinfoEndpoint, nil)
	if err != nil {
		http.Error(w, "Erro ao consultar userinfo OIDC", http.StatusInternalServerError)
		return
	}
	uiReq.Header.Set("Authorization", "Bearer "+tokenData.AccessToken)
	uiReq.Header.Set("Accept", "application/json")
	uiResp, err := client.Do(uiReq)
	if err != nil || uiResp.StatusCode != http.StatusOK {
		if uiResp != nil {
			uiResp.Body.Close()
		}
		http.Error(w, "Falha ao obter perfil do utilizador OIDC", http.StatusUnauthorized)
		return
	}
	var claims struct {
		Sub               string `json:"sub"`
		Email             string `json:"email"`
		EmailVerified     bool   `json:"email_verified"`
		PreferredUsername string `json:"preferred_username"`
	}
	err = json.NewDecoder(io.LimitReader(uiResp.Body, 1024*1024)).Decode(&claims)
	uiResp.Body.Close()
	if err != nil || claims.Sub == "" {
		http.Error(w, "Perfil OIDC inválido (sub ausente)", http.StatusUnauthorized)
		return
	}

	var user *database.User
	if claims.Email != "" && claims.EmailVerified {
		user, _ = h.db.GetUserByEmail(r.Context(), claims.Email)
	}
	if user == nil {
		uname := "oidc_" + claims.Sub
		if len(uname) > 64 {
			uname = uname[:64]
		}
		user, _ = h.db.GetUserByName(r.Context(), uname)
		if user == nil {
			randPass, _ := auth.GenerateSessionKey()
			hashed, _ := auth.HashPassword(randPass)
			email := ""
			if claims.EmailVerified {
				email = claims.Email
			}
			uid, cErr := h.db.CreateUser(r.Context(), uname, email, hashed, auth.RoleDownload|auth.RoleViewer|auth.RoleEditShelfs)
			if cErr != nil {
				http.Error(w, "Falha ao provisionar utilizador OIDC", http.StatusInternalServerError)
				return
			}
			user, _ = h.db.GetUserByID(r.Context(), uid)
		}
	}
	if user == nil {
		http.Error(w, "Utilizador OIDC não encontrado", http.StatusUnauthorized)
		return
	}

	sessionKey, err := auth.GenerateSessionKey()
	if err != nil {
		http.Error(w, "Falha ao gerar sessão", http.StatusInternalServerError)
		return
	}
	if err := h.db.CreateUserSession(r.Context(), user.ID, sessionKey); err != nil {
		http.Error(w, "Falha ao criar sessão", http.StatusInternalServerError)
		return
	}
	secureCookie := isHTTPSRequest(r)
	http.SetCookie(w, &http.Cookie{
		Name:     "session",
		Value:    sessionKey,
		Path:     "/",
		HttpOnly: true,
		Secure:   secureCookie,
		MaxAge:   86400 * 30,
		SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     "session_key",
		Value:    sessionKey,
		Path:     "/",
		HttpOnly: true,
		Secure:   secureCookie,
		MaxAge:   86400 * 30,
		SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, "/", http.StatusFound)
}

// APICurrentUser retorna os dados do utilizador autenticado no formato JSON
func (h *Handler) APICurrentUser(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	u := h.AuthenticatedUser(r)
	if u == nil {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{"authenticated": false})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"authenticated":    true,
		"id":               u.ID,
		"name":             u.Name,
		"email":            u.Email,
		"kindle_mail":      u.KindleMail,
		"locale":           u.Locale,
		"default_language": u.DefaultLanguage,
		"downloads":        u.Downloads,
		"role":             u.Role,
		"is_admin":         u.IsAdmin || auth.HasPermission(u, auth.RoleAdmin),
	})
}
