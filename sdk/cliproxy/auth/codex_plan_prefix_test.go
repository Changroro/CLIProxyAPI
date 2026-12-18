package auth

import (
	"context"
	"maps"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	internalconfig "github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	internallogging "github.com/router-for-me/CLIProxyAPI/v8/internal/logging"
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

type planRefreshExecutor struct {
	recordingSIWCExecutor
	plans     map[string]string
	refreshes atomic.Int32
}

func (e *planRefreshExecutor) Refresh(_ context.Context, auth *Auth) (*Auth, error) {
	e.refreshes.Add(1)
	updated := auth.Clone()
	updated.Metadata = maps.Clone(auth.Metadata)
	updated.Metadata["plan_type"] = e.plans[auth.ID]
	return updated, nil
}

func TestCodexPlanPrefixRefreshesOnResponsePlanHeader(t *testing.T) {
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
	// The seats of one workspace swap: b becomes team, its sibling c (in quota cooldown, so no
	// responses of its own) becomes prolite.
	executor := &planRefreshExecutor{
		recordingSIWCExecutor: recordingSIWCExecutor{id: "codex"},
		plans:                 map[string]string{"codex-b.json": "team", "codex-c.json": "self_serve_business_prolite"},
	}
	m.RegisterExecutor(executor)
	register := func(id, plan string) *Auth {
		registered, errRegister := m.Register(context.Background(), &Auth{
			ID:         id,
			Provider:   "codex",
			Metadata:   map[string]any{"type": "codex", "plan_type": plan, "account_id": "ws-1", "refresh_token": "r", "priority": 5},
			Attributes: map[string]string{"priority": "5"},
		})
		if errRegister != nil {
			t.Fatalf("Register(%s) error = %v", id, errRegister)
		}
		return registered
	}
	registered := register("codex-b.json", "self_serve_business_prolite")
	sibling := register("codex-c.json", "team")
	assertCodexPrefix(t, registered, "pro_10x")
	assertCodexPrefix(t, sibling, "plus_5x")

	// The seat moved upstream before the scheduled refresh: the response header triggers one now.
	ctx := internallogging.WithResponseHeadersHolder(context.Background())
	internallogging.SetResponseHeaders(ctx, http.Header{"X-Codex-Plan-Type": []string{"team"}})
	for range 3 {
		m.MarkResult(ctx, Result{AuthID: registered.ID, Provider: "codex", Model: "gpt-5.3-codex", Success: true})
	}

	waitForCodexPrefix(t, m, registered.ID, "plus_5x")
	waitForCodexPrefix(t, m, sibling.ID, "pro_10x")
	if got := executor.refreshes.Load(); got != 2 {
		t.Fatalf("refreshes = %d, want one per workspace seat for repeated mismatching responses", got)
	}
}

func waitForCodexPrefix(t *testing.T, m *Manager, id, prefix string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		current, _ := m.GetByID(id)
		if current != nil && current.Prefix == prefix {
			assertCodexPrefix(t, current, prefix)
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s prefix = %q after response header, want %q", id, current.Prefix, prefix)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
