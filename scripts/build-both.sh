#!/bin/sh
# Build both Keenetic IPK and Ubuntu DEB from the same source version.
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
VERSION=${VERSION:-$(sed -n 's/^var version = "\([^"]*\)"/\1/p' "$ROOT/cmd/octabox/main.go")}
[ -n "$VERSION" ] || { echo 'Cannot determine version' >&2; exit 1; }
GO=${GO:-go}
OUT=${OUT:-$ROOT/build/releases}
UBUNTU_CORE=${UBUNTU_CORE:-$ROOT/build/sing-box-ubuntu-amd64}
if [ ! -x "$UBUNTU_CORE" ]; then
  [ -n "${CORE_SOURCE:-}" ] || { echo 'Set CORE_SOURCE or UBUNTU_CORE for the Ubuntu core' >&2; exit 1; }
  CORE_SOURCE="$CORE_SOURCE" GO="$GO" OUT="$UBUNTU_CORE" sh "$ROOT/packaging/ubuntu/build-core-experimental.sh"
fi
mkdir -p "$OUT"
VERSION="$VERSION" GO="$GO" OUT="$OUT" sh "$ROOT/scripts/build-ipk.sh"
VERSION="$VERSION" GO="$GO" CORE="$UBUNTU_CORE" OUT="$OUT" sh "$ROOT/scripts/build-deb.sh"
(cd "$OUT" && sha256sum "octabox_${VERSION}_aarch64-3.10.ipk" "octabox_${VERSION}_amd64.deb" > SHA256SUMS.txt)
echo "Both packages and SHA256SUMS.txt: $OUT"
