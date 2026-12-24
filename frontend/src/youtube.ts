export const validId = (id: unknown) => typeof id === 'string' && /^[\w-]{11}$/.test(id) ? id : ''

export function videoId(input: string) {
  const value = input.trim()
  if (validId(value)) return value
  try {
    const url = new URL(value.includes('://') ? value : 'https://' + value)
    if (!['http:', 'https:'].includes(url.protocol)) return ''
    const host = url.hostname.replace(/^www\./, '')
    const [, path, id] = url.pathname.split('/')
    if (host === 'youtu.be') return validId(path)
    if (!['youtube.com', 'm.youtube.com', 'music.youtube.com', 'youtube-nocookie.com'].includes(host)) return ''
    if (path === 'watch') return validId(url.searchParams.get('v'))
    if (path === 'embed' || path === 'shorts' || path === 'live') return validId(id)
  } catch {
    return ''
  }
  return ''
}
