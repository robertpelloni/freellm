package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// PiAuthEntry mirrors the OAuth credential shape stored in ~/.pi/agent/auth.json.
// cline/kilo use {access, refresh, expires(ms)}; some providers store {key}.
type PiAuthEntry struct {
	Access  string `json:"access"`
	Refresh string `json:"refresh"`
	Expires int64  `json:"expires"`
	Key     string `json:"key"`
	Type    string `json:"type"`
}

// piAuthPath returns the path to the pi agent auth store.
func piAuthPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".pi", "agent", "auth.json")
}

// LoadPiAuthTokens reads ~/.pi/agent/auth.json and returns the OAuth entries
// relevant to FreeLLM providers (cline, kilo, kilocode). Missing/corrupt files
// return an empty map (never fatal).
func LoadPiAuthTokens() map[string]PiAuthEntry {
	path := piAuthPath()
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil
	}
	out := make(map[string]PiAuthEntry)
	for _, name := range []string{"cline", "kilo", "kilocode"} {
		blob, ok := raw[name]
		if !ok {
			continue
		}
		var e PiAuthEntry
		if err := json.Unmarshal(blob, &e); err != nil {
			continue
		}
		out[name] = e
	}
	return out
}

// savePiAuthEntry writes a single OAuth entry back to auth.json (best effort).
func savePiAuthEntry(name string, entry PiAuthEntry) {
	path := piAuthPath()
	if path == "" {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return
	}
	blob, err := json.Marshal(entry)
	if err != nil {
		return
	}
	raw[name] = blob
	out, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(path, out, 0o600)
}

// clineHeaders matches the real Cline VS Code extension's auth headers.
func clineHeaders() map[string]string {
	const ver = "3.76.0"
	return map[string]string{
		"Accept":             "application/json",
		"Content-Type":       "application/json",
		"User-Agent":         "Cline/" + ver,
		"X-PLATFORM":         "Visual Studio Code",
		"X-PLATFORM-VERSION": "1.109.3",
		"X-CLIENT-TYPE":      "VSCode Extension",
		"X-CLIENT-VERSION":   ver,
		"X-CORE-VERSION":     ver,
	}
}

// RefreshClineToken exchanges a cline refresh token for a fresh access token
// via POST https://api.cline.bot/api/v1/auth/refresh.
func RefreshClineToken(refresh string) (PiAuthEntry, error) {
	const endpoint = "https://api.cline.bot/api/v1/auth/refresh"
	body, _ := json.Marshal(map[string]string{
		"refreshToken": refresh,
		"grantType":    "refresh_token",
	})
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return PiAuthEntry{}, err
	}
	for k, v := range clineHeaders() {
		req.Header.Set(k, v)
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return PiAuthEntry{}, err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode != http.StatusOK {
		return PiAuthEntry{}, fmt.Errorf("cline refresh HTTP %d: %s", resp.StatusCode, string(respBody))
	}
	var parsed struct {
		Success bool `json:"success"`
		Data    struct {
			AccessToken  string `json:"accessToken"`
			RefreshToken string `json:"refreshToken"`
			ExpiresAt    string `json:"expiresAt"`
		} `json:"data"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return PiAuthEntry{}, err
	}
	if !parsed.Success || parsed.Data.AccessToken == "" {
		return PiAuthEntry{}, fmt.Errorf("cline refresh failed: %s", string(respBody))
	}
	expires := time.Now().Add(12 * time.Hour).UnixMilli()
	if t, err := time.Parse(time.RFC3339, parsed.Data.ExpiresAt); err == nil {
		expires = t.UnixMilli() - 5*60*1000 // 5m safety margin
	}
	newRefresh := parsed.Data.RefreshToken
	if newRefresh == "" {
		newRefresh = refresh
	}
	return PiAuthEntry{Access: parsed.Data.AccessToken, Refresh: newRefresh, Expires: expires, Type: "oauth"}, nil
}

// ResolveFreeOAuthKeys returns an apiKeys fragment for cline/kilo sourced from
// ~/.pi/agent/auth.json, auto-refreshing cline when its token is expired.
// Callers merge this over their env-derived key map so live OAuth tokens win.
func ResolveFreeOAuthKeys() map[string]string {
	tokens := LoadPiAuthTokens()
	if len(tokens) == 0 {
		return nil
	}
	keys := make(map[string]string)
	now := time.Now().UnixMilli()

	if c, ok := tokens["cline"]; ok {
		access := c.Access
		// Refresh when missing or expired.
		if access == "" || c.Expires <= now {
			// On refresh failure, drop the expired token entirely rather than
			// letting the router burn attempts on a guaranteed 401.
			access = ""
			if c.Refresh != "" {
				if fresh, err := RefreshClineToken(c.Refresh); err == nil {
					access = fresh.Access
					savePiAuthEntry("cline", fresh)
				}
			}
		}
		if access != "" {
			keys["cline"] = access
		}
	}

	if k, ok := tokens["kilo"]; ok && k.Access != "" && k.Expires > now {
		keys["kilo"] = k.Access
	} else if kc, ok := tokens["kilocode"]; ok && kc.Access != "" && kc.Expires > now {
		keys["kilo"] = kc.Access
	}

	return keys
}
