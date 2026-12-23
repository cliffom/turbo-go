"""Check the staged manuscript with the existing offline documentation tests."""

import os
from pathlib import Path
import re
import subprocess
import tempfile
import unittest
from urllib.parse import unquote, urlsplit

from package_docs import INLINE_CODE, LINK, ROOT, check_links, package_docs


GUIDE = Path("docs/USER_GUIDE.md")
COVERAGE = Path("docs/CONTRIBUTING.md")


def markdown(path):
    """Yield numbered prose lines and fenced listings without treating code as links."""
    fence = None
    for number, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
        if fence:
            if fence.fullmatch(line):
                yield start, language, "\n".join(code) + "\n"
                fence = None
            else:
                code.append(line)
        elif opening := re.match(r" {0,3}(`{3,}|~{3,})(.*)", line):
            delimiter, language = opening.groups()
            fence = re.compile(rf" {{0,3}}{delimiter[0]}{{{len(delimiter)},}}\s*")
            start, language, code = number, language.strip(), []
        else:
            yield number, None, line
    if fence:
        raise ValueError(f"{path}:{start}: unclosed code fence")


def check_sections(app):
    # The contributor coverage map owns the ordered slugs and their numbers.
    coverage = (app / COVERAGE).read_text(encoding="utf-8")
    plan = re.findall(r"^\| (\d+|[A-Z]) · `([a-z0-9-]+)` \|", coverage, re.M)
    if not plan or len({slug for _, slug in plan}) != len(plan):
        raise ValueError(f"{COVERAGE}: missing or duplicate destinations")

    sections = iter(plan)
    preface = True
    current = None
    heading = None
    body = False
    for number, language, line in markdown(app / GUIDE):
        if language is None and not line.strip():
            continue
        where = f"{GUIDE}:{number}"
        if heading:
            if language is not None or not line.startswith(heading) or not line[len(heading):].strip():
                raise ValueError(f"{where}: expected {heading}and a title")
            heading = None
        elif language is not None:
            if not current and not preface:
                raise ValueError(f"{where}: listing outside a section")
            if current and line.strip():
                body = True
        elif current and line == f"<!-- /{current} -->":
            if not body:
                raise ValueError(f"{where}: empty section")
            current = None
        elif re.match(r"\s*<!--\s*/?(?:chapter|appendix)\b", line, re.I):
            entry = next(sections, None)
            if current or not entry:
                raise ValueError(f"{where}: unexpected {line}")
            label, slug = entry
            preface = False
            current = "chapter" if label.isdigit() else "appendix"
            if line != f"<!-- {current}: {slug} -->":
                raise ValueError(f"{where}: unexpected {line}, expected {current} {slug}")
            heading = f"## {current.title()} {label} · "
            body = False
        elif line.startswith("## ") or (current and line.startswith("# ")):
            raise ValueError(f"{where}: unmarked section heading")
        elif not current and not preface:
            raise ValueError(f"{where}: content outside a section")
        elif current and not line.startswith(("#", "<!--")):
            body = True
    if current:
        raise ValueError(f"{GUIDE}: unclosed {current}")
    if missing := next(sections, None):
        raise ValueError(f"{GUIDE}: missing section {missing[1]}")


def check_references(app):
    anchors = {}
    links = []
    for path in [app / "README.md", *sorted((app / "docs").glob("*.md"))]:
        doc = path.relative_to(app)
        anchors[doc] = set()
        for number, language, line in markdown(path):
            if language is not None:
                continue
            if heading := re.fullmatch(r"#{1,6} +(.+)", line):
                # Match the website importer's GitHub fragments, including repeated spaces.
                anchor = re.sub(r"[^\w -]", "", heading[1].lower()).replace(" ", "-")
                if doc == GUIDE and (not anchor or anchor in anchors[doc]):
                    raise ValueError(f"{doc}:{number}: empty or duplicate anchor {anchor}")
                anchors[doc].add(anchor)
            prose = INLINE_CODE.sub(" ", line)
            if doc == GUIDE and "![" in prose:
                figure = re.fullmatch(r"!\[([^\]]+)\]\((assets/[\w-]+\.png)\)", prose)
                if not figure or not figure[1].strip():
                    raise ValueError(f"{doc}:{number}: expected a local PNG with alt text")
                with (path.parent / figure[2]).open("rb") as image:
                    if image.read(8) != b"\x89PNG\r\n\x1a\n":
                        raise ValueError(f"{doc}:{number}: invalid PNG signature")
            for md, html in LINK.findall(prose):
                url = urlsplit(md or html)
                if url.scheme or url.netloc or not url.fragment:
                    continue
                target = Path(os.path.normpath(doc.parent / unquote(url.path))) if url.path else doc
                if GUIDE in (doc, target):
                    links.append((doc, number, target, unquote(url.fragment)))
    for doc, number, target, anchor in links:
        if anchor not in anchors.get(target, set()):
            raise ValueError(f"{doc}:{number}: missing {target}#{anchor}")


