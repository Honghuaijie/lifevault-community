<script setup lang="ts">
import { ref, watch } from 'vue'
import type { Plan } from '../types/api'
import type { PlanInput } from '../api/plans'

const props = withDefaults(defineProps<{ plan?: Plan | null; submitting?: boolean; serverError?: string }>(), {
  plan: null,
  submitting: false,
  serverError: ''
})
const emit = defineEmits<{ save: [input: PlanInput]; cancel: [] }>()

const name = ref('')
const description = ref('')
const validationError = ref('')

function syncForm(plan: Plan | null | undefined): void {
  name.value = plan?.name || ''
  description.value = plan?.description || ''
  validationError.value = ''
}

watch(() => props.plan, syncForm, { immediate: true })

function submit(): void {
  const normalizedName = name.value.trim()
  if (!normalizedName) {
    validationError.value = '请输入计划名称'
    return
  }
  validationError.value = ''
  emit('save', { name: normalizedName, description: description.value.trim() })
}
</script>

<template>
  <form class="rounded-2xl border border-blue-100 bg-blue-50/50 p-5" @submit.prevent="submit">
    <div class="flex items-start justify-between gap-4">
      <h2 class="text-lg font-semibold text-slate-900">{{ plan ? '编辑计划' : '创建计划' }}</h2>
      <button class="text-sm text-slate-600 hover:underline" type="button" @click="emit('cancel')">取消</button>
    </div>
    <label class="mt-5 block">
      <span class="text-sm font-medium text-slate-700">计划名称</span>
      <input v-model="name" class="mt-2 w-full rounded-lg border border-slate-300 bg-white px-3 py-2.5" maxlength="100" required />
    </label>
    <label class="mt-4 block">
      <span class="text-sm font-medium text-slate-700">简介（选填）</span>
      <textarea v-model="description" class="mt-2 min-h-24 w-full rounded-lg border border-slate-300 bg-white px-3 py-2.5" maxlength="500" />
    </label>
    <p v-if="validationError || serverError" class="mt-3 text-sm text-red-700" role="alert">{{ validationError || serverError }}</p>
    <button class="mt-5 rounded-lg bg-blue-600 px-4 py-2.5 font-medium text-white hover:bg-blue-700 disabled:opacity-60" type="submit" :disabled="submitting">
      {{ submitting ? '保存中…' : '保存计划' }}
    </button>
  </form>
</template>
