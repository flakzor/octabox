#!/bin/sh
# Experimental only: builds the amd64 core, NOT an Ubuntu panel or .deb.
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
SRC=${CORE_SOURCE:?Set CORE_SOURCE to the patched sing-box-extended source directory}
GO=${GO:-go}
CC=${CC:-clang-22}
CXX=${CXX:-clang++-22}
OUT=${OUT:-$ROOT/build/sing-box-ubuntu-amd64}
mkdir -p "$(dirname "$OUT")" "$ROOT/build/ubuntu-go-tmp"
# local-stats patch must already be applied, as in the 0.12.0 source archive.
grep -q 'startLocalStats' "$SRC/experimental/v2rayapi/server.go" || {
  echo 'Patched local-stats source not detected; check CORE_SOURCE.' >&2; exit 1;
}
export GOOS=linux GOARCH=amd64 CGO_ENABLED=1 GOTOOLCHAIN=local CC CXX
export GOTMPDIR=${GOTMPDIR:-$ROOT/build/ubuntu-go-tmp}
export CGO_LDFLAGS='-fuse-ld=lld-22 -Wl,--threads=1 -Wl,--lto-O1'
cd "$SRC"
"$GO" build -p 1 \
  -tags 'with_quic,with_utls,with_clash_api,with_trusttunnel,with_naive_outbound,with_v2ray_api,badlinkname,tfogo_checklinkname0' \
  -ldflags '-s -w -checklinkname=0 -X github.com/sagernet/sing-box/constant.Version=1.14.12-extended-2.8.0-mieru3.41-localstats-upstream-sniff' \
  -o "$OUT" ./cmd/sing-box
"$OUT" version
sha256sum "$OUT"
echo 'Experimental core only; no .deb or Ubuntu compatibility guarantee.'
