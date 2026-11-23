package auth

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/auth/codex"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

// FindCodexPlanPredecessors returns stored credentials for the same Codex
// account (email and account hash) saved under a different plan suffix. The
// plan is part of the filename, so a re-login after a plan change would
// otherwise leave the old credential beside the new one.
func FindCodexPlanPredecessors(ctx context.Context, store coreauth.Store, target *coreauth.Auth) ([]*coreauth.Auth, error) {
	if store == nil || target == nil || !strings.EqualFold(strings.TrimSpace(target.Provider), "codex") {
		return nil, nil
	}
	email := metadataStringValue(target.Metadata, "email")
	plan := codex.NormalizePlanTypeForFilename(metadataStringValue(target.Metadata, "plan_type"))
	targetName := strings.TrimSpace(target.FileName)
	if targetName == "" {
		targetName = strings.TrimSpace(target.ID)
	}
	targetBase := filepath.Base(targetName)
	if email == "" || plan == "" || targetName == "" {
		return nil, nil
	}
	stem, ok := strings.CutSuffix(targetBase, "-"+plan+".json")
	// Only hashed names carry account identity; email-only names may belong to other workspaces.
	if !ok || !strings.HasPrefix(stem, "codex-") || strings.EqualFold(stem, "codex-"+email) {
		return nil, nil
	}

	records, errList := store.List(ctx)
	if errList != nil {
		if errors.Is(errList, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("list Codex credentials for plan migration: %w", errList)
	}
	var predecessors []*coreauth.Auth
	for _, candidate := range records {
		if candidate == nil || !strings.EqualFold(strings.TrimSpace(candidate.Provider), "codex") {
			continue
		}
		candidateName := strings.TrimSpace(candidate.FileName)
		if candidateName == "" {
			candidateName = strings.TrimSpace(candidate.ID)
		}
		candidateBase := filepath.Base(candidateName)
		if strings.EqualFold(candidateBase, targetBase) {
			continue
		}
		rest, hasStem := strings.CutPrefix(candidateBase, stem+"-")
		if !hasStem {
			continue
		}
		candidatePlan, isJSON := strings.CutSuffix(rest, ".json")
		if !isJSON || candidatePlan == "" || codex.NormalizePlanTypeForFilename(candidatePlan) != candidatePlan {
			continue
		}
		if !strings.EqualFold(metadataStringValue(candidate.Metadata, "email"), email) {
			continue
		}
		predecessors = append(predecessors, candidate)
	}
	return predecessors, nil
}

// AdoptCodexPlanPredecessors copies settings such as prefix and priority from
// the old credentials into record; token fields are never copied.
func AdoptCodexPlanPredecessors(record *coreauth.Auth, predecessors []*coreauth.Auth) {
	for _, predecessor := range predecessors {
		coreauth.MergeExistingAuthMetadata(record, predecessor.Metadata)
	}
}

// DeleteCodexPlanPredecessors removes the old credentials once the new one is saved.
func DeleteCodexPlanPredecessors(ctx context.Context, store coreauth.Store, predecessors []*coreauth.Auth) error {
	for _, predecessor := range predecessors {
		id := strings.TrimSpace(predecessor.ID)
		if id == "" {
			id = strings.TrimSpace(predecessor.FileName)
		}
		if errDelete := store.Delete(ctx, id); errDelete != nil {
			return fmt.Errorf("canonical Codex credential saved but previous plan credential cleanup failed: %w", errDelete)
		}
	}
	return nil
}
