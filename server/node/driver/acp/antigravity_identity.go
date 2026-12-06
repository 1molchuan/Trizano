package acp

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const (
	keyringBase64Prefix  = "go-keyring-base64:"
	keyringEncodedPrefix = "go-keyring-encoded:"
)

func readAntigravityTokenFile() ([]byte, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	return os.ReadFile(filepath.Join(home, ".gemini", "antigravity-cli", "antigravity-oauth-token"))
}

// parseAntigravityEmail extracts the account email from agy's stored credential
// payload (plain JSON, or go-keyring-base64 / go-keyring-encoded wrapped JSON).
func parseAntigravityEmail(raw []byte) string {
	s := strings.TrimSpace(string(raw))
	var payload []byte
	switch {
	case strings.HasPrefix(s, keyringBase64Prefix):
		var err error
		payload, err = base64.StdEncoding.DecodeString(strings.TrimPrefix(s, keyringBase64Prefix))
		if err != nil {
			return ""
		}
	case strings.HasPrefix(s, keyringEncodedPrefix):
		var err error
		payload, err = hex.DecodeString(strings.TrimPrefix(s, keyringEncodedPrefix))
		if err != nil {
			return ""
		}
	default:
		payload = []byte(s)
	}

	var doc struct {
		IDTokenEmail string `json:"id_token_email"`
		IDToken      string `json:"id_token"`
		Token        *struct {
			IDToken string `json:"id_token"`
		} `json:"token"`
	}
	if err := json.Unmarshal(payload, &doc); err != nil {
		return ""
	}
	if email := strings.TrimSpace(doc.IDTokenEmail); email != "" {
		return email
	}
	idToken := doc.IDToken
	if idToken == "" && doc.Token != nil {
		idToken = doc.Token.IDToken
	}
	if idToken == "" {
		return ""
	}
	return parseJWTEmail(idToken)
}

func parseJWTEmail(jwt string) string {
	parts := strings.Split(jwt, ".")
	if len(parts) != 3 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return ""
	}
	var claims struct {
		Email string `json:"email"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return ""
	}
	return strings.TrimSpace(claims.Email)
}
