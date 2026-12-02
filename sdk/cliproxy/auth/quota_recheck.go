package auth

import (
	"context"
	"net/http"
	"sync"
	"time"

	log "github.com/sirupsen/logrus"
)

// quotaRecheckTick is how often the loop looks for re-checkable cooldowns; each
// executor's QuotaRecheckInterval decides how often one credential is actually probed.
const quotaRecheckTick = time.Minute

// QuotaRechecker is implemented by executors that can ask upstream whether a
// credential held in a quota cooldown is usable again before the cooldown ends.
type QuotaRechecker interface {
	// QuotaRecheckInterval returns how often to re-check one credential; 0 disables re-checks.
	QuotaRecheckInterval() time.Duration
	// QuotaAvailable reports whether upstream accepts requests for auth again.
	QuotaAvailable(ctx context.Context, auth *Auth) (bool, error)
}

type quotaRecheckLoop struct {
	manager *Manager
	mu      sync.Mutex
	last    map[string]time.Time
	running map[string]bool
}

// StartQuotaRecheck launches the background loop that clears quota cooldowns
// once upstream reports the credential usable again. Starting again replaces the previous loop.
func (m *Manager) StartQuotaRecheck(parent context.Context) {
	m.StopQuotaRecheck()
	ctx, cancel := context.WithCancel(parent)
	m.mu.Lock()
	m.quotaRecheckCancel = cancel
	m.mu.Unlock()
	loop := &quotaRecheckLoop{manager: m, last: make(map[string]time.Time), running: make(map[string]bool)}
	go func() {
		ticker := time.NewTicker(quotaRecheckTick)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				loop.sweep(ctx, now)
			}
		}
	}()
}

// StopQuotaRecheck cancels the quota re-check loop and any in-flight probes.
func (m *Manager) StopQuotaRecheck() {
	m.mu.Lock()
	cancel := m.quotaRecheckCancel
	m.quotaRecheckCancel = nil
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// sweep starts one probe per eligible credential and returns a WaitGroup for those probes.
// Probes carry no timeout (see AGENTS.md); a credential with a probe in flight is skipped.
func (l *quotaRecheckLoop) sweep(ctx context.Context, now time.Time) *sync.WaitGroup {
	var wg sync.WaitGroup
	for _, auth := range l.manager.List() {
		if auth == nil || auth.Disabled || auth.Status == StatusDisabled {
			continue
		}
		rechecker, ok := l.manager.executorFor(executorKeyFromAuth(auth)).(QuotaRechecker)
		if !ok {
			continue
		}
		interval := rechecker.QuotaRecheckInterval()
		if interval <= 0 || auth.quotaBlockedUntil(now).Sub(now) <= interval {
			continue
		}
		if !l.claim(auth.ID, now, interval) {
			continue
		}
		wg.Add(1)
		go func(auth *Auth) {
			defer wg.Done()
			defer l.release(auth.ID)
			available, errProbe := rechecker.QuotaAvailable(ctx, auth)
			if errProbe != nil {
				log.Debugf("quota recheck: probe failed for %s: %v", auth.ID, errProbe)
				return
			}
			if !available {
				return
			}
			if _, _, errReset := l.manager.ResetQuota(ctx, auth.ID); errReset != nil {
				log.Warnf("quota recheck: failed to clear cooldown for %s: %v", auth.ID, errReset)
				return
			}
			log.Infof("quota recheck: upstream usage is open again, cleared cooldown for %s", auth.ID)
		}(auth)
	}
	return &wg
}

func (l *quotaRecheckLoop) claim(authID string, now time.Time, interval time.Duration) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.running[authID] || now.Sub(l.last[authID]) < interval {
		return false
	}
	l.running[authID] = true
	l.last[authID] = now
	return true
}

func (l *quotaRecheckLoop) release(authID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.running, authID)
}

// quotaBlockedUntil returns the latest end of any active quota or 429 block, mirroring hasActiveQuotaBlock.
func (a *Auth) quotaBlockedUntil(now time.Time) time.Time {
	var until time.Time
	consider := func(exceeded bool, recoverAt time.Time, unavailable bool, retryAfter time.Time, lastErr *Error) {
		if exceeded && recoverAt.After(now) && recoverAt.After(until) {
			until = recoverAt
		}
		if unavailable && retryAfter.After(now) && lastErr != nil && lastErr.HTTPStatus == http.StatusTooManyRequests && retryAfter.After(until) {
			until = retryAfter
		}
	}
	consider(a.Quota.Exceeded, a.Quota.NextRecoverAt, a.Unavailable, a.NextRetryAfter, a.LastError)
	for _, state := range a.ModelStates {
		if state != nil {
			consider(state.Quota.Exceeded, state.Quota.NextRecoverAt, state.Unavailable, state.NextRetryAfter, state.LastError)
		}
	}
	return until
}
