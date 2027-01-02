#!/bin/sh
# Prepare sing-box-extended core sources from pristine upstream + the
# patch stack in core-patches/. Used by .github/workflows/build-core.yml
# and usable locally to verify that the patches still apply.
#
# Layout produced (default CORE_DEST=third_party):
#   third_party/sing-box-extended/  upstream sing-box at $SINGBOX_TAG with
#                                   extended + Octabox patches applied
#   third_party/sing-tun/           sagernet/sing-tun at $SINGTUN_COMMIT
#                                   with the start-down patch applied;
#                                   wired in via a go.mod replace
#
# Environment (defaults shown):
#   CORE_DEST        third_party           (must stay inside the repo)
#   SINGBOX_TAG      v1.14.13
#   SINGBOX_REPO     https://github.com/SagerNet/sing-box
#   SINGTUN_REPO     https://github.com/sagernet/sing-tun (github.com only,
#                    tarball fetched from codeload by commit)
#   SINGTUN_COMMIT   f1802ede657b          (short SHA OK, resolved below)
#   EXTENDED_PATCH   core-patches/extended-1.14.13.patch
#   MIERU_VERSION    v3.41.0
#   SKIP_GO_MOD      1 = skip go get/tidy (patch-apply verification only)
set -eu

ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
DEST=${CORE_DEST:-third_party}
SINGBOX_TAG=${SINGBOX_TAG:-v1.14.13}
SINGBOX_REPO=${SINGBOX_REPO:-https://github.com/SagerNet/sing-box}
SINGTUN_REPO=${SINGTUN_REPO:-https://github.com/sagernet/sing-tun}
SINGTUN_COMMIT=${SINGTUN_COMMIT:-f1802ede657b}
EXTENDED_PATCH=${EXTENDED_PATCH:-core-patches/extended-1.14.13.patch}
MIERU_VERSION=${MIERU_VERSION:-v3.41.0}

notice() {
  if [ -n "${GITHUB_ACTIONS:-}" ]; then
    echo "::notice::$1"
  else
    echo "INFO: $1"
  fi
}

case "$DEST" in
  /*) ;;
  *) DEST="$ROOT/$DEST" ;;
esac
case "$DEST" in
  "$ROOT"/*) ;;
  *)
    echo "::error::CORE_DEST must be inside the repository: $DEST" >&2
    exit 2
    ;;
esac
case "$EXTENDED_PATCH" in
  /*) EP="$EXTENDED_PATCH" ;;
  *) EP="$ROOT/$EXTENDED_PATCH" ;;
esac
for f in "$EP" \
  "$ROOT/core-patches/sing-tun-startdown.patch" \
  "$ROOT/core-patches/version-marker.patch" \
  "$ROOT/core-patches/local-stats-experimental.patch"
do
  [ -f "$f" ] || { echo "::error::patch not found: $f" >&2; exit 2; }
done

SB="$DEST/sing-box-extended"
ST="$DEST/sing-tun"
rm -rf "$SB" "$ST"
mkdir -p "$DEST"

echo "cloning sing-box $SINGBOX_TAG ($SINGBOX_REPO)"
git clone --depth 1 --branch "$SINGBOX_TAG" "$SINGBOX_REPO" "$SB"
notice "CORE_SINGBOX_COMMIT=$(git -C "$SB" rev-parse HEAD)"

case "$SINGTUN_REPO" in
  https://github.com/*) slug=${SINGTUN_REPO#https://github.com/} ;;
  *)
    echo "::error::SINGTUN_REPO must be a github.com URL: $SINGTUN_REPO" >&2
    exit 2
    ;;
esac
slug=${slug%.git}
echo "fetching sing-tun $SINGTUN_COMMIT ($slug)"
mkdir -p "$ST"
curl -fsSL "https://codeload.github.com/$slug/tar.gz/$SINGTUN_COMMIT" \
  | tar xz -C "$ST" --strip-components=1
notice "CORE_SINGTUN_COMMIT_INPUT=$SINGTUN_COMMIT"

echo "applying patches to sing-box-extended"
git -C "$SB" apply "$EP"
git -C "$SB" apply "$ROOT/core-patches/version-marker.patch"
git -C "$SB" apply "$ROOT/core-patches/local-stats-experimental.patch"

echo "applying patches to sing-tun"
if command -v patch >/dev/null 2>&1; then
  patch -p1 -d "$ST" < "$ROOT/core-patches/sing-tun-startdown.patch"
else
  (cd "$ST" && git init -q && git apply "$ROOT/core-patches/sing-tun-startdown.patch")
fi

if ! grep -q '^replace github\.com/sagernet/sing-tun ' "$SB/go.mod"; then
  printf '\nreplace github.com/sagernet/sing-tun => ../sing-tun\n' >> "$SB/go.mod"
fi

# Invariants the panel relies on; fail loudly if a patch goes missing.
grep -q 'SBX-TUN-START-DOWN-EXCL-V1' "$SB/cmd/sing-box/cmd_version.go" \
  || { echo "::error::version-marker patch missing" >&2; exit 1; }
grep -q 'localServer' "$SB/experimental/v2rayapi/server.go" \
  || { echo "::error::local-stats patch missing" >&2; exit 1; }
if grep -q 'netlink\.LinkSetUp' "$ST/tun_linux.go"; then
  echo "::error::sing-tun start-down patch missing (LinkSetUp present)" >&2
  exit 1
fi
grep -q '^replace github\.com/sagernet/sing-tun ' "$SB/go.mod" \
  || { echo "::error::sing-tun replace missing in go.mod" >&2; exit 1; }
notice "core patches applied and invariants verified"

# The prepared tree is built with -buildvcs=false; drop VCS metadata so
# CI artifacts stay small and local rebuilds do not depend on it.
rm -rf "$SB/.git"

if [ "${SKIP_GO_MOD:-}" = "1" ]; then
  echo "SKIP_GO_MOD=1: skipping go get/tidy"
  exit 0
fi
command -v go >/dev/null 2>&1 || {
  echo "::error::go toolchain not found (set SKIP_GO_MOD=1 to only verify patches)" >&2
  exit 1
}
export GOTOOLCHAIN=local

run_logged() {
  name=$1
  shift
  log=$(mktemp)
  if "$@" >"$log" 2>&1; then
    tail -n 3 "$log"
    echo "$name OK"
  else
    code=$?
    grep -m 15 -v '^go: downloading' "$log" | sed "s/^/::error::$name: /" || true
    [ "$code" -ne 0 ] || code=1
    exit "$code"
  fi
}

cd "$SB"
run_logged "go get mieru" go get "github.com/enfein/mieru/v3@$MIERU_VERSION"
run_logged "go mod tidy" go mod tidy
grep -n "enfein/mieru" go.mod
notice "core sources ready: $SB"
