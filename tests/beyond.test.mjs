import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { runInNewContext } from 'node:vm'
import { decodePreview, encodePreview } from '../frontend/src/dndbeyond.ts'

function script(name, globals, tabs) {
  let listener
  const browser = { tabs, runtime: { onMessage: { addListener(fn) { listener = fn } } } }
  runInNewContext(readFileSync(new URL('../safari/' + name + '.js', import.meta.url), 'utf8'),
    { browser, URL, getComputedStyle: () => ({ display: 'block' }), setTimeout: fn => fn(), ...globals })
  return listener
}

const sender = { tab: { id: 1 }, frameId: 0, url: 'http://localhost:5173/editor/123' }
const origin = 'https://www.dndbeyond.com'

test('only trusted editor pages and numeric reference links can open tabs', async () => {
  const request = script('background', {}, { create: () => assert.fail() })
  const url = origin + '/spells/2102-fireball'
  assert.equal(request({ url }, { ...sender, url: 'http://localhost:8000/editor' }), undefined)
  assert.equal(request({ url }, { ...sender, frameId: 2 }), undefined)
  for (const link of [origin + '/characters/123', origin + '.example/spells/12',
    origin + '/spells/search', origin + '/classes', origin + '/classes/barbarian']) {
    assert.ok((await request({ url: link }, sender)).error)
  }
})

for (const [kind, selector] of [
  ['spells', '.more-info-content'],
  ['monsters', '.mon-stat-block, .mon-stat-block-2024'],
  ['magic-items', '.item-details .more-info-content'],
]) {
  test(kind + ' preview is scoped to the newly opened tab and matching ID', async () => {
    const pathname = '/' + kind + '/123-example'
    const elements = { '.page-title': { innerText: 'Example' }, [selector]: { innerText: 'Description' } }
    const document = { querySelector: key => elements[key], querySelectorAll: () => [] }
    const read = script('reference', { location: { pathname }, document })
    const request = script('background', {}, {
      create(options) {
        assert.equal(options.url, origin + pathname)
        assert.equal(options.active, false)
        return { id: 9 }
      },
      sendMessage(id, data) {
        assert.equal(id, 9)
        return read(data)
      },
    })
    const card = await request({ url: origin + pathname + '?x=1#anchor' }, sender)
    assert.equal(card.body, 'Description')
    assert.equal(card.title, 'Example')
    assert.equal(card.blocks, undefined)
    assert.ok((await read({ kind, id: '999' })).error)
    delete elements[selector]
    assert.ok((await read({ kind, id: '123' })).error)
  })
}

test('class, magic item, and spell imports save wrapped tables and their links', async () => {
  const pathname = '/classes/2190875-barbarian'
  const block = (innerText, selector = '', visible = true) => ({
    innerText, matches: selectors => selectors.split(', ').includes(selector),
    getClientRects: () => visible ? [{}] : [],
  })
  const anchor = {
    ...block('Example rule'), href: origin + '/sources/dnd/free-rules/rules-glossary',
    prepend(marker) { this.before = marker },
    append(marker) { this.after = marker },
  }
  const feature = {
    ...block(''), querySelectorAll: () => [anchor],
    get innerText() {
      return 'Level 1: Example feature\nSee ' + (anchor.before?.text || '') +
        anchor.innerText + (anchor.after?.text || '') + '.'
    },
  }
  const row = (head, cells) => ({
    ...block(''), parentElement: { tagName: head ? 'THEAD' : 'TBODY' }, cells,
  })
  const cell = (text, tagName, colSpan = 1) => ({ ...block(text), tagName, colSpan, rowSpan: 1 })
  const progression = {
    ...block(''), tagName: 'TABLE', caption: block('Barbarian Features'),
    rows: [
      row(true, [cell('Level', 'TH'), cell('Class Features', 'TH', 2)]),
      row(false, [cell('1', 'TD'), cell('Example feature', 'TD'), cell('2', 'TD')]),
    ],
  }
  const content = { children: [
    block('Create a character', '.create-character-button'), block('Barbarian Class Details', 'h1'),
    { ...block('Class traits'), tagName: 'H2' }, block('Hidden feature', '', false),
    { ...block('Flattened progression text', '.table-overflow-wrapper'), children: [progression] }, feature,
  ] }
  const description = { ...content, querySelector: key => key === 'table' ? progression : null }
  const document = {
    querySelector: selector => ({
      '.page-title': block('Barbarian'),
      '.static-container-details > .content-container': content,
      '.item-details .more-info-content': description,
      '.item-details .item-info .details': block('Weapon'),
      '.more-info-content': description,
      '.components-blurb': block('A material component'),
    })[selector],
    querySelectorAll: selector => selector === '.ddb-statblock-spell .ddb-statblock-item' ? [{
      querySelector: key => key === '.ddb-statblock-item-label' ? block('Range') : block('Touch'),
    }] : [],
    createTextNode: text => ({ text, remove() { this.text = '' } }),
  }
  const read = script('reference', { location: { pathname }, document })
  const request = script('background', {}, {
    create({ url }) {
      assert.equal(url, origin + pathname)
      return { id: 9 }
    },
    sendMessage(id, data) {
      assert.equal(id, 9)
      return read(data)
    },
  })
  const saved = decodePreview(encodePreview(await request({ url: origin + pathname }, sender)))
  assert.equal(saved.title, 'Barbarian')
  assert.equal(saved.body, 'Class traits\n\nBarbarian Features\nLevel\tClass Features\n1\tExample feature\t2\n\nLevel 1: Example feature\nSee Example rule.')
  const [heading, table, paragraph] = saved.blocks
  const text = ({ start, length }) => saved.body.slice(start, start + length)
  assert.equal(heading.level, 3)
  assert.equal(text(heading), 'Class traits')
  assert.equal(table.kind, 'table')
  assert.equal(text(table.caption), 'Barbarian Features')
  assert.deepEqual(table.rows.map(({ head, cells }) => [head, cells.map(text)]),
    [[true, ['Level', 'Class Features']], [false, ['1', 'Example feature', '2']]])
  assert.equal(table.rows[0].cells[1].colspan, 2)
  assert.equal(table.rows[0].cells[1].header, true)
  assert.equal(paragraph.kind, 'paragraph')
  const { blocks, ...legacy } = saved
  assert.deepEqual(decodePreview(encodePreview({ ...legacy, classBlocks: blocks })), saved)
  const malformed = decodePreview(encodePreview({ ...saved, blocks: [{ ...heading, start: saved.body.length }] }))
  assert.equal(malformed.blocks, undefined)
  assert.equal(malformed.body, saved.body)
  assert.deepEqual(saved.links, [{
    section: 'body', start: saved.body.indexOf('Example rule'),
    length: anchor.innerText.length, href: anchor.href,
  }])
  const readItem = script('reference', { location: { pathname: '/magic-items/9228603-executioners-axe' }, document })
  const item = decodePreview(encodePreview(await readItem({ kind: 'magic-items', id: '9228603' })))
  assert.deepEqual(item.fields, [{ label: 'Item', value: 'Weapon' }])
  assert.deepEqual(item.blocks, saved.blocks)
  assert.deepEqual(item.links, saved.links)
  const readSpell = script('reference', { location: { pathname: '/spells/123-example' }, document })
  const spell = decodePreview(encodePreview(await readSpell({ kind: 'spells', id: '123' })))
  assert.deepEqual(spell.fields, [{ label: 'Range', value: 'Touch' }])
  assert.equal(spell.body, saved.body + '\n\nA material component')
  assert.deepEqual(spell.blocks, [...saved.blocks, {
    kind: 'paragraph', start: saved.body.length + 2, length: 'A material component'.length,
  }])
  assert.deepEqual(spell.links, saved.links)
  assert.ok((await read({ kind: 'classes', id: '999' })).error)
  content.children = []
  assert.ok((await read({ kind: 'classes', id: '2190875' })).error)
})

