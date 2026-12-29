import { diffLines } from 'diff'

export type MergePart =
  | { text: string }
  | { base: string; yours: string; latest: string }

export function mergeValue<T>(base: T, yours: T, latest: T) {
  if (yours === latest || latest === base) return { value: yours, conflict: false }
  if (yours === base) return { value: latest, conflict: false }
  return { value: yours, conflict: true }
}

type Change = { start: number; end: number; text: string; side: 'yours' | 'latest' }

function lines(text: string) {
  return text.match(/[^\n]*\n|[^\n]+$/g) ?? []
}

function changes(base: string, text: string, side: Change['side']): Change[] {
  const diff = diffLines(base, text, { timeout: 250 })
  if (!diff) throw new Error('These changes took too long to compare. Your draft is still open.')
  const edits: Change[] = []
  let offset = 0
  let current: Change | undefined
  for (const part of diff) {
    if (!part.added && !part.removed) {
      offset += part.count
      current = undefined
      continue
    }
    if (!current) {
      current = { start: offset, end: offset, text: '', side }
      edits.push(current)
    }
    if (part.removed) {
      offset += part.count
      current.end = offset
    } else {
      current.text += part.value
    }
  }
  return edits.flatMap(edit => {
    const replacement = lines(edit.text)
    // Equal-length replacements can overlap on one line and be independent on the next.
    if (replacement.length !== edit.end - edit.start || replacement.length < 2) return [edit]
    return replacement.map((text, index) => ({
      start: edit.start + index, end: edit.start + index + 1, text, side,
    }))
  })
}

export function mergeMarkdown(base: string, yours: string, latest: string): MergePart[] {
  const trivial = mergeValue(base, yours, latest)
  if (!trivial.conflict) return [{ text: trivial.value }]

  const local = changes(base, yours, 'yours')
  const remote = changes(base, latest, 'latest')

  const original = lines(base)
  const edits = [...local, ...remote].sort((a, b) => a.start - b.start || a.end - b.end)
  const result: MergePart[] = []
  let offset = 0
  const originalText = (start: number, end: number) => original.slice(start, end).join('')

  for (let i = 0; i < edits.length;) {
    const first = edits[i++]!
    const start = first.start
    let end = first.end
    const group = [first]
    while (i < edits.length) {
      const next = edits[i]!
      const sameInsertionPoint = start === end && next.start === end && next.end === end
      if (next.start >= end && !sameInsertionPoint) break
      group.push(next)
      end = Math.max(end, next.end)
      i++
    }

    function apply(side: Change['side']) {
      const text = []
      let cursor = start
      for (const edit of group) {
        if (edit.side !== side) continue
        text.push(originalText(cursor, edit.start), edit.text)
        cursor = edit.end
      }
      text.push(originalText(cursor, end))
      return text.join('')
    }

    if (offset < start) result.push({ text: originalText(offset, start) })
    const base = originalText(start, end)
    const yours = apply('yours')
    const latest = apply('latest')
    const merged = mergeValue(base, yours, latest)
    result.push(merged.conflict ? { base, yours, latest } : { text: merged.value })
    offset = end
  }
  if (offset < original.length) result.push({ text: originalText(offset, original.length) })
  return result
}
