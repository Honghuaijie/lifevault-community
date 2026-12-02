<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { usePlansStore } from '../stores/plans'
import type { Plan } from '../types/api'
import type { PlanInput } from '../api/plans'
import { ApiError } from '../types/api'
import PlanCard from '../components/PlanCard.vue'
import PlanForm from '../components/PlanForm.vue'
import AsyncState from '../components/AsyncState.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'

const plans = usePlansStore()
const showForm = ref(false)
const editing = ref<Plan | null>(null)
const pendingDelete = ref<Plan | null>(null)
const deleteDialogOpen = computed({
  get: () => pendingDelete.value !== null,
  set: (open: boolean) => { if (!open) pendingDelete.value = null }
})
const successMessage = ref('')
const deleteError = ref('')
const deleteBlocked = ref(false)

onMounted(() => {
  void load()
})

async function load(): Promise<void> {
  try {
    await plans.loadPlans()
  } catch {
    // The store keeps the user-readable error for the retry action.
  }
}

function openCreate(): void {
  successMessage.value = ''
  editing.value = null
  showForm.value = true
}

function openEdit(plan: Plan): void {
  successMessage.value = ''
  editing.value = plan
  showForm.value = true
}

function closeForm(): void {
  showForm.value = false
  editing.value = null
}

async function save(input: PlanInput): Promise<void> {
  try {
    if (editing.value) await plans.update({ ...input, id: editing.value.id })
    else await plans.create(input)
    closeForm()
    successMessage.value = '计划已保存'
  } catch {
    // The form displays the store error.
  }
}

function askRemove(plan: Plan): void {
  deleteError.value = ''
  deleteBlocked.value = false
  pendingDelete.value = plan
}

async function remove(): Promise<void> {
  const plan = pendingDelete.value
  pendingDelete.value = null
  if (!plan) return
  successMessage.value = ''
  try {
    await plans.remove(plan.id)
    successMessage.value = '计划已删除'
  } catch (error) {
    deleteError.value = plans.error
    deleteBlocked.value = error instanceof ApiError && error.code === 40902
  }
}
</script>

<template>
  <div>
    <header class="flex flex-wrap items-end justify-between gap-4">
      <div>
        <p class="text-sm font-medium text-blue-700">人生影像档案</p>
        <h1 class="mt-1 text-3xl font-semibold text-slate-900">我的计划</h1>
        <p class="mt-2 text-sm text-slate-500">按最近更新时间整理你的生活记录。</p>
      </div>
      <button class="rounded-lg bg-blue-600 px-4 py-2.5 font-medium text-white hover:bg-blue-700" type="button" @click="openCreate">创建计划</button>
    </header>

    <p v-if="successMessage" class="mt-5 rounded-lg bg-emerald-50 px-4 py-3 text-sm text-emerald-700" role="status">{{ successMessage }}</p>
    <div v-if="deleteError" class="mt-5 rounded-lg bg-red-50 px-4 py-3 text-sm text-red-700" role="alert">
      <p>{{ deleteError }}</p>
      <p v-if="deleteBlocked" class="mt-1">请先处理计划中的事件：将正常事件移到其他计划，或删除事件后在回收站永久删除。回收站中的事件也会阻止删除。</p>
    </div>
    <PlanForm v-if="showForm" class="mt-6" :plan="editing" :submitting="plans.loading" :server-error="plans.error" @save="save" @cancel="closeForm" />

    <AsyncState v-if="plans.loading && !plans.items.length" class="mt-8" state="loading"><template #loading>正在加载计划…</template></AsyncState>
    <AsyncState v-else-if="plans.error && !plans.items.length" class="mt-8" state="error" :error="plans.error" @retry="load" />
    <AsyncState v-else-if="!plans.items.length" class="mt-8" state="empty">
      <template #empty>
        <h2 class="text-lg font-semibold text-slate-900">还没有计划</h2>
        <p class="mt-2">创建第一个计划，开始整理人生片段。</p>
        <button class="mt-5 rounded-lg bg-blue-600 px-4 py-2.5 font-medium text-white hover:bg-blue-700" type="button" @click="openCreate">创建第一个计划</button>
      </template>
    </AsyncState>
    <section v-else class="mt-8 grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
      <PlanCard v-for="plan in plans.items" :key="plan.id" :plan="plan" @edit="openEdit(plan)" @delete="askRemove(plan)" />
    </section>
    <ConfirmDialog v-model="deleteDialogOpen" :title="`删除计划“${pendingDelete?.name || ''}”`" message="只有空计划可以删除。确认继续吗？" confirm-text="删除计划" danger @confirm="remove" />
  </div>
</template>
