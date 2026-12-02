import { sha256 } from '@noble/hashes/sha256'

const FINGERPRINT_SAMPLE_SIZE = 64 * 1024
const FINGERPRINT_VERSION = 'lifevault-media-fingerprint-v1\0'

export interface ChunkedFile {
  size: number
  slice(start: number, end: number): Blob
}

function toHex(bytes: Uint8Array): string {
  return Array.from(bytes, (byte) => byte.toString(16).padStart(2, '0')).join('')
}

function fingerprintRanges(size: number): Array<[number, number]> {
  if (size <= FINGERPRINT_SAMPLE_SIZE * 3) return [[0, size]]
  const middleStart = Math.floor((size - FINGERPRINT_SAMPLE_SIZE) / 2)
  return [
    [0, FINGERPRINT_SAMPLE_SIZE],
    [middleStart, middleStart + FINGERPRINT_SAMPLE_SIZE],
    [size - FINGERPRINT_SAMPLE_SIZE, size]
  ]
}

export async function fingerprintFile(file: ChunkedFile, onProgress?: (progress: number) => void): Promise<string> {
  const hash = sha256.create()
  hash.update(new TextEncoder().encode(`${FINGERPRINT_VERSION}${file.size}\0`))
  const ranges = fingerprintRanges(file.size)
  for (const [index, [start, end]] of ranges.entries()) {
    hash.update(new Uint8Array(await file.slice(start, end).arrayBuffer()))
    onProgress?.((index + 1) / ranges.length)
  }
  return toHex(hash.digest())
}
