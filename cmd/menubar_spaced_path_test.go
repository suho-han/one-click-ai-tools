package cmd

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestMenubarStopTargetWithSpacesInPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("macOS process command lines")
	}
	helper := filepath.Join(t.TempDir(), "My Apps", stableHelperName+".app", "Contents", "MacOS", stableHelperName)
	if err := os.MkdirAll(filepath.Dir(helper), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(helper, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	for command, want := range map[string]bool{
		helper:                             true,
		helper + " --flag":                 true,
		"/bin/zsh -c " + helper:            false,
		"/usr/bin/tail " + helper + ".log": false,
	} {
		if got := isMenubarStopTarget(10, 1, command); got != want {
			t.Errorf("%q: got %v, want %v", command, got, want)
		}
	}
}
