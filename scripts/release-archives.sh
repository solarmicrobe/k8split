#!/bin/sh
set -eu

export CGO_ENABLED=0 TZ=UTC
version=$(go list -m -f '{{.Version}}' go@latest)
export GOTOOLCHAIN="go$version"
go version
mkdir -p bin
stage=$(mktemp -d bin/archives.XXXXXXXX)
trap 'rm -rf "$stage"' EXIT

for platform in darwin_arm64 darwin_amd64 linux_arm64 linux_amd64; do
    GOOS=${platform%_*} GOARCH=${platform#*_} go build -trimpath -buildvcs=false -o "$stage/k8split" .
    # Normalize ZIP metadata so rebuilding identical binaries preserves checksums.
    chmod 0755 "$stage/k8split"
    touch -t 200001010000 "$stage/k8split"
    zip -qXj "$stage/k8split_$platform.zip" "$stage/k8split"
done

(cd "$stage" && shasum -a 256 k8split_*.zip > checksums.txt)
mkdir -p bin/release
mv "$stage"/*.zip "$stage/checksums.txt" bin/release/
cat bin/release/checksums.txt
