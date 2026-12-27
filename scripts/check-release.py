"""Verify trusted local GoReleaser output and run the host archive."""

import argparse
import hashlib
import json
import os
import re
import stat
import subprocess
import tarfile
import tempfile
import zipfile
from pathlib import Path


MODULE = "github.com/tetzng/typolice"
PART = r"(?:0|[1-9][0-9]*)"
TAG = rf"v{PART}\.{PART}\.{PART}(?:-rc\.[1-9][0-9]*)?"


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def split_install_pins(data):
    text = data.decode("utf-8")
    headings = list(re.finditer(r"^## Install typolice\r?\n", text, re.M))
    error = "Expected one consistent install example in README.md"
    require(len(headings) == 1, error)
    start = headings[0].end()
    section = text[start:].split("\n## ", 1)[0]
    command = f"go install {MODULE}/cmd/typolice@"
    match = re.search(rf"^```sh\r?\n{re.escape(command)}({TAG})\r?\ntypolice --version\r?\n```\r?$", section, re.M)
    require(match and text.count(command) == 1, error)
    tag = match[1]
    parts = [text[:start + match.start(1)]]
    offset = start + match.end(1)
    for prefix, suffix in (("Expect `typolice ", "`."),
                           (f"[release archive](https://{MODULE}/releases/tag/", ").")):
        require(section.count(prefix) == 1, error)
        pos = start + section.index(prefix) + len(prefix)
        require(pos > offset and text.startswith(tag + suffix, pos), error)
        parts.append(text[offset:pos])
        offset = pos + len(tag)
    return tag, (*parts, text[offset:])


def install_tag(version, published):
    tag = f"v{version}"
    if re.fullmatch(rf"{TAG}-SNAPSHOT-[0-9a-f]+", tag):
        return published
    require(re.fullmatch(TAG, tag), "Invalid GoReleaser version")
    return tag


def packaged_documents(version, revision):
    docs = release_documents()
    published, parts = split_install_pins(docs["README.md"])
    tag = install_tag(version, published)
    snapshot = "-SNAPSHOT-" in version
    require(re.fullmatch("[0-9a-f]{40}", revision), "Expected a full commit ID")
    docs["README.md"] = tag.join(parts).encode()

    def pin(name, pattern):
        key = f"docs/{name}.md"
        require(key in docs, f"Missing {key}")
        text = docs[key].decode()
        matches = list(re.finditer(pattern, text, re.M))
        require(len(matches) == 1 and matches[0]["tag"] == published, f"Expected one matching pin in {key}")
        match = matches[0]
        text = text[:match.start("tag")] + tag + text[match.end("tag"):]
        if "sha" in match.groupdict() and not snapshot:
            text = text[:match.start("sha")] + revision + text[match.end("sha"):]
        docs[key] = text.encode()

    value = rf"(?P<tag>{TAG})"
    pin("installation", rf"^go install {re.escape(MODULE)}/cmd/typolice@{value}\r?$")
    pin("installation", rf"^check for `typolice {value}`\.")
    pin("go-api", rf"`go get {re.escape(MODULE)}@{value}`")
    pin("quickstart", rf"\[typolice {value}\]\(installation\.md\)")
    pin("integrations", rf"^These examples use {value}\.")
    pin("integrations", rf"^ +repository: tetzng/typolice\r?\n +ref: (?P<sha>[0-9a-f]{{40}}) # {value}\r?$")

    if not snapshot:
        docs["CHANGELOG.md"] = packaged_changelog(docs["CHANGELOG.md"], tag)
    return docs


def packaged_changelog(data, tag):
    text = data.decode()
    headings = list(re.finditer(r"^##[ \t]+(\S+)[^\r\n]*", text, re.M))
    error = f"Expected a single leading entry for {tag} in CHANGELOG.md"
    require(headings, error)
    first = headings[0]
    base = tag.split("-")[0]
    for older in headings[1:]:
        require(older[1] not in (base, tag) and not older[0].rstrip().endswith("(unreleased)"), error)
    if re.fullmatch(rf"## {re.escape(tag)} \([0-9]{{4}}-[0-9]{{2}}-[0-9]{{2}}\)", first[0]):
        return data
    require(first[0] == f"## {base} (unreleased)", error)
    return (text[:first.start()] + f"## {tag}" + text[first.end():]).encode()


def stage_documents(version, revision):
    docs = packaged_documents(version, revision)
    root = Path(".release")
    for path in (root, root / "docs"):
        path.mkdir(exist_ok=True)
        require(not path.is_symlink(), f"Refusing symlink at {path}")
    targets = {root / name: data for name, data in docs.items()
               if name in ("README.md", "CHANGELOG.md") or name.startswith("docs/")}
    require(set((root / "docs").glob("*.md")) <= targets.keys(), "Unexpected file in .release/docs")
    require(all(not p.is_symlink() for p in targets), "Refusing a symlink in staged documents")
    with tempfile.TemporaryDirectory(dir=root) as scratch:
        for target, data in targets.items():
            staged = Path(scratch) / target.name
            staged.write_bytes(data)
            staged.replace(target)


