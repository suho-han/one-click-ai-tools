package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The menubar helper is launched with a minimal PATH, so the default lookup
// must also search execenv's bootstrap directories. PATH is emptied and HOME
// faked; the HOME bin dirs precede the system ones, so a real gh cannot win.
func TestAttestationGhLookupSearchesBootstrapPATH(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the bootstrap-dir fallback needs an executable extension on Windows")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", "")

	toolDir := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(toolDir, 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	want := filepath.Join(toolDir, "gh")
	if err := os.WriteFile(want, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	got, err := attestationGhLookup()
	if err != nil {
		t.Fatalf("attestationGhLookup() error = %v, want %q", err, want)
	}
	if got != want {
		t.Fatalf("attestationGhLookup() = %q, want %q", got, want)
	}
}

func TestVerifyReleaseAttestationSkipsWhenGhMissing(t *testing.T) {
	origLookup, origRun := attestationGhLookup, runAttestationVerify
	t.Cleanup(func() { attestationGhLookup, runAttestationVerify = origLookup, origRun })

	t.Setenv("OCT_UPDATE_SKIP_ATTESTATION", "")
	attestationGhLookup = func() (string, error) { return "", errors.New("not found") }
	runAttestationVerify = func(ctx context.Context, ghPath, artifactPath, repo string) error {
		t.Fatal("verification must not run without gh")
		return nil
	}
	t.Setenv("OCT_UPDATE_REQUIRE_ATTESTATION", "")

	if _, err := verifyReleaseAttestation(context.Background(), "suho-han/one-click-ai-tools", "/tmp/asset.tar.gz"); err != nil {
		t.Fatalf("expected skip without gh, got error: %v", err)
	}
}

func TestVerifyReleaseAttestationFailsWhenGhMissingAndRequired(t *testing.T) {
	origLookup := attestationGhLookup
	t.Cleanup(func() { attestationGhLookup = origLookup })

	attestationGhLookup = func() (string, error) { return "", errors.New("not found") }
	t.Setenv("OCT_UPDATE_REQUIRE_ATTESTATION", "1")

	_, err := verifyReleaseAttestation(context.Background(), "suho-han/one-click-ai-tools", "/tmp/asset.tar.gz")
	if err == nil {
		t.Fatalf("expected error when attestation is required but gh is missing")
	}
}

func TestVerifyReleaseAttestationSkipsWhenCLITooOld(t *testing.T) {
	origLookup, origRun := attestationGhLookup, runAttestationVerify
	t.Cleanup(func() { attestationGhLookup, runAttestationVerify = origLookup, origRun })

	attestationGhLookup = func() (string, error) { return "/usr/bin/gh", nil }
	runAttestationVerify = func(ctx context.Context, ghPath, artifactPath, repo string) error {
		return errAttestationUnsupported
	}
	t.Setenv("OCT_UPDATE_REQUIRE_ATTESTATION", "")

	if _, err := verifyReleaseAttestation(context.Background(), "suho-han/one-click-ai-tools", "/tmp/asset.tar.gz"); err != nil {
		t.Fatalf("expected skip for old gh, got error: %v", err)
	}
}

func TestVerifyReleaseAttestationFailsOnVerificationFailure(t *testing.T) {
	origLookup, origRun := attestationGhLookup, runAttestationVerify
	t.Cleanup(func() { attestationGhLookup, runAttestationVerify = origLookup, origRun })

	attestationGhLookup = func() (string, error) { return "/usr/bin/gh", nil }
	runAttestationVerify = func(ctx context.Context, ghPath, artifactPath, repo string) error {
		return errors.New("no attestations found")
	}
	t.Setenv("OCT_UPDATE_REQUIRE_ATTESTATION", "")
	t.Setenv("OCT_UPDATE_SKIP_ATTESTATION", "")

	if _, err := verifyReleaseAttestation(context.Background(), "suho-han/one-click-ai-tools", "/tmp/asset.tar.gz"); err == nil {
		t.Fatalf("expected verification failure to abort the install")
	}
}

func TestVerifyReleaseAttestationSkipsWithoutSubprocessWhenOptedOut(t *testing.T) {
	origLookup, origRun := attestationGhLookup, runAttestationVerify
	t.Cleanup(func() { attestationGhLookup, runAttestationVerify = origLookup, origRun })

	attestationGhLookup = func() (string, error) {
		t.Fatal("gh lookup must not run when attestation is opted out")
		return "", nil
	}
	runAttestationVerify = func(ctx context.Context, ghPath, artifactPath, repo string) error {
		t.Fatal("verification must not run when opted out")
		return nil
	}
	t.Setenv("OCT_UPDATE_SKIP_ATTESTATION", "1")

	if _, err := verifyReleaseAttestation(context.Background(), "suho-han/one-click-ai-tools", "/tmp/asset.tar.gz"); err != nil {
		t.Fatalf("expected skip, got error: %v", err)
	}
}

func TestVerifyReleaseAttestationReportsOutcome(t *testing.T) {
	found := func() (string, error) { return "/usr/bin/gh", nil }
	missing := func() (string, error) { return "", errors.New("not found") }
	const checksumOnly = "; only the SHA-256 checksum was verified"

	for _, tc := range []struct {
		name      string
		skipEnv   string
		lookup    func() (string, error)
		verifyErr error
		want      attestationOutcome
		summary   string
	}{
		{
			name:    "verified",
			lookup:  found,
			want:    attestationOutcome{state: attestationVerified},
			summary: "Provenance: verified (GitHub artifact attestation)",
		},
		{
			name:    "gh missing",
			lookup:  missing,
			want:    attestationOutcome{attestationSkipped, "gh CLI not found"},
			summary: "Provenance: skipped (gh CLI not found)" + checksumOnly,
		},
		{
			name:      "gh too old",
			lookup:    found,
			verifyErr: errAttestationUnsupported,
			want:      attestationOutcome{attestationSkipped, "installed gh CLI predates attestation support"},
			summary:   "Provenance: skipped (installed gh CLI predates attestation support)" + checksumOnly,
		},
		{
			name:    "disabled",
			skipEnv: "1",
			lookup:  found,
			want:    attestationOutcome{attestationDisabled, "OCT_UPDATE_SKIP_ATTESTATION=1"},
			summary: "Provenance: disabled (OCT_UPDATE_SKIP_ATTESTATION=1)" + checksumOnly,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			origLookup, origRun := attestationGhLookup, runAttestationVerify
			t.Cleanup(func() { attestationGhLookup, runAttestationVerify = origLookup, origRun })
			attestationGhLookup = tc.lookup
			runAttestationVerify = func(context.Context, string, string, string) error { return tc.verifyErr }
			t.Setenv("OCT_UPDATE_REQUIRE_ATTESTATION", "")
			t.Setenv("OCT_UPDATE_SKIP_ATTESTATION", tc.skipEnv)

			got, err := verifyReleaseAttestation(context.Background(), "suho-han/one-click-ai-tools", "/tmp/asset.tar.gz")
			if err != nil {
				t.Fatalf("verifyReleaseAttestation() error = %v", err)
			}
			if got != tc.want {
				t.Fatalf("outcome = %+v, want %+v", got, tc.want)
			}
			if got.summary() != tc.summary {
				t.Fatalf("summary() = %q, want %q", got.summary(), tc.summary)
			}
		})
	}
}

