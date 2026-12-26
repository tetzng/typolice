"""Check README packaging offline and exercise trusted GoReleaser output."""

import hashlib
import io
import json
import runpy
import shutil
import stat
import subprocess
import sys
import tarfile
import tempfile
import unittest
import warnings
import zipfile
from pathlib import Path


CHECKER = Path(__file__).with_name("check-release.py").resolve()


def sha256(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def write_archive(archive, names, link=None, data=None):
    data = data or {}
    if archive.suffix == ".zip":
        with warnings.catch_warnings(), zipfile.ZipFile(archive, "w") as files:
            warnings.filterwarnings("ignore", message="Duplicate name")
            for name in names:
                item = zipfile.ZipInfo(name)
                item.external_attr = (stat.S_IFLNK if name == link else stat.S_IFREG) << 16
                files.writestr(item, data.get(name, b""))
    else:
        with tarfile.open(archive, "w:gz") as files:
            for name in names:
                item = tarfile.TarInfo(name)
                if name == link:
                    item.type = tarfile.SYMTYPE
                if name == "typolice":
                    item.mode = 0o755
                content = data.get(name, b"")
                item.size = len(content)
                files.addfile(item, io.BytesIO(content))


class ArchiveReadmeTest(unittest.TestCase):
    def setUp(self):
        scratch = tempfile.TemporaryDirectory()
        self.addCleanup(scratch.cleanup)
        self.root = Path(scratch.name)
        self.source = self.root / "README.md"
        self.output = self.root / ".release/README.md"
        self.source.write_bytes(self.readme("v0.1.0"))

    @staticmethod
    def readme(tag):
        return f"""# typolice

## Install typolice

```sh
go install github.com/tetzng/typolice/cmd/typolice@{tag}
typolice --version
```

Expect `typolice {tag}`. You can also download a
[release archive](https://github.com/tetzng/typolice/releases/tag/{tag}).
See [v0.1.0](https://github.com/tetzng/typolice/releases/tag/v0.1.0).

## Examples

Try `typolice v0.1.0`.
""".encode()

    def stage(self, version, valid=True):
        result = subprocess.run([sys.executable, "-B", CHECKER, "--stage-readme", version],
                                cwd=self.root, capture_output=True, text=True)
        self.assertEqual(result.returncode == 0, valid, result.stdout + result.stderr)

    def test_stage(self):
        for version, expected in (("0.2.0-rc.1", "v0.2.0-rc.1"), ("0.2.0", "v0.2.0"),
                                  ("0.2.0-SNAPSHOT-f01eff9", "v0.1.0")):
            with self.subTest(version=version):
                self.stage(version)
                self.assertEqual(self.source.read_bytes(), self.readme("v0.1.0"))
                self.assertEqual(self.output.read_bytes(), self.readme(expected))

    def test_repository_readme(self):
        shutil.copy("README.md", self.root)
        self.stage("0.2.0-SNAPSHOT-f01eff9")
        self.assertEqual(self.output.read_bytes(), Path("README.md").read_bytes())

    def test_preserve_crlf(self):
        original = self.readme("v0.1.0").replace(b"\n", b"\r\n")
        self.source.write_bytes(original)
        self.stage("0.2.0")
        self.assertEqual(self.source.read_bytes(), original)
        self.assertEqual(self.output.read_bytes(), self.readme("v0.2.0").replace(b"\n", b"\r\n"))

    def test_reject_ambiguous_pins(self):
        original = self.source.read_bytes()
        self.source.write_bytes(original + b"\ngo install github.com/tetzng/typolice/cmd/typolice@v0.0.2\n")
        self.stage("0.2.0", valid=False)
        for prefix in (b"go install ", b"Expect ", b"[release archive]"):
            line = next(line for line in original.splitlines(keepends=True) if line.startswith(prefix))
            for new in (b"", line * 2, line.replace(b"v0.1.0", b"v0.0.2")):
                with self.subTest(prefix=prefix, replacement=new):
                    self.source.write_bytes(original.replace(line, new))
                    self.stage("0.2.0", valid=False)
                    self.assertFalse(self.output.exists())

    def test_reject_invalid_version(self):
        for version in ("v0.2.0", "0.2.0-rc.0", "0.2.0-SNAPSHOT-bogus", "latest"):
            with self.subTest(version=version):
                self.stage(version, valid=False)
                self.assertFalse(self.output.exists())

    def test_reject_symlinks(self):
        self.output.parent.symlink_to(self.root, target_is_directory=True)
        self.stage("0.2.0", valid=False)
        self.output.parent.unlink()
        self.output.parent.mkdir()
        self.output.symlink_to(self.source)
        self.stage("0.2.0", valid=False)
        self.assertEqual(self.source.read_bytes(), self.readme("v0.1.0"))

    def test_stale_readme(self):
        install = runpy.run_path(str(CHECKER))["install"]
        documents = {"README.md": self.source.read_bytes()}
        expected = self.readme("v0.2.0")
        for ext, binary in (("tar.gz", "typolice"), ("zip", "typolice.exe")):
            with self.subTest(ext=ext):
                archive = self.root / f"typolice.{ext}"
                for readme in (documents["README.md"], expected + b" ",
                               expected.replace(b"/tag/v0.2.0", b"/tag/v0.1.0")):
                    write_archive(archive, [binary, *documents], data={"README.md": readme})
                    with self.assertRaisesRegex(SystemExit, "README.md"):
                        install(archive, self.root, documents, "0.2.0")
                write_archive(archive, [binary, *documents], data={"README.md": expected})
                install(archive, self.root, documents, "0.2.0")


class ReleaseTest(unittest.TestCase):
    def setUp(self):
        scratch = tempfile.TemporaryDirectory(dir=".")
        self.addCleanup(scratch.cleanup)
        self.root = Path(scratch.name)
        shutil.copy("go.mod", self.root)
        self.documents = runpy.run_path(str(CHECKER))["release_documents"]()
        (self.root / "docs").mkdir()
        for name, data in self.documents.items():
            (self.root / name).write_bytes(data)
        self.dist = self.root / "dist"
        shutil.copytree("dist", self.dist, ignore=shutil.ignore_patterns("local-evidence"))
        self.manifest = self.dist / "checksums.txt"

    def check(self, *flags, error=None):
        result = subprocess.run(
            [sys.executable, CHECKER, *flags],
            cwd=self.root, capture_output=True, text=True,
        )
        if error is None:
            self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
            self.assertIn("Ran typolice", result.stdout)
        else:
            self.assertNotEqual(result.returncode, 0, result.stdout)
            self.assertIn(error, result.stderr)
            self.assertNotIn("Ran typolice", result.stdout)

    def test_version(self):
        for tag in ("", "v1", "v01.2.3", "v1.2.3-rc.0", "v1.2.3+metadata", "HEAD"):
            with self.subTest(tag=tag):
                self.check("--version", tag, error="Expected vX.Y.Z")
        path = self.dist / "metadata.json"
        metadata = json.loads(path.read_text())
        tag = "v0.1.0" if metadata["tag"] != "v0.1.0" else "v0.1.0-rc.1"
        self.check("--version", tag, error="Wrong release tag or version")
        path.write_text(json.dumps({**metadata, "commit": "0" * 40}))
        self.check(error="Build is from a different commit")

    def test_tagged_build(self):
        metadata = json.loads((self.dist / "metadata.json").read_text())
        tag = metadata["tag"]
        if tag != "v" + metadata["version"]:
            self.skipTest("Requires a tagged release build")
        checkout = self.root / "checkout"
        subprocess.run(["git", "clone", "--quiet", "--local", "--no-hardlinks", ".", checkout], check=True)
        self.root = checkout
        self.dist = self.dist.rename(checkout / "dist")
        self.check("--version", tag, "--sign-local")
        self.check("--version", tag, "--verify-local")
        extra = checkout / "untracked"
        extra.touch()
        self.check("--version", tag, error="Expected a clean Git checkout")
        extra.unlink()
        other = tag.split("-")[0] + "-rc.999999"
        path = self.dist / "metadata.json"
        path.write_text(json.dumps({**metadata, "tag": other, "version": other[1:]}))
        self.check("--version", other, error=f"Expected tag {other} at HEAD")
        path.write_text(json.dumps(metadata))
        (checkout / "README.md").write_text("changed")
        self.check("--version", tag, error="Expected a clean Git checkout")

    def test_signature(self):
        self.check("--sign-local")
        self.check("--verify-local")
        folder = self.dist / "local-evidence"
        self.assertEqual({p.name for p in folder.iterdir()}, {"build.json", "build.sig", "public.pem"})
        record = json.loads((folder / "build.json").read_bytes())
        metadata = self.dist / "metadata.json"
        self.assertEqual(record["revision"], json.loads(metadata.read_bytes())["commit"])
        files = [*self.dist.glob("*.zip"), *self.dist.glob("*.tar.gz"), *self.dist.glob("*.sbom.json")]
        self.assertEqual(len(files), 12)
        files.extend((metadata, self.manifest))
        self.assertEqual(record["sha256"], {p.relative_to(self.dist).as_posix(): sha256(p) for p in files})
        self.check("--sign-local", error="Keep existing evidence")
        for path in (folder / "build.sig", folder / "build.json", metadata):
            with self.subTest(tampered=path.name):
                original = path.read_bytes()
                path.write_bytes(original + b" ")
                self.check("--verify-local", error="Evidence differs" if path == metadata else "Invalid local signature")
                path.write_bytes(original)
        self.check("--verify-local")

    def test_bad_inputs(self):
        for path, error in (
            (next(self.dist.glob("*.zip")), "SHA-256"),
            (next(self.dist.glob("*.sbom.json")), "SHA-256"),
            (self.manifest, "SHA-256"),
            (self.root / "LICENSE", "Wrong LICENSE"),
            (self.root / "README.md", "Wrong README.md"),
            (self.root / "SECURITY.md", "Wrong SECURITY.md"),
            (self.root / "docs/release.md", "Wrong docs/release.md"),
            (self.root / "THIRD_PARTY_NOTICES.txt", "Wrong THIRD_PARTY_NOTICES.txt"),
        ):
            with self.subTest(path=path.name):
                original = path.read_bytes()
                path.write_bytes(original + b" ")
                self.check(error=error)
                path.write_bytes(original)
        (self.dist / "extra.sbom.json").write_text("{}")
        self.check(error="Unexpected archive or SBOM set")

    def test_dependencies(self):
        module = self.root / "go.mod"
        original = module.read_text()
        module.write_text(original.replace("github.com/tetzng/typolice", "example.com/other"))
        self.check(error="Unexpected module")
        module.write_text(original + "\nrequire example.com/extra v1.0.0\n")
        self.check(error="Wrong dependencies")

    def update_digest(self, path, old):
        new = sha256(path)
        self.manifest.write_text(self.manifest.read_text().replace(old, new))

    def test_sbom(self):
        sbom = next(self.dist.glob("*.sbom.json"))
        doc = json.loads(sbom.read_bytes())
        mod = json.loads(subprocess.check_output(["go", "mod", "edit", "-json"], cwd=self.root))
        names = ["stdlib"]
        if mod.get("Require"):
            names.append(mod["Require"][0]["Path"])
        for name in names:
            with self.subTest(missing=name):
                old = sha256(sbom)
                packages = [p for p in doc["packages"] if p["name"] != name]
                sbom.write_text(json.dumps({**doc, "packages": packages}))
                self.update_digest(sbom, old)
                self.check(error=f"Wrong {name}")

    def test_archive_members(self):
        for ext in ("zip", "tar.gz"):
            archive = next(self.dist.glob(f"*.{ext}"))
            original = archive.read_bytes()
            executable = "typolice.exe" if ext == "zip" else "typolice"
            names = [executable, *self.documents]
            cases = [
                ("missing", [n for n in names if n != "docs/release.md"], None),
                ("extra", [*names, "docs/extra.md"], None),
            ]
            for name in (executable, "LICENSE", "THIRD_PARTY_NOTICES.txt", "docs/release.md"):
                cases.append((f"duplicate {name}", [*names, name], None))
                cases.append((f"symlink {name}", names, name))
            for case, members, link in cases:
                with self.subTest(archive=ext, case=case):
                    old = sha256(archive)
                    write_archive(archive, members, link)
                    self.update_digest(archive, old)
                    self.check(error=f"Non-file {link}" if link else "Wrong archive members")
                    old = sha256(archive)
                    archive.write_bytes(original)
                    self.update_digest(archive, old)


if __name__ == "__main__":
    unittest.main()
