#!/bin/sh
# Build the single-script UI from the ordered, unbundled source files.
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
WEB="$ROOT/cmd/octabox/web"
# Text assets precompressed with gzip -n -9; served as-is by
# precompressedHandler, so requests never pay for a fresh gzip pass.
COMPRESSED="app.js style.css index.html theme.js favicon.svg"
# UI sources in bundle order (single list for build and --check).
FILES="ui-src/app.js ui-src/session-views.js ui-src/live-runtime.js ui-src/state-coordinator.js ui-src/confirm.js ui-src/profile-editor.js ui-src/import.js ui-src/profile-save.js ui-src/profile-fill.js ui-src/probe.js ui-src/profile-actions.js ui-src/profile-help.js ui-src/app-settings.js ui-src/panel-select.js ui-src/inbounds.js ui-src/service.js ui-src/restore.js ui-src/app-main.js ui-src/dom-sync.js ui-src/monitor.js ui-src/app-init.js ui-src/core-watch.js ui-src/logs.js ui-src/update.js ui-src/groups.js ui-src/app-tail.js ui-src/geo.js ui-src/clients.js ui-src/subscriptions.js"
concat_ui() {
  for f in $FILES; do cat "$ROOT/$f"; done
}
if [ "${1:-}" = "--check" ]; then
  tmp=$(mktemp "${TMPDIR:-/tmp}/octabox-web.XXXXXX")
  trap 'rm -f "$tmp"' EXIT HUP INT TERM
  concat_ui > "$tmp"
  if ! cmp -s "$tmp" "$WEB/app.js"; then
    echo 'cmd/octabox/web/app.js is out of date; run sh scripts/build-web.sh' >&2; exit 1
  fi
  # Verify .gz contents by decompressing (byte-compare would depend on
  # the local gzip version); a stale or missing .gz fails the check.
  for asset in $COMPRESSED; do
    if ! gzip -dc "$WEB/$asset.gz" > "$tmp" 2>/dev/null || ! cmp -s "$tmp" "$WEB/$asset"; then
      echo "cmd/octabox/web/$asset.gz is missing or stale; run sh scripts/build-web.sh" >&2; exit 1
    fi
  done
else
  tmp=$(mktemp "$WEB/.app.js.XXXXXX")
  trap 'rm -f "$tmp"' EXIT HUP INT TERM
  concat_ui > "$tmp"
  chmod 0644 "$tmp"
  mv -f "$tmp" "$WEB/app.js"
  for asset in $COMPRESSED; do
    gz_tmp=$(mktemp "$WEB/.gz.XXXXXX")
    trap 'rm -f "$tmp" "$gz_tmp"' EXIT HUP INT TERM
    gzip -n -9 -c "$WEB/$asset" > "$gz_tmp"
    chmod 0644 "$gz_tmp"
    mv -f "$gz_tmp" "$WEB/$asset.gz"
  done
fi
