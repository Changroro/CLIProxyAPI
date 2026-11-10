package cliproxy

import (
	"testing"

	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/config"
)

func TestForceModelPrefixForAuth(t *testing.T) {
	credit := &coreauth.Auth{Prefix: "codex-api", Attributes: map[string]string{"force_model_prefix": "true"}}
	subscription := &coreauth.Auth{Prefix: "bizteam"}
	models := []*ModelInfo{{ID: "gpt-6.1-sol"}}

	out := applyModelPrefixes(models, credit.Prefix, forceModelPrefixForAuth(&config.Config{}, credit))
	if len(out) != 1 || out[0].ID != "codex-api/gpt-6.1-sol" {
		t.Fatalf("credential-level force: got %v, want only codex-api/gpt-6.1-sol", modelIDs(out))
	}

	out = applyModelPrefixes(models, subscription.Prefix, forceModelPrefixForAuth(&config.Config{}, subscription))
	if len(out) != 2 {
		t.Fatalf("no force: got %v, want unprefixed and prefixed IDs", modelIDs(out))
	}

	if !forceModelPrefixForAuth(&config.Config{SDKConfig: config.SDKConfig{ForceModelPrefix: true}}, subscription) {
		t.Fatal("global force-model-prefix must still apply")
	}
	if forceModelPrefixForAuth(nil, nil) {
		t.Fatal("nil config and auth must not force prefixes")
	}
}

func TestApplyModelPrefixes_LabelsPrefixedDisplayName(t *testing.T) {
	out := applyModelPrefixes([]*ModelInfo{{ID: "gpt-5.6-luna", DisplayName: "GPT 5.6 Luna"}, {ID: "mistral-vibe-cli-latest"}}, "bizlite", false)
	got := make(map[string]string, len(out))
	for _, m := range out {
		got[m.ID] = m.DisplayName
	}
	want := map[string]string{
		"gpt-5.6-luna":                    "GPT 5.6 Luna",
		"bizlite/gpt-5.6-luna":            "GPT 5.6 Luna (bizlite)",
		"mistral-vibe-cli-latest":         "",
		"bizlite/mistral-vibe-cli-latest": "mistral-vibe-cli-latest (bizlite)",
	}
	for id, name := range want {
		if got[id] != name {
			t.Errorf("%s display name = %q, want %q", id, got[id], name)
		}
	}
}

func modelIDs(models []*ModelInfo) []string {
	ids := make([]string, 0, len(models))
	for _, m := range models {
		ids = append(ids, m.ID)
	}
	return ids
}
