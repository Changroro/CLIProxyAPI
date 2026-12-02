package executor

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/runtime/executor/helps"
	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	log "github.com/sirupsen/logrus"
)

const codexUsageURL = "https://chatgpt.com/backend-api/wham/usage"

// QuotaRecheckInterval implements cliproxyauth.QuotaRechecker.
func (e *CodexExecutor) QuotaRecheckInterval() time.Duration {
	if e == nil || e.cfg == nil || e.cfg.Codex.QuotaRecheckSeconds <= 0 {
		return 0
	}
	return time.Duration(e.cfg.Codex.QuotaRecheckSeconds) * time.Second
}

// QuotaAvailable implements cliproxyauth.QuotaRechecker by asking the ChatGPT usage
// endpoint whether the credential's rate-limit windows are open again.
func (e *CodexExecutor) QuotaAvailable(ctx context.Context, auth *cliproxyauth.Auth) (bool, error) {
	if auth == nil || auth.Metadata == nil || codexAuthUsesAPIKey(auth) {
		return false, nil
	}
	// wham/usage only describes ChatGPT OAuth credentials served by chatgpt.com.
	if auth.Attributes != nil && strings.TrimSpace(auth.Attributes["base_url"]) != "" {
		return false, nil
	}
	token, _ := auth.Metadata["access_token"].(string)
	if strings.TrimSpace(token) == "" {
		return false, nil
	}
	req, errRequest := http.NewRequestWithContext(ctx, http.MethodGet, codexUsageURL, nil)
	if errRequest != nil {
		return false, errRequest
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Originator", codexOriginator)
	userAgent, _ := codexHeaderDefaults(e.cfg, auth)
	if userAgent == "" {
		userAgent = codexUserAgent
	}
	req.Header.Set("User-Agent", userAgent)
	if accountID, ok := auth.Metadata["account_id"].(string); ok && strings.TrimSpace(accountID) != "" {
		req.Header.Set("Chatgpt-Account-Id", accountID)
	}

	resp, errDo := helps.NewUtlsHTTPClient(ctx, e.cfg, auth, 0).Do(req)
	if errDo != nil {
		return false, errDo
	}
	defer func() {
		if errClose := resp.Body.Close(); errClose != nil {
			log.Errorf("codex usage: close response body: %v", errClose)
		}
	}()
	body, errRead := io.ReadAll(resp.Body)
	if errRead != nil {
		return false, errRead
	}
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("codex usage: upstream status %d", resp.StatusCode)
	}
	return helps.CodexUsageWindowsOpen(body)
}

// QuotaRecheckInterval implements cliproxyauth.QuotaRechecker.
func (e *CodexAutoExecutor) QuotaRecheckInterval() time.Duration {
	if e == nil || e.httpExec == nil {
		return 0
	}
	return e.httpExec.QuotaRecheckInterval()
}

// QuotaAvailable implements cliproxyauth.QuotaRechecker.
func (e *CodexAutoExecutor) QuotaAvailable(ctx context.Context, auth *cliproxyauth.Auth) (bool, error) {
	if e == nil || e.httpExec == nil {
		return false, nil
	}
	return e.httpExec.QuotaAvailable(ctx, auth)
}
