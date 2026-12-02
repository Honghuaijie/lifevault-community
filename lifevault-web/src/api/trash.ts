import type { DeletedEvent, DeletedMedia, Event, Media } from '../types/api'
import { request } from './http'
import { collectPages } from './pagination'


export async function listDeletedEvents(): Promise<DeletedEvent[]> {
  return collectPages<DeletedEvent>('/v1/user/events/deletedList')
}

export async function restoreEvent(id: number): Promise<Event> {
  const data = await request<{ event: Event }>('/v1/user/events/restore', { method: 'POST', body: JSON.stringify({ id }) })
  return data.event
}

export async function permanentlyDeleteEvent(id: number): Promise<{ id: number }> {
  return request<{ id: number }>('/v1/user/events/permanentlyDelete', { method: 'POST', body: JSON.stringify({ id }) })
}

export async function listDeletedMedia(eventId: number): Promise<DeletedMedia[]> {
  return collectPages<DeletedMedia>(`/v1/user/media/deletedList?event_id=${encodeURIComponent(eventId)}`)
}

export async function restoreMedia(id: number): Promise<Media> {
  const data = await request<{ media: Media }>('/v1/user/media/restore', { method: 'POST', body: JSON.stringify({ id }) })
  return data.media
}

export async function permanentlyDeleteMedia(id: number): Promise<{ id: number }> {
  return request<{ id: number }>('/v1/user/media/permanentlyDelete', { method: 'POST', body: JSON.stringify({ id }) })
}
