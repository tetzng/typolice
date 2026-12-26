# Install typolice

## Pick a build

| Source | What to expect |
| --- | --- |
| A checkout of this revision | The CLI, Go API and examples in these guides. |
| The published v0.0.2 module | A single text argument and the original dictionary API. No flag parser. |
| `@latest` | The version Go selects from published modules. Check the version before using these guides. |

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

Add the directory named by `GOBIN` to your shell's search path.
If it is empty, Go installs to the `bin` directory under the first
`GOPATH` entry. Use `command -v typolice` in a POSIX shell or
`Get-Command typolice` in PowerShell to find the executable.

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
The version observed during preparation of these guides was v0.0.2.
To reproduce its behavior, specify `@v0.0.2` explicitly.

That version reads only the first argument, including a string such as
`--version`. It can print `No typos found.` even when later arguments
contain typos. Pass one quoted sentence, for example `typolice "Try Github"`.
To use the [quickstart](quickstart.md), install from a checkout.

Installing different builds to the same directory replaces the command.
To compare them, set a different absolute `GOBIN` for each installation.

## Archives

Use the [release guide](release.md) to verify a package before running it.
Keep `docs/` beside the README when unpacking. A rehearsal build has no
public download or trusted release signature.

The macOS build does not include Apple Developer ID signing or notarization.
An archive signature and a successful Homebrew installation do not confirm
that macOS will launch the binary. If it cannot open, see
[Apple’s guidance](https://support.apple.com/en-us/102445) and
[build from a trusted checkout](#run-from-source).
