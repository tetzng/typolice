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
TAG = "v0.3.0"
COMMIT = "1281057464238baf9e8cc832f69a9874efd235ab"
# Update the expected @latest version once the next release is public.
LATEST = "v0.3.0"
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
    "darwin/amd64": "1846b3faf893adfdbb58efc9f05109f61d9a9f8696c518c5a4b73b5b1a2ed6ca",
    "darwin/arm64": "33b518483730809d7ee76de5ae9238c7f0987f0cc3ee7b9508c9e62d235d7216",
    "linux/amd64": "5545471e968ac31337a280717c575cb22eabd5f39c6c927c7bdafc322ed662f3",
    "linux/arm64": "403876ae47df6c25be0a982528404e041e5c07d3881bddbc757c4e07bcf392e0",
    "windows/amd64": "d6e729af8ba96f122b91f50cbf49f05cd0a9a8f2c614013bac533f5d5c212725",
    "windows/arm64": "19f0c1d2df32329ebb52705a97d3eb16c79d332b7df55b7eb891af9942cea877",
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
