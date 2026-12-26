#!/usr/bin/env python3
"""Verify the published archive and Go installs on a native runner."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tarfile
import tempfile
import zipfile


REPO = "tetzng/typolice"
MODULE = f"github.com/{REPO}"
PACKAGE = f"{MODULE}/cmd/typolice"
TAG = "v0.1.0"
COMMIT = "3c47cc3c8589fc8c634e6bfd7e320cfa4a426f37"
# Update the expected @latest version once the next release is public.
LATEST = "v0.1.0"
GH_VERSION = "2.108.0"
GH_SHA256 = {
    "darwin/amd64": "6cbee34b495083414c5d24539741b1cd0628ac96f8ee1007ca205f1a4a3f50c4",
    "darwin/arm64": "1d64e18a3b08c9c22109179b4c7e71efee59851afdcf36a67f0dbedbb77dc509",
    "linux/amd64": "09e70fd99387e52be0194131aafbac111d3404970ccc0a936f77654bba5f691e",
    "linux/arm64": "46bb1b078dc84ce817b6a14dc1eeb3e1d7c7e6c16f61a84b73ed8a2f4466df02",
    "windows/amd64": "fbf16c540c4c167fd0b55da15e52cd62ee47a36bdb54e3092583699eff301ef7",
    "windows/arm64": "b5c83ab9c836e89ebbe779902495565903b9eddf98688c7bf4af8898693c087e",
}
ARCHIVE_SHA256 = {
    "darwin/amd64": "873f0917472d1e297c308e9498462fe1b3275a1cc77ee114fe8ad90bb34d140c",
    "darwin/arm64": "987fc1467df0930915e799af3fc0fa815ecc988e4b9c16cecf9bc8834f676906",
    "linux/amd64": "d9d3993ab5dc9ed8102f70a4d9247dee07a48ca578d02dd60ec1cd5f116ea1f7",
    "linux/arm64": "23e590a61f4f0327edc124863fbd982a7eee7bdb3381266fa93a7706d0370659",
    "windows/amd64": "4a66433bced0035e8ab9bbb74d102b470cb30aa2e9df464c96e3c33df55f4869",
    "windows/arm64": "b842faddb7904d6445e00547ff8c43ebdab6860d57679c465e32cbec60e598ca",
}


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def verify_binary(binary, version, target, env, revision=None):
    info = json.loads(subprocess.check_output(
        ["go", "version", "-m", "-json", binary], text=True, env=env, timeout=15,
    ))
    settings = {item["Key"]: item.get("Value") for item in info["Settings"]}
    actual_target = f'{settings.get("GOOS")}/{settings.get("GOARCH")}'
    main = info["Main"]
    require((info["Path"], main["Path"], main["Version"], actual_target) ==
            (PACKAGE, MODULE, version, target), f"Unexpected Go build info for {binary}: {info}")
    if revision:
        require(settings.get("vcs.revision") == revision and settings.get("vcs.modified") == "false",
                f"Unexpected source revision for {binary}: {settings}")

    (binary.parent / "clean.txt").write_bytes(b"GitHub\r\n")
    (binary.parent / "typo.txt").write_bytes(b"gIt HuB\r\n")
    cases = [
        (["--version"], 0, f"typolice {version}"),
        (["--prose", "--fail-on=review", "--file", "clean.txt"], 0, "No typos found."),
        (["--prose", "--fail-on=review", "--file", "typo.txt"], 2,
         "Typo: gIt HuB, Preferred: GitHub\nTotal typos found:  1"),
    ]
    for arguments, expected_status, expected_stdout in cases:
        result = subprocess.run([binary, *arguments], cwd=binary.parent, env=env,
                                capture_output=True, text=True, timeout=15)
        require((result.returncode, result.stdout.rstrip("\n"), result.stderr) ==
                (expected_status, expected_stdout, ""),
                f"{binary} {arguments}: exit {result.returncode}, "
                f"stdout {result.stdout!r}, stderr {result.stderr!r}")


def download(base_url, asset, env, expected_digest=None):
    subprocess.run(["curl", "--fail", "--silent", "--show-error", "--location",
                    "--proto", "=https", "--proto-redir", "=https", "--max-time", "90",
                    "--output", asset, f"{base_url}/{asset.name}"],
                   env=env, timeout=100, check=True)
    if expected_digest:
        digest = hashlib.sha256(asset.read_bytes()).hexdigest()
        require(digest == expected_digest, f"Unexpected SHA-256 for {asset.name}: {digest}")


def extract_binary(archive, member_name, binary):
    if archive.suffix == ".zip":
        with zipfile.ZipFile(archive) as contents:
            member = contents.getinfo(member_name)
            binary.write_bytes(contents.read(member))
            if os.name != "nt":
                binary.chmod((member.external_attr >> 16) & 0o777)
    else:
        with tarfile.open(archive, "r:gz") as contents:
            member = contents.getmember(member_name)
            require(member.isfile(), f"{member_name} is not a file in {archive.name}")
            with contents.extractfile(member) as stream:
                binary.write_bytes(stream.read())
            binary.chmod(member.mode & 0o777)


def verify_archive(directory, target, executable, env):
    system, arch = target.split("/")
    extension = "zip" if system == "windows" else "tar.gz"
    archive = directory / f"typolice_{TAG[1:]}_{system}_{arch}.{extension}"
    bundle = directory / "attestation.json"
    url = f"https://github.com/{REPO}/releases/download/{TAG}"
    download(url, archive, env, ARCHIVE_SHA256[target])
    download(url, bundle, env)

    gh_system = "macOS" if system == "darwin" else system
    gh_stem = f"gh_{GH_VERSION}_{gh_system}_{arch}"
    gh_extension = "tar.gz" if system == "linux" else "zip"
    gh_archive = directory / f"{gh_stem}.{gh_extension}"
    gh = directory / ("gh.exe" if system == "windows" else "gh")
    member = f"bin/{gh.name}" if system == "windows" else f"{gh_stem}/bin/{gh.name}"
    download(f"https://github.com/cli/cli/releases/download/v{GH_VERSION}",
             gh_archive, env, GH_SHA256[target])
    extract_binary(gh_archive, member, gh)
    subprocess.run([
        gh, "attestation", "verify", archive, "--repo", REPO, "--bundle", bundle,
        "--deny-self-hosted-runners", "--signer-workflow", f"{REPO}/.github/workflows/release.yml",
        "--source-ref", f"refs/tags/{TAG}", "--source-digest", COMMIT,
    ], env=env, timeout=90, check=True)

    binary = directory / executable
    extract_binary(archive, executable, binary)
    verify_binary(binary, TAG, target, env, COMMIT)
    print(f"PASS {archive.name}: {TAG} ({target})", flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("target", choices=ARCHIVE_SHA256)
    target = parser.parse_args().target

    with tempfile.TemporaryDirectory(prefix="typolice-install-") as temporary:
        work = Path(temporary)
        env = os.environ.copy()
        env.update(GOENV="off", GOAUTH="off", GOFLAGS="", GOWORK="off", GOTOOLCHAIN="local", CGO_ENABLED="0",
                   GOPROXY="https://proxy.golang.org", GOSUMDB="sum.golang.org",
                   GOPRIVATE="", GONOPROXY="none", GONOSUMDB="none", GOINSECURE="",
                   GH_CONFIG_DIR=str(work / "gh"), GH_PROMPT_DISABLED="1")
        env.pop("GH_TOKEN", None)
        env.pop("GITHUB_TOKEN", None)
        system, arch = subprocess.check_output(
            ["go", "env", "GOHOSTOS", "GOHOSTARCH"], env=env, text=True, timeout=15,
        ).split()
        require(f"{system}/{arch}" == target, f"Expected a native {target} runner, got {system}/{arch}")
        env.update(GOOS=system, GOARCH=arch)
        executable = "typolice.exe" if system == "windows" else "typolice"

        archive = work / "archive"
        archive.mkdir()
        verify_archive(archive, target, executable, env)

        for query, version in [(TAG, TAG), ("latest", LATEST)]:
            install = work / query
            install.mkdir()
            bin_dir = install / "bin"
            clean_env = dict(env, GOBIN=str(bin_dir), GOMODCACHE=str(install / "modules"),
                             GOCACHE=str(install / "build"))
            subprocess.run(["go", "install", f"{PACKAGE}@{query}"], cwd=install, env=clean_env,
                           timeout=240, check=True)
            verify_binary(bin_dir / executable, version, target, clean_env)
            print(f"PASS go install @{query}: {version} ({target})", flush=True)


if __name__ == "__main__":
    main()
