import type { Plan } from '../types/api'
import { request } from './http'
import { collectPages } from './pagination'

interface PlanData {
  plan: Plan
}

export interface PlanInput {
  name: string
  description: string
}

export async function listPlans(): Promise<Plan[]> {
  return collectPages<Plan>('/v1/user/plans/list')
}

export async function getPlan(id: number): Promise<Plan> {
  const data = await request<PlanData>(`/v1/user/plans/get/${id}`)
  return data.plan
}

export async function createPlan(input: PlanInput): Promise<Plan> {
  const data = await request<PlanData>('/v1/user/plans/create', {
    method: 'POST',
    body: JSON.stringify(input)
  })
  return data.plan
}

export async function updatePlan(input: PlanInput & { id: number }): Promise<Plan> {
  const data = await request<PlanData>('/v1/user/plans/update', {
    method: 'POST',
    body: JSON.stringify(input)
  })
  return data.plan
}

export async function deletePlan(id: number): Promise<{ id: number }> {
  return request<{ id: number }>('/v1/user/plans/delete', {
    method: 'POST',
    body: JSON.stringify({ id })
  })
}
