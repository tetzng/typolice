# Rehearse a release

Run these commands in a trusted checkout with an empty or absent `dist/`.
Use Go 1.26.0 or newer with Git metadata enabled, GoReleaser 2.12.7,
Syft 1.38.2, and Python 3.9 or newer.
The [SBOM configuration](https://goreleaser.com/customization/sbom/) uses Syft.
Keep credentials out of the rehearsal. For offline use, cache Go dependencies
and install the tools in advance.

```sh
export GOPROXY=off GOTOOLCHAIN=local
make licenses
goreleaser check
SYFT_CHECK_FOR_APP_UPDATE=false goreleaser release --snapshot --skip=sign
python3 scripts/check-release.py
```

Expect six verified archives and one successful run on the host. The checker
compares the SHA-256 manifest with the archives and their SPDX inventories.
Each archive must contain one executable, the README, the changelog,
`LICENSE`, `SECURITY.md`, `CONTRIBUTING.md`, `THIRD_PARTY_NOTICES.txt`
and every `docs/*.md` file. Keep the `docs/`
directory when extracting the archive so relative links work. The checker
rejects missing, extra, duplicate and non-file entries.

Keep the repository examples pinned to the published release. GoReleaser
prepares the archive documents under `.release/` before building. For
releases and RCs, the README, installation guide, quickstart, Go API and
integration examples use the packaged tag. The example workflow checks
out the full commit ID. Historical examples and dated observations of
`@latest` stay unchanged.

Prepare the next changelog entry as `## vX.Y.Z (unreleased)`. The bundled
heading uses the exact release or RC tag. A missing or mismatched entry
stops packaging. Date the repository entry only after publication.
Snapshots keep the original documents. The checker
reconstructs the expected files from the checkout and compares every byte
with the contents of each archive before signing.

The checker verifies each executable's package, OS, architecture, and Git
revision. It compares dependency versions in each binary and SBOM with `go.mod`.
This assumes the CLI links every required module on all targets.

The checker runs the host binary with its bundled dictionary in a temporary
directory. Repeat on native runners to exercise all six targets. A dirty checkout
can include uncommitted changes even when the recorded Git revision matches.

## Rehearse signing offline

Use OpenSSL 3 or newer with a disposable P-256 key. Run the signing step once per snapshot.
The checker leaves the public key, signature, and `build.json` in
`dist/local-evidence/`. It discards the private key.

```sh
python3 scripts/check-release.py --sign-local
python3 scripts/check-release.py --verify-local
python3 scripts/test-release.py
```

Inspect `build.json` for the build host, Go toolchain, version, source revision,
and the Go compiler's modified flag. The record includes SHA-256 digests of
the archives, SBOMs, metadata, and checksum manifest.
Verification compares the signed record with the local snapshot before the
host binary runs.
The tests use a copy of the snapshot.

Keep this evidence local. Anyone can replace the public key and sign a new
record. This rehearsal provides no trusted identity or GitHub or SLSA provenance.

## Rehearse an exact candidate privately

CI builds from source and checks the version, standard input and a clean
name on all six target platforms. The [hosted runners](https://docs.github.com/en/actions/reference/runners/github-hosted-runners)
use each target's OS and architecture. These tests use a local build
marked `ci`. Check the packaged executables separately.

Use a fresh local clone of the approved source candidate with no push
destination. Verify the full commit ID, ensure the candidate tag does
not exist, and create an annotated tag **only in that disposable clone**.
Use separate clones for the candidate and final tags. Do not push either
tag. Keep GitHub tokens and release credentials out of this environment.

Use a fresh Go module cache for each tag. Building the same commit before
tagging it can leave an earlier pseudo-version in the cache. Even a fresh
Git checkout can then produce the wrong module version. Keep the original
cache as a local file proxy for dependencies and check the embedded version
before accepting the archives.

The following commands use cached dependencies and local tools. Start
with an empty `dist/` and set `tag` to the exact local tag. GoReleaser
needs a repository URL for metadata. The command supplies an unusable
local URL and disables Git transports for the build.

```sh
set -eu
export GOTOOLCHAIN=local SYFT_CHECK_FOR_APP_UPDATE=false
cache=$(go env GOMODCACHE)
proxy=$(python3 -c 'from pathlib import Path; import sys; print(Path(sys.argv[1], "cache/download").as_uri())' "$cache")
GOMODCACHE=$(mktemp -d)
export GOMODCACHE
GOPROXY="$proxy" GONOPROXY=none go mod download
export GOPROXY=off
make licenses
goreleaser check
GIT_ALLOW_PROTOCOL= GIT_CONFIG_COUNT=2 \
  GIT_CONFIG_KEY_0=remote.origin.url GIT_CONFIG_VALUE_0=file:///dev/null/typolice.git \
  GIT_CONFIG_KEY_1=remote.origin.pushurl GIT_CONFIG_VALUE_1=/dev/null \
  goreleaser release --skip=publish,announce,sign
python3 scripts/check-release.py --version "$tag" --sign-local
python3 scripts/check-release.py --version "$tag" --verify-local
python3 scripts/test-release.py
```

Require a clean source tree, matching tag, commit, package and module
version for each executable. Check the host CLI version and a real
dictionary lookup before accepting the build. Inspect the output and
the local evidence in each clone. Use `--snapshot` only for the earlier
packaging test. It skips release validation and changes the version.

## Publish after approval

The [release workflow](https://github.com/tetzng/typolice/blob/main/.github/workflows/release.yml)
and `scripts/verify-download.sh` target v0.3.0. The confirmation string
is `publish-v0.3.0`. For future releases update both pins, the
confirmation string and release notes in a reviewed pull request.
Keep existing tags and published assets intact.
The workflow only accepts a manual dispatch on the approved tag. It
requires successful CI and Accuracy push runs on main for the same
commit, the full reviewed commit ID and an explicit confirmation. Never use the workflow
to rehearse a candidate.

1. Complete both private rehearsals. Record the commit, checks, remaining
   platform tests and requested publication destinations. Obtain approval
   for the exact operations, including creation of the remote tag.
2. Check that the approved commit still heads `main`, the tag is unused
   and no draft or release exists. Create a signed annotated tag
   at that commit and push just that tag to `tetzng/typolice`.
3. Dispatch `release.yml` on the tag using `gh workflow run release.yml
   --ref "$tag"` with `approved_commit` set to the approved full commit
   ID and `confirmation` set to the reviewed confirmation string. The job
   needs permission to write release assets, obtain an OIDC token and
   write attestations. If access is missing, stop and request permission.
4. Inspect both jobs. The build runs GoReleaser without publishing.
   [GitHub attestations](https://docs.github.com/en/actions/how-tos/secure-your-work/use-artifact-attestations/use-artifact-attestations)
   then sign build provenance covering six archives, their six SPDX files,
   the checksum manifest and build metadata. This step records public
   evidence even if release creation later fails.
5. After signature verification, the workflow creates the release with
   the prepared notes, publishes the files and attestation
   bundle, downloads them into an empty directory and verifies them again.
   It installs the pinned module with empty Go caches on Linux amd64.
   If public module resolution lags, repeat the installation separately.
   Do not rerun publication to retry a post-release check.

## Verify a download

Use a separate trusted checkout at the approved tag with Git history,
Go, Bash, Python and GitHub CLI 2.108.0. Each release defines its own set
of signed files. For [v0.2.0](v0.2.0.md) and [v0.1.0](v0.1.0.md), use
the verifier from the corresponding tag. The v0.1.0 verifier checks all
15 original subjects. Set `tag` and `approved_commit` from the
approved release record independently of the downloads. From the checkout
root, run

```sh
assets=$(mktemp -d)
gh release download "$tag" --repo tetzng/typolice --dir "$assets"
bash scripts/verify-download.sh "$approved_commit" "$assets"
```

The script verifies each expected file with the
[GitHub CLI](https://cli.github.com/manual/gh_attestation_verify),
requiring a hosted runner and the expected repository, workflow,
tag and commit. It compares the signed manifest with each archive and
SBOM, checks the module and documents, and runs the matching host
executable. Stop on any error. Keep the bundle and logs for investigation.

Repeat on Linux, macOS and Windows for amd64 and arm64. On Windows use
Git Bash for the verifier, then run the extracted `typolice.exe` in a
clean directory. Check `--version`, a clean file and a known spelling
variant. Verify both the pinned Go install and `@latest` with a fresh
`GOBIN` and empty caches. Compare `go version -m` with the intended
module version. Record each platform and installation path separately.

## Check a published release on six hosts

Run [Verify published installs](https://github.com/tetzng/typolice/blob/main/.github/workflows/verify-install.yml)
from the Actions tab. The workflow has read access and cannot publish a release.
Each host checks its archive digest and signed provenance before running the
binary. It installs the pinned Go module and `@latest` in separate empty caches.
Each path must report the expected version and pass clean and misspelled inputs.

After a new release, update the tag, commit, expected latest version and archive
digests in `scripts/verify-install.py` using the verified release record.
Changing this script or its workflow runs all six checks on the pull request.
To repeat one check locally, run `python3 scripts/verify-install.py darwin/arm64`
on an Apple silicon Mac, or substitute your host's Go OS and architecture.

## Approve a release

A pull request or a merge to the default branch must never publish a release.
Before pushing any remote tag, including an RC, obtain explicit approval
for the version, full commit ID, completed checks, unverified targets,
destinations and planned operations. Include build signatures, release
assets and any repository changes as separate items. Keep the
candidate private until then. Any change to that commit requires a fresh
rehearsal and approval.

Check that the release notes and [migration guide](migration.md) match
the candidate's version, toolchain, commands and package list.
Use absolute links in the release notes. GitHub resolves relative links
from the repository root on the release page, even for a file in `docs/`.
Check the links on the published page.

## Recover from a failure

- Before publication, keep failed build logs, identify the failing step,
  and start again in a fresh directory. Preserve prior evidence.
- If a remote tag exists, verify its target. Never move an existing
  release tag. Inspect any draft and uploaded assets before retrying.
- If verification fails after publication, stop further distribution.
  Preserve the evidence, notify maintainers privately for security issues,
  and direct users to the last verified version. Review a fix and release
  a new patch version. Never replace binaries under an existing version.
- If a module proxy update lags behind the release, check it
  independently. Use the verified archive in the meantime.

## Patch and stability policy

For v0.1.x, v0.2.x and v0.3.x, prefer narrow fixes for crashes, incorrect
results, security, packaging and documentation. Add a regression case and list
changes to findings or exit behavior. Keep flag meanings, configuration
fields and public Go signatures compatible. Put new behavior behind an
explicit option or plan it for a later minor version.

Before v1.0.0, confirm the following with downstream examples.

- CLI flags, position units, JSON fields, exit codes and redaction have
  stable contracts and a tested deprecation path.
- Configuration and dictionary formats have versioning or migration
  rules, tested precedence and actionable failures for invalid input.
- Public Go APIs have examples for errors, concurrency and ownership.
  Compare exported signatures and compile existing clients on supported Go
  versions.
- Verify correction safety, performance budgets, reproducible packaging,
  signed provenance and installation on every supported target.
