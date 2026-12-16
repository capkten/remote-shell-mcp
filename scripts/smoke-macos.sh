#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
version=$(node -p "require('./desktop/package.json').version")
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
(cd dist/desktop && shasum -a 256 -c macos-checksums.txt)
ditto -xk "dist/desktop/Remote-Shell-$version-macOS-arm64.zip" "$tmp"
app="$tmp/Remote Shell.app"
codesign --verify --deep --strict "$app"
exe="$app/Contents/MacOS/Remote Shell"
lipo "$exe" -verify_arch arm64
export REMOTE_SHELL_DESKTOP_DATA="$tmp/profile"
export REMOTE_SHELL_DESKTOP_SMOKE=1
"$exe"
node - <<'JS'
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const profile = process.env.REMOTE_SHELL_DESKTOP_DATA;
const result = JSON.parse(fs.readFileSync(path.join(profile, 'desktop-smoke.json'), 'utf8'));
assert.equal(result.packaged, true);
assert.equal(result.title, 'Remote Shell');
assert.equal(new URL(result.page).pathname, '/ui');
assert.equal(result.config.command, path.join(profile, 'bin', 'remote-shell-mcp'));
assert.deepEqual(result.config.args, [
  '--handle', path.join(profile, 'daemon.json'),
  '--daemon-binary', path.join(profile, 'bin', 'remote-shell-mcpd')
]);
JS
for bin in "$tmp/profile/bin/remote-shell-mcp"{,d}; do
  test -x "$bin"
  lipo "$bin" -verify_arch arm64
done
test "$("$tmp/profile/bin/remote-shell-mcp" version)" = "remote-shell-mcp $version"
echo "Remote Shell $version arm64 smoke test passed"
