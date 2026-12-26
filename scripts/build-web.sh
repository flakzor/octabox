#!/bin/sh
# Build the single-script UI from the ordered, unbundled source files.
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
WEB="$ROOT/cmd/octabox/web"
if [ "${1:-}" = "--check" ]; then
  tmp=$(mktemp "${TMPDIR:-/tmp}/octabox-web.XXXXXX")
  trap 'rm -f "$tmp"' EXIT HUP INT TERM
  cat "$ROOT/ui-src/app.js" "$ROOT/ui-src/session-views.js" "$ROOT/ui-src/live-runtime.js" "$ROOT/ui-src/state-coordinator.js" "$ROOT/ui-src/confirm.js" "$ROOT/ui-src/profile-editor.js" "$ROOT/ui-src/import.js" "$ROOT/ui-src/profile-save.js" "$ROOT/ui-src/profile-fill.js" "$ROOT/ui-src/probe.js" "$ROOT/ui-src/profile-actions.js" "$ROOT/ui-src/profile-help.js" "$ROOT/ui-src/app-settings.js" "$ROOT/ui-src/panel-select.js" "$ROOT/ui-src/inbounds.js" "$ROOT/ui-src/service.js" "$ROOT/ui-src/restore.js" "$ROOT/ui-src/app-main.js" "$ROOT/ui-src/dom-sync.js" "$ROOT/ui-src/monitor.js" "$ROOT/ui-src/app-init.js" "$ROOT/ui-src/core-watch.js" "$ROOT/ui-src/logs.js" "$ROOT/ui-src/update.js" "$ROOT/ui-src/groups.js" "$ROOT/ui-src/app-tail.js" "$ROOT/ui-src/geo.js" "$ROOT/ui-src/clients.js" "$ROOT/ui-src/subscriptions.js" > "$tmp"
  if ! cmp -s "$tmp" "$WEB/app.js"; then
    echo 'cmd/octabox/web/app.js is out of date; run sh scripts/build-web.sh' >&2; exit 1
  fi
else
  tmp=$(mktemp "$WEB/.app.js.XXXXXX")
  trap 'rm -f "$tmp"' EXIT HUP INT TERM
  cat "$ROOT/ui-src/app.js" "$ROOT/ui-src/session-views.js" "$ROOT/ui-src/live-runtime.js" "$ROOT/ui-src/state-coordinator.js" "$ROOT/ui-src/confirm.js" "$ROOT/ui-src/profile-editor.js" "$ROOT/ui-src/import.js" "$ROOT/ui-src/profile-save.js" "$ROOT/ui-src/profile-fill.js" "$ROOT/ui-src/probe.js" "$ROOT/ui-src/profile-actions.js" "$ROOT/ui-src/profile-help.js" "$ROOT/ui-src/app-settings.js" "$ROOT/ui-src/panel-select.js" "$ROOT/ui-src/inbounds.js" "$ROOT/ui-src/service.js" "$ROOT/ui-src/restore.js" "$ROOT/ui-src/app-main.js" "$ROOT/ui-src/dom-sync.js" "$ROOT/ui-src/monitor.js" "$ROOT/ui-src/app-init.js" "$ROOT/ui-src/core-watch.js" "$ROOT/ui-src/logs.js" "$ROOT/ui-src/update.js" "$ROOT/ui-src/groups.js" "$ROOT/ui-src/app-tail.js" "$ROOT/ui-src/geo.js" "$ROOT/ui-src/clients.js" "$ROOT/ui-src/subscriptions.js" > "$tmp"
  chmod 0644 "$tmp"
  mv -f "$tmp" "$WEB/app.js"
fi
