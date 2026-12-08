"""Tests for check-versions.py. Run with `python3 -m unittest discover -s scripts`."""

from __future__ import annotations

import importlib.util
from pathlib import Path
import tempfile
import unittest

spec = importlib.util.spec_from_file_location("check_versions", Path(__file__).with_name("check-versions.py"))
check_versions = importlib.util.module_from_spec(spec)
spec.loader.exec_module(check_versions)

INSTALL = "go install github.com/krapht-foundation/goje/cmd/goje@{v}\n"


class CheckVersions(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.write("README.md", INSTALL.format(v="v0.3.0") + "`v0.3.0` is a preview.\n")
        self.write("docs/first-game.md", INSTALL.format(v="v0.3.0"))
        self.write("docs/building.md", "Install `goje@v0.3.0`.\n")
        self.write("docs/stability.md", "go get github.com/krapht-foundation/goje@v0.3.0\n")
        self.write("docs/tutorial/README.md", "git clone --branch v0.3.0 https://x\n" + INSTALL.format(v="v0.3.0"))
        self.write("SECURITY.md", "The supported version, which is `v0.3`, gets fixes.\n")

    def write(self, name: str, text: str) -> None:
        path = self.root / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text, encoding="utf-8")

    def problems(self, at_head: list[str] | None = None, tags: list[str] | None = None) -> list[str]:
        return check_versions.check(self.root, at_head or [], tags or [])

    def test_agreeing_pages_pass(self) -> None:
        self.assertEqual(self.problems(["v0.3.0"], ["v0.2.0", "v0.3.0"]), [])

    def test_a_page_with_another_version_fails(self) -> None:
        self.write("docs/tutorial/README.md", INSTALL.format(v="v0.2.0"))
        found = self.problems()
        self.assertEqual(len(found), 1, found)
        self.assertIn("docs/tutorial/README.md ['v0.2.0']", found[0])

    def test_the_security_minor_must_match(self) -> None:
        self.write("SECURITY.md", "The supported version, which is `v0.2`, gets fixes.\n")
        self.assertIn("SECURITY.md supports v0.2", self.problems()[0])

    def test_a_missing_install_line_fails(self) -> None:
        self.write("docs/first-game.md", "No version here.\n")
        self.assertIn("docs/first-game.md names no version", self.problems())

    def test_a_tagged_commit_with_older_pages_fails(self) -> None:
        self.assertTrue(self.problems(["v0.3.1"], ["v0.3.0", "v0.3.1"])[0].startswith("the commit is tagged ['v0.3.1']"))

    def test_pages_ahead_of_the_tags_pass_before_the_tag_exists(self) -> None:
        self.assertEqual(self.problems([], ["v0.2.0"]), [])
        self.assertEqual(self.problems(["v0.2.0"], ["v0.2.0"]), [])

    def test_the_repository_passes(self) -> None:
        root = Path(__file__).resolve().parent.parent
        self.assertEqual(check_versions.check(root, [], []), [])


if __name__ == "__main__":
    unittest.main()
