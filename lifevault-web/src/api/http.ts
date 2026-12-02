import { ApiError, type ApiResponse } from '../types/api'
import { publicConfig } from '../config'

const NETWORK_ERROR_MESSAGE = '网络请求失败，请稍后重试'
const INVALID_RESPONSE_MESSAGE = '服务器返回了无效响应'

type UnauthorizedHandler = () => void | Promise<void>

let unauthorizedHandler: UnauthorizedHandler | undefined

export function registerUnauthorizedHandler(handler: UnauthorizedHandler): () => void {
  unauthorizedHandler = handler
  return () => {
    if (unauthorizedHandler === handler) unauthorizedHandler = undefined
  }
}

function buildUrl(path: string): string {
  const baseUrl = publicConfig().apiBaseUrl.replace(/\/+$/, '')
  const normalizedPath = path.startsWith('/') ? path : `/${path}`
  return `${baseUrl}${normalizedPath}`
}

function responseMessage(status: number): string {
  return status > 0 ? `请求失败（HTTP ${status}）` : NETWORK_ERROR_MESSAGE
}

export async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers)
  headers.set('Accept', 'application/json')
  if (init.body !== undefined && init.body !== null && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }

  let response: Response
  try {
    response = await fetch(buildUrl(path), {
      ...init,
      headers,
      credentials: 'include'
    })
  } catch {
    throw new ApiError(NETWORK_ERROR_MESSAGE, 0, -1)
  }

  if (response.status === 401 && unauthorizedHandler) {
    try {
      await unauthorizedHandler()
    } catch {
      // Session invalidation failures must not replace the API error.
    }
  }

  let decoded: unknown
  try {
    decoded = await response.json()
  } catch {
    throw new ApiError(responseMessage(response.status), response.status, -1)
  }

  if (
    decoded === null ||
    typeof decoded !== 'object' ||
    Array.isArray(decoded) ||
    typeof (decoded as Partial<ApiResponse<T>>).code !== 'number' ||
    typeof (decoded as Partial<ApiResponse<T>>).message !== 'string'
  ) {
    throw new ApiError(INVALID_RESPONSE_MESSAGE, response.status, -1)
  }

  const payload = decoded as ApiResponse<T>

  if (!response.ok || payload.code !== 0) {
    const message = typeof payload.message === 'string' && payload.message
      ? payload.message
      : responseMessage(response.status)
    throw new ApiError(message, response.status, payload.code)
  }

  if (!Object.prototype.hasOwnProperty.call(decoded, 'data')) {
    throw new ApiError(INVALID_RESPONSE_MESSAGE, response.status, -1)
  }

  return payload.data
}
