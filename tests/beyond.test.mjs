import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { runInNewContext } from 'node:vm'

function script(name, globals, tabs) {
  let listener
  const browser = { tabs, runtime: { onMessage: { addListener(fn) { listener = fn } } } }
  runInNewContext(readFileSync(new URL('../safari/' + name + '.js', import.meta.url), 'utf8'),
    { browser, URL, setTimeout: fn => fn(), ...globals })
  return listener
}

const sender = { tab: { id: 1 }, frameId: 0, url: 'http://localhost:5173/editor/123' }
const origin = 'https://www.dndbeyond.com'

test('only trusted editor pages and numeric reference links can open tabs', async () => {
  const request = script('background', {}, { create: () => assert.fail() })
  const url = origin + '/spells/2102-fireball'
  assert.equal(request({ url }, { ...sender, url: 'http://localhost:8000/editor' }), undefined)
  assert.equal(request({ url }, { ...sender, frameId: 2 }), undefined)
  for (const link of [origin + '/characters/123', origin + '.example/spells/12', origin + '/spells/search']) {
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
    assert.ok((await read({ kind, id: '999' })).error)
    delete elements[selector]
    assert.ok((await read({ kind, id: '123' })).error)
  })
}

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
