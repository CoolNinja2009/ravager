#!/usr/bin/env bash
# Builds the release archives of the six targets into dist/, with the license texts and SHA256SUMS.
#   bash tools/package.sh <version>
set -euo pipefail
version=${1:?usage: package.sh <version>}
cd "$(dirname "$0")/.."
mkdir -p dist
if [ -n "$(ls -A dist)" ]; then echo "dist is not empty" >&2; exit 1; fi
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# The program contains the Go runtime and these modules, so each archive has their license texts.
mkdir "$work/licenses"
go mod download
go run ./tools/getmodels
cp LICENSE NOTICE.md README.md "$work/"
cp docs/usage.md "$work/USAGE.md"
cp "$(go env GOROOT)/LICENSE" "$work/licenses/go.txt"
cp "$(go list -m -f '{{.Dir}}' golang.org/x/sys)/LICENSE" "$work/licenses/golang.org-x-sys.txt"
yaml=$(go list -m -f '{{.Dir}}' gopkg.in/yaml.v3)
cat "$yaml/LICENSE" "$yaml/NOTICE" > "$work/licenses/yaml.v3.txt"

for target in windows/amd64 windows/arm64 darwin/amd64 darwin/arm64 linux/amd64 linux/arm64; do
  os=${target%/*} arch=${target#*/}
  name="ravager-$version-$os-$arch"
  mkdir "$work/$name"
  cp -r "$work/LICENSE" "$work/NOTICE.md" "$work/README.md" "$work/USAGE.md" "$work/licenses" "$work/$name/"
  exe=ravager
  if [ "$os" = windows ]; then exe=ravager.exe; fi
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags="-s -w -X ravager/internal/engine.Version=$version" -o "$work/$name/$exe" ./cmd/ravager
  if [ "$os" = windows ]; then
    (cd "$work" && zip -qr - "$name") > "dist/$name.zip"
  else
    tar -C "$work" -czf "dist/$name.tar.gz" "$name"
  fi
  echo "ok   $name"
done
(cd dist && sha256sum ravager-* > SHA256SUMS)
