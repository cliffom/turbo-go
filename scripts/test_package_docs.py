"""Exercise the same documentation staging step as release builds."""

from pathlib import Path
import tempfile
import unittest

from package_docs import ROOT, check_links, package_docs


class PackagedDocs(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.app = Path(tmp.name) / "turbo-go"

    def test_generator_source_is_available_offline(self):
        package_docs(self.app)
        generator = Path("scripts/graphics.py")
        self.assertEqual((self.app / generator).read_bytes(), (ROOT / generator).read_bytes())
        self.assertFalse((self.app / generator).stat().st_mode & 0o111)
        (self.app / generator).unlink()
        with self.assertRaisesRegex(RuntimeError, r"docs/CONTRIBUTING\.md:\d+: .*\.\./scripts/graphics\.py"):
            check_links(self.app)

    def test_paths_are_relative_to_the_linking_document(self):
        self.app.mkdir()
        readme = self.app / "README.md"
        readme.write_text('[section](#intro) [online](https://example.org/demo) [guide](docs/guide.md#start)')
        docs = self.app / "docs"
        docs.mkdir()
        guide = docs / "guide.md"
        guide.write_text('[back](../README.md)\n```\n[example](missing)\n```\n![demo](demo%20image.png)')
        with self.assertRaisesRegex(RuntimeError, r"guide\.md:5: .*demo%20image\.png"):
            check_links(self.app)
        (docs / "demo image.png").touch()
        check_links(self.app)
        readme.write_text('<img src="missing.png">')
        with self.assertRaisesRegex(RuntimeError, r"README\.md:1: .*missing\.png"):
            check_links(self.app)

    def test_file_outside_the_package_cannot_satisfy_a_link(self):
        self.app.mkdir()
        (self.app.parent / "outside").touch()
        (self.app / "README.md").write_text("[outside](../outside)")
        with self.assertRaisesRegex(RuntimeError, "outside"):
            check_links(self.app)
