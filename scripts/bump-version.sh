#!/bin/sh
# Bump the panel version everywhere it is recorded, then rebuild the web
# bundle (.gz siblings of index.html/style.css embed the version).
# The FILES list below is the single registry of known version sites;
# an occurrence is replaced only when not followed by another digit.
# Usage: sh scripts/bump-version.sh X.Y.Z
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
NEW=${1:-}
case "$NEW" in
  *[!0-9.]* | '' | *.*.*.* | .* | *. | *..*)
    echo "usage: sh scripts/bump-version.sh X.Y.Z" >&2; exit 2 ;;
esac
command -v perl >/dev/null 2>&1 || { echo "perl is required" >&2; exit 1; }
OLD=$(sed -n 's/^var version = "\([0-9.]*\)".*/\1/p' "$ROOT/cmd/octabox/main.go" | head -n 1)
[ -n "$OLD" ] || { echo "cannot read current version from main.go" >&2; exit 1; }
if [ "$NEW" = "$OLD" ]; then
  echo "version is already $OLD"
  exit 0
fi
OLD_ESC=$(printf '%s' "$OLD" | sed 's/\./\\./g')
FILES="README.md cmd/octabox/main.go cmd/octabox/web/index.html cmd/octabox/web/style.css docs/ubuntu.md packaging/control/control packaging/data/opt/share/octabox/NOTICE.txt scripts/build-deb.sh scripts/build-ipk.sh"
for f in $FILES; do
  perl -i -pe "s/${OLD_ESC}(?![0-9])/${NEW}/g" "$ROOT/$f"
done
PATHS=""
for f in $FILES; do PATHS="$PATHS $ROOT/$f"; done
if grep -F "$OLD" $PATHS >/dev/null 2>&1; then
  echo "leftover $OLD occurrences after bump; inspect manually" >&2
  exit 1
fi
sh "$ROOT/scripts/build-web.sh"
echo "version $OLD -> $NEW"
