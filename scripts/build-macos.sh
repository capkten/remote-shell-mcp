#!/bin/bash
# Build the Apple Silicon desktop app with the Electron version pinned in package.json.
set -euo pipefail
cd "$(dirname "$0")/.."
if [[ "$(uname -sm)" != 'Darwin arm64' ]]; then
  echo "Run this script on an Apple Silicon Mac in a native terminal." >&2
  exit 1
fi

version=$(node -p "require('./desktop/package.json').version")
electron=$(node -p "require('./desktop/package.json').devDependencies.electron")
out="$PWD/dist/desktop"
mkdir -p "$out" dev-bin
stage=$(mktemp -d "$out/build.XXXXXX")
trap 'rm -rf "$stage"' EXIT

export GOOS=darwin GOARCH=arm64
go test ./...
go vet ./...
go build -trimpath -o dev-bin/remote-shell-mcpd ./cmd/remote-shell-mcpd
go build -trimpath -ldflags="-X main.version=$version" -o dev-bin/remote-shell-mcp ./cmd/remote-shell-mcp
node --check desktop/main.cjs

asset="electron-v$electron-darwin-arm64.zip"
url="https://github.com/electron/electron/releases/download/v$electron"
archive=${ELECTRON_ZIP:-"$stage/$asset"}
if [[ -z "${ELECTRON_ZIP:-}" ]]; then
  curl -fsSL --connect-timeout 15 --retry 3 "$url/$asset" -o "$archive"
fi
# Pin the official Electron SHASUMS256.txt entry for offline verification.
expected=$(awk -v name="$asset" '$2 == "*" name {print $1}' desktop/electron-macos.sha256)
if [[ -z "$expected" ]]; then
  echo "Update desktop/electron-macos.sha256 from $url/SHASUMS256.txt for $asset" >&2
  exit 1
fi
if [[ "$(shasum -a 256 "$archive" | cut -d' ' -f1)" != "$expected" ]]; then
  echo "Electron checksum mismatch for $asset" >&2
  exit 1
fi
ditto -xk "$archive" "$stage"
app="$stage/Remote Shell.app"
mv "$stage/Electron.app" "$app"
contents="$app/Contents"
resources="$contents/Resources"
mkdir "$resources/app" "$resources/bin"
cp desktop/{main.cjs,package.json} "$resources/app/"
cp dev-bin/remote-shell-mcp{,d} "$resources/bin/"
cp "$stage/LICENSE" "$stage/LICENSES.chromium.html" "$resources/"
cp LICENSE "$resources/Remote-Shell-LICENSE"
rm "$resources/default_app.asar"
sips -s format icns desktop/app.ico --out "$resources/electron.icns"
mv "$contents/MacOS/Electron" "$contents/MacOS/Remote Shell"
plist="$contents/Info.plist"
for key in CFBundleName CFBundleDisplayName CFBundleExecutable; do
  plutil -replace "$key" -string 'Remote Shell' "$plist"
done
plutil -replace CFBundleIdentifier -string io.capkten.remoteshell "$plist"
for key in CFBundleShortVersionString CFBundleVersion; do
  plutil -replace "$key" -string "$version" "$plist"
done

codesign --force --deep --sign - "$app"
codesign --verify --deep --strict "$app"
zip="Remote-Shell-$version-macOS-arm64.zip"
ditto -c -k --keepParent "$app" "$stage/$zip"
mv "$stage/$zip" "$out/$zip"
(cd "$out" && shasum -a 256 "$zip" > macos-checksums.txt)
echo "$out/$zip"
