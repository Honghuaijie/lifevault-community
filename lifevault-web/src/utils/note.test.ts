import { describe, expect, it } from 'vitest'
import { EMPTY_NOTE_DOCUMENT, normalizeNoteDocument, parseNoteJson } from './note'

describe('note document helpers', () => {
  it('normalizes a blank editor document to the backend empty document', () => {
    expect(normalizeNoteDocument({ type: 'doc', content: [{ type: 'paragraph' }] })).toEqual(EMPTY_NOTE_DOCUMENT)
    expect(normalizeNoteDocument({ type: 'doc', content: [] })).toEqual(EMPTY_NOTE_DOCUMENT)
  })

  it('keeps meaningful TipTap content', () => {
    expect(normalizeNoteDocument({
      type: 'doc',
      content: [{ type: 'heading', attrs: { level: 1 }, content: [{ type: 'text', text: '生日' }] }]
    })).toEqual({
      type: 'doc',
      content: [{ type: 'heading', attrs: { level: 1 }, content: [{ type: 'text', text: '生日' }] }]
    })
  })

  it('falls back to the empty document when the server note is invalid', () => {
    expect(parseNoteJson('{not-json}')).toEqual({ document: EMPTY_NOTE_DOCUMENT, invalid: true })
    expect(parseNoteJson('{"type":"doc","content":[]}')).toEqual({ document: EMPTY_NOTE_DOCUMENT, invalid: false })
  })
})
