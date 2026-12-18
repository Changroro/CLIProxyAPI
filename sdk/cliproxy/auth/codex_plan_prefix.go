package auth

import (
	"context"
	"maps"
	"strings"
	"time"

	internalconfig "github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	internallogging "github.com/router-for-me/CLIProxyAPI/v8/internal/logging"
	log "github.com/sirupsen/logrus"
)

// applyCodexPlanPrefix replaces a ChatGPT OAuth credential's prefix with the codex.plan-prefix
// entry for its plan_type, so a seat swap re-routes on the next login, refresh or reload.
// Metadata is updated too, so the auth file records the result.
func (m *Manager) applyCodexPlanPrefix(auth *Auth) {
	cfg, _ := m.runtimeConfig.Load().(*internalconfig.Config)
	if cfg == nil || len(cfg.Codex.PlanPrefix) == 0 || auth == nil ||
		!strings.EqualFold(strings.TrimSpace(auth.Provider), "codex") || auth.AuthKind() == AuthKindAPIKey {
		return
	}
	plan := codexStoredPlan(auth)
	configured, ok := cfg.Codex.PlanPrefix[plan]
	if !ok && auth.Prefix != "" {
		log.WithFields(log.Fields{"auth_id": auth.ID, "plan_type": plan}).Warn("codex plan-prefix has no entry for this plan_type; routing without prefix")
	}
	prefix := strings.Trim(strings.TrimSpace(configured), "/")

	// Stored maps may be shared with other snapshots: replace, never mutate in place.
	metadata := maps.Clone(auth.Metadata)
	if metadata == nil {
		metadata = make(map[string]any)
	}
	if prefix == "" {
		delete(metadata, "prefix")
	} else {
		metadata["prefix"] = prefix
	}
	auth.Prefix = prefix
	auth.Metadata = metadata
}

// codexPlanResyncInterval bounds forced refreshes when a fresh token still reports the old plan.
const codexPlanResyncInterval = 10 * time.Minute

// syncCodexPlanFromResponse force-refreshes a credential whose X-Codex-Plan-Type response header
// disagrees with its stored plan_type, so a seat swap re-prefixes it after its first response
// instead of waiting for the scheduled refresh. plan_type is bound to the token on disk and only
// a refresh may rewrite it. Runs async: markResult takes the per-auth gate the refresh needs.
func (m *Manager) syncCodexPlanFromResponse(ctx context.Context, authID string) {
	cfg, _ := m.runtimeConfig.Load().(*internalconfig.Config)
	if cfg == nil || len(cfg.Codex.PlanPrefix) == 0 {
		return
	}
	plan := strings.ToLower(strings.TrimSpace(internallogging.GetResponseHeaders(ctx).Get("X-Codex-Plan-Type")))
	if plan == "" {
		return
	}
	m.mu.RLock()
	auth := m.auths[authID]
	stale := auth != nil && strings.EqualFold(strings.TrimSpace(auth.Provider), "codex") &&
		auth.AuthKind() != AuthKindAPIKey && codexStoredPlan(auth) != plan
	from := ""
	if stale {
		from = codexStoredPlan(auth)
	}
	m.mu.RUnlock()
	if !stale {
		return
	}
	now := time.Now()
	if last, loaded := m.codexPlanSyncs.LoadOrStore(authID, now); loaded {
		if now.Sub(last.(time.Time)) < codexPlanResyncInterval || !m.codexPlanSyncs.CompareAndSwap(authID, last, now) {
			return
		}
	}
	log.WithFields(log.Fields{"auth_id": authID, "stored": from, "upstream": plan}).Info("codex plan_type changed upstream; refreshing token to re-apply plan-prefix")
	go func() {
		if _, errRefresh := m.ForceRefreshAuth(context.Background(), authID); errRefresh != nil {
			log.WithError(errRefresh).WithField("auth_id", authID).Warn("codex plan_type refresh failed")
		}
	}()
}

func codexStoredPlan(auth *Auth) string {
	plan, _ := auth.Metadata["plan_type"].(string)
	if strings.TrimSpace(plan) == "" {
		plan = auth.Attributes["plan_type"]
	}
	return strings.ToLower(strings.TrimSpace(plan))
}
