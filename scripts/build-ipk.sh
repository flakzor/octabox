#!/bin/sh
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
sh "$ROOT/scripts/build-web.sh"
VERSION=${VERSION:-1.0.19}
ARCH=${ARCH:-aarch64-3.10}
OUT=${OUT:-$ROOT/dist}
BUILD=${BUILD:-$ROOT/build}
GO=${GO:-go}
[ -x "$GO" ] || GO=go
CORE="$ROOT/packaging/data/opt/libexec/octabox/sing-box-extended"
[ -f "$CORE" ] || { echo "Missing the expected ARM64 core; see docs/CORE_BUILD.md" >&2; exit 1; }
HELPER="$ROOT/packaging/data/opt/libexec/octabox/uninstall-self"
[ -f "$HELPER" ] || { echo "Missing uninstall helper" >&2; exit 1; }
EXPECTED_CORE_SHA256=5285bc60fca48f752d2c434cdcbd53b5c82e396f2cdcbb4e58de57e78aee77be
ACTUAL_CORE_SHA256=$(sha256sum "$CORE" | cut -d' ' -f1)
[ "$ACTUAL_CORE_SHA256" = "$EXPECTED_CORE_SHA256" ] || { echo "Core checksum mismatch" >&2; exit 1; }
mkdir -p "$OUT" "$BUILD"
rm -rf "$BUILD/data" "$BUILD/control" "$BUILD"/*.tar.gz "$BUILD"/debian-binary

echo "==> building octabox (linux/arm64)"
(
    cd "$ROOT"
    CGO_ENABLED=0 GOOS=linux GOARCH=arm64 "$GO" build -trimpath -ldflags="-s -w -X main.version=$VERSION" -o "$BUILD/octabox" ./cmd/octabox
)
mkdir -p "$BUILD/data/opt/sbin" "$BUILD/data/opt/etc/init.d" "$BUILD/data/opt/etc/octabox" "$BUILD/data/opt/share/octabox"
cp "$BUILD/octabox" "$BUILD/data/opt/sbin/octabox"
cp -R "$ROOT/packaging/data/." "$BUILD/data/"
cp "$ROOT/docs/CORE_BUILD.md" "$BUILD/data/opt/share/octabox/CORE_BUILD.md"
cp "$ROOT/core-patches/local-stats-experimental.patch" "$BUILD/data/opt/share/octabox/local-stats-experimental.patch"
chmod 0755 "$BUILD/data/opt/sbin/octabox" "$BUILD/data/opt/libexec/octabox/sing-box-extended" "$BUILD/data/opt/libexec/octabox/uninstall-self" "$BUILD/data/opt/libexec/octabox/clean-opkg-defaults" "$BUILD/data/opt/libexec/octabox/install-update" "$BUILD/data/opt/etc/init.d/octabox"
chmod 0700 "$BUILD/data/opt/etc/octabox"
chmod 0600 "$BUILD/data/opt/etc/octabox/settings.json" "$BUILD/data/opt/etc/octabox/profiles.json"
chmod 0644 "$BUILD/data/opt/etc/octabox/README.txt"

mkdir -p "$BUILD/control"
cp "$ROOT/packaging/control/control" "$BUILD/control/control"
sed -i "s/^Version:.*/Version: $VERSION/; s/^Architecture:.*/Architecture: $ARCH/" "$BUILD/control/control"
INSTALLED_KB=$(du -sk "$BUILD/data" | awk '{print $1}')
printf 'Installed-Size: %s\n' "$INSTALLED_KB" >> "$BUILD/control/control"
cp "$ROOT/packaging/control/conffiles" "$BUILD/control/conffiles"
cp "$ROOT/packaging/control/preinst" "$BUILD/control/preinst"
cp "$ROOT/packaging/control/postinst" "$BUILD/control/postinst"
cp "$ROOT/packaging/control/prerm" "$BUILD/control/prerm"
cp "$ROOT/packaging/control/postrm" "$BUILD/control/postrm"
chmod 0755 "$BUILD/control/preinst" "$BUILD/control/postinst" "$BUILD/control/prerm" "$BUILD/control/postrm"

echo "==> packing data.tar.gz"
tar --format=gnu --owner=0 --group=0 --numeric-owner -czf "$BUILD/data.tar.gz" -C "$BUILD/data" .
echo "==> packing control.tar.gz"
tar --format=gnu --owner=0 --group=0 --numeric-owner -czf "$BUILD/control.tar.gz" -C "$BUILD/control" .
echo '2.0' > "$BUILD/debian-binary"
IPK="$OUT/octabox_${VERSION}_${ARCH}.ipk"
rm -f "$IPK"
( cd "$BUILD" && tar --format=gnu --owner=0 --group=0 --numeric-owner -czf "$IPK" ./debian-binary ./data.tar.gz ./control.tar.gz )
echo "==> $IPK"
ls -lh "$IPK"
