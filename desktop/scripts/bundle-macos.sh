#!/usr/bin/env bash
set -euo pipefail

# Packages the compiled Tauri v2 macOS release binary PLUS the embedded Go
# `molchuan` Hub & `molchuan-node` sidecar binaries into a self-contained
# native .app bundle and compressed .dmg installer.
ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
TAURI_DIR="$ROOT_DIR/desktop/src-tauri"
VERSION="${VERSION:-0.4.6}"
ARCH="$(uname -m)"
if [[ "$ARCH" == "arm64" ]]; then
  ARCH_TAG="arm64"
else
  ARCH_TAG="x64"
fi

BIN="$TAURI_DIR/target/release/molchuan-desktop"
echo "Building Tauri v2 release binary..."
(cd "$TAURI_DIR" && cargo build --release)

OUT_DIR="$ROOT_DIR/bin/desktop"
APP_NAME="1molchuan code.app"
APP_DIR="$OUT_DIR/$APP_NAME"
DMG_PATH="$OUT_DIR/molchuan_${VERSION}_macos_${ARCH_TAG}.dmg"
STAGE_DIR="$OUT_DIR/dmg-stage"

rm -rf "$APP_DIR" "$STAGE_DIR" "$DMG_PATH"
mkdir -p "$APP_DIR/Contents/MacOS" "$APP_DIR/Contents/Resources"

cp "$BIN" "$APP_DIR/Contents/MacOS/molchuan-desktop"
chmod +x "$APP_DIR/Contents/MacOS/molchuan-desktop"
cp "$TAURI_DIR/icons/icon.icns" "$APP_DIR/Contents/Resources/icon.icns"

# Bundle Go Hub + local node + cross-platform SSH node dist sidecars so Mode 1
# (Standalone T3code-style desktop-first mode) works completely out of the box.
SIDECAR_DIR="${SIDECAR_DIR:-$ROOT_DIR/bin/sidecars}"
if [[ -x "$SIDECAR_DIR/molchuan" && -x "$SIDECAR_DIR/molchuan-node" ]]; then
  echo "Bundling Go Hub & Node sidecars from $SIDECAR_DIR..."
  cp "$SIDECAR_DIR/molchuan" "$APP_DIR/Contents/MacOS/molchuan"
  cp "$SIDECAR_DIR/molchuan-node" "$APP_DIR/Contents/MacOS/molchuan-node"
  chmod +x "$APP_DIR/Contents/MacOS/molchuan" "$APP_DIR/Contents/MacOS/molchuan-node"
  if [[ -d "$SIDECAR_DIR/dist" ]]; then
    cp -R "$SIDECAR_DIR/dist" "$APP_DIR/Contents/MacOS/dist"
  fi
else
  echo "WARNING: Go sidecars not found in $SIDECAR_DIR; Mode 1 standalone will fall back to ~/.1molchuan/app"
fi

cat > "$APP_DIR/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleDevelopmentRegion</key>
  <string>zh_CN</string>
  <key>CFBundleDisplayName</key>
  <string>1molchuan code</string>
  <key>CFBundleExecutable</key>
  <string>molchuan-desktop</string>
  <key>CFBundleIconFile</key>
  <string>icon.icns</string>
  <key>CFBundleIdentifier</key>
  <string>top.onemolchuan.code.desktop</string>
  <key>CFBundleInfoDictionaryVersion</key>
  <string>6.0</string>
  <key>CFBundleName</key>
  <string>1molchuan code</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>CFBundleShortVersionString</key>
  <string>${VERSION}</string>
  <key>CFBundleVersion</key>
  <string>${VERSION}</string>
  <key>LSApplicationCategoryType</key>
  <string>public.app-category.developer-tools</string>
  <key>LSMinimumSystemVersion</key>
  <string>12.0</string>
  <key>NSHighResolutionCapable</key>
  <true/>
  <key>NSAppTransportSecurity</key>
  <dict>
    <key>NSAllowsArbitraryLoads</key>
    <true/>
  </dict>
</dict>
</plist>
PLIST

# Ad-hoc codesign every executable inside the bundle so macOS Silicon runs cleanly.
codesign --force --deep --sign - "$APP_DIR"

mkdir -p "$STAGE_DIR"
cp -R "$APP_DIR" "$STAGE_DIR/$APP_NAME"
ln -s /Applications "$STAGE_DIR/Applications"

hdiutil create \
  -volname "1molchuan code" \
  -srcfolder "$STAGE_DIR" \
  -ov \
  -format UDZO \
  "$DMG_PATH"

rm -rf "$STAGE_DIR"
ls -lh "$APP_DIR/Contents/MacOS" "$DMG_PATH"
