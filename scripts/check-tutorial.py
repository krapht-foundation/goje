"""Check that the tutorial lessons show code that exists in examples/tutorial.

A fenced go block whose first line is `// from examples/tutorial/stepN/FILE.go` must appear in
that file, and one with `lines A-B` must equal those lines. Other blocks are illustrative and
may have at most eight lines. See specs/docs-m56.md.
"""

from __future__ import annotations

from pathlib import Path
import re
import sys
from urllib.parse import unquote, urlsplit

ROOT = Path(__file__).resolve().parent.parent
LESSON_COUNT = 6
MAX_UNMARKED_LINES = 8
FROM = re.compile(r"^//\s*from\s+(examples/tutorial/step\d+/\S+?)(?:\s+lines\s+(\d+)-(\d+))?\s*$")
LINK = re.compile(r"!?\[[^\]\n]+\]\(([^\s)]+)\)")


def trimmed(lines: list[str]) -> list[str]:
    """Return the lines with surrounding whitespace removed and blank lines dropped."""
    return [line.strip() for line in lines if line.strip()]


def go_blocks(text: str) -> list[tuple[int, list[str]]]:
    """Return the line number of each fenced go block's opening fence and its lines."""
    blocks, lines, start, in_fence, is_go = [], [], 0, False, False
    for number, line in enumerate(text.splitlines(), 1):
        stripped = line.strip()
        if not in_fence:
            if stripped.startswith("```"):
                in_fence, is_go, start, lines = True, stripped[3:].split(" ")[0] == "go", number, []
        elif stripped == "```":
            in_fence = False
            if is_go:
                blocks.append((start, lines))
        else:
            lines.append(line)
    return blocks


def contains_run(haystack: list[str], needle: list[str]) -> bool:
    """Report whether needle appears in haystack as consecutive items."""
    return any(haystack[i:i + len(needle)] == needle for i in range(len(haystack) - len(needle) + 1))


def check_block(root: Path, where: str, lines: list[str]) -> str | None:
    """Return a failure message for one go block, or None when it passes."""
    match = FROM.match(lines[0].strip()) if lines else None
    if not match:
        if len(lines) > MAX_UNMARKED_LINES:
            return f"{where}: unmarked block has {len(lines)} lines, at most {MAX_UNMARKED_LINES} allowed"
        return None
    name, first, last = match.group(1), match.group(2), match.group(3)
    source = root / name
    if not source.is_file():
        return f"{where}: {name} does not exist"
    file_lines = source.read_text(encoding="utf-8").splitlines()
    shown = trimmed(lines[1:])
    if first:
        a, b = int(first), int(last)
        if not 1 <= a <= b <= len(file_lines):
            return f"{where}: lines {a}-{b} are outside {name}, which has {len(file_lines)} lines"
        want = trimmed(file_lines[a - 1:b])
        if shown != want:
            for line, expected in zip(shown + [None], want + [None]):
                if line != expected:
                    return f"{where}: {name} lines {a}-{b} differ; first mismatch: {line!r}"
    wanted = trimmed(file_lines)
    if contains_run(wanted, shown):
        return None
    # Report the first line that no longer continues a matching run.
    for end in range(len(shown), 0, -1):
        if contains_run(wanted, shown[:end - 1]) and not contains_run(wanted, shown[:end]):
            return f"{where}: {name} does not contain this run; first line that did not match: {shown[end - 1]!r}"
    return f"{where}: {name} does not contain this run; first line that did not match: {shown[0]!r}"


def check(root: Path) -> list[str]:
    """Return every failure for the tutorial of the repository at root."""
    tutorial = root / "docs" / "tutorial"
    if not tutorial.is_dir():
        return []
    failures = []
    lessons = sorted(p for p in tutorial.glob("[0-9][0-9]-*.md"))
    expected = [f"{n:02d}" for n in range(1, LESSON_COUNT + 1)]
    if [p.name[:2] for p in lessons] != expected:
        failures.append(f"docs/tutorial: want lessons {expected[0]} to {expected[-1]}, have {[p.name for p in lessons]}")
    index = tutorial / "README.md"
    if not index.is_file():
        failures.append("docs/tutorial/README.md does not exist")
    else:
        listed = [Path(unquote(urlsplit(t).path)).name for t in LINK.findall(index.read_text(encoding="utf-8"))]
        listed = [name for name in listed if re.match(r"\d\d-.*\.md$", name)]
        if listed != [p.name for p in lessons]:
            failures.append(f"docs/tutorial/README.md lists {listed}, want {[p.name for p in lessons]} in order")
    steps = sorted(p.name for p in (root / "examples" / "tutorial").glob("step[0-9]*") if p.is_dir())
    mentions = {step: [] for step in steps}
    for lesson in lessons:
        rel = lesson.relative_to(root)
        text = lesson.read_text(encoding="utf-8")
        for step in steps:
            if re.search(rf"examples/tutorial/{step}(?!\d)", text):
                mentions[step].append(lesson.name)
        for number, line in enumerate(text.splitlines(), 1):
            for target in LINK.findall(line):
                url = urlsplit(target)
                if not (url.scheme or url.netloc) and url.path and not (lesson.parent / unquote(url.path)).exists():
                    failures.append(f"{rel}:{number}: broken link: {target}")
        for number, lines in go_blocks(text):
            message = check_block(root, f"{rel}:{number}", lines)
            if message:
                failures.append(message)
    for step, names in mentions.items():
        if len(names) != 1:
            failures.append(f"examples/tutorial/{step} is mentioned by {len(names)} lessons {names}, want exactly one")
    return failures


def main() -> bool:
    """Print each failure and return whether any were found."""
    failures = check(ROOT)
    for failure in failures:
        print(failure, file=sys.stderr)
    if not failures:
        print("Checked the tutorial snippets")
    return bool(failures)


if __name__ == "__main__":
    sys.exit(main())
