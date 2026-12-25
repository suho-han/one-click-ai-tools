//go:build windows

package execenv

import "os/exec"

// IsolateSession is a no-op on Windows, which has no sessions to detach from:
// cancellation kills only the child, and WaitDelay bounds the wait.
func IsolateSession(cmd *exec.Cmd) {
	_ = cmd
}
