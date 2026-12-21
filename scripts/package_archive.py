"""Build and check the metadata of the macOS release archive."""

import argparse
import os
from pathlib import Path
import subprocess
import tarfile


# Permit long names, large files and fractional modification times.
ALLOWED_PAX_HEADERS = {"path", "linkpath", "size", "mtime"}


def check_archive(archive):
    with tarfile.open(archive, "r:gz") as bundle:
        for entry in bundle:
            if entry.uid != 0 or entry.gid != 0 or entry.uname or entry.gname:
                raise RuntimeError(f"{entry.name}: unexpected archive ownership")
            extra = entry.pax_headers.keys() - ALLOWED_PAX_HEADERS
            if extra:
                raise RuntimeError(f"{entry.name}: unexpected PAX headers {sorted(extra)}")
            if any(part.startswith("._") or part == "__MACOSX" for part in entry.name.split("/")):
                raise RuntimeError(f"{entry.name}: macOS metadata file")


def package_archive(app, archive):
    # AppleDouble files and PAX attributes are independent metadata channels.
    subprocess.run([
        "/usr/bin/tar", "-czf", archive,
        "--uid", "0", "--gid", "0", "--numeric-owner",
        "--no-xattrs", "--no-mac-metadata", "--no-acls", "--no-fflags",
        "-C", app.parent, app.name,
    ], env=dict(os.environ, COPYFILE_DISABLE="1"), check=True)
    check_archive(archive)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("archive", type=Path)
    parser.add_argument("--app", type=Path, help="Create the archive from this directory before checking it")
    args = parser.parse_args()
    if args.app:
        package_archive(args.app, args.archive)
    else:
        check_archive(args.archive)
