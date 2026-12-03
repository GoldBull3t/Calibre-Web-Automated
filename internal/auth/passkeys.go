package auth

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/crocodilestick/calibre-web-go/internal/database"
)

// GenerateWebAuthnChallenge cria um desafio aleatório de 32 bytes codificado em Base64URL sem padding.
func GenerateWebAuthnChallenge() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("erro ao gerar entropia para desafio: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// BuildRegistrationOptions prepara o JSON de configuração para navigator.credentials.create().
func BuildRegistrationOptions(rpID, rpName string, user *database.User, challenge string) map[string]any {
	return map[string]any{
		"rp": map[string]any{
			"name": rpName,
			"id":   rpID,
		},
		"user": map[string]any{
			"id":          base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(user.ID, 10))),
			"name":        user.Name,
			"displayName": user.Name,
		},
		"challenge": challenge,
		"pubKeyCredParams": []map[string]any{
			{"type": "public-key", "alg": -7},   // ES256 (P-256)
			{"type": "public-key", "alg": -257}, // RS256
		},
		"timeout": 60000,
		"authenticatorSelection": map[string]any{
			"userVerification": "preferred",
			"residentKey":      "preferred",
		},
		"attestation": "none",
	}
}

// BuildLoginOptions prepara o JSON de configuração para navigator.credentials.get().
func BuildLoginOptions(rpID string, challenge string, allowedCredIDs []string) map[string]any {
	var allowCredentials []map[string]any
	for _, id := range allowedCredIDs {
		allowCredentials = append(allowCredentials, map[string]any{
			"type": "public-key",
			"id":   id,
		})
	}

	res := map[string]any{
		"challenge":        challenge,
		"timeout":          60000,
		"rpId":             rpID,
		"userVerification": "preferred",
	}
	if len(allowCredentials) > 0 {
		res["allowCredentials"] = allowCredentials
	}
	return res
}

// DecodeClientDataJSON decodifica clientDataJSON (Base64URL, Base64 ou JSON direto) e extrai tipo, challenge e origin.
func DecodeClientDataJSON(raw string) (typ, challenge, origin string, rawBytes []byte, err error) {
	if raw == "" {
		return "", "", "", nil, errors.New("client_data_json vazio")
	}
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "{") {
		rawBytes = []byte(trimmed)
	} else {
		rawBytes, err = decodeB64Any(trimmed)
		if err != nil {
			return "", "", "", nil, fmt.Errorf("client_data_json inválido: %w", err)
		}
	}
	var cd struct {
		Type      string `json:"type"`
		Challenge string `json:"challenge"`
		Origin    string `json:"origin"`
	}
	if err := json.Unmarshal(rawBytes, &cd); err != nil {
		return "", "", "", nil, fmt.Errorf("JSON de client_data_json inválido: %w", err)
	}
	return cd.Type, cd.Challenge, cd.Origin, rawBytes, nil
}

func decodeB64Any(s string) ([]byte, error) {
	if b, err := base64.RawURLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	if b, err := base64.URLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.StdEncoding.DecodeString(s)
}

// VerifyRegistration valida a resposta do cliente na criação de uma Passkey.
func VerifyRegistration(rawID, clientDataJSON string) bool {
	if rawID == "" || clientDataJSON == "" {
		return false
	}
	typ, challenge, _, _, err := DecodeClientDataJSON(clientDataJSON)
	if err != nil {
		return false
	}
	return typ == "webauthn.create" && challenge != ""
}

// VerifyAssertion valida criptograficamente uma asserção WebAuthn (signature, clientDataJSON, authenticatorData, rpID).
func VerifyAssertion(pubKeyB64, rpID, clientDataRaw, authDataRaw, sigRaw string) (uint32, error) {
	if pubKeyB64 == "" || clientDataRaw == "" || authDataRaw == "" || sigRaw == "" {
		return 0, errors.New("parâmetros WebAuthn incompletos")
	}

	typ, _, _, clientDataBytes, err := DecodeClientDataJSON(clientDataRaw)
	if err != nil {
		return 0, err
	}
	if typ != "webauthn.get" {
		return 0, errors.New("tipo de clientData inválido")
	}

	authData, err := decodeB64Any(authDataRaw)
	if err != nil || len(authData) < 37 {
		return 0, errors.New("authenticatorData inválido")
	}

	// Verifica rpIdHash (primeiros 32 bytes)
	expectedRPHash := sha256.Sum256([]byte(rpID))
	if subtle.ConstantTimeCompare(authData[:32], expectedRPHash[:]) != 1 {
		return 0, errors.New("rpIdHash não corresponde ao domínio")
	}

	// Verifica flag UP (User Present, bit 0)
	if (authData[32] & 0x01) == 0 {
		return 0, errors.New("utilizador não presente na asserção")
	}
	signCount := binary.BigEndian.Uint32(authData[33:37])

	sigBytes, err := decodeB64Any(sigRaw)
	if err != nil {
		return 0, errors.New("assinatura inválida")
	}

	pubBytes, err := decodeB64Any(pubKeyB64)
	if err != nil {
		return 0, errors.New("chave pública inválida")
	}
	pubAny, err := x509.ParsePKIXPublicKey(pubBytes)
	if err != nil {
		return 0, fmt.Errorf("chave pública SPKI inválida: %w", err)
	}

	clientHash := sha256.Sum256(clientDataBytes)
	signedData := make([]byte, 0, len(authData)+len(clientHash))
	signedData = append(signedData, authData...)
	signedData = append(signedData, clientHash[:]...)
	digest := sha256.Sum256(signedData)

	switch pk := pubAny.(type) {
	case *ecdsa.PublicKey:
		if !ecdsa.VerifyASN1(pk, digest[:], sigBytes) {
			return 0, errors.New("assinatura ECDSA inválida")
		}
	case ed25519.PublicKey:
		if !ed25519.Verify(pk, signedData, sigBytes) {
			return 0, errors.New("assinatura Ed25519 inválida")
		}
	case *rsa.PublicKey:
		if err := rsa.VerifyPKCS1v15(pk, crypto.SHA256, digest[:], sigBytes); err != nil {
			return 0, errors.New("assinatura RSA inválida")
		}
	default:
		return 0, errors.New("algoritmo de chave pública não suportado")
	}

	return signCount, nil
}

// OIDCSession armazena o estado temporário de autenticação OIDC antes do callback.
type OIDCSession struct {
	State     string
	Nonce     string
	CreatedAt time.Time
}

