"""Exercise release archive metadata without building the IDE."""

from pathlib import Path
import subprocess
import sys
import tarfile
import tempfile
import unittest

from package_archive import check_archive, package_archive


class PackagedArchive(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.archive = self.root / "release.tar.gz"

    @unittest.skipUnless(sys.platform == "darwin", "requires macOS tar and xattr")
    def test_packaging_strips_host_metadata_and_preserves_executable(self):
        app = self.root / "turbo-go"
        app.mkdir()
        binary = app / "tgo"
        binary.write_bytes(b"test executable")
        binary.chmod(0o755)
        for path in (app, binary):
            subprocess.run(["/usr/bin/xattr", "-w", "org.example.test", "private", path], check=True)

        package_archive(app, self.archive)
        with tarfile.open(self.archive) as bundle:
            self.assertEqual(set(bundle.getnames()), {"turbo-go", "turbo-go/tgo"})
            for entry in bundle:
                self.assertEqual((entry.uid, entry.gid, entry.uname, entry.gname), (0, 0, "", ""))
                self.assertFalse(any("xattr" in key for key in entry.pax_headers))
            self.assertEqual(bundle.getmember("turbo-go/tgo").mode, 0o755)
            self.assertEqual(bundle.extractfile("turbo-go/tgo").read(), binary.read_bytes())

    def test_allows_long_paths_and_fractional_times(self):
        with tarfile.open(self.archive, "w:gz", format=tarfile.PAX_FORMAT) as bundle:
            entry = tarfile.TarInfo("turbo-go/" + "long-name/" * 15 + "source.go")
            entry.mtime = 1.5
            bundle.addfile(entry)
        check_archive(self.archive)

    def test_rejects_metadata_after_a_clean_directory(self):
        cases = [
            ("ownership", {"uid": 501}),
            ("ownership", {"gid": 20}),
            ("ownership", {"uname": "builder"}),
            ("ownership", {"gname": "staff"}),
            ("PAX", {"pax_headers": {"LIBARCHIVE.xattr.org.example.test": "value"}}),
            ("PAX", {"pax_headers": {"SCHILY.xattr.org.example.test": "value"}}),
            ("metadata file", {"name": "turbo-go/bin/._tgo"}),
            ("metadata file", {"name": "__MACOSX/turbo-go/tgo"}),
        ]
        for error, fields in cases:
            with self.subTest(fields=fields):
                with tarfile.open(self.archive, "w:gz") as bundle:
                    directory = tarfile.TarInfo("turbo-go")
                    directory.type = tarfile.DIRTYPE
                    bundle.addfile(directory)
                    entry = tarfile.TarInfo("turbo-go/tgo")
                    for key, value in fields.items():
                        setattr(entry, key, value)
                    bundle.addfile(entry)
                with self.assertRaisesRegex(RuntimeError, error):
                    check_archive(self.archive)
