"""Build the self-contained New Graphics Project template beside tgo."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import zipfile


SOURCE = Path(__file__).resolve().parents[1] / "graphics"
STARTER = SOURCE / "starter"
NOTICE_PREFIXES = ("LICENSE", "COPYING", "NOTICE", "PATENTS")


def go(folder, *args):
    return subprocess.check_output(
        ["go", *args], cwd=folder, env=dict(os.environ, GOWORK="off"), text=True
    )


def module_notices(module, source, vendor, licenses):
    # Check against the original module so a file skipped by vendoring is visible.
    notices = [
        path for path in source.iterdir()
        if path.name.startswith(NOTICE_PREFIXES) and path.is_file()
    ]
    if not any(p.name.startswith("LICENSE") for p in notices):
        raise RuntimeError(f"Missing LICENSE for {module}")
    for original in notices:
        vendored = vendor / original.name
        data = vendored.read_bytes() if vendored.is_file() else None
        if not data or data != original.read_bytes():
            raise RuntimeError(f"Missing or changed {original.name} for {module} in vendor")
        if licenses is not None:
            target = licenses / module
            target.mkdir(parents=True, exist_ok=True)
            (target / original.name).write_bytes(data)


def build(output, licenses=None):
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
        paths = [dep["Path"] for dep in manifest["Require"]]
        modules = go(
            STARTER, "list", "-mod=readonly", "-m", "-f", "{{.Path}}@{{.Version}} {{.Dir}}", *paths
        )
        sources = dict(line.split(" ", 1) for line in modules.splitlines())
        for dep in manifest["Require"]:
            key = f"{dep['Path']}@{dep['Version']}"
            if not sources.get(key):
                raise RuntimeError(f"Missing module source for {key}")
            module_notices(key, Path(sources[key]), root / "vendor" / dep["Path"], licenses)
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
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path)
    parser.add_argument("--licenses", type=Path, help="Also copy notices into the distribution")
    args = parser.parse_args()
    build(args.output.resolve(), args.licenses)
