<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useEventsStore } from '../stores/events'
import { usePlansStore } from '../stores/plans'
import type { Plan } from '../types/api'
import type { PlanInput } from '../api/plans'
import EventCard from '../components/EventCard.vue'
import PlanForm from '../components/PlanForm.vue'
import AsyncState from '../components/AsyncState.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'

const route = useRoute()
const router = useRouter()
const plans = usePlansStore()
const events = useEventsStore()
const editingPlan = ref(false)
const pendingDeleteEventId = ref<number | null>(null)
const deleteEventDialogOpen = computed({
  get: () => pendingDeleteEventId.value !== null,
  set: (open: boolean) => { if (!open) pendingDeleteEventId.value = null }
})
const successMessage = ref('')

const planId = computed(() => Number(route.params.planId))
const otherPlans = computed(() => plans.items.filter((plan) => plan.id !== planId.value))
const loading = computed(() => plans.loading || events.loading)

onMounted(() => {
  void load()
})

watch(planId, () => {
  void load()
})

async function load(): Promise<void> {
  if (!Number.isInteger(planId.value) || planId.value <= 0) return
  successMessage.value = ''
  try {
    await Promise.all([plans.loadPlan(planId.value), events.loadEvents(planId.value), plans.loadPlans()])
  } catch {
    // Individual stores expose the user-readable error.
  }
}

function startEdit(): void {
  editingPlan.value = true
  successMessage.value = ''
}

async function savePlan(input: PlanInput): Promise<void> {
  if (!plans.current) return
  try {
    await plans.update({ ...input, id: plans.current.id })
    editingPlan.value = false
    successMessage.value = '计划已保存'
  } catch {
    // PlanForm renders the store error.
  }
}

function askRemoveEvent(id: number): void {
  pendingDeleteEventId.value = id
}

async function removeEvent(): Promise<void> {
  const id = pendingDeleteEventId.value
  pendingDeleteEventId.value = null
  if (id === null) return
  try {
    await events.remove(id, planId.value)
    await plans.loadPlan(planId.value)
    successMessage.value = '事件已移入回收站'
  } catch {
    // The store displays the error.
  }
}

async function moveEvent(id: number, targetPlanId: number): Promise<void> {
  try {
    await events.move(id, targetPlanId, planId.value)
    await plans.loadPlan(planId.value)
    successMessage.value = '事件已移动'
  } catch {
    // The store displays the error.
  }
}

function eventError(): string {
  return events.error || plans.error
}
</script>

<template>
  <div v-if="!Number.isInteger(planId) || planId <= 0" class="rounded-2xl bg-red-50 p-6 text-red-700" role="alert">计划编号无效。</div>
  <div v-else>
    <button class="text-sm text-slate-600 hover:text-slate-900 hover:underline" type="button" @click="router.push('/plans')">← 返回计划</button>
    <AsyncState v-if="loading && !plans.current" class="mt-8" state="loading"><template #loading>正在加载计划…</template></AsyncState>
    <AsyncState v-else-if="plans.error && !plans.current" class="mt-8" state="error" :error="plans.error" @retry="load" />
    <template v-else-if="plans.current">
      <header class="mt-5 flex flex-wrap items-start justify-between gap-4">
        <div>
          <p class="text-sm font-medium text-blue-700">计划详情</p>
          <h1 class="mt-1 text-3xl font-semibold text-slate-900">{{ plans.current.name }}</h1>
          <p class="mt-2 max-w-2xl whitespace-pre-wrap text-sm text-slate-600">{{ plans.current.description || '还没有简介' }}</p>
        </div>
        <div class="flex flex-wrap gap-3">
          <button class="rounded-lg border border-slate-300 px-4 py-2.5 text-sm font-medium text-slate-700 hover:bg-slate-50" type="button" @click="startEdit">编辑计划</button>
          <RouterLink class="rounded-lg bg-blue-600 px-4 py-2.5 text-sm font-medium text-white hover:bg-blue-700" :to="`/plans/${plans.current.id}/events/new`">创建事件</RouterLink>
        </div>
      </header>

      <p v-if="successMessage" class="mt-5 rounded-lg bg-emerald-50 px-4 py-3 text-sm text-emerald-700" role="status">{{ successMessage }}</p>
      <PlanForm v-if="editingPlan" class="mt-6" :plan="plans.current" :submitting="plans.loading" :server-error="plans.error" @save="savePlan" @cancel="editingPlan = false" />

      <section class="mt-8">
        <div class="flex items-end justify-between gap-4">
          <div>
            <h2 class="text-xl font-semibold text-slate-900">事件</h2>
            <p class="mt-1 text-sm text-slate-500">按发生日期倒序展示。</p>
          </div>
          <span class="text-sm text-slate-500">{{ events.items.length }} 个事件</span>
        </div>
        <AsyncState v-if="eventError()" class="mt-5" state="error" :error="eventError()" @retry="load" />
        <AsyncState v-else-if="events.loading && !events.items.length" class="mt-5" state="loading"><template #loading>正在加载事件…</template></AsyncState>
        <AsyncState v-else-if="!events.items.length" class="mt-5" state="empty">
          <template #empty>
            <p>这个计划还没有事件。</p>
            <RouterLink class="mt-4 inline-block font-medium text-blue-700 hover:underline" :to="`/plans/${plans.current.id}/events/new`">创建第一个事件</RouterLink>
          </template>
        </AsyncState>
        <div v-else class="mt-5 grid gap-4 lg:grid-cols-2">
          <EventCard v-for="event in events.items" :key="event.id" :event="event" :other-plans="otherPlans" :disabled="events.loading" @delete="askRemoveEvent(event.id)" @move="moveEvent(event.id, $event)" />
        </div>
      </section>
    </template>
    <ConfirmDialog v-model="deleteEventDialogOpen" title="删除事件" message="事件及其媒体会进入回收站，确认继续吗？" confirm-text="删除事件" danger @confirm="removeEvent" />
  </div>
</template>
