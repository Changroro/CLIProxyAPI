package auth

import (
	"maps"
	"strings"

	internalconfig "github.com/router-for-me/CLIProxyAPI/v8/internal/config"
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
	plan, _ := auth.Metadata["plan_type"].(string)
	if strings.TrimSpace(plan) == "" {
		plan = auth.Attributes["plan_type"]
	}
	plan = strings.ToLower(strings.TrimSpace(plan))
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
