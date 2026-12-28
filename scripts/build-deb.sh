#!/bin/sh
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
sh "$ROOT/scripts/build-web.sh"
VERSION=${VERSION:-1.0.21}
GO=${GO:-go}
CORE=${CORE:-$ROOT/build/sing-box-ubuntu-amd64}
OUT=${OUT:-$ROOT/dist}
STAGE=${STAGE:-$ROOT/build/ubuntu-deb}
[ -x "$CORE" ] || { echo 'Missing amd64 core; set CORE.' >&2; exit 1; }
mkdir -p "$OUT"; rm -rf "$STAGE"; mkdir -p "$STAGE/DEBIAN" "$STAGE/usr/sbin" "$STAGE/usr/libexec/octabox" "$STAGE/lib/systemd/system" "$STAGE/usr/share/doc/octabox"
(cd "$ROOT"; CGO_ENABLED=0 GOOS=linux GOARCH=amd64 "$GO" build -trimpath -ldflags "-s -w -X main.version=$VERSION -X main.distribution=ubuntu" -o "$STAGE/usr/sbin/octabox" ./cmd/octabox)
install -m 0755 "$CORE" "$STAGE/usr/libexec/octabox/sing-box-extended"
install -m 0755 "$ROOT/packaging/ubuntu/install-update" "$STAGE/usr/libexec/octabox/install-update"
install -m 0644 "$ROOT/packaging/ubuntu/octabox.service" "$STAGE/lib/systemd/system/octabox.service"
install -m 0644 "$ROOT/docs/CORE_BUILD.md" "$STAGE/usr/share/doc/octabox/CORE_BUILD.md"
install -m 0644 "$ROOT/core-patches/local-stats-experimental.patch" "$STAGE/usr/share/doc/octabox/local-stats-experimental.patch"
install -m 0644 "$ROOT/packaging/data/opt/share/octabox/LICENSE-sing-box-extended.txt" "$STAGE/usr/share/doc/octabox/LICENSE-sing-box-extended.txt"
install -m 0644 "$ROOT/packaging/data/opt/share/octabox/LICENSE-mieru.txt" "$STAGE/usr/share/doc/octabox/LICENSE-mieru.txt"
install -m 0644 "$ROOT/packaging/data/opt/share/octabox/LICENSE-maxminddb-golang.txt" "$STAGE/usr/share/doc/octabox/LICENSE-maxminddb-golang.txt"
for f in golos inter rubik roboto; do install -m 0644 "$ROOT/packaging/data/opt/share/octabox/LICENSE-fonts-$f.txt" "$STAGE/usr/share/doc/octabox/LICENSE-fonts-$f.txt"; done
for f in preinst postinst prerm postrm; do install -m 0755 "$ROOT/packaging/ubuntu/$f" "$STAGE/DEBIAN/$f"; done
SIZE=$(du -sk "$STAGE" | awk '{print $1}')
cat > "$STAGE/DEBIAN/control" <<EOF
Package: octabox
Version: $VERSION
Architecture: amd64
Maintainer: local
Depends: libc6 (>= 2.38), ca-certificates, systemd, dpkg
Section: net
Priority: optional
Installed-Size: $SIZE
Homepage: https://github.com/flakzor/octabox
Description: Octabox — 8-protocol sing-box tunnel manager with web UI for Linux
 Ubuntu 24.04 amd64; SOCKS5 inbounds and outbound profiles (no TUN management).
EOF
dpkg-deb -Zgzip -z6 --root-owner-group --build "$STAGE" "$OUT/octabox_${VERSION}_amd64.deb"
