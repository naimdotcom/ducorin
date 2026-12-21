#!/bin/sh
# Update the installed Ducorin.app so the phone gets the new version.
# By default the running Ducorin quits by itself once no chat it runs is busy, so no reply is cut off.
# --now quits it at once, stopping any chat that is still working.
set -eu

cd "$(dirname "$0")/.."

now=false
if [ "${1:-}" = "--now" ]; then
  now=true
fi
port="${DUCORIN_PORT:-7878}"
binary='/Applications/Ducorin.app/Contents/MacOS/ducorin'

running() {
  pgrep -f "$binary" >/dev/null 2>&1
}

make app

if running && [ "$now" = false ]; then
  if answer=$(curl -fsS -X POST "http://127.0.0.1:$port/api/update/restart-when-idle" 2>/dev/null); then
    busy=$(printf '%s' "$answer" | sed -n 's/.*"busyChats":\([0-9]*\).*/\1/p')
    if [ "${busy:-0}" != "0" ]; then
      printf 'Waiting for %s busy chat(s) to finish; Ducorin restarts when they are done. (--now to stop them)\n' "$busy"
    fi
    # Waiting for another process to exit has no event to wait on from a shell, so this checks by design.
    while running; do
      sleep 2
    done
  else
    printf '%s\n' 'The running Ducorin cannot wait for its chats (older version); quitting it now.'
    now=true
  fi
fi

if running && [ "$now" = true ]; then
  osascript -e 'quit app "Ducorin"' >/dev/null 2>&1 || true
  i=0
  while [ "$i" -lt 10 ] && running; do
    sleep 1
    i=$((i + 1))
  done
  if running; then
    pkill -9 -f "$binary" >/dev/null 2>&1 || true
  fi
fi

rm -rf /Applications/Ducorin.app
cp -R bin/Ducorin.app /Applications/
open /Applications/Ducorin.app
printf '%s\n' 'Ducorin.app updated and started.'
