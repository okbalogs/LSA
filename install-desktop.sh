#!/usr/bin/env bash
# install-desktop.sh — Register LSA as the default APK file handler
set -e

DESKTOP_FILE="lsa-apk-handler.desktop"
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
APP_DIR="$HOME/.local/share/applications"

mkdir -p "$APP_DIR"

echo "Installing APK handler..."
cp "$SCRIPT_DIR/$DESKTOP_FILE" "$APP_DIR/$DESKTOP_FILE"

echo "Setting LSA as default handler for .apk files..."
xdg-mime default "$DESKTOP_FILE" application/vnd.android.package-archive

echo "Updating desktop database..."
update-desktop-database "$APP_DIR" 2>/dev/null || true

echo "Done! Double-clicking .apk files will now trigger 'lsa install'."
