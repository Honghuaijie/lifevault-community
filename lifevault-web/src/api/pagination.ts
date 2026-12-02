import { request } from './http'

interface ListPage<T> { items: T[]; nextPageToken?: string }

// Existing screens still consume arrays. Fetch bounded server pages so the
// protocol can migrate without hiding items on older views.
export async function collectPages<T>(path: string): Promise<T[]> {
  const items: T[] = []
  let token = ''
  const seen = new Set<string>()
  do {
    const separator = path.includes('?') ? '&' : '?'
    const page = await request<ListPage<T>>(token ? `${path}${separator}page_token=${encodeURIComponent(token)}` : path)
    items.push(...page.items)
    token = page.nextPageToken ?? ''
    if (token && seen.has(token)) throw new Error('列表分页游标重复')
    if (token) seen.add(token)
  } while (token)
  return items
}
