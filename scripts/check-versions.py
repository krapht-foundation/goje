#!/usr/bin/env python3
"""Check that the pages that tell a reader which Goje version to install agree.

The install lines of README.md, docs/first-game.md, docs/building.md, docs/stability.md, and
docs/tutorial/*.md, the preview notice of README.md, and the supported minor release of
SECURITY.md must all name the same version. When the checked commit has a tag, the version must
also be at least the highest tag, so a release cannot be tagged with documents that name the
previous one. The release runbook bumps the pages in the release commit, before the tag.

Usage: scripts/check-versions.py [ROOT]
"""

from __future__ import annotations

from pathlib import Path
import re
import subprocess
import sys

FILES = ["README.md", "docs/first-game.md", "docs/building.md", "docs/stability.md"]
TUTORIAL = "docs/tutorial/*.md"
# An install or checkout pointer, and the README's preview notice.
POINTERS = [
    re.compile(r"@(v\d+\.\d+\.\d+)\b"),
    re.compile(r"--branch (v\d+\.\d+\.\d+)\b"),
    re.compile(r"`(v\d+\.\d+\.\d+)` is a preview"),
]
SUPPORTED = re.compile(r"supported version, which is `(v\d+\.\d+)`")


def key(version: str) -> tuple[int, ...]:
    return tuple(int(part) for part in version.removeprefix("v").split("."))


def pointers(root: Path) -> dict[str, list[str]]:
    """Returns the versions that each page names, by path relative to root."""
    found: dict[str, list[str]] = {}
    paths = [root / name for name in FILES] + sorted(root.glob(TUTORIAL))
    for path in paths:
        text = path.read_text(encoding="utf-8")
        versions = [m for pattern in POINTERS for m in pattern.findall(text)]
        found[str(path.relative_to(root))] = versions
    return found


def check(root: Path, tags_at_head: list[str], all_tags: list[str]) -> list[str]:
    """Returns the problems, empty when the pages agree."""
    problems: list[str] = []
    found = pointers(root)
    names = {v for versions in found.values() for v in versions}
    readme = found["README.md"]
    if not readme:
        problems.append("README.md names no version in its install line")
    if len(names) > 1:
        named = ", ".join(f"{path} {sorted(set(v))}" for path, v in found.items() if v)
        return problems + [f"the pages name different versions: {named}"]
    for path in ("docs/first-game.md", "docs/stability.md"):
        if not found[path]:
            problems.append(f"{path} names no version")
    security = SUPPORTED.search((root / "SECURITY.md").read_text(encoding="utf-8"))
    if not security:
        problems.append("SECURITY.md does not name the supported minor release")
    elif names:
        minor = {".".join(v.split(".")[:2]) for v in names}
        if minor != {security.group(1)}:
            problems.append(f"SECURITY.md supports {security.group(1)}, but the pages name {sorted(names)}")
    if tags_at_head and names:
        highest = max(all_tags, key=key)
        if key(min(names, key=key)) < key(highest):
            problems.append(
                f"the commit is tagged {tags_at_head}, but the pages name {sorted(names)}, "
                f"older than the highest tag {highest}; bump them in the release commit before tagging"
            )
    return problems


def git_tags(root: Path, *args: str) -> list[str]:
    result = subprocess.run(
        ["git", "tag", "--list", "v[0-9]*", *args], cwd=root, capture_output=True, text=True, check=False
    )
    return result.stdout.split() if result.returncode == 0 else []


def main() -> int:
    root = Path(sys.argv[1] if len(sys.argv) > 1 else ".").resolve()
    problems = check(root, git_tags(root, "--points-at", "HEAD"), git_tags(root))
    for problem in problems:
        print(f"check-versions: {problem}", file=sys.stderr)
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main())
