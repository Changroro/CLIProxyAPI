package helps

import "testing"

func TestCodexUsageWindowsOpen(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		open    bool
		wantErr bool
	}{
		{"weekly reset", `{"rate_limit":{"primary_window":{"used_percent":0,"limit_window_seconds":604800}}}`, true, false},
		{"both open", `{"rate_limit":{"primary_window":{"used_percent":12},"secondary_window":{"used_percent":99.5}}}`, true, false},
		{"five hour exhausted", `{"rate_limit":{"primary_window":{"used_percent":100},"secondary_window":{"used_percent":92}}}`, false, false},
		{"weekly exhausted", `{"rate_limit":{"primary_window":{"used_percent":3},"secondary_window":{"used_percent":100}}}`, false, false},
		{"additional limit ignored", `{"rate_limit":{"primary_window":{"used_percent":5}},"additional_rate_limits":[{"rate_limit":{"primary_window":{"used_percent":100}}}]}`, true, false},
		{"missing rate limit", `{"plan_type":"team"}`, false, true},
		{"no windows", `{"rate_limit":{}}`, false, true},
		{"missing used percent", `{"rate_limit":{"primary_window":{"reset_at":1}}}`, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			open, err := CodexUsageWindowsOpen([]byte(tt.body))
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if open != tt.open {
				t.Fatalf("open = %v, want %v", open, tt.open)
			}
		})
	}
}
