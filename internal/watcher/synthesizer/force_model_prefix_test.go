package synthesizer

import (
	"testing"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
)

func TestConfigSynthesizer_ForceModelPrefixAttribute(t *testing.T) {
	cfg := &config.Config{
		GeminiKey:          []config.GeminiKey{{APIKey: "g", Prefix: "g", ForceModelPrefix: true}},
		ClaudeKey:          []config.ClaudeKey{{APIKey: "c", Prefix: "c", ForceModelPrefix: true}},
		CodexKey:           []config.CodexKey{{APIKey: "x", Prefix: "x", BaseURL: "https://api.openai.com/v1", ForceModelPrefix: true}},
		VertexCompatAPIKey: []config.VertexCompatKey{{APIKey: "v", Prefix: "v", BaseURL: "https://vertex.example.com", ForceModelPrefix: true}},
		OpenAICompatibility: []config.OpenAICompatibility{{
			Name: "m", Prefix: "m", BaseURL: "https://api.mistral.ai/v1", ForceModelPrefix: true,
			APIKeyEntries: []config.OpenAICompatibilityAPIKey{{APIKey: "k"}},
			Models:        []config.OpenAICompatibilityModel{{Name: "devstral-latest"}},
		}},
	}
	auths, err := NewConfigSynthesizer().Synthesize(&SynthesisContext{Config: cfg, Now: time.Now(), IDGenerator: NewStableIDGenerator()})
	if err != nil {
		t.Fatalf("synthesize: %v", err)
	}
	if len(auths) != 5 {
		t.Fatalf("auths = %d, want 5", len(auths))
	}
	for _, a := range auths {
		if a.Attributes["force_model_prefix"] != "true" {
			t.Errorf("%s: force_model_prefix attribute = %q, want true", a.Provider, a.Attributes["force_model_prefix"])
		}
	}

	cfg.ClaudeKey[0].ForceModelPrefix = false
	auths, err = NewConfigSynthesizer().Synthesize(&SynthesisContext{Config: &config.Config{ClaudeKey: cfg.ClaudeKey}, Now: time.Now(), IDGenerator: NewStableIDGenerator()})
	if err != nil || len(auths) != 1 {
		t.Fatalf("synthesize: auths=%d err=%v", len(auths), err)
	}
	if _, ok := auths[0].Attributes["force_model_prefix"]; ok {
		t.Errorf("force_model_prefix attribute set without the option")
	}
}
