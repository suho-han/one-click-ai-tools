// Package syscmd runs short-lived system utilities with a bounded deadline so
// a wedged launchctl/crontab/codesign process cannot hang the CLI.
package syscmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"time"
)

// DefaultTimeout bounds one system utility invocation.
const DefaultTimeout = 10 * time.Second

// timeout is a variable so tests can exercise the deadline path quickly.
var timeout = DefaultTimeout

// Command returns a command bound to a fresh deadline and the deadline
// context. Callers must call the cancel function after the command finishes.
func Command(name string, args ...string) (*exec.Cmd, context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	cmd := exec.CommandContext(ctx, name, args...)
	// A descendant that inherits stdout/stderr must not keep the timeout
	// waiting on an unclosed pipe after the direct child is killed.
	cmd.WaitDelay = time.Second
	return cmd, ctx, cancel
}

func WrapError(ctx context.Context, name string, err error) error {
	if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("%s timed out after %s", name, timeout)
	}
	return err
}

func Run(name string, args ...string) error {
	cmd, ctx, cancel := Command(name, args...)
	defer cancel()
	return WrapError(ctx, name, cmd.Run())
}

func Output(name string, args ...string) ([]byte, error) {
	cmd, ctx, cancel := Command(name, args...)
	defer cancel()
	out, err := cmd.Output()
	return out, WrapError(ctx, name, err)
}

func CombinedOutput(name string, args ...string) ([]byte, error) {
	cmd, ctx, cancel := Command(name, args...)
	defer cancel()
	out, err := cmd.CombinedOutput()
	return out, WrapError(ctx, name, err)
}

func CombinedOutputWithInput(input io.Reader, name string, args ...string) ([]byte, error) {
	cmd, ctx, cancel := Command(name, args...)
	defer cancel()
	cmd.Stdin = input
	out, err := cmd.CombinedOutput()
	return out, WrapError(ctx, name, err)
}
