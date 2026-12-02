import type { DeletedMedia, Media, UploadCredential } from '../types/api'
import { request } from './http'
import { collectPages } from './pagination'

export interface PrepareUploadInput {
  uploadId?: string
  eventId: number
  originalName: string
  mimeType: string
  sizeBytes: number
  fingerprint: string
}

export interface DuplicateMediaHint {
  mediaId: number
  status: string
  deleted: boolean
}

export interface PrepareUploadData {
  uploaded?: boolean
  uploadId: string
  objectKey: string
  credential?: UploadCredential
  duplicate?: DuplicateMediaHint
}

interface MediaData { media: Media }
interface BatchDeleteMediaData { items: DeletedMedia[]; total: number }

export interface MediaUrl {
  usage: string
  url: string
  expiredAt: string
}

export async function prepareUpload(input: PrepareUploadInput): Promise<PrepareUploadData> {
  return request<PrepareUploadData>('/v1/user/media/prepareUpload', { method: 'POST', body: JSON.stringify(input) })
}

export async function confirmUpload(uploadId: string): Promise<Media> {
  const data = await request<MediaData>('/v1/user/media/confirmUpload', { method: 'POST', body: JSON.stringify({ uploadId }) })
  return data.media
}

export async function listMedia(eventId: number): Promise<Media[]> {
  return collectPages<Media>(`/v1/user/media/list?event_id=${encodeURIComponent(eventId)}`)
}

export async function getMedia(id: number): Promise<Media> {
  const data = await request<MediaData>(`/v1/user/media/get/${id}`)
  return data.media
}

export async function createMediaUrl(id: number, usage: string): Promise<MediaUrl> {
  return request<MediaUrl>('/v1/user/media/createUrl', { method: 'POST', body: JSON.stringify({ id, usage }) })
}

export async function deleteMedia(id: number): Promise<Media> {
  const data = await request<{ media: Media }>('/v1/user/media/delete', { method: 'POST', body: JSON.stringify({ id }) })
  return data.media
}

export async function batchDeleteMedia(ids: number[]): Promise<DeletedMedia[]> {
  const data = await request<BatchDeleteMediaData>('/v1/user/media/batchDelete', { method: 'POST', body: JSON.stringify({ ids }) })
  return data.items
}

export async function listDeletedMedia(eventId?: number): Promise<Media[]> {
  const query = eventId === undefined ? '' : `?event_id=${encodeURIComponent(eventId)}`
  return collectPages<Media>(`/v1/user/media/deletedList${query}`)
}

export async function restoreMedia(id: number): Promise<Media> {
  const data = await request<MediaData>('/v1/user/media/restore', { method: 'POST', body: JSON.stringify({ id }) })
  return data.media
}

export async function permanentlyDeleteMedia(id: number): Promise<{ id: number }> {
  return request<{ id: number }>('/v1/user/media/permanentlyDelete', { method: 'POST', body: JSON.stringify({ id }) })
}
