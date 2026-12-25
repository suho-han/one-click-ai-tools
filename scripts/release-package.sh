#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

VERSION_ARG="${1:-}"
if [[ -z "$VERSION_ARG" ]]; then
  echo "Usage: bash scripts/release-package.sh vX.Y.Z|auto|beta"
  exit 1
fi

if [[ "$VERSION_ARG" == "auto" ]]; then
  VERSION_ARG="$(bash scripts/next-version.sh)"
  echo "Auto-detected version (see scripts/next-version.sh for the bump rule): ${VERSION_ARG}"
elif [[ "$VERSION_ARG" == "beta" ]]; then
  VERSION_ARG="$(bash scripts/next-version.sh beta)"
  echo "Next beta (see scripts/next-version.sh): ${VERSION_ARG}"
fi

VERSION="${VERSION_ARG#v}"
RELEASE_TAG="v${VERSION}"

if [[ ! "$RELEASE_TAG" =~ ^v[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z.-]+)?$ ]]; then
  echo "ERROR: release version must look like vX.Y.Z"
  exit 1
fi

if [[ -n "$(git status --short)" ]]; then
  echo "ERROR: working tree is not clean"
  git status --short
  exit 1
fi

# Stable releases are cut from main. Prereleases (vX.Y.Z-beta.N) may also be
# cut from dev. Detached HEAD yields an empty branch and is refused.
BRANCH="$(git symbolic-ref --quiet --short HEAD || true)"
if [[ "$BRANCH" != "main" && ! ( "$BRANCH" == "dev" && "$VERSION" == *-* ) ]]; then
  echo "ERROR: ${RELEASE_TAG} cannot be released from '${BRANCH:-detached HEAD}'"
  echo "Stable releases require main; prereleases require main or dev."
  exit 1
fi

echo "--- Step 1: Updating cmd/root.go version and CHANGELOG.md ---"
python3 - "$VERSION" <<'PY'
import re
import sys
from pathlib import Path
version = sys.argv[1]
path = Path('cmd/root.go')
text = path.read_text()
updated, count = re.subn(r'(Version:\s*")([^"]+)(")', rf'\g<1>{version}\g<3>', text, count=1)
if count != 1:
    raise SystemExit('failed to update cmd/root.go version')
path.write_text(updated)
PY
# Betas leave their notes under "Unreleased" until the stable release.
if [[ "$VERSION" != *-* ]]; then
  PREVIOUS_TAG="$(git for-each-ref --sort=-creatordate --format '%(refname:short)' refs/tags \
    | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | head -1 || true)"
  python3 scripts/cut_changelog.py "$VERSION" "$(date -u +%Y-%m-%d)" "$PREVIOUS_TAG"
fi

echo
echo "--- Step 2: Running tests (before committing the release bump) ---"
if [[ "${CI:-}" == "true" ]]; then
  # This process holds a write token in CI, so tests must not run here. They
  # run in auto-release.yml's read-only test job, for this exact commit.
  if [[ "${OCT_RELEASE_TESTED_SHA:-}" != "$(git rev-parse HEAD)" ]]; then
    echo "ERROR: OCT_RELEASE_TESTED_SHA does not match HEAD; tests have not passed for this commit"
    exit 1
  fi
  echo "Skipped: tests already passed in the read-only test job for ${OCT_RELEASE_TESTED_SHA}"
else
  GOTOOLCHAIN=auto go test ./...
fi

echo
echo "--- Step 3: Verifying release integrity ---"
RELEASE_TAG="$RELEASE_TAG" bash scripts/verify-release-integrity.sh

echo
echo "--- Step 4: Committing and tagging ---"
# Committing and tagging happens only after tests and integrity checks pass;
# a failing test then leaves no local commit/tag debris to unwind.
git add cmd/root.go CHANGELOG.md
git commit -m "chore(release): ${VERSION}"
git tag -a "$RELEASE_TAG" -m "$RELEASE_TAG"

echo
echo "--- Step 5: Pushing git commit and tag ---"
# Atomic: if the branch is rejected (e.g. origin moved), the tag is not pushed
# either, so no release can start from an orphan tag.
git push --atomic origin "refs/heads/${BRANCH}" "refs/tags/${RELEASE_TAG}"
git ls-remote --exit-code origin "refs/tags/${RELEASE_TAG}"

echo
echo "--- Step 6: Publishing GitHub Release workflow ---"
if command -v gh >/dev/null 2>&1; then
  RUN_ID=""
  if [[ "${CI:-}" == "true" ]]; then
    # A tag pushed with the workflow's own GITHUB_TOKEN does not trigger the
    # goreleaser workflow's `push: tags` event -- GitHub suppresses further
    # workflow runs triggered by GITHUB_TOKEN to prevent infinite loops. This
    # is the same manual "reissue a release" path documented in
    # docs/release-checklist.md, just invoked programmatically; it *is*
    # exempt from that restriction.
    DISPATCH_AT="$(date -u +%Y-%m-%dT%H:%M:%S)"
    gh workflow run goreleaser --ref main -f release_mode=release -f "git_ref=${RELEASE_TAG}"
    for _ in $(seq 1 12); do
      sleep 5
      RUN_ID="$(gh run list --workflow goreleaser --event workflow_dispatch --json databaseId,createdAt --limit 5 | python3 -c 'import json, sys
dispatch_at = sys.argv[1]
runs = json.load(sys.stdin)
for run in sorted(runs, key=lambda r: r["createdAt"], reverse=True):
    if run["createdAt"] >= dispatch_at:
        print(run["databaseId"])
        break
' "$DISPATCH_AT")"
      if [[ -n "$RUN_ID" ]]; then
        break
      fi
    done
  else
    for _ in $(seq 1 12); do
      RUN_ID="$(gh run list --workflow goreleaser --event push --json databaseId,headBranch --limit 20 | python3 -c 'import json, sys
release_tag = sys.argv[1]
runs = json.load(sys.stdin)
for run in runs:
    if run.get("headBranch") == release_tag:
        print(run["databaseId"])
        break
' "$RELEASE_TAG")"
      if [[ -n "$RUN_ID" ]]; then
        break
      fi
      sleep 10
    done
  fi
  if [[ -n "$RUN_ID" ]]; then
    gh run watch "$RUN_ID" --exit-status
    gh release view "$RELEASE_TAG" --json assets
  else
    echo "WARN: could not find matching goreleaser run for ${RELEASE_TAG}"
    echo "Check manually: gh run list --workflow goreleaser --limit 10"
  fi
else
  echo "WARN: gh not available; skipping workflow watch"
fi

echo
echo "=========================================="
echo "Release completed successfully"
echo "tag: $RELEASE_TAG"
echo "distribution: GitHub Releases"
echo "installer: scripts/install.sh"
echo "=========================================="
