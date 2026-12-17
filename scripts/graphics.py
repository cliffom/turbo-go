"""Build the self-contained New Graphics Project template beside tgo."""

import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import zipfile


SOURCE = Path(__file__).resolve().parents[1] / "graphics"
STARTER = SOURCE / "starter"


def go(folder, *args):
    return subprocess.check_output(
        ["go", *args], cwd=folder, env=dict(os.environ, GOWORK="off"), text=True
    )


def build(output):
    output.mkdir(parents=True, exist_ok=True)
    manifest = json.loads(go(STARTER, "mod", "edit", "-json"))
    if manifest.get("Replace"):
        raise RuntimeError("The portable starter must not use module replacements")
    for folder in (SOURCE, STARTER):
        go(folder, "mod", "tidy", "-diff")
        go(folder, "mod", "verify")
    module = go(SOURCE, "list", "-m").strip()
    with tempfile.TemporaryDirectory(dir=output) as tmp:
        root = Path(tmp) / "project"
        root.mkdir()
        for name in ("main.go", "go.mod", "go.sum"):
            shutil.copyfile(STARTER / name, root / name)
        go(STARTER, "mod", "vendor", "-o", root / "vendor")
        # Only the entry point varies. All examples share the same library and vendor tree.
        for source in (SOURCE / "examples").glob("*/main.go"):
            target = root / source.relative_to(SOURCE)
            target.parent.mkdir(parents=True)
            shutil.copyfile(source, target)
        notice = (SOURCE.parent / "LICENSE").read_bytes()
        for folder in (SOURCE, root / "vendor" / module):
            if (folder / "LICENSE").read_bytes() != notice:
                raise RuntimeError("Turbo Go and Turbo Graphics MIT notices differ")
        for dep in manifest["Require"]:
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
