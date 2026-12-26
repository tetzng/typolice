# Security policy

## Report a vulnerability

[Report vulnerabilities privately on GitHub](https://github.com/tetzng/typolice/security/advisories/new).
Keep the details out of public issues and pull requests.

Include the typolice version or commit, Go version, operating system, impact, and steps to reproduce.
Use a small synthetic example. Remove credentials, private text, and confidential dictionary entries.

## Supported Go versions

Use the latest patch release of a [Go version supported by the Go team](https://go.dev/doc/devel/release#policy).
The minimum in `go.mod` sets the build requirement. [CI](https://github.com/tetzng/typolice/blob/main/.github/workflows/ci.yml) checks one pinned Go version.
