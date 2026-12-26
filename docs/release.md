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
Each archive must contain one executable and exact copies of `LICENSE`,
`README.md`, `SECURITY.md`, `CONTRIBUTING.md`, `CHANGELOG.md`, `THIRD_PARTY_NOTICES.txt`, and every `docs/*.md`
file. Keep the `docs/` directory when you extract the archive so relative links
work. The checker rejects missing, extra, duplicate, and non-file entries.

The checker verifies each executable's package, OS, architecture, and Git
revision. It compares dependency versions in each binary and SBOM with `go.mod`.
This assumes the CLI links every required module on all targets.

The checker runs the host binary with its bundled dictionary in a temporary
directory. Repeat on native runners to exercise all six targets. A dirty checkout
can include uncommitted changes even when the recorded Git revision matches.

## Inspect the Homebrew cask

The [cask](https://goreleaser.com/customization/homebrew_casks/) uses a proposed
tap name, `tetzng/homebrew-tap`. Both publishing and cask uploads are disabled.
The check compares each macOS and Linux URL and digest with the local archive.
If Ruby is available, run `ruby -c dist/homebrew/Casks/typolice.rb`.
Snapshot URLs have no published assets. Do not install this preview with Homebrew.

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
the archives, SBOMs, metadata, checksum manifest, and proposed cask.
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
Use separate clones for `v0.1.0-rc.1` and `v0.1.0`. Do not push either
tag. Keep GitHub tokens and release credentials out of this environment.

The following commands use cached dependencies and local tools. Start
with an empty `dist/` and set `tag` to the exact local tag. GoReleaser
needs a repository URL for metadata. The command supplies an unusable
local URL and disables Git transports for the build.

```sh
export GOPROXY=off GOTOOLCHAIN=local SYFT_CHECK_FOR_APP_UPDATE=false
make licenses
goreleaser check
GIT_ALLOW_PROTOCOL= GIT_CONFIG_COUNT=2 \
  GIT_CONFIG_KEY_0=remote.origin.url GIT_CONFIG_VALUE_0=file:///dev/null/typolice.git \
  GIT_CONFIG_KEY_1=remote.origin.pushurl GIT_CONFIG_VALUE_1=/dev/null \
  goreleaser release --skip=publish,announce,sign
python3 scripts/check-release.py --version "$tag" --sign-local
python3 scripts/check-release.py --version "$tag" --verify-local
python3 scripts/test-release.py
ruby -c dist/homebrew/Casks/typolice.rb
```

Require a clean source tree, matching tag, commit, package and module
version for each executable. Check the host CLI version and a real
dictionary lookup before accepting the build. Inspect the output and
the local evidence in each clone. Use `--snapshot` only for the earlier
packaging test. It skips release validation and changes the version.

## Check an approved release

1. Use a clean tagged checkout. Sign the SHA-256 manifest with the approved
   release identity and produce [build provenance](https://docs.github.com/en/actions/how-tos/secure-your-work/use-artifact-attestations/use-artifact-attestations)
   for each archive in the release workflow.
2. Download the published artifacts into a fresh directory. Verify the manifest
   signature against the expected identity before checking the file digests.
   Run `gh attestation verify "$archive" -R tetzng/typolice` for each archive.
   Confirm the expected workflow, tag, and source commit in the verified result.
3. Install each archive on its target OS and architecture. Run
   `typolice --text "Chat GPT"` outside the checkout and expect `Preferred: ChatGPT`.
4. On a clean Homebrew runner, install the published cask from the confirmed tap.
   Repeat the CLI check and record the version, platform, and workflow run.

## Approve a release

A pull request or a merge to the default branch must never publish a release.
Before pushing any remote tag, including an RC, obtain explicit approval
for the version, full commit ID, completed checks, unverified targets,
destinations and planned operations. Include build signatures, release
assets, the tap and any repository changes as separate items. Keep the
candidate private until then. Any change to that commit requires a fresh
rehearsal and approval.

Use the [v0.1.0 notes](v0.1.0.md) and [migration guide](migration.md)
when preparing the release. Check that the version, toolchain, commands
and package list match the exact candidate.

## Recover from a failure

- Before publication, keep failed build logs, identify the failing step,
  and start again in a fresh directory. Preserve prior evidence.
- If a remote tag exists, verify its target. Never move an existing
  release tag. Inspect any draft and uploaded assets before retrying.
- If verification fails after publication, stop further distribution.
  Preserve the evidence, notify maintainers privately for security issues,
  and direct users to the last verified version. Review a fix and release
  a new patch version. Never replace binaries under an existing version.
- If a tap or module proxy update lags behind the release, check it
  independently. Use the verified archive in the meantime. Preserve the
  prior cask until the new download, digest and installation pass.

## Patch and stability policy

For v0.1.x, prefer narrowly scoped fixes for crashes, incorrect results,
security, packaging and documentation. Add a regression case and list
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
