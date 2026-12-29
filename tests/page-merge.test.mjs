import test from 'node:test'
import assert from 'node:assert/strict'
import { mergeMarkdown, mergeValue } from '../frontend/src/pageMerge.ts'

function merged(base, yours, latest) {
  const parts = mergeMarkdown(base, yours, latest)
  assert.ok(parts.every(part => 'text' in part), 'expected a clean merge')
  return parts.map(part => part.text).join('')
}

test('merges independent edits, including adjacent lines and insertions at edit boundaries', () => {
  assert.equal(merged('a\nb\nc\n', 'A\nb\nc\n', 'a\nB\nc\n'), 'A\nB\nc\n')
  assert.equal(merged('a\nb\n', 'a\nadded\nb\n', 'a\nB\n'), 'a\nadded\nB\n')
  assert.equal(merged('a\nb\nc', 'b\nc', 'a\nb\nC'), 'b\nC')
})

test('keeps identical changes and leaves clean regions around an overlapping conflict', () => {
  assert.equal(merged('a\nb', 'a\nB', 'a\nB'), 'a\nB')
  assert.equal(merged('a\nb\n', 'A\nb\n', 'A\nB\n'), 'A\nB\n')
  assert.deepEqual(mergeMarkdown('a\nb\nc\nd\n', 'A\nb\nC\nd\n', 'a\nb\nOther C\nD\n'), [
    { text: 'A\n' },
    { text: 'b\n' },
    { base: 'c\n', yours: 'C\n', latest: 'Other C\n' },
    { text: 'D\n' },
  ])
  assert.deepEqual(mergeMarkdown('', 'mine\n', 'theirs\n'), [{ base: '', yours: 'mine\n', latest: 'theirs\n' }])
})

test('merges page metadata when only one editor changed it', () => {
  assert.deepEqual(mergeValue('old', 'old', 'new'), { value: 'new', conflict: false })
  assert.deepEqual(mergeValue(null, 'folder-a', 'folder-b'), { value: 'folder-a', conflict: true })
})
