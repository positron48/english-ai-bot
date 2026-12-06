import { apiClient } from '../api/client'
import { withCourseCode } from '../api/grammarClient'

const wordPattern = /[\p{L}\p{M}]+(?:['’-][\p{L}\p{M}]+)*/gu
const wordOnly = /^[\p{L}\p{M}]+(?:['’-][\p{L}\p{M}]+)*$/u
const joinable = /^[^\S\r\n\u2028\u2029]+$/u
const key = (word: string) => word.normalize('NFC').toLowerCase()

export interface TextPart {
  text: string
  word: boolean
}

export function textParts(text: string): TextPart[] {
  const parts: TextPart[] = []
  let end = 0
  for (const match of text.matchAll(wordPattern)) {
    if (end < match.index) parts.push({ text: text.slice(end, match.index), word: false })
    parts.push({ text: match[0], word: true })
    end = match.index + match[0].length
  }
  if (end < text.length) parts.push({ text: text.slice(end), word: false })
  return parts
}

// Collect immediate neighbours inside one phrase. Punctuation, newlines and
// cloze blanks terminate the window. All positions are in the original array.
export function neighbours(parts: TextPart[], idx: number, step: 1 | -1): string[] {
  const words: string[] = []
  for (let i = idx + step; i >= 0 && i < parts.length && words.length < 3; i += step) {
    if (parts[i].word) words.push(parts[i].text)
    else if (!joinable.test(parts[i].text)) break
  }
  return step < 0 ? words.reverse() : words
}

export function lookupURL(parts: TextPart[], idx: number, course?: string, hint?: string): string {
  const word = parts[idx].text
  const params = new URLSearchParams({ lemma: hint || word })
  if (hint && hint !== word) params.set('surface', word)
  const before = neighbours(parts, idx, -1).join(' ')
  const after = neighbours(parts, idx, 1).join(' ')
  if (before) params.set('before', before)
  if (after) params.set('after', after)
  return withCourseCode('/api/reading/word-lookup?' + params, course)
}

export function readingLookupURL(
  tokens: { surface: string; lemma?: string }[], idx: number, course?: string, sentence?: string,
): string {
  const hint = tokens[idx].lemma
  // Published passages may omit separator tokens. Recover the actual spacing
  // from the segment when all word positions agree, including repeated words.
  if (sentence) {
    const parts = textParts(sentence)
    const wordPositions = parts.flatMap((part, i) => part.word ? [i] : [])
    const wordTokens = tokens.filter(token => wordOnly.test(token.surface))
    const aligned = wordPositions.length === wordTokens.length &&
      wordPositions.every((pos, i) => key(parts[pos].text) === key(wordTokens[i].surface))
    if (aligned) {
      const ordinal = tokens.slice(0, idx).filter(token => wordOnly.test(token.surface)).length
      if (wordOnly.test(tokens[idx].surface)) return lookupURL(parts, wordPositions[ordinal], course, hint)
    }
  }
  const parts = tokens.map(({ surface }) => ({ text: surface, word: wordOnly.test(surface) }))
  return lookupURL(parts, idx, course, hint)
}

// A hint and its example can mount together. Share only the pending request
// so later exercises see newly imported aliases and a failed lookup can retry.
const pendingProtection = new Map<string, Promise<string[]>>()

export function fetchProtectedForms(lemma: string, text: string, course?: string): Promise<string[]> {
  const url = withCourseCode(`/api/reading/protected-forms?lemma=${encodeURIComponent(lemma)}&text=${encodeURIComponent(text)}`, course)
  const pending = pendingProtection.get(url)
  if (pending) return pending
  const request = apiClient.request<string[]>(url).finally(() => pendingProtection.delete(url))
  pendingProtection.set(url, request)
  return request
}

export function protectedIndices(parts: TextPart[], forms: string[]): Set<number> {
  const protectedWords = new Set<number>()
  const phrases = new Set(forms.map(form => key(form.trim().replace(/\s+/gu, ' '))))
  let longest = 1
  for (const phrase of phrases) longest = Math.max(longest, phrase.split(' ').length)
  for (let i = 0; i < parts.length; i++) {
    if (!parts[i].word) continue
    const indices = []
    let phrase = ''
    for (let j = i; j < parts.length && indices.length < longest; j++) {
      const part = parts[j]
      if (!part.word) {
        if (!joinable.test(part.text)) break
        continue
      }
      indices.push(j)
      phrase = phrase ? phrase + ' ' + key(part.text) : key(part.text)
      if (phrases.has(phrase)) for (const idx of indices) protectedWords.add(idx)
    }
  }
  return protectedWords
}
