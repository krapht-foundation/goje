"""Tests for check-tutorial.py. Run with `python3 -m unittest discover -s scripts`."""

from __future__ import annotations

import importlib.util
from pathlib import Path
import tempfile
import unittest

spec = importlib.util.spec_from_file_location("check_tutorial", Path(__file__).with_name("check-tutorial.py"))
check_tutorial = importlib.util.module_from_spec(spec)
spec.loader.exec_module(check_tutorial)

NAMES = ["01-a.md", "02-b.md", "03-c.md", "04-d.md", "05-e.md", "06-f.md"]
SOURCE = "package main\n\nfunc main() {\n\tx := 1\n\ty := 2\n\t_ = x + y\n}\n"


def fence(*lines: str) -> str:
    return "```go\n" + "\n".join(lines) + "\n```\n"


class CheckTutorial(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.write("examples/tutorial/step1/main.go", SOURCE)
        self.write("examples/tutorial/step2/main.go", SOURCE)
        self.lessons = {name: f"# {name}\n" for name in NAMES}
        self.lessons["01-a.md"] += "Directory `examples/tutorial/step1`.\n"
        self.lessons["02-b.md"] += "Directory `examples/tutorial/step2`.\n"
        self.index = "".join(f"- [{n}]({n})\n" for n in NAMES)

    def write(self, name: str, text: str) -> None:
        path = self.root / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text, encoding="utf-8")

    def failures(self) -> list[str]:
        for name, text in self.lessons.items():
            self.write(f"docs/tutorial/{name}", text)
        self.write("docs/tutorial/README.md", self.index)
        return check_tutorial.check(self.root)

    def test_pass(self) -> None:
        self.lessons["01-a.md"] += fence("// from examples/tutorial/step1/main.go", "  x := 1", "", "y := 2")
        self.lessons["01-a.md"] += fence("fmt.Println(1)")
        self.assertEqual(self.failures(), [])

    def test_no_lessons_directory(self) -> None:
        self.assertEqual(check_tutorial.check(self.root), [])

    def test_edited_snippet(self) -> None:
        self.lessons["01-a.md"] += fence("// from examples/tutorial/step1/main.go", "x := 1", "y := 3")
        (found,) = self.failures()
        self.assertIn("01-a.md:3", found)
        self.assertIn("'y := 3'", found)

    def test_missing_file(self) -> None:
        self.lessons["01-a.md"] += fence("// from examples/tutorial/step1/gone.go", "x := 1")
        (found,) = self.failures()
        self.assertIn("gone.go does not exist", found)

    def test_long_unmarked_block(self) -> None:
        self.lessons["01-a.md"] += fence(*["x"] * 9)
        (found,) = self.failures()
        self.assertIn("unmarked block has 9 lines", found)
        self.lessons["01-a.md"] = self.lessons["01-a.md"].replace("x\n" * 9, "x\n" * 8)
        self.assertEqual(self.failures(), [])

    def test_lines_form(self) -> None:
        self.lessons["01-a.md"] += fence("// from examples/tutorial/step1/main.go lines 4-5", "x := 1", "y := 2")
        self.assertEqual(self.failures(), [])
        self.lessons["01-a.md"] = self.lessons["01-a.md"].replace("lines 4-5", "lines 4-6")
        (found,) = self.failures()
        self.assertIn("lines 4-6 differ", found)
        self.lessons["01-a.md"] = self.lessons["01-a.md"].replace("lines 4-6", "lines 4-99")
        (found,) = self.failures()
        self.assertIn("outside", found)

    def test_unmentioned_step(self) -> None:
        self.write("examples/tutorial/step3/main.go", SOURCE)
        (found,) = self.failures()
        self.assertIn("step3 is mentioned by 0 lessons", found)

    def test_step_mentioned_twice(self) -> None:
        self.lessons["03-c.md"] += "See examples/tutorial/step1 again.\n"
        (found,) = self.failures()
        self.assertIn("step1 is mentioned by 2 lessons", found)

    def test_index_order(self) -> None:
        self.index = "".join(f"- [{n}]({n})\n" for n in reversed(NAMES))
        (found,) = self.failures()
        self.assertIn("README.md lists", found)

    def test_broken_link(self) -> None:
        self.lessons["01-a.md"] += "[x](gone.md)\n"
        (found,) = self.failures()
        self.assertIn("broken link", found)


if __name__ == "__main__":
    unittest.main()
