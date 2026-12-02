#!/bin/sh
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
LIFEVAULT_CONFIG_OUTPUT="$tmp/config.js" LIFEVAULT_API_BASE_URL='https://api.example.test/api/lifevault/' LIFEVAULT_MAX_IMAGE_BYTES=1024 LIFEVAULT_MAX_VIDEO_BYTES=2048 PRIVATE_SECRET=must-not-leak sh "$root/docker/40-runtime-config.sh"
node - "$tmp/config.js" <<'JS'
const fs = require('node:fs'); const vm = require('node:vm'); const assert = require('node:assert/strict');
const source = fs.readFileSync(process.argv[2], 'utf8'); const context = {};
vm.runInNewContext(source, context);
assert.equal(context.__LIFEVAULT_CONFIG__.apiBaseUrl, 'https://api.example.test/api/lifevault/');
assert.equal(context.__LIFEVAULT_CONFIG__.maxImageBytes, '1024');
assert.equal(Object.keys(context.__LIFEVAULT_CONFIG__).length, 3);
assert.equal(source.includes('must-not-leak'), false);
JS
if LIFEVAULT_CONFIG_OUTPUT="$tmp/bad.js" LIFEVAULT_API_BASE_URL='javascript:alert(1)' sh "$root/docker/40-runtime-config.sh"; then
  echo 'Invalid API URL must fail startup' >&2; exit 1
fi
if LIFEVAULT_CONFIG_OUTPUT="$tmp/bad.js" LIFEVAULT_API_BASE_URL=https://api.example.test LIFEVAULT_MAX_IMAGE_BYTES=0 sh "$root/docker/40-runtime-config.sh"; then
  echo 'Invalid media limit must fail startup' >&2; exit 1
fi
echo 'Runtime config generation tests passed'
