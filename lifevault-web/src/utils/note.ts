export interface NoteNode {
  type?: string
  text?: string
  content?: NoteNode[]
  [key: string]: unknown
}

export interface NoteDocument extends NoteNode {
  type: 'doc'
  content?: NoteNode[]
}

export const EMPTY_NOTE_DOCUMENT: NoteDocument = { type: 'doc', content: [] }

function emptyDocument(): NoteDocument {
  return { type: 'doc', content: [] }
}

function hasMeaningfulContent(node: NoteNode): boolean {
  if (typeof node.text === 'string' && node.text.length > 0) return true
  return Array.isArray(node.content) && node.content.some(hasMeaningfulContent)
}

export function normalizeNoteDocument(value: unknown): NoteDocument {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return emptyDocument()
  const candidate = value as NoteDocument
  if (candidate.type !== 'doc' || !Array.isArray(candidate.content)) return emptyDocument()
  if (!candidate.content.some(hasMeaningfulContent)) return emptyDocument()
  return { ...candidate, content: candidate.content }
}

export function parseNoteJson(value: string | null | undefined): { document: NoteDocument; invalid: boolean } {
  if (!value?.trim()) return { document: emptyDocument(), invalid: false }
  try {
    const parsed: unknown = JSON.parse(value)
    const document = normalizeNoteDocument(parsed)
    const invalid = !parsed || typeof parsed !== 'object' || Array.isArray(parsed) || (parsed as { type?: unknown }).type !== 'doc'
    return { document, invalid }
  } catch {
    return { document: emptyDocument(), invalid: true }
  }
}
