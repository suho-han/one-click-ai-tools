package execenv

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// DefaultWaitDelay is how long a wait goes on for output after the process
// itself is gone but a descendant still holds its stdout or stderr.
const DefaultWaitDelay = time.Second

func Environ() []string {
	return WithPathEnv(os.Environ(), BuildPATH(os.Getenv("PATH")))
}

func WithPathEnv(env []string, pathValue string) []string {
	filtered := make([]string, 0, len(env)+1)
	for _, entry := range env {
		if !strings.HasPrefix(entry, "PATH=") {
			filtered = append(filtered, entry)
		}
	}
	return append(filtered, "PATH="+pathValue)
}

func BuildPATH(base string) string {
	sep := string(os.PathListSeparator)
	seen := map[string]bool{}
	parts := make([]string, 0, 16)

	add := func(path string) {
		path = strings.TrimSpace(path)
		if path == "" {
			return
		}
		path = filepath.Clean(path)
		if path == "." || seen[path] {
			return
		}
		seen[path] = true
		parts = append(parts, path)
	}

	for _, part := range strings.Split(base, sep) {
		add(part)
	}

	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		home = filepath.Clean(home)
		add(filepath.Join(home, ".local", "bin"))
		add(filepath.Join(home, ".npm-global", "bin"))
		add(filepath.Join(home, ".opencode", "bin"))
		add(filepath.Join(home, ".cargo", "bin"))
		add(filepath.Join(home, "go", "bin"))
		if runtime.GOOS == "darwin" {
			add(filepath.Join(home, "Library", "pnpm"))
		}
	}

	if runtime.GOOS == "darwin" {
		add("/opt/homebrew/bin")
		add("/usr/local/bin")
	}

	return strings.Join(parts, sep)
}

func Command(name string, args ...string) *exec.Cmd {
	resolved := ResolveExecutable(name)
	cmd := exec.Command(resolved, args...)
	cmd.Env = Environ()
	return cmd
}

// CommandContext returns a command whose wait ends within DefaultWaitDelay of
// ctx killing it, even if a descendant keeps the output pipes open.
//
// A child that exits by itself is still waited on until its pipes close:
// WaitDelay set up front would report exec.ErrWaitDelay for a successful exit,
// which callers that treat any error as failure would misread. Callers that
// handle it set WaitDelay themselves and pass the error to IgnoreWaitDelay.
func CommandContext(ctx context.Context, name string, args ...string) *exec.Cmd {
	resolved := ResolveExecutable(name)
	cmd := exec.CommandContext(ctx, resolved, args...)
	cmd.Env = Environ()
	kill := cmd.Cancel
	cmd.Cancel = func() error {
		// os/exec reads WaitDelay after Cancel returns.
		if cmd.WaitDelay == 0 {
			cmd.WaitDelay = DefaultWaitDelay
		}
		return kill()
	}
	return cmd
}

// IgnoreWaitDelay clears the exec.ErrWaitDelay that a finished cmd reports when
// it exited successfully but a descendant kept its output open. The output
// captured up to then is valid.
func IgnoreWaitDelay(cmd *exec.Cmd, err error) error {
	if errors.Is(err, exec.ErrWaitDelay) && cmd.ProcessState != nil && cmd.ProcessState.Success() {
		return nil
	}
	return err
}

func ResolveExecutable(name string) string {
	if strings.ContainsRune(name, os.PathSeparator) {
		return name
	}
	if resolved, err := LookPath(name); err == nil && strings.TrimSpace(resolved) != "" {
		return resolved
	}
	return name
}

func LookPath(name string) (string, error) {
	if path, err := exec.LookPath(name); err == nil {
		return path, nil
	}

	pathValue := BuildPATH(os.Getenv("PATH"))
	for _, dir := range strings.Split(pathValue, string(os.PathListSeparator)) {
		dir = strings.TrimSpace(dir)
		// A relative entry would search the working directory.
		if !filepath.IsAbs(dir) {
			continue
		}
		candidate := filepath.Join(dir, name)
		if info, err := os.Stat(candidate); err == nil && isExecutableCandidate(info, candidate) {
			return candidate, nil
		}
	}

	return "", exec.ErrNotFound
}

// isExecutableCandidate gates the bootstrap-dir fallback so a stale
// non-runnable file does not count as "found": Unix requires an exec bit,
// Windows (no exec bit) requires an executable extension instead.
func isExecutableCandidate(info os.FileInfo, path string) bool {
	if info.IsDir() {
		return false
	}
	if runtime.GOOS == "windows" {
		return hasWindowsExecutableExt(path)
	}
	return info.Mode().Perm()&0o111 != 0
}

func hasWindowsExecutableExt(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".exe", ".bat", ".cmd", ".com":
		return true
	default:
		return false
	}
}
