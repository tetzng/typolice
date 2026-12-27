# Install typolice

## Pick a build

| Source | What to expect |
| --- | --- |
| [v0.3.0](v0.3.0.md) | Adds a stream limit and protects file metadata during corrections. |
| `@latest` | The version Go selects from published modules. It resolved to v0.3.0 on 2026-12-27 and can change. |
| A source checkout | The selected revision. See the [changelog](../CHANGELOG.md). |
| [v0.2.0](v0.2.0.md) | See [upgrading to v0.3.0](v0.3.0.md#upgrading-from-v020). |
| [v0.1.0](v0.1.0.md) | See [upgrading to v0.2.0](v0.2.0.md#upgrading-from-v010) before using new settings. |
| v0.0.2 and earlier | A single text argument and the original dictionary API. See [migration](migration.md). |

## Install the release

Use the [README](../README.md#install-typolice) to check the version and
download link. In a release archive, keep the guides beside the README.

With [Go](https://go.dev/doc/install) 1.26.0 or newer, run

```sh
go install github.com/tetzng/typolice/cmd/typolice@v0.3.0
go env GOBIN GOPATH
```

Add the directory named by `GOBIN` to your shell's search path.
If it is empty, Go installs to the `bin` directory under the first
`GOPATH` entry. Use `command -v typolice` in a POSIX shell or
`Get-Command typolice` in PowerShell. Run `typolice --version` and
check for `typolice v0.3.0`.

## Run from source

Install [Go](https://go.dev/doc/install) 1.26.0 or newer. From a checkout
of [tetzng/typolice](https://github.com/tetzng/typolice), run the CLI directly.

```sh
go run ./cmd/typolice --prose "Try Github"
```

For repeated checks, build once.

```sh
go build -o ./typolice ./cmd/typolice
./typolice --version
./typolice --prose "Try Github"
```

On Windows, use `go build -o typolice.exe ./cmd/typolice` and invoke
`.\typolice.exe` in PowerShell.

## Install from a checkout

```sh
go install ./cmd/typolice
go env GOBIN GOPATH
```

The development CLI prints `typolice` followed by the version supplied
at link time, the Go module version, or `dev` if neither is available.
A local build can include a Go pseudo-version and a modified-source marker.

## Identify a published build

```sh
go install github.com/tetzng/typolice/cmd/typolice@latest
go version -m "$(command -v typolice)"
```

The second command prints the module name and version on the `mod` line.
In PowerShell use `go version -m (Get-Command typolice).Source`.
This also identifies older builds such as v0.0.2, which treat
`--version` as input text.

Installing different builds to the same directory replaces the command.
To compare them, set a different absolute `GOBIN` for each installation.

## Archives

Use the [release guide](release.md) to verify a package before running it.
Keep `docs/` beside the README when unpacking. The v0.2.0 archives contain
pre-publication guides that still show v0.1.0 in install commands. To install
v0.2.0 with Go, use `go install github.com/tetzng/typolice/cmd/typolice@v0.2.0`.
For v0.3.0, follow the bundled README. Its installation and API guides
still show v0.2.0, and its changelog still labels v0.3.0 as unreleased.

The macOS build does not include Apple Developer ID signing or notarization.
Even after you verify the archive signature, macOS may block the binary.
If it cannot open, see
[Apple’s guidance](https://support.apple.com/en-us/102445) and
[build from a trusted checkout](#run-from-source).
