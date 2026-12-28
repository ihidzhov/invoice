#!/bin/sh
# Collects the licenses of the fonts and Go modules in the release programs.
# Run it after changing dependencies.
set -eu
cd "$(dirname "$0")/.."
target=web/static/vendor/LICENSE-third-party
modules=$(for system in windows darwin linux; do
  CGO_ENABLED=0 GOOS=$system go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}{{end}}' ./cmd/fastinvoice
done | sort -u)
{
  echo "FastInvoice includes the following fonts and libraries. Tabler and Tabler Icons have separate license files."
  printf '\n%s\n\n' "==== Go standard library ===="
  cat "$(go env GOROOT)/LICENSE"
  echo "$modules" | while IFS='|' read -r name version folder; do
    [ -n "$name" ] || continue
    for file in "$folder"/LICENSE*; do
      printf '\n%s\n\n' "==== $name $version: $(basename "$file") ===="
      cat "$file"
    done
  done
} > "$target"