// attestFakeGh routes the lookup seam to a shell script that prints stderr and
// exits with code, so the real runAttestationVerify classifies the result.
func attestFakeGh(t *testing.T, code int, stderr string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake gh is a shell script")
	}
	path := filepath.Join(t.TempDir(), "gh")
	script := fmt.Sprintf("#!/bin/sh\ncat >&2 <<'EOF'\n%s\nEOF\nexit %d\n", stderr, code)
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	orig := attestationGhLookup
	t.Cleanup(func() { attestationGhLookup = orig })
	attestationGhLookup = func() (string, error) { return path, nil }
	t.Setenv("OCT_UPDATE_SKIP_ATTESTATION", "")
	t.Setenv("OCT_UPDATE_REQUIRE_ATTESTATION", "")
}

func TestVerifyReleaseAttestationGhNotLoggedIn(t *testing.T) {
	for _, tc := range []struct {
		name   string
		code   int
		stderr string
	}{
		{
			name:   "no credentials",
			code:   4,
			stderr: "To get started with GitHub CLI, please run:  gh auth login\nAlternatively, populate the GH_TOKEN environment variable with a GitHub API authentication token.",
		},
		{
			name:   "rejected token",
			code:   1,
			stderr: "HTTP 401: Bad credentials (https://api.github.com/)\nTry authenticating with:  gh auth login",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			attestFakeGh(t, tc.code, tc.stderr)
			got, err := verifyReleaseAttestation(context.Background(), "suho-han/one-click-ai-tools", "/tmp/asset.tar.gz")
			if err != nil {
				t.Fatalf("expected skip when gh cannot authenticate, got error: %v", err)
			}
			if want := (attestationOutcome{attestationSkipped, "gh is not logged in"}); got != want {
				t.Fatalf("outcome = %+v, want %+v", got, want)
			}

			t.Setenv("OCT_UPDATE_REQUIRE_ATTESTATION", "1")
			_, err = verifyReleaseAttestation(context.Background(), "suho-han/one-click-ai-tools", "/tmp/asset.tar.gz")
			if err == nil || !strings.Contains(err.Error(), "gh is not logged in") {
				t.Fatalf("required attestation error = %v, want not-logged-in error", err)
			}
		})
	}
}

func TestVerifyReleaseAttestationFailureReportsGhStderr(t *testing.T) {
	for _, tc := range []struct{ name, stderr, want string }{
		{"missing attestation", "Error: HTTP 404: Not Found\nno attestations found", "HTTP 404: Not Found no attestations found"},
		{"digest mismatch", "Error: verifying with issuer \"sigstore.dev\": digest mismatch", "digest mismatch"},
		{"login hint alone", "Error: policy mismatch; see gh auth login", "policy mismatch"},
		{"network", "error connecting to api.github.com\ncheck your internet connection", "error connecting to api.github.com"},
		{"long output", "first-line " + strings.Repeat("x", 5000) + "\nlast-line", "last-line"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			attestFakeGh(t, 1, tc.stderr)
			_, err := verifyReleaseAttestation(context.Background(), "suho-han/one-click-ai-tools", "/tmp/asset.tar.gz")
			if err == nil {
				t.Fatal("expected verification failure to abort the install")
			}
			msg := err.Error()
			if !strings.Contains(msg, tc.want) {
				t.Fatalf("error = %q, want containing %q", msg, tc.want)
			}
			if strings.Contains(msg, "\n") || len(msg) > 700 {
				t.Fatalf("error must be one bounded line, got %d bytes: %q", len(msg), msg)
			}
		})
	}
}
