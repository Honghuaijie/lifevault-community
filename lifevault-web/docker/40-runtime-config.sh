#!/bin/sh
set -eu

: "${LIFEVAULT_API_BASE_URL:?set LIFEVAULT_API_BASE_URL to the public API base URL}"
image_limit=${LIFEVAULT_MAX_IMAGE_BYTES:-52428800}
video_limit=${LIFEVAULT_MAX_VIDEO_BYTES:-524288000}
output=${LIFEVAULT_CONFIG_OUTPUT:-/usr/share/nginx/html/runtime-config.js}

# Serialize a fixed allowlist, never the whole container environment.
config=$(jq -cn --arg api "$LIFEVAULT_API_BASE_URL" --arg image "$image_limit" --arg video "$video_limit" '
  def limit($max): test("^[1-9][0-9]*$") and (tonumber <= $max);
  if ($api | test("^https?://[A-Za-z0-9.-]+(:[0-9]+)?(/[A-Za-z0-9_./~-]*)?$"))
    and ($image | limit(52428800)) and ($video | limit(524288000))
  then {apiBaseUrl: $api, maxImageBytes: $image, maxVideoBytes: $video}
  else error("Invalid public API URL or media limits") end
')
printf 'globalThis.__LIFEVAULT_CONFIG__ = %s;\n' "$config" > "$output"
