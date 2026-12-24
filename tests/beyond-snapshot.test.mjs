import test from 'node:test'
import assert from 'node:assert/strict'
import { linkedParts, localArtwork, decodePreview, encodePreview, readPreview } from '../frontend/src/dndbeyond.ts'

test('snapshots preserve multiline stats, spell fields and artwork URLs', () => {
  const card = {
    title: 'Goblin Boss', body: 'WIS\t8\t−1\nActions\n"Attack" & {roll} 🐉',
    fields: [{ label: 'Range', value: '30 ft.' }],
    image: 'https://www.dndbeyond.com/avatars/example.png', lore: 'First\nSecond',
    habitat: 'Forest', treasure: 'Individual', source: 'Manual',
  }
  const clean = readPreview({ ...card, unrelated: 'omit' })
  const encoded = encodePreview(clean)
  assert.match(encoded, /^[A-Za-z0-9+/]+=*$/)
  assert.deepEqual(decodePreview(encoded), card)
})

test('old links and malformed snapshots fall back to a link', () => {
  for (const value of [undefined, '', '!', btoa('{}'), btoa('invalid')]) {
    assert.equal(decodePreview(value), undefined)
  }
  assert.equal(readPreview({ title: 'Test', body: 'Text', fields: [null] }), undefined)
})

test('legacy JPEG artwork renders and unsafe images are rejected', () => {
  const image = 'data:image/jpeg;base64,/9j/' + 'A'.repeat(200000)
  const card = { title: 'Example', body: 'Stats', fields: [], image }
  assert.equal(localArtwork(decodePreview(encodePreview(card)).image), true)
  assert.equal(localArtwork('https://www.dndbeyond.com/avatars/example.png'), false)
  assert.equal(localArtwork('data:image/svg+xml;base64,PHN2Zz4='), false)
  assert.equal(localArtwork(image + 'A'.repeat(100000)), false)
})

test('transparent PNG artwork survives a snapshot round trip byte for byte', () => {
  const image = 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAAC0lEQVR42mNgAAIAAAUAAen63NgAAAAASUVORK5CYII='
  const card = { title: 'Example', body: 'Stats', fields: [], image }
  assert.equal(decodePreview(encodePreview(card)).image, image)
})

test('WebP artwork with transparent, translucent and opaque pixels survives reopening', () => {
  const image = 'data:image/webp;base64,UklGRmgAAABXRUJQVlA4WAoAAAAQAAAAAgAAAAAAQUxQSAQAAAAAAID/VlA4ID4AAACwAgCdASoDAAEAAUAiJZACdEcAfoBlgH6AAt2suogA/vsTi0UCjR9AfqTcMvlxLDv+o/m/56x+3dL8vgAAAA=='
  const card = { title: 'Example', body: 'Stats', fields: [], image }
  assert.deepEqual(decodePreview(encodePreview(card)), card)
})

test('links stay scoped to the correct field and reject untrusted destinations after saving', () => {
  const href = 'https://www.dndbeyond.com/rules/actions#Hide'
  const card = { title: 'Goblin', body: 'Hide. Take the Hide action.', fields: [],
    links: [href, 'javascript:alert(1)', 'https://www.dndbeyond.com.example.org/'].map(url =>
      ({ section: 'body', start: 15, length: 4, href: url })) }
  const saved = decodePreview(encodePreview(card))
  assert.equal(saved.links.length, 1)
  assert.deepEqual(linkedParts(card.body.slice(5), saved.links, 'body', 5),
    [{ text: ' Take the ' }, { text: 'Hide', href }, { text: ' action.' }])
  assert.deepEqual(linkedParts(card.body, saved.links, 'lore'), [{ text: card.body }])
})
