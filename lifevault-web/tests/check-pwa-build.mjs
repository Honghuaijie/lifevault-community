import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

// Validate the generated worker: a successful build alone does not ensure
// Workbox can bind its navigation handler to a precached resource.
const worker = readFileSync(new URL('../dist/sw.js', import.meta.url), 'utf8')
const origin = 'https://lifevault.example/'
const fallback = worker.match(/createHandlerBoundToURL\(["']([^"']+)["']\)/)?.[1]
assert.ok(fallback, 'Generated worker must have a navigation fallback')
const precached = [...worker.matchAll(/\burl:["']([^"']+)["']/g)]
  .map((match) => new URL(match[1], origin).href)
assert.ok(precached.includes(new URL(fallback, origin).href),
  `Navigation fallback ${fallback} is not precached`)
assert.ok(!precached.includes(new URL('runtime-config.js', origin).href),
  'Runtime configuration must not be precached')
console.log('PWA build checks passed')
