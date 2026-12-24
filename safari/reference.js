// Mark anchor boundaries during one innerText read so Safari supplies the same
// line breaks and table tabs used by the stat block parser. Restore immediately.
function linkedText(element, section, links, offset = 0, title = '') {
  if (!element) return ''
  const candidates = element.matches?.('a[href]') ? [element] : Array.from(element.querySelectorAll?.('a[href]') || [])
  const anchors = candidates.filter(anchor => anchor.getClientRects().length && anchor.innerText.trim())
  const markers = []
  const token = '\uE000'
  let text = element.innerText.trim()
  if (anchors.length && !text.includes(token)) {
    try {
      for (const anchor of anchors) {
        const start = document.createTextNode(token)
        const end = document.createTextNode(token)
        markers.push(start, end)
        anchor.prepend(start)
        anchor.append(end)
      }
      const parts = element.innerText.trim().split(token)
      if (parts.length === anchors.length * 2 + 1) {
        text = parts[0]
        const prefix = title && parts.join('').startsWith(title + '\n') ? title.length + 1 : 0
        for (const [i, anchor] of anchors.entries()) {
          const label = parts[2 * i + 1]
          const href = anchor.href
          if (label && text.length >= prefix && /^https:\/\/(?:www\.)?dndbeyond\.com\//i.test(href)) {
            links.push({ section, start: offset + text.length - prefix, length: label.length, href })
          }
          text += label + parts[2 * i + 2]
        }
      }
    } finally {
      for (const marker of markers) marker.remove()
    }
  }
  return title && text.startsWith(title + '\n') ? text.slice(title.length + 1) : text
}

function readFormattedReference(content, links) {
  const blocks = []
  let body = ''
  function capture(element, separator = '\n\n') {
    const start = body ? body.length + separator.length : 0
    const text = linkedText(element, 'body', links, start)
    if (text) body += (body ? separator : '') + text
    return { start: text ? start : body.length, length: text.length }
  }
  function visit(block) {
    if (block.matches('h1, script, style, .content-image, .create-character-button')) return
    if (!block.getClientRects().length && getComputedStyle(block).display !== 'contents') return
    // D&D Beyond wraps compendium tables after the page loads.
    if (block.matches('.table-overflow-wrapper, .subitems-list-details, .subitems-list-details-item, hgroup')
      || (block.tagName !== 'TABLE' && block.querySelector?.('table'))) {
      visitChildren(block)
      return
    }
    if (block.tagName === 'TABLE') {
      const caption = capture(block.caption)
      const rows = Array.from(block.rows).filter(row => row.getClientRects().length).map(row => ({
        head: row.parentElement.tagName === 'THEAD',
        cells: Array.from(row.cells).filter(cell => cell.getClientRects().length).map((cell, index) => ({
          ...capture(cell, index ? '\t' : '\n'),
          header: cell.tagName === 'TH',
          colspan: cell.colSpan,
          rowspan: cell.rowSpan,
        })),
      })).filter(row => row.cells.length)
      if (rows.length) blocks.push({ kind: 'table', caption, rows })
    } else if (block.matches('ul, ol')) {
      const items = Array.from(block.children).filter(item => item.getClientRects().length)
        .map(item => capture(item)).filter(item => item.length)
      if (items.length) blocks.push({ kind: 'list', ordered: block.tagName === 'OL', items })
    } else {
      const range = capture(block)
      if (!range.length) return
      const level = /^H([2-6])$/.exec(block.tagName)
      blocks.push(level
        ? { kind: 'heading', level: Math.min(6, Number(level[1]) + 1), ...range }
        : { kind: 'paragraph', ...range })
    }
  }
  function visitChildren(container) {
    for (const node of container?.childNodes ?? container?.children ?? []) {
      if (node.nodeType === 3) {
        const range = capture({ innerText: node.textContent })
        if (range.length) blocks.push({ kind: 'paragraph', ...range })
      } else if (node.nodeType === 1 || node.tagName || node.matches) {
        visit(node)
      }
    }
  }
  visitChildren(content)
  return { body, blocks }
}

