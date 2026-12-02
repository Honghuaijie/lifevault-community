<script setup lang="ts">
import { useRouter } from 'vue-router'
import type { Event, Plan } from '../types/api'

const props = withDefaults(defineProps<{ event: Event; otherPlans?: Plan[]; disabled?: boolean }>(), {
  otherPlans: () => [],
  disabled: false
})
const emit = defineEmits<{ edit: []; delete: []; move: [targetPlanId: number] }>()
const router = useRouter()

function openEvent(): void {
  void router.push(`/events/${props.event.id}`)
}

function changePlan(value: string): void {
  const targetPlanId = Number(value)
  if (targetPlanId > 0) emit('move', targetPlanId)
}
</script>

<template>
  <article class="cursor-pointer rounded-2xl border border-slate-200 bg-white p-4 shadow-sm transition hover:border-blue-300 hover:shadow-md" role="link" tabindex="0" :aria-label="`打开事件${event.name}`" @click="openEvent" @keydown.enter.prevent="openEvent" @keydown.space.prevent="openEvent">
    <div class="flex items-start justify-between gap-3">
      <div class="min-w-0">
        <RouterLink class="font-semibold text-slate-900 hover:text-blue-700" :to="`/events/${event.id}`" @click.stop>
          {{ event.name }}
        </RouterLink>
        <p class="mt-1 text-sm text-slate-500">{{ event.eventDate }}<span v-if="event.location"> · {{ event.location }}</span></p>
      </div>
      <div class="flex shrink-0 items-center gap-2 text-sm">
        <RouterLink class="text-blue-700 hover:underline" :to="`/events/${event.id}/edit`" @click.stop>编辑</RouterLink>
        <button class="text-red-700 hover:underline" type="button" :disabled="disabled" @click.stop="emit('delete')">删除</button>
      </div>
    </div>
    <label v-if="otherPlans.length" class="mt-4 flex items-center gap-2 text-sm text-slate-600" @click.stop>
      <span>移动到</span>
      <select class="min-w-0 flex-1 rounded-lg border border-slate-300 bg-white px-2 py-1.5 text-slate-900" :disabled="disabled" @click.stop @change="changePlan(($event.target as HTMLSelectElement).value)">
        <option value="">选择其他计划</option>
        <option v-for="plan in otherPlans" :key="plan.id" :value="plan.id">{{ plan.name }}</option>
      </select>
    </label>
  </article>
</template>
