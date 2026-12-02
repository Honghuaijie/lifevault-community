import type { Account } from '../types/api'
import { request } from './http'

interface AccountData {
  account: Account
}

export interface LoginInput {
  username: string
  password: string
}

export interface ChangePasswordInput {
  currentPassword: string
  newPassword: string
}

export async function login(input: LoginInput): Promise<Account> {
  const data = await request<AccountData>('/v1/public/auth/login', {
    method: 'POST',
    body: JSON.stringify(input)
  })
  return data.account
}

export async function getAccount(): Promise<Account> {
  const data = await request<AccountData>('/v1/user/account/get')
  return data.account
}

export function logout(): Promise<Record<string, never>> {
  return request('/v1/user/auth/logout', {
    method: 'POST',
    body: JSON.stringify({})
  })
}

export function logoutAll(): Promise<Record<string, never>> {
  return request('/v1/user/auth/logoutAll', {
    method: 'POST',
    body: JSON.stringify({})
  })
}

export function changePassword(input: ChangePasswordInput): Promise<Record<string, never>> {
  return request('/v1/user/account/changePassword', {
    method: 'POST',
    body: JSON.stringify(input)
  })
}
