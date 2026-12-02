const UNSAFE_CHARACTERS = /[\\\u0000-\u001f\u007f]/

export function safeRedirect(candidate: unknown): string | undefined {
  if (
    typeof candidate !== 'string' ||
    !candidate.startsWith('/') ||
    candidate.startsWith('//') ||
    UNSAFE_CHARACTERS.test(candidate)
  ) {
    return undefined
  }

  try {
    const target = new URL(candidate, window.location.origin)
    if (target.origin !== window.location.origin) return undefined
    return `${target.pathname}${target.search}${target.hash}`
  } catch {
    return undefined
  }
}
