#!/bin/bash
# Build on ARM64 with the HarmonyOS Go toolchain, or cross-build on Linux.
set -euo pipefail
cd "$(dirname "$0")/.."
out=$PWD/dist
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$out/bin" "$out/libexec" "$out/licenses"
url=https://codeload.github.com/hqzing/ohos-selfsign/tar.gz/refs/tags/v3.1.1
curl -fsSL --retry 3 "$url" -o "$tmp/tool.tar.gz"
echo "f784f201b23dd8446edefdbccfd1a284a43af4fc23895674c28232fd62b1bb5f  $tmp/tool.tar.gz" | sha256sum -c -
tar -xzf "$tmp/tool.tar.gz" -C "$tmp" ohos-selfsign-3.1.1/{selfsign.go,LICENSE}
cp "$tmp/ohos-selfsign-3.1.1/LICENSE" "$out/licenses/ohos-selfsign.txt"
license="$(go env GOROOT)/LICENSE"
if [ ! -f "$license" ]; then license="$(go env GOROOT)/../LICENSE"; fi
cp "$license" "$out/licenses/Go.txt"
for dep in github.com/andybalholm/brotli github.com/ulikunitz/xz; do
  module=$(go list -m -f '{{.Dir}}' "$dep")
  cp "$module/LICENSE" "$out/licenses/${dep##*/}.txt"
done
export CGO_ENABLED=0
opts=(-trimpath -ldflags='-s -w -buildid=' -buildvcs=false)
tool="$tmp/ohos-selfsign-3.1.1/selfsign.go"
go build "${opts[@]}" -o "$tmp/sign" "$tool"
export GOOS=linux GOARCH=arm64
go build "${opts[@]}" -o "$out/libexec/hg-sign" "$tool"
go build "${opts[@]}" -o "$out/bin/harmonyget" .
for file in "$out/bin/harmonyget" "$out/libexec/hg-sign"; do
  if ! "$tmp/sign" --check "$file" >/dev/null 2>&1; then "$tmp/sign" "$file"; fi
  "$tmp/sign" --check "$file"
done
