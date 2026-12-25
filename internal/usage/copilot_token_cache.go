package usage

import (
	"context"
	"strings"
	"sync"
	"time"
)

// copilotGhTokenTTL keeps the `gh auth token` subprocess from running on
// every refresh when no config/env token is set. The value stays in memory
// only: writing a GitHub token to a cache file would turn a convenience
// optimization into a credential leak.
const copilotGhTokenTTL = 10 * time.Minute

var (
	copilotGhTokenCommand = commandOutput
	copilotGhTokenNow     = time.Now

	copilotGhTokenMu      sync.Mutex
	copilotGhTokenValue   string
	copilotGhTokenExpires time.Time
)

func copilotGhAuthToken(ctx context.Context) (string, error) {
	copilotGhTokenMu.Lock()
	if copilotGhTokenValue != "" && copilotGhTokenNow().Before(copilotGhTokenExpires) {
		token := copilotGhTokenValue
		copilotGhTokenMu.Unlock()
		return token, nil
	}
	copilotGhTokenMu.Unlock()

	token, err := copilotGhTokenCommand(ctx, 3*time.Second, "gh", "auth", "token")
	token = strings.TrimSpace(token)
	if err != nil || token == "" {
		return "", err
	}

	copilotGhTokenMu.Lock()
	copilotGhTokenValue = token
	copilotGhTokenExpires = copilotGhTokenNow().Add(copilotGhTokenTTL)
	copilotGhTokenMu.Unlock()
	return token, nil
}

// dropCopilotGhToken forgets a token the API rejected, so a new gh login takes
// effect before the TTL expires. A newer token stored meanwhile is kept.
func dropCopilotGhToken(rejected string) {
	copilotGhTokenMu.Lock()
	if copilotGhTokenValue == rejected {
		copilotGhTokenValue = ""
		copilotGhTokenExpires = time.Time{}
	}
	copilotGhTokenMu.Unlock()
}

func resetCopilotGhTokenCache() {
	copilotGhTokenMu.Lock()
	copilotGhTokenValue = ""
	copilotGhTokenExpires = time.Time{}
	copilotGhTokenMu.Unlock()
}