function readReference({ kind, id }) {
  const [, category, slug] = location.pathname.split('/')
  if (category !== kind || slug?.split('-')[0] !== id) {
    return { error: 'D&D Beyond redirected to another page. Check the opened tab.' }
  }

  const text = selector => document.querySelector(selector)?.innerText.trim() || ''
  const title = text('.page-title').split('\n')[0]
  const fields = []
  const links = []
  const read = (selector, section, offset = 0) => linkedText(document.querySelector(selector), section, links, offset)
  const list = (selector, section) => {
    let value = ''
    for (const el of document.querySelectorAll(selector)) {
      if (value) value += ', '
      value += linkedText(el, section, links, value.length)
    }
    return value
  }
  let body = ''
  let blocks
  const readDescription = selector => {
    const content = document.querySelector(selector)
    if (!content?.querySelector?.('table')) return linkedText(content, 'body', links)
    const formatted = readFormattedReference(content, links)
    blocks = formatted.blocks
    return formatted.body
  }
  if (kind === 'spells') {
    for (const item of document.querySelectorAll('.ddb-statblock-spell .ddb-statblock-item')) {
      const label = item.querySelector('.ddb-statblock-item-label')?.innerText.trim()
      const value = linkedText(item.querySelector('.ddb-statblock-item-value'), 'field' + fields.length, links)
      if (label && value) fields.push({ label, value })
    }
    body = readDescription('.more-info-content')
    const start = body ? body.length + 2 : 0
    const components = read('.components-blurb', 'body', start)
    if (components) {
      body = [body, components].filter(Boolean).join('\n\n')
      blocks?.push({ kind: 'paragraph', start, length: components.length })
    }
  } else if (kind === 'magic-items') {
    const details = read('.item-details .item-info .details', 'field0')
    if (details) fields.push({ label: 'Item', value: details })
    body = readDescription('.item-details .more-info-content')
  } else if (kind === 'monsters') {
    body = linkedText(document.querySelector('.mon-stat-block, .mon-stat-block-2024'), 'body', links, 0, title)
  } else if (kind === 'classes') {
    const content = document.querySelector('.static-container-details > .content-container')
    const formatted = readFormattedReference(content, links)
    body = formatted.body
    blocks = formatted.blocks
  }
  if (!title || !body) {
    return { error: 'No readable reference found. Check your access or the page layout in the opened tab.' }
  }
  if (kind === 'monsters') {
    const lore = read('.monster-details .more-info-content', 'lore')
    const habitat = list('.monster-details .environment-tag', 'habitat')
    const treasure = list('.monster-details .treasure-link', 'treasure')
    const source = read('.monster-details .monster-source', 'source')
    return { title, fields, body, lore, habitat, treasure, source, links }
  }
  return { title, fields, body, links, ...(blocks?.length && { blocks }) }
}

// Capture only the reference illustration already accessible in the source tab.
async function withArtwork(request) {
  const card = readReference(request)
  if (card.error) return card
  const selector = request.kind === 'monsters' ? '.monster-details img.monster-image'
    : request.kind === 'magic-items' ? '.item-details img.magic-item-image' : null
  const image = selector && document.querySelector(selector)
  if (!image) return card

  let timer
  try {
    image.loading = 'eager'
    await Promise.race([
      image.decode(),
      new Promise((_, reject) => { timer = setTimeout(reject, 8000) }),
    ])
    const canvas = document.createElement('canvas')
    const ctx = canvas.getContext('2d')
    let format
    for (const edge of [960, 720, 560, 440, 360, 300, 240, 200]) {
      const scale = Math.min(1, edge / Math.max(image.naturalWidth, image.naturalHeight))
      canvas.width = Math.max(1, Math.round(image.naturalWidth * scale))
      canvas.height = Math.max(1, Math.round(image.naturalHeight * scale))
      ctx.drawImage(image, 0, 0, canvas.width, canvas.height)
      // Check once at the largest size and preserve even partially transparent edges.
      if (!format) {
        const pixels = ctx.getImageData(0, 0, canvas.width, canvas.height).data
        format = 'image/jpeg'
        for (let i = 3; i < pixels.length; i += 4) {
          if (pixels[i] < 255) {
            format = 'image/png'
            break
          }
        }
      }
      const data = canvas.toDataURL(format, 0.85)
      if (data.startsWith('data:' + format + ';base64,') && data.length <= 256 * 1024) {
        return { ...card, image: data }
      }
    }
  } catch {
    // Safari can deny canvas reads for cross-origin or unavailable artwork.
  } finally {
    clearTimeout(timer)
  }
  return { ...card, artworkFailed: true }
}

browser.runtime.onMessage.addListener(withArtwork)
