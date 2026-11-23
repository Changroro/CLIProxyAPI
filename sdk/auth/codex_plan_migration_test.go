package auth

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/MoeForge/moego/json"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/auth/codex"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

func TestManagerLogin_ReplacesCodexCredentialFromPreviousPlan(t *testing.T) {
	authDir := t.TempDir()
	writeCredential := func(name string, fields map[string]any) string {
		t.Helper()
		raw, errMarshal := json.Marshal(fields)
		if errMarshal != nil {
			t.Fatal(errMarshal)
		}
		path := filepath.Join(authDir, name)
		if errWrite := os.WriteFile(path, raw, 0o600); errWrite != nil {
			t.Fatal(errWrite)
		}
		return path
	}
	oldPath := writeCredential(codex.CredentialFileName("user@example.com", "team", "abcd1234", true), map[string]any{
		"type": "codex", "email": "user@example.com", "plan_type": "team", "access_token": "old-token", "prefix": "plus_5x", "priority": float64(2),
	})
	otherWorkspace := writeCredential(codex.CredentialFileName("user@example.com", "team", "ffff0000", true), map[string]any{
		"type": "codex", "email": "user@example.com", "plan_type": "team", "access_token": "other-workspace",
	})
	otherEmail := writeCredential(codex.CredentialFileName("other@example.com", "team", "abcd1234", true), map[string]any{
		"type": "codex", "email": "other@example.com", "plan_type": "team", "access_token": "other-email",
	})

	targetName := codex.CredentialFileName("user@example.com", "self_serve_business_prolite", "abcd1234", true)
	record := &coreauth.Auth{
		ID:       targetName,
		FileName: targetName,
		Provider: "codex",
		Storage:  &codex.CodexTokenStorage{Type: "codex", Email: "user@example.com", AccessToken: "new-token", PlanType: "self_serve_business_prolite"},
		Metadata: map[string]any{"email": "user@example.com", "plan_type": "self_serve_business_prolite"},
	}
	store := NewFileTokenStore()
	store.SetBaseDir(authDir)
	mgr := NewManager(store, &dummyAuthenticator{provider: "codex", record: record})

	_, savedPath, errLogin := mgr.Login(context.Background(), "codex", &config.Config{AuthDir: authDir}, nil)
	if errLogin != nil {
		t.Fatalf("Login error: %v", errLogin)
	}
	if _, errStat := os.Stat(oldPath); !os.IsNotExist(errStat) {
		t.Fatalf("previous plan credential still exists or stat failed: %v", errStat)
	}
	for _, kept := range []string{otherWorkspace, otherEmail} {
		if _, errStat := os.Stat(kept); errStat != nil {
			t.Fatalf("unrelated credential %s was removed: %v", filepath.Base(kept), errStat)
		}
	}
	raw, errRead := os.ReadFile(savedPath)
	if errRead != nil {
		t.Fatal(errRead)
	}
	var saved map[string]any
	if errUnmarshal := json.Unmarshal(raw, &saved); errUnmarshal != nil {
		t.Fatal(errUnmarshal)
	}
	for key, want := range map[string]any{
		"access_token": "new-token",
		"plan_type":    "self_serve_business_prolite",
		"prefix":       "plus_5x",
		"priority":     float64(2),
	} {
		if got := saved[key]; got != want {
			t.Errorf("%s = %#v, want %#v", key, got, want)
		}
	}
}
