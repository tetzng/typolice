#!/bin/sh
set -eu

goroot=$(go env GOROOT)
printf 'Go runtime and standard library\n\n'
cat "$goroot/LICENSE"

packages=$(go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}{{end}}{{end}}' ./cmd/typolice)
modules=$(printf '%s\n' "$packages" | LC_ALL=C sort -u)
for module in $modules; do
    name=$(go list -m "$module")
    dir=$(go list -m -f '{{.Dir}}' "$module")
    printf '\n%s\n\n' "$name"
    cat "${dir:?Run go mod download first}/LICENSE"
done
