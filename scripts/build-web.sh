#!/bin/sh
# Build the single-script UI from the ordered, unbundled source files.
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
WEB="$ROOT/cmd/octabox/web"
# Text assets precompressed with gzip -n -9; served as-is by
# precompressedHandler, so requests never pay for a fresh gzip pass.
COMPRESSED="app.js style.css index.html theme.js favicon.svg"
if [ "${1:-}" = "--check" ]; then
  tmp=$(mktemp "${TMPDIR:-/tmp}/octabox-web.XXXXXX")
  trap 'rm -f "$tmp"' EXIT HUP INT TERM
  cat "$ROOT/ui-src/app.js" "$ROOT/ui-src/session-views.js" "$ROOT/ui-src/live-runtime.js" "$ROOT/ui-src/state-coordinator.js" "$ROOT/ui-src/confirm.js" "$ROOT/ui-src/profile-editor.js" "$ROOT/ui-src/import.js" "$ROOT/ui-src/profile-save.js" "$ROOT/ui-src/profile-fill.js" "$ROOT/ui-src/probe.js" "$ROOT/ui-src/profile-actions.js" "$ROOT/ui-src/profile-help.js" "$ROOT/ui-src/app-settings.js" "$ROOT/ui-src/panel-select.js" "$ROOT/ui-src/inbounds.js" "$ROOT/ui-src/service.js" "$ROOT/ui-src/restore.js" "$ROOT/ui-src/app-main.js" "$ROOT/ui-src/dom-sync.js" "$ROOT/ui-src/monitor.js" "$ROOT/ui-src/app-init.js" "$ROOT/ui-src/core-watch.js" "$ROOT/ui-src/logs.js" "$ROOT/ui-src/update.js" "$ROOT/ui-src/groups.js" "$ROOT/ui-src/app-tail.js" "$ROOT/ui-src/geo.js" "$ROOT/ui-src/clients.js" "$ROOT/ui-src/subscriptions.js" > "$tmp"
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
  cat "$ROOT/ui-src/app.js" "$ROOT/ui-src/session-views.js" "$ROOT/ui-src/live-runtime.js" "$ROOT/ui-src/state-coordinator.js" "$ROOT/ui-src/confirm.js" "$ROOT/ui-src/profile-editor.js" "$ROOT/ui-src/import.js" "$ROOT/ui-src/profile-save.js" "$ROOT/ui-src/profile-fill.js" "$ROOT/ui-src/probe.js" "$ROOT/ui-src/profile-actions.js" "$ROOT/ui-src/profile-help.js" "$ROOT/ui-src/app-settings.js" "$ROOT/ui-src/panel-select.js" "$ROOT/ui-src/inbounds.js" "$ROOT/ui-src/service.js" "$ROOT/ui-src/restore.js" "$ROOT/ui-src/app-main.js" "$ROOT/ui-src/dom-sync.js" "$ROOT/ui-src/monitor.js" "$ROOT/ui-src/app-init.js" "$ROOT/ui-src/core-watch.js" "$ROOT/ui-src/logs.js" "$ROOT/ui-src/update.js" "$ROOT/ui-src/groups.js" "$ROOT/ui-src/app-tail.js" "$ROOT/ui-src/geo.js" "$ROOT/ui-src/clients.js" "$ROOT/ui-src/subscriptions.js" > "$tmp"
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
