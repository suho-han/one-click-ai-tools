#!/usr/bin/env python3
"""Turn the "Unreleased" section of CHANGELOG.md into a release section.

Usage: python3 scripts/cut_changelog.py VERSION DATE [PREVIOUS_TAG] [FILE]

An empty "Unreleased" heading stays on top for the next changes. Exits 1
without writing when there is nothing to cut, or when VERSION is already there.
"""
import re
import sys
from pathlib import Path

REPOSITORY = "https://github.com/suho-han/one-click-ai-tools"
HEADING = "## Unreleased"


def cut(text: str, version: str, date: str, previous: str = "") -> str:
    if re.search(rf"^#+ \[?{re.escape(version)}[\] ]", text, re.M):
        raise SystemExit(f"CHANGELOG already has a section for {version}")
    head, found, rest = text.partition(f"\n{HEADING}\n")
    if not found:
        raise SystemExit(f'CHANGELOG has no "{HEADING}" section')
    # Release sections are "### [x.y.z](...)", or "## " for a minor release.
    following = re.search(r"^##+ \[?\d", rest, re.M)
    body = rest[: following.start()] if following else rest
    older = rest[following.start():] if following else ""
    if not body.strip():
        raise SystemExit("CHANGELOG has nothing under Unreleased")
    title = f"[{version}]({REPOSITORY}/compare/{previous}...v{version})" if previous else version
    return f"{head}\n{HEADING}\n\n### {title} ({date})\n\n{body.strip()}\n\n{older}".rstrip("\n") + "\n"


def main() -> None:
    args = sys.argv[1:]
    if len(args) < 2:
        raise SystemExit(__doc__)
    version, date = args[0], args[1]
    previous = args[2] if len(args) > 2 else ""
    path = Path(args[3] if len(args) > 3 else "CHANGELOG.md")
    path.write_text(cut(path.read_text(encoding="utf-8"), version, date, previous), encoding="utf-8")


if __name__ == "__main__":
    main()
