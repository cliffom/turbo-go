"""Build the self-contained New Graphics Project template beside tgo."""

import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import zipfile


SOURCE = Path(__file__).resolve().parents[1] / "graphics"
MODULE = "example.com/drawing"


def go(*args):
    return subprocess.check_output(
        ["go", *args], cwd=SOURCE, env=dict(os.environ, GOWORK="off"), text=True
    )


def build(output):
    output.mkdir(parents=True, exist_ok=True)
    go("mod", "tidy", "-diff")
    go("mod", "verify")
    package = json.loads(go("list", "-json", "."))
    with tempfile.TemporaryDirectory(dir=output) as tmp:
        root = Path(tmp) / "project"
        root.mkdir()
        go("mod", "vendor", "-o", root / "vendor")
        manifest = (SOURCE / "go.mod").read_text()
        (root / "go.mod").write_text(manifest.replace(
            "module " + package["ImportPath"], "module " + MODULE, 1
        ))
        (root / "go.sum").write_bytes((SOURCE / "go.sum").read_bytes())
        (root / "main.go").write_text((SOURCE / "starter.txt").read_text().replace("@module@", MODULE))
        # Only the entry point varies. All examples share the same library and vendor tree.
        for source in (SOURCE / "examples").glob("*/main.go"):
            target = root / source.relative_to(SOURCE)
            target.parent.mkdir(parents=True)
            target.write_text(source.read_text().replace(
                '"' + package["ImportPath"] + '"', '"' + MODULE + '/graphics"'
            ))
        library = root / "graphics"
        library.mkdir()
        for name in package["GoFiles"]:
            (library / name).write_bytes((SOURCE / name).read_bytes())
        for dep in json.loads(go("mod", "edit", "-json"))["Require"]:
            folder = root / "vendor" / dep["Path"]
            if not any(folder.glob("LICENSE*")):
                raise RuntimeError(f"Missing license for {dep['Path']}")
        # Use fixed timestamps, permissions and order. Do not archive host paths.
        archive = Path(tmp) / "graphics.zip"
        with zipfile.ZipFile(archive, "w") as bundle:
            for path in sorted(root.rglob("*")):
                if path.is_file():
                    entry = zipfile.ZipInfo(path.relative_to(root).as_posix())
                    entry.external_attr = 0o100644 << 16
                    bundle.writestr(entry, path.read_bytes(), compress_type=zipfile.ZIP_DEFLATED)
        checksum = archive.with_suffix(".zip.sha256")
        checksum.write_text(hashlib.sha256(archive.read_bytes()).hexdigest() + "\n")
        archive.replace(output / archive.name)
        checksum.replace(output / checksum.name)


if __name__ == "__main__":
    build(Path(sys.argv[1]).resolve())
