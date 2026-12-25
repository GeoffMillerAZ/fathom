#!/usr/bin/env bash
# LP2-69d: build the four fathom-lang binaries, the wheels and the npm tarballs from this checkout.
# usage: build.sh OUTDIR   (writes OUTDIR/bin and OUTDIR/archives)
# The archives are for this proof only and are never published, so their notices file is a placeholder.
set -euo pipefail
cd "$(dirname "$0")/../../../.."
out="$1"
mkdir -p "$out/bin" "$out/archives"
for os in darwin linux; do
  for arch in amd64 arm64; do
    CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -o "$out/bin/fathom-lang_${os}_${arch}" ./cmd/fathom-lang
  done
done
printf 'Proof build, not for distribution. No third-party notices are included.\n' >"$out/notices.txt"
go run ./cmd/langdist -bin "$out/bin" -version 0.0.0 -out "$out/archives" -notice "$out/notices.txt" -npm-name fathom-lang-proof
