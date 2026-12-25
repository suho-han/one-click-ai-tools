package update

import (
	"context"
	"os/exec"
	"time"

	"github.com/suho-han/one-click-ai-tools/internal/execenv"
)

func bootstrapPATH(base string) string {
	return execenv.BuildPATH(base)
}

func commandContextWithEnv(ctx context.Context, name string, args ...string) *exec.Cmd {
	return execenv.CommandContext(ctx, name, args...)
}

// installWaitDelay bounds the wait for output once an install command is gone
// but something it started still holds the pipe. Installs can prompt (sudo,
// vendor scripts), so they stay in the terminal's process group and a timeout
// kills only the direct child. Swappable in tests.
var installWaitDelay = 5 * time.Second

// boundedCombinedOutput runs cmd with a bounded wait. A command that exited
// successfully stays a success even if a process it left behind keeps the
// output open.
func boundedCombinedOutput(cmd *exec.Cmd) ([]byte, error) {
	if cmd.WaitDelay == 0 {
		cmd.WaitDelay = installWaitDelay
	}
	out, err := cmd.CombinedOutput()
	return out, execenv.IgnoreWaitDelay(cmd, err)
}

// probeOutput is Output with the same bounded wait, for version and package
// queries.
func probeOutput(cmd *exec.Cmd) ([]byte, error) {
	cmd.WaitDelay = execenv.DefaultWaitDelay
	out, err := cmd.Output()
	return out, execenv.IgnoreWaitDelay(cmd, err)
}

func resolveExecutable(name string) string {
	return execenv.ResolveExecutable(name)
}

func lookPathWithBootstrap(name string) (string, error) {
	return execenv.LookPath(name)
}
