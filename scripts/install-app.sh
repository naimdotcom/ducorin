#!/bin/sh
# Update the installed Tether.app so the phone gets the new version.
set -eu

cd "$(dirname "$0")/.."

make app

osascript -e 'quit app "Tether"' >/dev/null 2>&1 || true
i=0
while [ "$i" -lt 10 ] && pgrep -f '/Applications/Tether.app/Contents/MacOS/tether' >/dev/null 2>&1; do
  sleep 1
  i=$((i + 1))
done
if pgrep -f '/Applications/Tether.app/Contents/MacOS/tether' >/dev/null 2>&1; then
  pkill -9 -f '/Applications/Tether.app/Contents/MacOS/tether' >/dev/null 2>&1 || true
fi

rm -rf /Applications/Tether.app
cp -R bin/Tether.app /Applications/
open /Applications/Tether.app
printf '%s\n' 'macOS may ask on the Mac screen to allow Keychain access for the new build, and Tether only starts listening after Allow is clicked.'
