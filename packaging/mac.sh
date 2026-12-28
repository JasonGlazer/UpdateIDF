#!/bin/bash
# Makes UpdateIDF.app from the program UpdateIDF:  packaging/mac.sh <version such as 0.1.0> <folder for the app>
set -euo pipefail
cd "$(dirname "$0")/.."
version=$1
app=$2/UpdateIDF.app
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
cp UpdateIDF "$app/Contents/MacOS/"

icons=$(mktemp -d)/icon.iconset
mkdir "$icons"
for n in 16 32 128 256; do
    sips -z $n $n icon.png --out "$icons/icon_${n}x${n}.png" >/dev/null
    sips -z $((2 * n)) $((2 * n)) icon.png --out "$icons/icon_${n}x${n}@2x.png" >/dev/null
done
iconutil -c icns "$icons" -o "$app/Contents/Resources/icon.icns"

cat >"$app/Contents/Info.plist" <<END
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>CFBundleName</key><string>UpdateIDF</string>
    <key>CFBundleExecutable</key><string>UpdateIDF</string>
    <key>CFBundleIdentifier</key><string>io.github.jasonglazer.updateidf</string>
    <key>CFBundleIconFile</key><string>icon</string>
    <key>CFBundlePackageType</key><string>APPL</string>
    <key>CFBundleShortVersionString</key><string>$version</string>
    <key>CFBundleVersion</key><string>$version</string>
    <key>LSMinimumSystemVersion</key><string>${MACOSX_DEPLOYMENT_TARGET:-12.0}</string>
    <key>NSHighResolutionCapable</key><true/>
</dict>
</plist>
END
plutil -lint "$app/Contents/Info.plist"
# A signature without a certificate. Programs for Apple Silicon do not start without any.
codesign --force --sign - "$app"
codesign --verify --strict "$app"
