#!/usr/bin/env bash
set -euo pipefail
image=${1:-lifevault-front:release-check}
name="lifevault-front-check-$$"
trap 'docker rm -f "$name" >/dev/null 2>&1 || true' EXIT
docker run -d --name "$name" -p 127.0.0.1::80 -e LIFEVAULT_API_BASE_URL=https://api.example.com/api/lifevault -e LIFEVAULT_MAX_IMAGE_BYTES=1024 -e PRIVATE_SECRET=must-not-leak "$image" >/dev/null
port=$(docker port "$name" 80/tcp | awk -F: '{print $NF}')
for attempt in {1..20}; do
  if curl -fsS "http://127.0.0.1:$port/healthz" >/dev/null 2>&1; then break; fi
  sleep 1
done
export FRONT_TEST_URL="http://127.0.0.1:$port"
python3 - <<'PY'
import os, urllib.request, urllib.error
base=os.environ['FRONT_TEST_URL']
def get(path):
 with urllib.request.urlopen(base+path) as r:return r.headers,r.read().decode()
h,config=get('/runtime-config.js')
assert h['Cache-Control']=='no-store'
assert 'https://api.example.com/api/lifevault' in config
assert 'must-not-leak' not in config
assert '"maxImageBytes":"1024"' in config
assert get('/')[1]==get('/plans/123')[1]
sw=get('/sw.js')[1]
assert 'url:"runtime-config.js"' not in sw
for path in ['/v1/test','/api/lifevault/v1/test','/assets/missing.js']:
 try:get(path);raise AssertionError('Expected 404: '+path)
 except urllib.error.HTTPError as e:assert e.code==404
print('Container runtime env, no-store, SPA, API exclusion and missing asset checks passed')
PY
docker exec "$name" nginx -t
docker exec "$name" sh -c 'test ! -e /usr/share/nginx/html/.env.local && test ! -d /usr/share/nginx/html/node_modules'
