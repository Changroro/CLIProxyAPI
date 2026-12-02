package auth

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

type quotaRecheckExecutor struct {
	codexOnlyFailureExecutor
	interval  time.Duration
	available bool
	calls     atomic.Int32
}

func (e *quotaRecheckExecutor) QuotaRecheckInterval() time.Duration { return e.interval }

func (e *quotaRecheckExecutor) QuotaAvailable(context.Context, *Auth) (bool, error) {
	e.calls.Add(1)
	return e.available, nil
}

func newQuotaRecheckFixture(t *testing.T, exec *quotaRecheckExecutor, blockedFor time.Duration, now time.Time) (*Manager, *quotaRecheckLoop) {
	t.Helper()
	m := NewManager(nil, nil, nil)
	m.RegisterExecutor(exec)
	auth := &Auth{ID: "codex-a.json", Provider: "codex", Status: StatusActive, ModelStates: map[string]*ModelState{
		"gpt-x": {Status: StatusError, Unavailable: true, NextRetryAfter: now.Add(blockedFor),
			Quota: QuotaState{Exceeded: true, Reason: "quota", NextRecoverAt: now.Add(blockedFor)}},
	}}
	if _, err := m.Register(context.Background(), auth); err != nil {
		t.Fatalf("register: %v", err)
	}
	return m, &quotaRecheckLoop{manager: m, last: map[string]time.Time{}, running: map[string]bool{}}
}

func blocked(t *testing.T, m *Manager, now time.Time) bool {
	t.Helper()
	auth, ok := m.GetByID("codex-a.json")
	if !ok {
		t.Fatal("auth missing")
	}
	return auth.hasActiveQuotaBlock(now)
}

func TestQuotaRecheckClearsCooldownWhenUpstreamIsOpen(t *testing.T) {
	now := time.Now()
	exec := &quotaRecheckExecutor{interval: 5 * time.Minute, available: true}
	m, loop := newQuotaRecheckFixture(t, exec, 6*24*time.Hour, now)
	if !blocked(t, m, now) {
		t.Fatal("fixture should start blocked")
	}
	loop.sweep(context.Background(), now).Wait()
	if exec.calls.Load() != 1 || blocked(t, m, now) {
		t.Fatalf("calls=%d blocked=%v, want 1 probe and cleared cooldown", exec.calls.Load(), blocked(t, m, now))
	}
}

func TestQuotaRecheckKeepsCooldownWhenUpstreamIsExhausted(t *testing.T) {
	now := time.Now()
	exec := &quotaRecheckExecutor{interval: 5 * time.Minute}
	m, loop := newQuotaRecheckFixture(t, exec, 6*24*time.Hour, now)
	loop.sweep(context.Background(), now).Wait()
	loop.sweep(context.Background(), now.Add(time.Minute)).Wait()
	if exec.calls.Load() != 1 || !blocked(t, m, now) {
		t.Fatalf("calls=%d blocked=%v, want one probe per interval and cooldown kept", exec.calls.Load(), blocked(t, m, now))
	}
	loop.sweep(context.Background(), now.Add(5*time.Minute)).Wait()
	if exec.calls.Load() != 2 {
		t.Fatalf("calls=%d, want a second probe after the interval", exec.calls.Load())
	}
}

func TestQuotaRecheckSkipsShortOrDisabledRechecks(t *testing.T) {
	now := time.Now()
	short := &quotaRecheckExecutor{interval: 5 * time.Minute, available: true}
	_, loop := newQuotaRecheckFixture(t, short, 2*time.Minute, now)
	loop.sweep(context.Background(), now).Wait()
	disabled := &quotaRecheckExecutor{available: true}
	_, loopDisabled := newQuotaRecheckFixture(t, disabled, 6*24*time.Hour, now)
	loopDisabled.sweep(context.Background(), now).Wait()
	if short.calls.Load() != 0 || disabled.calls.Load() != 0 {
		t.Fatalf("short=%d disabled=%d, want no probes", short.calls.Load(), disabled.calls.Load())
	}
}
