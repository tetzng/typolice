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
`README.md`, `SECURITY.md`, `THIRD_PARTY_NOTICES.txt`, and every `docs/*.md`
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
