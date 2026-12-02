type RuntimeConfig = {
  apiBaseUrl?: string
  maxImageBytes?: string
  maxVideoBytes?: string
}

declare global {
  var __LIFEVAULT_CONFIG__: RuntimeConfig | undefined
}

// Only public settings belong here; all browser-delivered values are readable.
export function publicConfig() {
  const runtime = globalThis.__LIFEVAULT_CONFIG__
  return {
    apiBaseUrl: runtime?.apiBaseUrl ?? import.meta.env.VITE_API_BASE_URL ?? '',
    maxImageBytes: runtime?.maxImageBytes ?? import.meta.env.VITE_MEDIA_MAX_IMAGE_BYTES,
    maxVideoBytes: runtime?.maxVideoBytes ?? import.meta.env.VITE_MEDIA_MAX_VIDEO_BYTES
  }
}