def sha256(path):
    require(path.is_file() and not path.is_symlink(), f"Expected regular file at {path}")
    return hashlib.sha256(path.read_bytes()).hexdigest()


def check_sbom(archive, digest, info, dependencies):
    sbom = archive.with_name(archive.name + ".sbom.json")
    doc = json.loads(sbom.read_bytes())
    packages = {p["name"]: p for p in doc["packages"]}
    require(len(packages) == len(doc["packages"]), f"Duplicate packages in {sbom}")
    require(doc["spdxVersion"].startswith("SPDX-"), f"Expected SPDX in {sbom}")
    expected = [(MODULE, info["Main"]["Version"]), ("stdlib", info["GoVersion"]), *dependencies]
    for name, version in expected:
        require(packages.get(name, {}).get("versionInfo") == version, f"Wrong {name} in {sbom}")
    checksum = {"algorithm": "SHA256", "checksumValue": digest}
    require(checksum in packages.get(archive.name, {}).get("checksums", []), f"Wrong archive in {sbom}")


def release_documents():
    docs = Path("docs")
    require(docs.is_dir() and not docs.is_symlink(), "Expected a docs directory")
    paths = [Path(name) for name in ("LICENSE", "README.md", "SECURITY.md", "THIRD_PARTY_NOTICES.txt",
                                     "CONTRIBUTING.md", "CHANGELOG.md")]
    paths.extend(docs.glob("*.md"))
    documents = {}
    for path in paths:
        require(path.is_file() and not path.is_symlink(), f"Expected regular file at {path}")
        documents[path.as_posix()] = path.read_bytes()
    return documents


def install(archive, directory, documents):
    windows = archive.suffix == ".zip"
    binary = directory / ("typolice.exe" if windows else "typolice")
    expected = sorted((*documents, binary.name))
    if windows:
        with zipfile.ZipFile(archive) as files:
            require(sorted(files.namelist()) == expected, f"Wrong archive members in {archive}")
            for item in files.infolist():
                require(stat.S_ISREG(item.external_attr >> 16) and not item.external_attr & 0x10,
                        f"Non-file {item.filename} in {archive}")
            contents = {name: files.read(name) for name in expected}
    else:
        with tarfile.open(archive, "r:gz") as files:
            require(sorted(files.getnames()) == expected, f"Wrong archive members in {archive}")
            for item in files.getmembers():
                require(item.isfile(), f"Non-file {item.name} in {archive}")
            require(files.getmember(binary.name).mode & 0o100, f"Bad executable in {archive}")
            contents = {name: files.extractfile(name).read() for name in expected}
    for name, data in documents.items():
        require(data and contents[name] == data, f"Wrong {name} in {archive}")
    with open(binary, "xb", opener=lambda path, flags: os.open(path, flags, 0o700)) as output:
        output.write(contents[binary.name])
    return binary


def local_signature(dist, record, sign):
    folder = dist / "local-evidence"
    evidence = folder / "build.json"
    public = folder / "public.pem"
    signature = folder / "build.sig"
    if sign:
        require(not folder.exists(), f"Keep existing evidence in {folder}. Use a fresh snapshot.")
        folder.mkdir()
        evidence.write_text(json.dumps(record, sort_keys=True, indent=2) + "\n")
        with tempfile.TemporaryDirectory() as scratch:
            key = Path(scratch) / "key.pem"
            subprocess.run(["openssl", "genpkey", "-algorithm", "EC", "-pkeyopt",
                            "ec_paramgen_curve:P-256", "-out", key], check=True)
            subprocess.run(["openssl", "pkey", "-in", key, "-pubout", "-out", public], check=True)
            subprocess.run(["openssl", "dgst", "-sha256", "-sign", key,
                            "-out", signature, evidence], check=True)
    verification = subprocess.run([
        "openssl", "pkeyutl", "-verify", "-rawin", "-digest", "sha256",
        "-pubin", "-inkey", public, "-sigfile", signature, "-in", evidence,
    ])
    require(verification.returncode == 0, "Invalid local signature")
    require(json.loads(evidence.read_text()) == record, "Evidence differs from this snapshot")
    print("Verified local rehearsal only. No trusted build identity.")


def check_tag(tag, metadata, revision):
    require(re.fullmatch(TAG, tag), "Expected vX.Y.Z or vX.Y.Z-rc.N")
    require(metadata["tag"] == tag and metadata["version"] == tag[1:], "Wrong release tag or version")
    require(not subprocess.check_output(["git", "status", "--porcelain", "--untracked-files=all"]),
            "Expected a clean Git checkout")
    tagged = subprocess.run(["git", "rev-parse", "--verify", "--quiet", f"refs/tags/{tag}^{{commit}}"],
                            capture_output=True, text=True)
    require(tagged.returncode == 0 and tagged.stdout.strip() == revision, f"Expected tag {tag} at HEAD")


