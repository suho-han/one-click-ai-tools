package cmd

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestMain points the whole package at a throwaway home. Commands under test
// write usage history (~/.oct/state) and repoint a registered menubar
// LaunchAgent (~/Library/LaunchAgents), so a test that forgets
// isolateTestHome must not reach the developer's real files. Likewise
// `oct menubar` replaces a running instance (EOF on stdin means yes), so the
// process lookup is stubbed out to keep the developer's own menubar alive.
func TestMain(m *testing.M) {
	findMenubarInstancePIDsCmd = func() []int { return nil }
	stopMenubarInstancesCmd = func() (menubarStopResult, error) {
		return menubarStopResult{}, errors.New("tests must not stop real menubar instances")
	}
	// Tests re-exec this binary as a helper process and may os.Exit there;
	// those children keep the parent's home instead of leaking their own.
	const isolatedEnv = "OCT_TEST_HOME_ISOLATED"
	if os.Getenv(isolatedEnv) != "" {
		os.Exit(m.Run())
	}

	home, err := os.MkdirTemp("", "oct-cmd-test-home-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "create test home:", err)
		os.Exit(1)
	}
	env := map[string]string{isolatedEnv: "1", "HOME": home, "USERPROFILE": home}
	// Go's caches default to paths under HOME. Pin the real ones so tests
	// that shell out to `go run` neither re-download modules nor leave a
	// read-only module cache in the temp home.
	for _, key := range []string{"GOPATH", "GOMODCACHE", "GOCACHE"} {
		if out, err := exec.Command("go", "env", key).Output(); err == nil {
			env[key] = strings.TrimSpace(string(out))
		}
	}
	for key, value := range env {
		if err := os.Setenv(key, value); err != nil {
			fmt.Fprintln(os.Stderr, "set test environment:", err)
			os.Exit(1)
		}
	}
	code := m.Run()
	if err := os.RemoveAll(home); err != nil {
		fmt.Fprintln(os.Stderr, "remove test home:", err)
	}
	os.Exit(code)
}
