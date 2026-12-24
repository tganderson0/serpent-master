export function beyondUrl(value: unknown): string {
  if (typeof value !== 'string') return ''
  try {
    const url = new URL(value.trim())
    if (!['https://www.dndbeyond.com', 'https://dndbeyond.com'].includes(url.origin)
      || url.protocol !== 'https:' || url.username || url.password) return ''
    return url.href
  } catch {
    return ''
  }
}

export interface ReferenceLink {
  section: string
  start: number
  length: number
  href: string
}

export interface BeyondPreview {
  links?: ReferenceLink[]
  title: string
  fields: { label: string, value: string }[]
  body: string
  image?: string
  lore?: string
  habitat?: string
  treasure?: string
  source?: string
}

export function localArtwork(image: unknown): image is string {
  return typeof image === 'string' && image.length <= 256 * 1024
    && /^data:image\/(?:jpeg;base64,\/9j\/|png;base64,iVBORw0KGgo|webp;base64,UklGR)[A-Za-z0-9+/]*={0,2}$/.test(image)
}

// Only persist display fields, even if an extension sends other page data.
export function readPreview(value: unknown): BeyondPreview | undefined {
  if (!value || typeof value !== 'object') return
  const card = value as Partial<BeyondPreview>
  if (typeof card.title !== 'string' || !card.title || typeof card.body !== 'string'
    || !card.body || !Array.isArray(card.fields)) return
  const fields = []
  for (const field of card.fields) {
    if (typeof field?.label !== 'string' || typeof field.value !== 'string') return
    fields.push({ label: field.label, value: field.value })
  }
  const result: BeyondPreview = { title: card.title, body: card.body, fields }
  if (localArtwork(card.image)) result.image = card.image
  // Retain legacy URLs as metadata only. They are never rendered.
  else if (typeof card.image === 'string' && /^https:\/\/(www|media)\.dndbeyond\.com\/avatars\//.test(card.image)) {
    result.image = card.image
  }
  for (const key of ['lore', 'habitat', 'treasure', 'source'] as const) {
    const text = card[key]
    if (typeof text === 'string' && text) result[key] = text
  }
  if (Array.isArray(card.links)) {
    const links: ReferenceLink[] = []
    for (const link of card.links) {
      const href = beyondUrl(link?.href)
      if (!href || typeof link.section !== 'string' || !Number.isSafeInteger(link.start)
        || link.start < 0 || !Number.isSafeInteger(link.length) || link.length <= 0) continue
      links.push({ section: link.section, start: link.start, length: link.length, href })
    }
    if (links.length) result.links = links
  }
  return result
}

export function linkedParts(text: string, links: ReferenceLink[] = [], section = 'body', offset = 0) {
  const parts: { text: string, href?: string }[] = []
  let cursor = 0
  for (const link of links) {
    if (link.section !== section) continue
    const start = Math.max(0, link.start - offset)
    const end = Math.min(text.length, link.start + link.length - offset)
    if (start < cursor || end <= start) continue
    if (start > cursor) parts.push({ text: text.slice(cursor, start) })
    parts.push({ text: text.slice(start, end), href: link.href })
    cursor = end
  }
  if (cursor < text.length) parts.push({ text: text.slice(cursor) })
  return parts
}

// Keep multiline text and Markdown punctuation inside one directive attribute.
export function encodePreview(card: BeyondPreview): string {
  return encodeBytes(new TextEncoder().encode(JSON.stringify(card)))
}

export function encodeBytes(bytes: Uint8Array): string {
  let binary = ''
  for (let i = 0; i < bytes.length; i += 8192) {
    binary += String.fromCharCode(...bytes.subarray(i, i + 8192))
  }
  return btoa(binary)
}

export function decodePreview(encoded: unknown): BeyondPreview | undefined {
  if (!encoded || typeof encoded !== 'string') return
  try {
    const binary = atob(encoded)
    const bytes = new Uint8Array(binary.length)
    for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i)
    return readPreview(JSON.parse(new TextDecoder().decode(bytes)))
  } catch {
    return undefined
  }
}
