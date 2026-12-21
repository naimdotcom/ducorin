#!/bin/sh
# Render every app icon from the SVGs in packaging/icons. Needs rsvg-convert (brew install librsvg).
set -eu

cd "$(dirname "$0")/.."

icons=packaging/icons
public=web/public

rsvg-convert -w 192 -h 192 "$icons/ducorin.svg" -o "$public/icon-192.png"
rsvg-convert -w 512 -h 512 "$icons/ducorin.svg" -o "$public/icon-512.png"
rsvg-convert -w 512 -h 512 "$icons/ducorin-maskable.svg" -o "$public/icon-maskable-512.png"
cp "$icons/ducorin.svg" "$public/favicon.svg"
cp "$icons/ducorin-maskable.svg" "$public/icon-maskable.svg"
# iOS fills transparent corners with black and rounds the icon itself, so it gets the full-bleed version.
rsvg-convert -w 180 -h 180 "$icons/ducorin-maskable.svg" -o "$public/apple-touch-icon.png"

# Android shows the notification badge as a white silhouette, so it is the mark alone.
sed 's/#000/#fff/g' "$icons/ducorin-mark.svg" | rsvg-convert -w 96 -h 96 -o "$public/badge-96.png"

# macOS tints a template icon itself, so the menu bar icon is the black mark on transparent.
rsvg-convert -w 36 -h 36 "$icons/ducorin-mark.svg" -o internal/tray/trayicon.png

iconset=$(mktemp -d)/AppIcon.iconset
mkdir -p "$iconset"
for size in 16 32 128 256 512; do
  rsvg-convert -w "$size" -h "$size" "$icons/ducorin-macos.svg" -o "$iconset/icon_${size}x${size}.png"
  rsvg-convert -w "$((size * 2))" -h "$((size * 2))" "$icons/ducorin-macos.svg" -o "$iconset/icon_${size}x${size}@2x.png"
done
iconutil -c icns "$iconset" -o packaging/macos/AppIcon.icns
rm -rf "$(dirname "$iconset")"