test('artwork is resized, embedded and never falls back to a remote URL', async () => {
  const image = { naturalWidth: 1200, naturalHeight: 1600, decode: async () => {} }
  let alpha = 255
  const canvas = {
    getContext: () => ({ drawImage() {}, getImageData: () => ({ data: [1, 2, 3, alpha] }) }),
    toDataURL: format => format === 'image/png'
      ? 'data:image/png;base64,iVBORw0KGgo=' : 'data:image/jpeg;base64,/9j/2Q==',
  }
  const elements = {
    '.page-title': { innerText: 'Example' },
    '.mon-stat-block, .mon-stat-block-2024': { innerText: 'Stats' },
    '.monster-details img.monster-image': image,
  }
  const document = {
    querySelector: key => elements[key], querySelectorAll: () => [],
    createElement: () => canvas,
  }
  const read = script('reference', {
    location: { pathname: '/monsters/123-example' }, document, setTimeout, clearTimeout,
  })
  const request = { kind: 'monsters', id: '123' }
  assert.equal((await read(request)).image, canvas.toDataURL())
  assert.equal(canvas.width, 720)
  assert.equal(canvas.height, 960)
  for (alpha of [0, 128, 254]) {
    assert.equal((await read(request)).image, canvas.toDataURL('image/png'))
  }
  canvas.toDataURL = () => { throw new Error('Canvas access denied') }
  const fallback = await read(request)
  assert.equal(fallback.artworkFailed, true)
  assert.equal(fallback.image, undefined)
  assert.equal(fallback.body, 'Stats')
})

test('inline references retain the linked occurrence after stripping the monster title', async () => {
  const anchor = {
    innerText: 'Hide', href: origin + '/rules/actions#Hide',
    getClientRects: () => [{}],
    prepend(marker) { this.before = marker },
    append(marker) { this.after = marker },
  }
  const block = {
    querySelectorAll: () => [anchor],
    get innerText() {
      return 'Goblin\nActions\nHide. Take the ' + (anchor.before?.text || '') +
        'Hide' + (anchor.after?.text || '') + ' action.'
    },
  }
  const document = {
    querySelector: key => key === '.page-title' ? { innerText: 'Goblin' } : key.startsWith('.mon-stat') ? block : null,
    querySelectorAll: () => [],
    createTextNode: text => ({ text, remove() { this.text = '' } }),
  }
  const read = script('reference', { location: { pathname: '/monsters/1-test' }, document })
  const card = await read({ kind: 'monsters', id: '1' })
  assert.equal(card.links.length, 1)
  assert.equal(card.links[0].start, card.body.lastIndexOf('Hide'))
  assert.equal(card.links[0].href, anchor.href)
  assert.equal(block.innerText, 'Goblin\n' + card.body)
})
