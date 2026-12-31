#!/bin/sh
# Prints the licenses of everything that is compiled into the Windows programs.
set -e
cd "$(dirname "$0")/../.."
export GOOS=windows GOARCH=amd64
echo "GoShare for Windows contains the following."
{
	printf 'Go %s\n' "$(go env GOROOT)"
	go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' ./cmd/... | sort -u
} | while read -r name dir; do
	find "$dir" -maxdepth 2 -name 'LICENSE*' -not -name '*.go' | sort | while read -r file; do
		printf '\n\n---- %s%s ----\n\n' "$name" "$(dirname "${file#"$dir"}" | sed 's|^/$||')"
		cat "$file"
	done
done
