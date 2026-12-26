"""Check project guides and execute the README and quickstart in a scratch directory."""

import os
import re
import shlex
import subprocess
import tempfile
from pathlib import Path
from urllib.parse import unquote, urlsplit


ROOT = Path(__file__).resolve().parents[1]
FENCE = re.compile(r"^```([^\n]*)\n(.*?)^```[ \t]*$", re.M | re.S)


def check_links(pages):
    links = 0
    for page, text in pages.items():
        prose = re.sub(r"`[^`\n]*`", "", FENCE.sub("", text))
        for href in re.findall(r"\]\(([^)\n]+)\)", prose):
            source = "https://github.com/tetzng/typolice/blob/main/"
            if href.startswith(source):
                path = (ROOT / unquote(href[len(source):])).resolve()
                if not path.is_relative_to(ROOT) or not path.is_file():
                    raise SystemExit(f"{page.name}: missing repository file {href}")
                links += 1
                continue
            url = urlsplit(href)
            if url.scheme == "https" and url.hostname:
                continue
            target = (page.parent / unquote(url.path)).resolve() if url.path else page
            if (url.scheme or url.netloc or not target.is_relative_to(ROOT)
                    or not target.is_file() or target.suffix == ".md" and target not in pages):
                raise SystemExit(f"{page.name}: invalid local link {href}")
            if url.fragment:
                headings = re.findall(r"^#+ (.+)$", FENCE.sub("", pages.get(target, "")), re.M)
                anchors = {re.sub(r"[^\w -]", "", h.lower()).replace(" ", "-") for h in headings}
                if unquote(url.fragment) not in anchors:
                    raise SystemExit(f"{page.name}: missing heading {href}")
            links += 1
    print(f"Checked {links} local links in {len(pages)} documents")


def examples(binary, page, text, directory):
    count = 0
    for kind, block in FENCE.findall(text):
        if kind == "markdown":
            (directory / "note.md").write_text(block, encoding="utf-8")
        elif kind == "json":
            name = "project.json" if '"dictionaries"' in block else "team.json"
            (directory / name).write_text(block, encoding="utf-8")
        elif kind == "console":
            if not block.startswith("$ "):
                raise SystemExit(f"{page.name}: expected a console command")
            for sample in re.split(r"^\$ ", block, flags=re.M)[1:]:
                command, _, output = sample.partition("\n")
                args = shlex.split(command)
                if not args or args[0] != "typolice":
                    raise SystemExit(f"{page.name}: expected a typolice command")
                result = subprocess.run([binary, *args[1:]], cwd=directory, stdin=subprocess.DEVNULL,
                                        capture_output=True, text=True, encoding="utf-8", timeout=15)
                if result.returncode or result.stderr or result.stdout != output.rstrip("\n") + "\n":
                    raise SystemExit(f"{page.name}: unexpected result for {command}\n{result}")
                count += 1
    if not count:
        raise SystemExit(f"{page.name}: missing CLI examples")
    print(f"Checked {count} examples in {page.name}")


def main():
    paths = sorted(ROOT.glob("*.md")) + sorted((ROOT / "docs").rglob("*.md"))
    pages = {p: p.read_text(encoding="utf-8") for p in paths}
    check_links(pages)
    workflow = (ROOT / ".github/workflows/typolice.yml").read_text(encoding="utf-8")
    if ("yaml", workflow) not in FENCE.findall(pages[ROOT / "docs/integrations.md"]):
        raise SystemExit("Keep the Actions example in sync with .github/workflows/typolice.yml")
    with tempfile.TemporaryDirectory() as folder:
        scratch = Path(folder)
        readme = ROOT / "README.md"
        released = re.search(r"^## (v\d+\.\d+\.\d+) \(\d{4}-\d{2}-\d{2}\)$",
                             pages[ROOT / "CHANGELOG.md"], re.M)
        if not released:
            raise SystemExit("Missing a dated release in CHANGELOG.md")
        for package in ("./cmd/typolice", f"github.com/tetzng/typolice/cmd/typolice@{released[1]}"):
            if ("sh", f"go install {package}\ntypolice --version\n") not in FENCE.findall(pages[readme]):
                raise SystemExit(f"Review the README installation command for {package}")
        subprocess.run(["go", "install", "./cmd/typolice"], cwd=ROOT, check=True,
                       env={**os.environ, "GOBIN": folder})
        binary = scratch / ("typolice.exe" if os.name == "nt" else "typolice")
        version = subprocess.check_output([binary, "--version"], cwd=scratch, text=True)
        if not re.fullmatch(r"typolice \S+\n", version):
            raise SystemExit("Unexpected --version output")
        for page in [readme, ROOT / "docs/quickstart.md"]:
            directory = scratch / page.stem
            directory.mkdir()
            examples(binary, page, pages[page], directory)
        subprocess.run([binary, "--prose", "--fail-on=review", "--jsonl",
                        *(arg for path in paths for arg in ("--file", path.relative_to(ROOT)))],
                       check=True, cwd=ROOT)


if __name__ == "__main__":
    main()
