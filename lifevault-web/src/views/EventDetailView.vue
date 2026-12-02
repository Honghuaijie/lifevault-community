<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useEventsStore } from '../stores/events'
import { parseNoteJson, type NoteDocument } from '../utils/note'
import RichTextEditor from '../components/RichTextEditor.vue'
import MediaGrid from '../components/MediaGrid.vue'
import UploadQueue from '../components/UploadQueue.vue'
import AsyncState from '../components/AsyncState.vue'

const route = useRoute()
const router = useRouter()
const events = useEventsStore()
const eventId = computed(() => Number(route.params.eventId))
const note = ref<NoteDocument>({ type: 'doc', content: [] })
const noteWarning = ref('')
const successMessage = ref('')

async function load(): Promise<void> {
  if (!Number.isInteger(eventId.value) || eventId.value <= 0) return
  try {
    const event = await events.loadEvent(eventId.value)
    const parsed = parseNoteJson(event.noteJson)
    note.value = parsed.document
    noteWarning.value = parsed.invalid ? '心得内容格式异常，暂时无法完整展示。' : ''
  } catch {
    // The store exposes the failure.
  }
}

onMounted(() => void load())

async function remove(): Promise<void> {
  const event = events.current
  if (!event || !window.confirm('确定删除这个事件吗？事件及其素材会进入回收站。')) return
  try {
    await events.remove(event.id, event.planId)
    await router.replace(`/plans/${event.planId}`)
  } catch {
    // The store exposes the failure.
  }
}
</script>

<template>
  <div>
    <AsyncState v-if="events.loading && !events.current" state="loading"><template #loading>正在加载事件…</template></AsyncState>
    <AsyncState v-else-if="events.error && !events.current" state="error" :error="events.error" @retry="load" />
    <template v-else-if="events.current">
      <button class="text-sm text-slate-600 hover:text-slate-900 hover:underline" type="button" @click="router.push(`/plans/${events.current!.planId}`)">← 返回计划</button>
      <header class="mt-5 flex flex-wrap items-start justify-between gap-4">
        <div>
          <p class="text-sm font-medium text-blue-700">事件详情</p>
          <h1 class="mt-1 text-3xl font-semibold text-slate-900">{{ events.current.name }}</h1>
          <p class="mt-2 text-sm text-slate-500">{{ events.current.eventDate }}<span v-if="events.current.location"> · {{ events.current.location }}</span></p>
        </div>
        <div class="flex flex-wrap gap-3">
          <RouterLink class="rounded-lg border border-slate-300 px-4 py-2.5 text-sm font-medium text-slate-700 hover:bg-slate-50" :to="`/events/${events.current.id}/edit`">编辑事件</RouterLink>
          <button class="rounded-lg border border-red-200 px-4 py-2.5 text-sm font-medium text-red-700 hover:bg-red-50" type="button" @click="remove">删除事件</button>
        </div>
      </header>

      <p v-if="successMessage" class="mt-5 rounded-lg bg-emerald-50 px-4 py-3 text-sm text-emerald-700" role="status">{{ successMessage }}</p>
      <section class="mt-8 rounded-2xl border border-slate-200 bg-white p-5 shadow-sm sm:p-8">
        <div class="flex items-center justify-between gap-4">
          <h2 class="text-xl font-semibold text-slate-900">心得</h2>
          <span v-if="noteWarning" class="text-xs text-amber-700" role="status">{{ noteWarning }}</span>
        </div>
        <p v-if="!note.content?.length" class="mt-4 text-sm text-slate-500">还没有心得，点击编辑事件开始记录。</p>
        <div v-else class="mt-4"><RichTextEditor v-model="note" :editable="false" /></div>
      </section>
      <MediaGrid :event-id="events.current.id" />
      <UploadQueue :event-id="events.current.id" :event-name="events.current.name" />
    </template>
  </div>
</template>
