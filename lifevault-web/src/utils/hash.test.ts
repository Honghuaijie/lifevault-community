import { describe, expect, it, vi } from 'vitest'
import { fingerprintFile } from './hash'

function sampledFile(size: number, byte = 97) {
  return {
    size,
    slice: vi.fn((start: number, end: number) => ({
      arrayBuffer: async () => new Uint8Array(end - start).fill(byte).buffer
    }))
  }
}

describe('fingerprintFile', () => {
  it('reads a small file once and reports completion', async () => {
    const file = sampledFile(3)
    const progress: number[] = []

    await fingerprintFile(file, (value) => progress.push(value))

    expect(file.slice.mock.calls).toEqual([[0, 3]])
    expect(progress).toEqual([1])
  })

  it('reads only the first, middle, and final 64 KiB samples of a large file', async () => {
    const kib = 1024
    const file = sampledFile(256 * kib)
    const progress: number[] = []

    await fingerprintFile(file, (value) => progress.push(value))

    expect(file.slice.mock.calls).toEqual([
      [0, 64 * kib],
      [96 * kib, 160 * kib],
      [192 * kib, 256 * kib]
    ])
    expect(progress).toEqual([1 / 3, 2 / 3, 1])
  })

  it('includes the file size even when sampled bytes are identical', async () => {
    await expect(fingerprintFile(sampledFile(3, 97))).resolves.not.toBe(await fingerprintFile(sampledFile(4, 97)))
  })
})
