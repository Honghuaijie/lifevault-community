import { defineStore } from 'pinia'
import { ref } from 'vue'
import * as eventsApi from '../api/events'
import type { EventInput, EventUpdateInput } from '../api/events'
import type { Event } from '../types/api'

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : '事件操作失败，请稍后重试'
}

export const useEventsStore = defineStore('events', () => {
  const items = ref<Event[]>([])
  const current = ref<Event | null>(null)
  const loading = ref(false)
  const error = ref('')

  async function loadEvents(planId: number): Promise<void> {
    loading.value = true
    error.value = ''
    try {
      items.value = await eventsApi.listEvents(planId)
    } catch (reason) {
      error.value = errorMessage(reason)
      throw reason
    } finally {
      loading.value = false
    }
  }

  async function loadEvent(id: number): Promise<Event> {
    loading.value = true
    error.value = ''
    try {
      current.value = await eventsApi.getEvent(id)
      return current.value
    } catch (reason) {
      error.value = errorMessage(reason)
      throw reason
    } finally {
      loading.value = false
    }
  }

  async function create(input: EventInput): Promise<Event> {
    loading.value = true
    error.value = ''
    try {
      const event = await eventsApi.createEvent(input)
      await loadEvents(input.planId)
      current.value = event
      return event
    } catch (reason) {
      error.value = errorMessage(reason)
      throw reason
    } finally {
      loading.value = false
    }
  }

  async function update(input: EventUpdateInput, planId: number): Promise<Event> {
    loading.value = true
    error.value = ''
    try {
      const event = await eventsApi.updateEvent(input)
      current.value = event
      await loadEvents(planId)
      return event
    } catch (reason) {
      error.value = errorMessage(reason)
      throw reason
    } finally {
      loading.value = false
    }
  }

  async function move(id: number, targetPlanId: number, sourcePlanId: number): Promise<Event> {
    loading.value = true
    error.value = ''
    try {
      const event = await eventsApi.moveEvent(id, targetPlanId)
      await loadEvents(sourcePlanId)
      current.value = event
      return event
    } catch (reason) {
      error.value = errorMessage(reason)
      throw reason
    } finally {
      loading.value = false
    }
  }

  async function remove(id: number, planId: number): Promise<void> {
    loading.value = true
    error.value = ''
    try {
      await eventsApi.deleteEvent(id)
      await loadEvents(planId)
      if (current.value?.id === id) current.value = null
    } catch (reason) {
      error.value = errorMessage(reason)
      throw reason
    } finally {
      loading.value = false
    }
  }

  function clearCurrent(): void {
    current.value = null
  }

  return { items, current, loading, error, loadEvents, loadEvent, create, update, move, remove, clearCurrent }
})
