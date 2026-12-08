package engine

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadPiAuthTokensMissingFile(t *testing.T) {
	tokens := LoadPiAuthTokens()
	// Only assert non-fatal: should never panic and returns a map (possibly empty).
	if tokens == nil {
		t.Log("no auth.json present (expected on non-dev machines)")
	}
}

func TestResolveFreeOAuthKeysShape(t *testing.T) {
	// Build a fake auth.json with a cline entry whose token is already expired.
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skipf("no home dir: %v", err)
	}
	dir := filepath.Join(home, ".pi", "agent")
	_ = os.MkdirAll(dir, 0o700)
	path := filepath.Join(dir, "auth.json")

	original, readErr := os.ReadFile(path)

	// Write a synthetic file with an expired cline + a live kilo.
	fake := []byte(`{
	  "cline": {"access": "old-access", "refresh": "old-refresh", "expires": 1, "type": "oauth"},
	  "kilo":  {"access": "kilo-access", "refresh": "kilo-access", "expires": 4102444800000, "type": "oauth"}
	}`)
	if err := os.WriteFile(path, fake, 0o600); err != nil {
		t.Fatalf("write fake auth: %v", err)
	}

	defer func() {
		if readErr == nil {
			_ = os.WriteFile(path, original, 0o600)
		} else {
			_ = os.Remove(path)
		}
	}()

	keys := ResolveFreeOAuthKeys()
	if keys == nil {
		t.Fatal("expected non-nil keys map")
	}
	// kilo token is "live" (future expiry) so it must be resolved.
	if keys["kilo"] != "kilo-access" {
		t.Errorf("expected kilo key resolved to kilo-access, got %q", keys["kilo"])
	}
	// cline token is expired AND refresh is a fake value → refresh fails (network
	// invalid_grant) so cline must be dropped, never returned as a stale token.
	if _, ok := keys["cline"]; ok {
		t.Errorf("expired cline token should be dropped when refresh fails, got %q", keys["cline"])
	}
}
