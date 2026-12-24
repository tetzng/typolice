#!/bin/sh
set -eu

goroot=$(go env GOROOT)
printf 'Go runtime and standard library\n\n'
cat "$goroot/LICENSE"

modules=$(go list -m -f '{{if not .Main}}{{.Path}}{{end}}' all)
for module in $modules; do
    name=$(go list -m "$module")
    dir=$(go list -m -f '{{.Dir}}' "$module")
    printf '\n%s\n\n' "$name"
    cat "${dir:?Run go mod download first}/LICENSE"
done
