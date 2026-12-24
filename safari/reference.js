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
  if (kind === 'spells') {
    for (const item of document.querySelectorAll('.ddb-statblock-spell .ddb-statblock-item')) {
      const label = item.querySelector('.ddb-statblock-item-label')?.innerText.trim()
      const value = linkedText(item.querySelector('.ddb-statblock-item-value'), 'field' + fields.length, links)
      if (label && value) fields.push({ label, value })
    }
    body = read('.more-info-content', 'body')
    const components = read('.components-blurb', 'body', body ? body.length + 2 : 0)
    if (components) body = [body, components].filter(Boolean).join('\n\n')
  } else if (kind === 'magic-items') {
    const details = read('.item-details .item-info .details', 'field0')
    if (details) fields.push({ label: 'Item', value: details })
    body = read('.item-details .more-info-content', 'body')
  } else if (kind === 'monsters') {
    body = linkedText(document.querySelector('.mon-stat-block, .mon-stat-block-2024'), 'body', links, 0, title)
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
  return { title, fields, body, links }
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
