<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useEventsStore } from '../stores/events'
import type { EventInput, EventUpdateInput } from '../api/events'
import EventForm from '../components/EventForm.vue'
import AsyncState from '../components/AsyncState.vue'

const route = useRoute()
const router = useRouter()
const events = useEventsStore()
const eventId = computed(() => Number(route.params.eventId))
const planId = computed(() => Number(route.params.planId || events.current?.planId || 0))
const isEditing = computed(() => route.name === 'event-edit')
const loadError = ref('')

onMounted(() => {
  if (isEditing.value && Number.isInteger(eventId.value) && eventId.value > 0) {
    void events.loadEvent(eventId.value).catch(() => { loadError.value = events.error })
  } else {
    events.clearCurrent()
  }
})

async function save(input: EventInput | EventUpdateInput): Promise<void> {
  try {
    const event = isEditing.value
      ? await events.update(input as EventUpdateInput, planId.value)
      : await events.create(input as EventInput)
    await router.replace(`/events/${event.id}`)
  } catch {
    // EventForm renders the store error.
  }
}

function cancel(): void {
  if (planId.value > 0) void router.push(`/plans/${planId.value}`)
  else void router.push('/plans')
}
</script>

<template>
  <div>
    <button class="text-sm text-slate-600 hover:text-slate-900 hover:underline" type="button" @click="cancel">← 返回计划</button>
    <div class="mt-5 max-w-3xl rounded-2xl border border-slate-200 bg-white p-5 shadow-sm sm:p-8">
      <p class="text-sm font-medium text-blue-700">{{ isEditing ? '编辑事件' : '创建事件' }}</p>
      <h1 class="mt-1 text-3xl font-semibold text-slate-900">{{ isEditing ? events.current?.name || '事件' : '记录一个事件' }}</h1>
      <AsyncState v-if="loadError" class="mt-4" state="error" :error="loadError" @retry="router.go(0)" />
      <AsyncState v-else-if="isEditing && !events.current" class="mt-5" state="loading"><template #loading>正在加载事件…</template></AsyncState>
      <EventForm v-else class="mt-8" :event="isEditing ? events.current : null" :plan-id="planId" :submitting="events.loading" :server-error="events.error" @save="save" @cancel="cancel" />
    </div>
  </div>
</template>
