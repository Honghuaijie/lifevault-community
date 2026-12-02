import { afterEach, describe, expect, it, vi } from 'vitest'
import { batchDeleteMedia, createMediaUrl, getMedia, listMedia, prepareUpload } from './media'

describe('media api', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('uses the media endpoints and returns unwrapped data', async () => {
    const fetchMock = vi.fn().mockImplementation(async () => new Response(JSON.stringify({
      code: 0,
      message: 'ok',
      data: {
        uploadId: 'upload-1',
        objectKey: 'accounts/1/events/2/upload-1/original/photo.jpg',
        credential: { temporarySecretId: 'id', temporarySecretKey: 'key', sessionToken: 'token', expiredAt: '2026-09-06T10:00:00Z', region: 'ap-shanghai', bucket: 'bucket' },
        media: { id: 3 },
        items: [{ id: 3 }],
        usage: 'original',
        url: 'https://example.test/original',
        expiredAt: '2026-09-06T10:05:00Z'
      }
    }), { status: 200, headers: { 'Content-Type': 'application/json' } }))
    vi.stubGlobal('fetch', fetchMock)

    await prepareUpload({ eventId: 2, originalName: 'photo.jpg', mimeType: 'image/jpeg', sizeBytes: 10, fingerprint: 'abc' })
    await listMedia(2)
    await getMedia(3)
    await createMediaUrl(3, 'original')

    expect(fetchMock.mock.calls.map(([path]) => path)).toEqual([
      '/v1/user/media/prepareUpload',
      '/v1/user/media/list?event_id=2',
      '/v1/user/media/get/3',
      '/v1/user/media/createUrl'
    ])
    expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toEqual({ eventId: 2, originalName: 'photo.jpg', mimeType: 'image/jpeg', sizeBytes: 10, fingerprint: 'abc' })
    expect(JSON.parse(fetchMock.mock.calls[3][1].body)).toEqual({ id: 3, usage: 'original' })
  })

  it('deletes multiple media items with one request', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(JSON.stringify({
      code: 0,
      message: 'ok',
      data: { items: [{ id: 3 }, { id: 4 }], total: 2 }
    }), { status: 200, headers: { 'Content-Type': 'application/json' } }))
    vi.stubGlobal('fetch', fetchMock)

    const deleted = await batchDeleteMedia([3, 4])

    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(fetchMock.mock.calls[0][0]).toBe('/v1/user/media/batchDelete')
    expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toEqual({ ids: [3, 4] })
    expect(deleted.map((item) => item.id)).toEqual([3, 4])
  })
})
