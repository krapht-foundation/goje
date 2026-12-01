"""Select the files and Go packages that a change affects, for the scoped make targets.

Usage: changed.py files | code | go-files | packages [PATTERN ...]

The change is everything between BASE (default: the merge base with origin/main) and the
working tree, including staged, unstaged, untracked, deleted, and renamed files. A change to
the module, the build, the lint policy, the scripts, or CI selects the full run. Markdown
files and the documentation directories never select Go work. Run the self-check with
`python3 -m doctest scripts/changed.py`.
"""

from __future__ import annotations

import json
import os
from pathlib import Path
import re
import subprocess
import sys

ROOT = Path(__file__).resolve().parent.parent
FULL_FILES = {"go.mod", "go.sum", "go.work", "go.work.sum", "Makefile", "tools.mk", ".golangci.yml"}
FULL_DIRS = ("scripts/", ".github/")
DOC_DIRS = (".ai/", "decisions/", "docs/", "rfcs/", "runbook/", "specs/")
# Tests read files of other packages through literal relative paths such as "../playground".
# A bare ".." is left out because tests use it as data far more often than as a path.
RELATIVE = re.compile(r'"(\.\./[^"\n]*)"')


def run(*args: str) -> str:
    """Run a command in the repository root and return its standard output."""
    return subprocess.run(args, cwd=ROOT, check=True, capture_output=True, text=True).stdout


def is_doc(path: str) -> bool:
    """Report whether a path is documentation that no Go code reads.

    >>> [is_doc(p) for p in ("README.md", "docs/a.png", "engine/doc.go", "engine/README.md")]
    [True, True, False, True]
    """
    return path.endswith(".md") or path.startswith(DOC_DIRS)


def forces_full(path: str) -> bool:
    """Report whether a changed path invalidates every check.

    >>> [forces_full(p) for p in ("go.sum", "scripts/x.mjs", ".github/a.yml", "engine/go.sum")]
    [True, True, True, False]
    """
    return path in FULL_FILES or path.startswith(FULL_DIRS)


def covers(directory: str, path: str) -> bool:
    """Report whether a repository-relative directory contains a path.

    >>> [covers(".", "a/b"), covers("a", "a/b"), covers("a", "ab/c"), covers("a/b", "a/b")]
    [True, True, False, True]
    """
    return directory in (".", path) or path.startswith(directory + "/")


def changed_files() -> list[str]:
    """Return every path that differs from the base, including untracked files."""
    base = os.environ.get("BASE") or run("git", "merge-base", "origin/main", "HEAD").strip()
    # --no-renames lists both sides of a rename, so the old package is selected too.
    diff = run("git", "diff", "--name-only", "--no-renames", "-z", base, "--")
    untracked = run("git", "ls-files", "--others", "--exclude-standard", "-z")
    return sorted({p for p in (diff + untracked).split("\0") if p})


def formattable(path: str) -> bool:
    """Report whether `golangci-lint fmt ./...` would visit a changed Go file.

    >>> [formattable(p) for p in ("a/b.go", "a/testdata/b.go", "_x/b.go", "a/b.txt")]
    [True, False, False, False]
    """
    parts = path.split("/")
    return path.endswith(".go") and not any(
        p == "testdata" or p.startswith(("_", ".")) for p in parts[:-1]
    )


def packages(paths: list[str], patterns: list[str]) -> list[str]:
    """Return the packages matching patterns that the changed paths affect.

    A package is affected if a changed file is in its directory tree, which covers embedded
    files and test data, if it depends on such a package, including through its tests, or if
    its Go files name a relative path that contains a changed file.
    """
    # Relate package directories to go list's module directory, which may be a symlink target.
    module, top = run("go", "list", "-m", "-f", "{{.Path}}\n{{.Dir}}").splitlines()
    listing = run("go", "list", "-e", "-test", "-json=ImportPath,Dir,Deps", *patterns)
    # go list -json prints one unindented object after another.
    entries = json.loads("[" + listing.replace("}\n{", "},{") + "]")
    # Test variants are listed as "path [path.test]"; their Deps include test imports.
    dirs = {e["ImportPath"].split(" ")[0]: os.path.relpath(e["Dir"], top) for e in entries}
    seeds = {p for p, d in dirs.items() if any(covers(d, os.path.dirname(f) or ".") for f in paths)}
    # A deleted package no longer lists, but its importers still name it.
    seeds |= {f"{module}/{os.path.dirname(f)}".rstrip("/") for f in paths if f.endswith(".go")}
    affected = {
        dirs[e["ImportPath"].split(" ")[0]]
        for e in entries
        if seeds.intersection(d.split(" ")[0] for d in [e["ImportPath"], *e.get("Deps", [])])
    }
    for directory in set(dirs.values()) - affected:
        for source in (ROOT / directory).glob("*.go"):
            for literal in RELATIVE.findall(source.read_text(encoding="utf-8")):
                target = os.path.normpath(os.path.join(directory, literal))
                if not target.startswith("..") and any(covers(target, f) for f in paths):
                    affected.add(directory)
    return sorted("./" + d if d != "." else d for d in affected)


def main(mode: str, patterns: list[str]) -> None:
    """Print the selection for one mode, one entry per line, or nothing if unaffected."""
    paths = changed_files()
    code = [p for p in paths if not is_doc(p)]
    full = any(forces_full(p) for p in code)
    if mode == "files":
        selection = paths
    elif mode == "code":
        selection = code
    elif mode == "go-files":
        selection = ["./..."] if full else [p for p in code if formattable(p) and (ROOT / p).exists()]
    elif mode == "packages":
        patterns = patterns or ["./..."]
        selection = patterns if full else packages(code, patterns) if code else []
    else:
        sys.exit(__doc__.splitlines()[2])
    print("\n".join(selection))


if __name__ == "__main__":
    main(sys.argv[1] if len(sys.argv) > 1 else "", sys.argv[2:])
