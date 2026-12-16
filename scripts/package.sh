#!/usr/bin/env bash
set -euo pipefail
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
mkdir -p dist
for os in linux darwin windows; do
  for arch in amd64 arm64; do
    name="omniquota-$os-$arch"
    dir="$out/$name"
    mkdir "$dir"
    cp -R LICENSE README.md docs "$dir/"
    binary=omniquota
    if [[ $os == windows ]]; then binary=omniquota.exe; fi
    CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -o "$dir/$binary" ./cmd/omniquota
    if [[ $os == windows ]]; then
      (cd "$out" && zip -qr "$name.zip" "$name")
    else
      tar -C "$out" -czf "$out/$name.tar.gz" "$name"
    fi
  done
done
tag="omniquota:$(git rev-parse --short HEAD)"
docker build --platform linux/amd64 -t "$tag" .
docker save "$tag" | gzip > "$out/omniquota-docker-linux-amd64.tar.gz"
(cd "$out" && shasum -a 256 ./*.zip ./*.tar.gz > SHA256SUMS)
cp "$out"/*.zip "$out"/*.tar.gz "$out/SHA256SUMS" dist/
