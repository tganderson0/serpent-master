import type { components } from './api'
import { WorkspaceError } from './workspaceApi'

type Schemas = components['schemas']

export type JellyfinMedia = Schemas['Track']

const base = '/api/v1/jellyfin'

async function request(path: string, init?: RequestInit) {
  const response = await fetch(base + path, { credentials: 'same-origin', cache: 'no-store', ...init })
  if (!response.ok) {
    const problem = await response.json().catch(() => null)
    throw new WorkspaceError(response.status, problem?.detail ?? 'The Jellyfin request failed.')
  }
  return response
}

export async function getJellyfinSettings(signal: AbortSignal): Promise<Schemas['SettingsResponseBody']> {
  return (await request('', { signal })).json()
}

export async function connectJellyfin(body: Schemas['ConnectInputBody']): Promise<Schemas['SettingsResponseBody']> {
  return (await request('', {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  })).json()
}

export async function disconnectJellyfin() {
  await request('', { method: 'DELETE' })
}

export async function findJellyfinMedia(search: string, offset: number, signal: AbortSignal): Promise<Schemas['TracksResponseBody']> {
  const query = new URLSearchParams({ search, offset: String(offset) })
  return (await request(`/tracks?${query}`, { signal })).json()
}

export async function getPlaylistSongs(id: string, offset: number, signal: AbortSignal): Promise<Schemas['TracksResponseBody']> {
  return (await request(`/playlists/${encodeURIComponent(id)}/tracks?offset=${offset}`, { signal })).json()
}

export function jellyfinAudioURL(id: string) {
  return `${base}/tracks/${encodeURIComponent(id)}/audio`
}

export function jellyfinCoverURL(id: string) {
  return `${base}/media/${encodeURIComponent(id)}/cover`
}
