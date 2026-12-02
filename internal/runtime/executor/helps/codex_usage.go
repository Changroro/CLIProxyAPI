package helps

import (
	"fmt"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/util"
)

// CodexUsageWindowsOpen reports whether a ChatGPT /backend-api/wham/usage response
// shows every primary rate-limit window below 100% used. Additional per-model
// limits are ignored because they do not gate the credential's general models.
func CodexUsageWindowsOpen(body []byte) (bool, error) {
	rate := util.ParseGJSONBytesNoCopy(body).Get("rate_limit")
	if !rate.Exists() || !rate.IsObject() {
		return false, fmt.Errorf("codex usage: rate_limit is missing")
	}
	windows := 0
	for _, key := range []string{"primary_window", "secondary_window"} {
		window := rate.Get(key)
		if !window.Exists() || !window.IsObject() {
			continue
		}
		used := window.Get("used_percent")
		if !used.Exists() {
			return false, fmt.Errorf("codex usage: %s.used_percent is missing", key)
		}
		windows++
		if used.Float() >= 100 {
			return false, nil
		}
	}
	if windows == 0 {
		return false, fmt.Errorf("codex usage: no rate limit windows")
	}
	return true, nil
}
