"""Stage the distribution's documentation and check its local file links offline."""

import argparse
import os
from pathlib import Path
import re
import shutil
from urllib.parse import unquote, urlsplit


ROOT = Path(__file__).resolve().parents[1]
# Code spans open and close with runs of the same number of backticks.
INLINE_CODE = re.compile(r"(?<!`)(`+)(?!`).*?(?<!`)\1(?!`)")
# Inline Markdown links and images, plus the HTML links and images in README.
LINK = re.compile(
    r"""\]\(\s*([^\s)]+)|<(?:a|img)\b[^>]*?\s(?:href|src)\s*=\s*["']([^"']+)""",
    re.IGNORECASE,
)


def check_links(app):
    app = app.resolve()
    for doc in [app / "README.md", *sorted((app / "docs").glob("*.md"))]:
        in_code = False
        for number, line in enumerate(doc.read_text(encoding="utf-8").splitlines(), 1):
            if line.lstrip().startswith("```"):
                in_code = not in_code
                continue
            if in_code:
                continue
            for markdown, html in LINK.findall(INLINE_CODE.sub(" ", line)):
                target = markdown or html
                url = urlsplit(target)
                if url.scheme or url.netloc or not url.path:
                    continue
                path = Path(os.path.normpath(doc.parent / unquote(url.path)))
                if not path.is_relative_to(app) or not path.is_file():
                    raise RuntimeError(f"{doc.relative_to(app)}:{number}: missing packaged file for {target}")


def package_docs(app):
    files = [
        ROOT / "LICENSE", ROOT / "README.md",
        *(ROOT / "docs").glob("*.md"),
        *(ROOT / "docs/assets").glob("*.png"),
        ROOT / "docs/assets/hello-world.gif",
        ROOT / "scripts/graphics.py",
    ]
    for source in files:
        # Unlike shell globs, Path.glob includes hidden files such as ._logo.png.
        if source.name.startswith("."):
            continue
        target = app / source.relative_to(ROOT)
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(source, target)
    check_links(app)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("app", type=Path)
    package_docs(parser.parse_args().app)
