<script setup lang="ts">
import { ref, watch } from 'vue'
import type { Event } from '../types/api'
import type { EventInput, EventUpdateInput } from '../api/events'
import { EMPTY_NOTE_DOCUMENT, parseNoteJson, type NoteDocument } from '../utils/note'
import RichTextEditor from './RichTextEditor.vue'

const props = withDefaults(defineProps<{ event?: Event | null; planId: number; submitting?: boolean; serverError?: string }>(), {
  event: null,
  submitting: false,
  serverError: ''
})
const emit = defineEmits<{ save: [input: EventInput | EventUpdateInput]; cancel: [] }>()

const name = ref('')
const eventDate = ref('')
const location = ref('')
const note = ref<NoteDocument>({ ...EMPTY_NOTE_DOCUMENT })
const validationError = ref('')
const noteWarning = ref('')

function syncForm(event: Event | null | undefined): void {
  name.value = event?.name || ''
  eventDate.value = event?.eventDate || ''
  location.value = event?.location || ''
  const parsed = parseNoteJson(event?.noteJson)
  note.value = parsed.document
  noteWarning.value = parsed.invalid ? '原心得内容格式异常，已使用空白编辑器。保存后会覆盖原内容。' : ''
  validationError.value = ''
}

watch(() => props.event, syncForm, { immediate: true })

function validDate(value: string): boolean {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) return false
  const date = new Date(`${value}T00:00:00Z`)
  return !Number.isNaN(date.getTime()) && date.toISOString().slice(0, 10) === value
}

function submit(): void {
  if (!name.value.trim()) {
    validationError.value = '请输入事件名称'
    return
  }
  if (!validDate(eventDate.value)) {
    validationError.value = '请输入有效的 YYYY-MM-DD 日期'
    return
  }
  validationError.value = ''
  const common = {
    name: name.value.trim(),
    eventDate: eventDate.value,
    location: location.value.trim(),
    noteJson: JSON.stringify(note.value)
  }
  if (props.event) emit('save', { ...common, id: props.event.id })
  else emit('save', { ...common, planId: props.planId })
}
</script>

<template>
  <form class="space-y-5" @submit.prevent="submit">
    <label class="block">
      <span class="text-sm font-medium text-slate-700">事件名称</span>
      <input v-model="name" class="mt-2 w-full rounded-lg border border-slate-300 bg-white px-3 py-2.5" maxlength="100" required />
    </label>
    <div class="grid gap-5 sm:grid-cols-2">
      <label class="block">
        <span class="text-sm font-medium text-slate-700">发生日期</span>
        <input v-model="eventDate" class="mt-2 w-full rounded-lg border border-slate-300 bg-white px-3 py-2.5" type="date" required />
      </label>
      <label class="block">
        <span class="text-sm font-medium text-slate-700">地点（选填）</span>
        <input v-model="location" class="mt-2 w-full rounded-lg border border-slate-300 bg-white px-3 py-2.5" maxlength="200" />
      </label>
    </div>
    <div>
      <div class="flex items-center justify-between gap-4">
        <h2 class="text-sm font-medium text-slate-700">心得（选填）</h2>
        <p v-if="noteWarning" class="text-xs text-amber-700" role="status">{{ noteWarning }}</p>
      </div>
      <div class="mt-2"><RichTextEditor v-model="note" /></div>
    </div>
    <p v-if="validationError || serverError" class="text-sm text-red-700" role="alert">{{ validationError || serverError }}</p>
    <div class="flex flex-wrap gap-3">
      <button class="rounded-lg bg-blue-600 px-4 py-2.5 font-medium text-white hover:bg-blue-700 disabled:opacity-60" type="submit" :disabled="submitting">
        {{ submitting ? '保存中…' : '保存事件' }}
      </button>
      <button class="rounded-lg border border-slate-300 px-4 py-2.5 font-medium text-slate-700 hover:bg-slate-50" type="button" @click="emit('cancel')">取消</button>
    </div>
  </form>
</template>
