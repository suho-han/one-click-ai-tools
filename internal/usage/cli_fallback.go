package usage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/suho-han/one-click-ai-tools/internal/execenv"
)

// commandWaitDelay stays under the second that fetchAntigravityCLIUsage leaves
// between its command timeout and the overall usage deadline.
const commandWaitDelay = 500 * time.Millisecond

// commandOutput runs a command with a per-command timeout derived from the
// caller's context, so provider-wide cancellation (e.g. the GetUsage
// deadline) also kills the subprocess.
func commandOutput(parent context.Context, timeout time.Duration, name string, args ...string) (string, error) {
	return runCommandOutput(parent, timeout, false, name, args...)
}

// commandOutputDetached is commandOutput with the child cut off from any
// controlling terminal, so an interactive login fallback cannot reach the
// user's browser. See detachCommandTTY.
func commandOutputDetached(parent context.Context, timeout time.Duration, name string, args ...string) (string, error) {
	return runCommandOutput(parent, timeout, true, name, args...)
}

func runCommandOutput(parent context.Context, timeout time.Duration, detachTTY bool, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()

	cmd := execenv.CommandContext(ctx, name, args...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	cmd.WaitDelay = commandWaitDelay
	if detachTTY {
		detachCommandTTY(cmd)
	}

	if err := execenv.IgnoreWaitDelay(cmd, cmd.Run()); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil && !errors.Is(err, ctxErr) {
			err = fmt.Errorf("%w (%w)", err, ctxErr)
		}
		trimmed := strings.TrimSpace(out.String())
		if trimmed == "" {
			return "", err
		}
		// Keep the command's own diagnostics visible, matching plan.go.
		return "", fmt.Errorf("%w: %s", err, trimmed)
	}

	return strings.TrimSpace(out.String()), nil
}
