<script setup lang="ts">
import { useRouter } from 'vue-router'
import type { Plan } from '../types/api'

const props = defineProps<{ plan: Plan }>()
const emit = defineEmits<{ edit: []; delete: [] }>()
const router = useRouter()

function openPlan(): void {
  void router.push(`/plans/${props.plan.id}`)
}
</script>

<template>
  <article class="flex h-full cursor-pointer flex-col rounded-2xl border border-slate-200 bg-white p-5 shadow-sm transition hover:border-blue-300 hover:shadow-md" role="link" tabindex="0" :aria-label="`打开计划${plan.name}`" @click="openPlan" @keydown.enter.prevent="openPlan" @keydown.space.prevent="openPlan">
    <div class="flex items-start justify-between gap-4">
      <div class="min-w-0">
        <RouterLink class="text-lg font-semibold text-slate-900 hover:text-blue-700" :to="`/plans/${plan.id}`" @click.stop>
          {{ plan.name }}
        </RouterLink>
        <p class="mt-2 line-clamp-3 min-h-18 whitespace-pre-wrap text-sm text-slate-600">
          {{ plan.description || '还没有简介' }}
        </p>
      </div>
      <span class="shrink-0 rounded-full bg-slate-100 px-2.5 py-1 text-xs text-slate-600">
        {{ plan.eventCount }} 个事件
      </span>
    </div>
    <div class="mt-auto flex items-center gap-3 pt-6 text-sm">
      <RouterLink class="font-medium text-blue-700 hover:underline" :to="`/plans/${plan.id}`" @click.stop>查看计划</RouterLink>
      <button class="text-slate-600 hover:text-slate-900 hover:underline" type="button" @click.stop="emit('edit')">编辑</button>
      <button class="ml-auto text-red-700 hover:underline" type="button" @click.stop="emit('delete')">删除</button>
    </div>
  </article>
</template>
