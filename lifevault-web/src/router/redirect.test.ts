import { afterEach, describe, expect, it, vi } from 'vitest'
import { safeRedirect } from './redirect'

describe('safeRedirect', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it.each([
    ['/\\evil.com', undefined],
    ['//evil.com', undefined],
    ['https://evil.com', undefined],
    ['/plans', '/plans']
  ])('maps %s to %s', (candidate, expected) => {
    vi.stubGlobal('window', { location: { origin: 'https://lifevault.example' } })
    expect(safeRedirect(candidate)).toBe(expected)
  })
})
