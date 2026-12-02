import { defineStore } from 'pinia'
import { ref } from 'vue'
import * as plansApi from '../api/plans'
import type { PlanInput } from '../api/plans'
import type { Plan } from '../types/api'

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : '计划操作失败，请稍后重试'
}

export const usePlansStore = defineStore('plans', () => {
  const items = ref<Plan[]>([])
  const current = ref<Plan | null>(null)
  const loading = ref(false)
  const error = ref('')

  async function loadPlans(): Promise<void> {
    loading.value = true
    error.value = ''
    try {
      items.value = await plansApi.listPlans()
    } catch (reason) {
      error.value = errorMessage(reason)
      throw reason
    } finally {
      loading.value = false
    }
  }

  async function loadPlan(id: number): Promise<Plan> {
    loading.value = true
    error.value = ''
    try {
      current.value = await plansApi.getPlan(id)
      return current.value
    } catch (reason) {
      error.value = errorMessage(reason)
      throw reason
    } finally {
      loading.value = false
    }
  }

  async function create(input: PlanInput): Promise<Plan> {
    loading.value = true
    error.value = ''
    try {
      const plan = await plansApi.createPlan(input)
      await loadPlans()
      return plan
    } catch (reason) {
      error.value = errorMessage(reason)
      throw reason
    } finally {
      loading.value = false
    }
  }

  async function update(input: PlanInput & { id: number }): Promise<Plan> {
    loading.value = true
    error.value = ''
    try {
      const plan = await plansApi.updatePlan(input)
      current.value = plan
      await loadPlans()
      return plan
    } catch (reason) {
      error.value = errorMessage(reason)
      throw reason
    } finally {
      loading.value = false
    }
  }

  async function remove(id: number): Promise<void> {
    loading.value = true
    error.value = ''
    try {
      await plansApi.deletePlan(id)
      await loadPlans()
    } catch (reason) {
      error.value = errorMessage(reason)
      throw reason
    } finally {
      loading.value = false
    }
  }

  function clearCurrent(): void {
    current.value = null
  }

  return { items, current, loading, error, loadPlans, loadPlan, create, update, remove, clearCurrent }
})
