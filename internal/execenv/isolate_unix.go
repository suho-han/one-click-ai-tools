//go:build unix

package execenv

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// IsolateSession starts cmd in a new session without a controlling terminal
// and makes cancellation kill everything still in the child's process group,
// not just the child. Only for commands that never prompt. The new session
// already makes the child a group leader; adding Setpgid would fail with EPERM.
func IsolateSession(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setsid = true

	// Cancel is nil, and must stay nil, on a Cmd built without a context.
	killChild := cmd.Cancel
	if killChild == nil {
		return
	}
	cmd.Cancel = func() error {
		// A child that was already waited for may have given up its pid.
		if !errors.Is(cmd.Process.Signal(syscall.Signal(0)), os.ErrProcessDone) {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		return killChild()
	}
}