class Guide(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.app = Path(tmp.name)
        package_docs(self.app)

    def test_packaged_guide(self):
        check_sections(self.app)
        check_references(self.app)

    def test_broken_sections_and_links(self):
        guide = self.app / GUIDE
        original = guide.read_text(encoding="utf-8")
        for old, new, message in [
            ("<!-- /chapter -->", "", "unexpected"),
            ("<!-- appendix: menus -->", "<!-- appendix: keyboard -->", "unexpected"),
            ("## Chapter 1 ·", "## Chapter 2 ·", "expected ## Chapter 1"),
            ("### Menu routes", "### Keyboard reference", "duplicate anchor"),
            ("(#menu-routes)", "(#missing-route)", "missing .*#missing-route"),
            ("../README.md#start", "../README.md#missing", "missing README.md#missing"),
            ("### Menu routes", "```go", "unclosed code fence"),
        ]:
            with self.subTest(old=old):
                self.assertIn(old, original)
                guide.write_text(original.replace(old, new, 1), encoding="utf-8")
                with self.assertRaisesRegex(ValueError, message):
                    check_sections(self.app)
                    check_references(self.app)

    def test_incoming_reference(self):
        with (self.app / "README.md").open("a", encoding="utf-8") as readme:
            readme.write("\n[Guide](docs/USER_GUIDE.md#missing-destination)\n")
        with self.assertRaisesRegex(ValueError, "missing-destination"):
            check_references(self.app)

    def test_section_boundaries(self):
        guide = self.app / GUIDE
        original = guide.read_text(encoding="utf-8")
        first, rest = original.split("<!-- /chapter -->", 1)
        title = "## Chapter 1 ·"
        listing = "```text\n<!-- /chapter -->\n```\n"
        for text, message in [
            (first.replace("### Checking your version",
                           "<!-- /chapter -->\n### Checking your version") + rest, "outside"),
            (original.replace(title, listing + title), "expected ## Chapter 1"),
            (original + "\n" + listing, "outside"),
        ]:
            with self.subTest(message=message):
                guide.write_text(text, encoding="utf-8")
                with self.assertRaisesRegex(ValueError, message):
                    check_sections(self.app)
        guide.write_text(first + listing + "<!-- /chapter -->" + rest, encoding="utf-8")
        check_sections(self.app)

    def test_packaged_figure(self):
        guide = self.app / GUIDE
        original = guide.read_text(encoding="utf-8")
        figure = re.search(r"^!\[([^\]]+)\]\((assets/[^)]+\.png)\)", original, re.M)
        self.assertIsNotNone(figure, "expected an illustrated guide")
        guide.write_text(original.replace(figure[0], f"![]({figure[2]})"), encoding="utf-8")
        with self.assertRaisesRegex(ValueError, "alt text"):
            check_references(self.app)
        guide.write_text(original, encoding="utf-8")
        image = guide.parent / figure[2]
        image.write_bytes(b"invalid")
        with self.assertRaisesRegex(ValueError, "invalid PNG"):
            check_references(self.app)
        image.unlink()
        with self.assertRaisesRegex(RuntimeError, r"USER_GUIDE.md:\d+: .*missing packaged file"):
            check_links(self.app)

    def test_go_examples(self):
        # gofmt on stdin accepts declarations and statements as well as whole files.
        for number, language, code in markdown(self.app / GUIDE):
            if language != "go":
                continue
            with self.subTest(line=number):
                self.assertTrue(code.strip(), "empty Go example")
                result = subprocess.run(["gofmt"], input=code, text=True, capture_output=True)
                self.assertEqual(result.returncode, 0, result.stderr)
                if re.search(r"^\s*package\s+main\b", code, re.M):
                    # Use the starter module fetched by graphics-bundle. Never run guide code.
                    source = self.app / "main.go"
                    source.write_text(code, encoding="utf-8")
                    result = subprocess.run(
                        ["go", "build", "-mod=readonly", "-o", os.devnull, source],
                        cwd=ROOT / "templates/graphics", capture_output=True, text=True,
                        env=dict(os.environ, GOWORK="off", GOPROXY="off", GOTOOLCHAIN="local"),
                    )
                    self.assertEqual(result.returncode, 0, result.stderr)
