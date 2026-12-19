"""Check the pinned gallery, offline starter and vendored notices."""

from pathlib import Path
import tempfile
import unittest
import zipfile

from graphics import GRAPHICS, ROOT, STARTER, build, copy_examples, go, module_notices


class GraphicsBundle(unittest.TestCase):
    def test_gallery_matches_the_pinned_module(self):
        with tempfile.TemporaryDirectory() as tmp:
            output = Path(tmp)
            build(output)
            source = Path(go(
                ROOT / STARTER, "list", "-mod=readonly", "-m", "-f", "{{.Dir}}", GRAPHICS
            ).strip())
            expected = {
                path.relative_to(source).as_posix(): path.read_bytes()
                for path in (source / "examples").glob("*/main.go")
            }
            self.assertTrue(expected)
            with zipfile.ZipFile(output / "graphics.zip") as bundle:
                self.assertEqual({
                    name: bundle.read(name) for name in bundle.namelist() if name.startswith("examples/")
                }, expected)

    def test_missing_gallery_fails(self):
        with tempfile.TemporaryDirectory() as tmp:
            with self.assertRaisesRegex(RuntimeError, "Missing examples"):
                copy_examples(Path(tmp), Path(tmp) / "project")


class GraphicsNotices(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name)
        self.module = "example.org/drawing@v1.2.3"
        self.source = root / "module cache"
        self.vendor = root / "vendor/example.org/drawing"
        self.licenses = root / "licenses"
        for folder in (self.source, self.vendor):
            folder.mkdir(parents=True)
            (folder / "LICENSE").write_bytes(b"license")
            (folder / "drawing.go").write_bytes(b"package drawing")

    def test_only_upstream_notices_are_required_and_copied(self):
        module_notices(self.module, self.source, self.vendor, None)
        for folder in (self.source, self.vendor):
            (folder / "NOTICE.md").write_bytes(b"credit")
            (folder / "PATENTS").write_bytes(b"grant")
        module_notices(self.module, self.source, self.vendor, self.licenses)
        target = self.licenses / self.module
        self.assertEqual({p.name: p.read_bytes() for p in target.iterdir()}, {
            "LICENSE": b"license", "NOTICE.md": b"credit", "PATENTS": b"grant",
        })

    def test_empty_notice_fails_even_when_it_matches(self):
        for folder in (self.source, self.vendor):
            (folder / "NOTICE").touch()
        with self.assertRaisesRegex(RuntimeError, "NOTICE"):
            module_notices(self.module, self.source, self.vendor, self.licenses)

    def test_missing_or_changed_notices_fail(self):
        for name in ("LICENSE", "NOTICE.md", "PATENTS"):
            with self.subTest(name=name):
                (self.source / name).write_bytes(b"original")
                vendored = self.vendor / name
                vendored.unlink(missing_ok=True)
                with self.assertRaisesRegex(RuntimeError, name):
                    module_notices(self.module, self.source, self.vendor, None)
                vendored.write_bytes(b"changed")
                with self.assertRaisesRegex(RuntimeError, name):
                    module_notices(self.module, self.source, self.vendor, self.licenses)
                vendored.write_bytes(b"original")
