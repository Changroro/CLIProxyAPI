package auth

import (
	"context"
	"testing"

	internalconfig "github.com/router-for-me/CLIProxyAPI/v8/internal/config"
)

func TestCodexPlanPrefixFollowsPlanType(t *testing.T) {
	cfg, errParse := internalconfig.ParseConfigBytes([]byte(`upstream:
  codex:
    plan-prefix:
      self_serve_business_prolite: pro_10x
      team: plus_5x
`))
	if errParse != nil {
		t.Fatalf("ParseConfigBytes() error = %v", errParse)
	}
	m := NewManager(nil, nil, nil)
	m.SetConfig(cfg)

	// The file still carries last month's alias; plan_type must win, priority stays the account's own.
	registered, errRegister := m.Register(context.Background(), &Auth{
		ID:         "codex-a.json",
		Provider:   "codex",
		Prefix:     "pro_10x",
		Metadata:   map[string]any{"type": "codex", "plan_type": "team", "prefix": "pro_10x", "priority": 5},
		Attributes: map[string]string{"priority": "5"},
	})
	if errRegister != nil {
		t.Fatalf("Register() error = %v", errRegister)
	}
	assertCodexPrefix(t, registered, "plus_5x")

	// A refresh that reports the other seat moves the credential to the other alias.
	refreshed := registered.Clone()
	refreshed.Metadata["plan_type"] = "self_serve_business_prolite"
	updated, errUpdate := m.UpdateRefreshedAuth(context.Background(), registered, refreshed)
	if errUpdate != nil {
		t.Fatalf("UpdateRefreshedAuth() error = %v", errUpdate)
	}
	assertCodexPrefix(t, updated, "pro_10x")

	// An unmapped plan routes without an alias instead of keeping a stale one.
	unknown := updated.Clone()
	unknown.Metadata["plan_type"] = "plus"
	updated, errUpdate = m.Update(context.Background(), unknown)
	if errUpdate != nil {
		t.Fatalf("Update() error = %v", errUpdate)
	}
	assertCodexPrefix(t, updated, "")
}

func assertCodexPrefix(t *testing.T, auth *Auth, prefix string) {
	t.Helper()
	if auth == nil {
		t.Fatal("auth = nil")
	}
	metaPrefix, _ := auth.Metadata["prefix"].(string)
	if auth.Prefix != prefix || metaPrefix != prefix {
		t.Fatalf("prefix = %q (metadata %q), want %q", auth.Prefix, metaPrefix, prefix)
	}
	if got := auth.Attributes["priority"]; got != "5" {
		t.Fatalf("priority attribute = %q, want the account's own 5", got)
	}
}
