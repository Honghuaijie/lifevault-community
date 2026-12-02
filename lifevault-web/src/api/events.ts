import type { Event } from '../types/api'
import { request } from './http'
import { collectPages } from './pagination'

interface EventData {
  event: Event
}

export interface EventInput {
  planId: number
  name: string
  eventDate: string
  location: string
  noteJson: string
}

export interface EventUpdateInput extends Omit<EventInput, 'planId'> {
  id: number
}

export async function listEvents(planId: number): Promise<Event[]> {
  return collectPages<Event>(`/v1/user/events/list?plan_id=${encodeURIComponent(planId)}`)
}

export async function getEvent(id: number): Promise<Event> {
  const data = await request<EventData>(`/v1/user/events/get/${id}`)
  return data.event
}

export async function createEvent(input: EventInput): Promise<Event> {
  const data = await request<EventData>('/v1/user/events/create', {
    method: 'POST',
    body: JSON.stringify(input)
  })
  return data.event
}

export async function updateEvent(input: EventUpdateInput): Promise<Event> {
  const data = await request<EventData>('/v1/user/events/update', {
    method: 'POST',
    body: JSON.stringify(input)
  })
  return data.event
}

export async function moveEvent(id: number, targetPlanId: number): Promise<Event> {
  const data = await request<EventData>('/v1/user/events/move', {
    method: 'POST',
    body: JSON.stringify({ id, targetPlanId })
  })
  return data.event
}

export async function deleteEvent(id: number): Promise<{ id: number }> {
  return request<{ id: number }>('/v1/user/events/delete', {
    method: 'POST',
    body: JSON.stringify({ id })
  })
}
