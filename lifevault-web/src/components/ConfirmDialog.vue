<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'

const props = withDefaults(defineProps<{
  modelValue: boolean
  title: string
  message: string
  confirmText?: string
  cancelText?: string
  danger?: boolean
}>(), {
  confirmText: '确认',
  cancelText: '取消',
  danger: false
})
const emit = defineEmits<{ 'update:modelValue': [value: boolean]; confirm: []; cancel: [] }>()
const dialog = ref<HTMLElement | null>(null)
const cancelButton = ref<HTMLButtonElement | null>(null)
const confirmButton = ref<HTMLButtonElement | null>(null)

function close(): void {
  emit('update:modelValue', false)
  emit('cancel')
}

function confirm(): void {
  emit('confirm')
  emit('update:modelValue', false)
}

function handleKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape') {
    event.preventDefault()
    close()
    return
  }
  if (event.key !== 'Tab') return
  const focusable = [cancelButton.value, confirmButton.value].filter(Boolean) as HTMLButtonElement[]
  if (!focusable.length) return
  const currentIndex = focusable.indexOf(document.activeElement as HTMLButtonElement)
  const nextIndex = event.shiftKey
    ? (currentIndex <= 0 ? focusable.length - 1 : currentIndex - 1)
    : (currentIndex === focusable.length - 1 ? 0 : currentIndex + 1)
  event.preventDefault()
  focusable[nextIndex].focus()
}

watch(() => props.modelValue, (open) => {
  if (open) void nextTick(() => cancelButton.value?.focus())
})
</script>

<template>
  <Teleport to="body">
    <div v-if="modelValue" ref="dialog" class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/40 p-4" @keydown="handleKeydown">
      <section class="w-full max-w-md rounded-2xl bg-white p-6 shadow-xl" role="dialog" aria-modal="true" :aria-labelledby="`${title}-dialog-title`">
        <h2 :id="`${title}-dialog-title`" class="text-lg font-semibold text-slate-900">{{ title }}</h2>
        <p class="mt-3 whitespace-pre-wrap text-sm leading-6 text-slate-600">{{ message }}</p>
        <div class="mt-6 flex justify-end gap-3">
          <button ref="cancelButton" class="rounded-lg border border-slate-300 px-4 py-2.5 text-sm font-medium text-slate-700 hover:bg-slate-50" type="button" @click="close">{{ cancelText }}</button>
          <button ref="confirmButton" class="rounded-lg px-4 py-2.5 text-sm font-medium text-white" :class="danger ? 'bg-red-600 hover:bg-red-700' : 'bg-blue-600 hover:bg-blue-700'" type="button" @click="confirm">{{ confirmText }}</button>
        </div>
      </section>
    </div>
  </Teleport>
</template>
