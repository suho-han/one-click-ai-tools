package cmd

import (
	"os"
	"path/filepath"
	"testing"
)

// chdirSourceCheckout makes a source checkout holding fake helpers and a
// Swift package, and changes into it (or into subdir below it). It returns the
// checkout root as os.Getwd spells it.
func chdirSourceCheckout(t *testing.T, subdir string) string {
	t.Helper()
	t.Chdir(t.TempDir())
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(root, "macos", "OctMenubar")
	writeFakeHelper(t, filepath.Join(root, stableHelperName), "CHECKOUT")
	writeFakeHelper(t, filepath.Join(project, ".build", "release", stableHelperName), "CHECKOUT")
	if err := os.WriteFile(filepath.Join(project, "Package.swift"), []byte("// swift-tools-version: 6.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if subdir != "" {
		dir := filepath.Join(root, subdir)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		t.Chdir(dir)
	}
	return root
}

func TestMenubarHelperIgnoresWorkingDirectoryByDefault(t *testing.T) {
	stubMenubarTrack(t, "0.1.6")
	isolateXcodeSearch(t)

	for _, tc := range []struct{ name, subdir string }{
		{"checkout root", ""},
		{"nested directory", filepath.Join("a", "b")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			chdirSourceCheckout(t, tc.subdir)
			workingDir, err := os.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			home := t.TempDir()
			swiftDir := t.TempDir()
			writeFakeHelper(t, filepath.Join(swiftDir, "swift"), "SWIFT")
			octPath := filepath.Join(t.TempDir(), "oct")
			env := map[string]string{"HOME": home, "PATH": swiftDir}

			if resolved, _ := resolveMenubarHelperPath(env, octPath, workingDir); resolved != "" {
				t.Errorf("resolved checkout helper %q, want none", resolved)
			}
			if launch, _ := resolveMenubarHelperLaunch(env, octPath, workingDir); launch.Executable != "" {
				t.Errorf("launch = %+v, want none (no checkout helper, no swift run)", launch)
			}

			installed := menubarHelperBundleExecutable(filepath.Join(home, ".local", "bin"), stableHelperName)
			writeFakeHelper(t, installed, "INSTALLED")
			if resolved, _ := resolveMenubarHelperPath(env, octPath, workingDir); resolved != installed {
				t.Errorf("resolved = %q, want the installed helper %q", resolved, installed)
			}

			beside := menubarHelperBundleExecutable(filepath.Dir(octPath), stableHelperName)
			writeFakeHelper(t, beside, "BESIDE")
			if resolved, _ := resolveMenubarHelperPath(env, octPath, workingDir); resolved != beside {
				t.Errorf("resolved = %q, want the helper beside oct %q", resolved, beside)
			}
		})
	}
}

func TestMenubarHelperIgnoresRelativePathEntries(t *testing.T) {
	stubMenubarTrack(t, "0.1.6")
	chdirSourceCheckout(t, "")

	env := map[string]string{"HOME": t.TempDir(), "PATH": "."}
	if resolved, _ := resolveMenubarHelperPath(env, filepath.Join(t.TempDir(), "oct"), ""); resolved != "" {
		t.Fatalf("resolved checkout helper %q through a relative PATH entry, want none", resolved)
	}
}

func TestMenubarHelperDevOptInPrefersSourceTree(t *testing.T) {
	stubMenubarTrack(t, "0.1.6")
	root := chdirSourceCheckout(t, "")
	want := filepath.Join(root, "macos", "OctMenubar", ".build", "release", stableHelperName)
	if err := os.Remove(filepath.Join(root, stableHelperName)); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	writeFakeHelper(t, menubarHelperBundleExecutable(filepath.Join(home, ".local", "bin"), stableHelperName), "INSTALLED")

	env := map[string]string{"HOME": home, "OCT_MENUBAR_DEV": "1"}
	if resolved, _ := resolveMenubarHelperPath(env, filepath.Join(t.TempDir(), "oct"), root); resolved != want {
		t.Fatalf("resolved = %q, want the source-tree helper %q", resolved, want)
	}
}
