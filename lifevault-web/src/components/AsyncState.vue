<script setup lang="ts">
type AsyncStateKind = 'loading' | 'empty' | 'error' | 'ready'

const props = withDefaults(defineProps<{ state: AsyncStateKind; error?: string }>(), { error: '' })
const emit = defineEmits<{ retry: [] }>()
</script>

<template>
  <div v-if="props.state === 'loading'" class="py-8 text-sm text-slate-500" role="status">
    <slot name="loading">正在加载…</slot>
  </div>
  <div v-else-if="props.state === 'empty'" class="rounded-2xl border border-dashed border-slate-300 bg-white p-8 text-center text-sm text-slate-500">
    <slot name="empty">暂无内容。</slot>
  </div>
  <div v-else-if="props.state === 'error'" class="rounded-lg bg-red-50 px-4 py-3 text-sm text-red-700" role="alert">
    <slot name="error">{{ props.error || '加载失败，请重试。' }}</slot>
    <button class="ml-2 font-medium underline" type="button" @click="emit('retry')">重试</button>
  </div>
  <slot v-else />
</template>