def check_release(args, tmp):
    dist = Path("dist")
    metadata = json.loads((dist / "metadata.json").read_text())
    revision = subprocess.check_output(["git", "rev-parse", "HEAD"], text=True).strip()
    require(metadata["commit"] == revision, "Build is from a different commit")
    if args.version is not None:
        check_tag(args.version, metadata, revision)
    version = metadata["version"]
    host = subprocess.check_output(["go", "env", "GOHOSTOS", "GOHOSTARCH"], text=True).split()
    mod = json.loads(subprocess.check_output(["go", "mod", "edit", "-json"]))
    require(mod["Module"]["Path"] == MODULE and not mod.get("Replace"), "Unexpected module or replacement")
    dependencies = sorted((dep["Path"], dep["Version"]) for dep in mod.get("Require") or [])
    manifest = (dist / "checksums.txt").read_text().splitlines()
    targets = {
        (system, arch): dist / f"typolice_{version}_{system}_{arch}.{suffix}"
        for system, suffix in (("darwin", "tar.gz"), ("linux", "tar.gz"), ("windows", "zip"))
        for arch in ("amd64", "arm64")
    }
    expected = {path.name + ext for path in targets.values() for ext in ("", ".sbom.json")}
    found = {p.name for pattern in ("*.zip", "*.tar.gz", "*.sbom.json") for p in dist.glob(pattern)}
    require(found == expected, "Unexpected archive or SBOM set")
    hashes = {name: sha256(dist / name) for name in expected}
    require(sorted(manifest) == sorted(f"{digest}  {name}" for name, digest in hashes.items()),
            "SHA-256 manifest differs from snapshot")
    require(tuple(host) in targets, f"No host archive for {host}")

    documents = packaged_documents(version, revision)
    toolchains = set()
    modified = set()
    for (system, arch), archive in targets.items():
        digest = hashes[archive.name]
        directory = tmp / f"{system}_{arch}"
        directory.mkdir()
        binary = install(archive, directory, documents)
        info = json.loads(subprocess.check_output(["go", "version", "-m", "-json", binary]))
        require(info["Path"] == MODULE + "/cmd/typolice" and info["Main"]["Path"] == MODULE,
                f"Wrong module in {archive}")
        deps = info.get("Deps", [])
        require(not any("Replace" in d for d in deps)
                and sorted((d["Path"], d["Version"]) for d in deps) == dependencies,
                f"Wrong dependencies in {archive}")
        check_sbom(archive, digest, info, dependencies)
        settings = {item["Key"]: item["Value"] for item in info["Settings"]}
        for key, value in (("GOOS", system), ("GOARCH", arch), ("vcs.revision", revision)):
            require(settings.get(key) == value, f"Wrong {key} in {archive}")
        if args.version is not None:
            require(settings.get("vcs.modified") == "false", f"Modified source in {archive}")
            require(info["Main"]["Version"] == args.version, f"Wrong module version in {archive}")
        toolchains.add(info["GoVersion"])
        modified.add(settings["vcs.modified"])
        print(f"Verified {archive.name}")
        if host == [system, arch]:
            host_binary = binary

    require(len(toolchains) == len(modified) == 1, "Inconsistent Go builds")
    if args.sign_local or args.verify_local:
        for name in ("metadata.json", "checksums.txt"):
            hashes[name] = sha256(dist / name)
        record = {
            "purpose": "Local rehearsal only. No GitHub or SLSA attestation.",
            "version": version,
            "revision": revision,
            "modified": modified.pop() == "true",
            "host": metadata["runtime"],
            "toolchain": toolchains.pop(),
            "sha256": hashes,
        }
        if args.verify_local:
            local_signature(dist, record, sign=False)

    reported = subprocess.check_output([host_binary, "--version"], cwd=tmp, text=True)
    require(reported == f"typolice v{version}\n", "Wrong CLI version")
    prose = "Chat GPT is mentioned. Try `Chat GPT`.\n"
    output = subprocess.check_output([host_binary, "--prose", "--stdin"], cwd=tmp, input=prose, text=True)
    require(output == "Typo: Chat GPT, Preferred: ChatGPT\nTotal typos found:  1\n",
            "Bundled dictionary or Markdown check failed")
    if args.sign_local:
        local_signature(dist, record, sign=True)
    print(f"Ran {host_binary.name} on {host[0]}/{host[1]}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--version", metavar="TAG", help="Require a clean build of this exact Git tag")
    action = parser.add_mutually_exclusive_group()
    action.add_argument("--stage-docs", nargs=2, metavar=("VERSION", "COMMIT"),
                        help="Prepare the archive documents for GoReleaser")
    action.add_argument("--sign-local", action="store_true", help="Sign once with a disposable key")
    action.add_argument("--verify-local", action="store_true", help="Check local evidence and signature")
    args = parser.parse_args()
    if args.stage_docs is not None:
        if args.version is not None:
            parser.error("--stage-docs cannot be combined with --version")
        stage_documents(*args.stage_docs)
        return
    with tempfile.TemporaryDirectory() as tmp:
        check_release(args, Path(tmp))


if __name__ == "__main__":
    main()
