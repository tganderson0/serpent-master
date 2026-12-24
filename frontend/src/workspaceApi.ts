import type { components } from './api'

type Schemas = components['schemas']

export type Folder = Schemas['Folder']
export type Page = Schemas['Page']
export type PageSummary = Schemas['PageSummary']

export class WorkspaceError extends Error {
  constructor(readonly status: number, message: string) {
    super(message)
  }
}

async function request<T>(path: string, method: 'GET' | 'POST' | 'PUT' | 'DELETE', body?: object, signal?: AbortSignal): Promise<T> {
  const response = await fetch(path, {
    method,
    credentials: 'same-origin',
    cache: 'no-store',
    headers: body ? { 'Content-Type': 'application/json' } : undefined,
    body: body ? JSON.stringify(body) : undefined,
    signal,
  })
  if (!response.ok) {
    const problem = await response.json().catch(() => null)
    throw new WorkspaceError(response.status, problem?.detail ?? 'The workspace request failed.')
  }
  return (response.status === 204 ? undefined : await response.json()) as T
}

export function loadWorkspace(signal?: AbortSignal) {
  return request<Schemas['WorkspaceResponseBody']>('/api/v1/workspace', 'GET', undefined, signal)
}

export function reorderWorkspace(body: Schemas['ReorderInputBody']) {
  return request<Schemas['ReorderResponseBody']>('/api/v1/workspace/order', 'PUT', body)
}

export function createFolder(body: Schemas['CreateFolderInputBody']) {
  return request<Folder>('/api/v1/folders', 'POST', body)
}

export function createPage(body: Schemas['CreatePageInputBody']) {
  return request<Page>('/api/v1/pages', 'POST', body)
}

export function loadPage(id: string, signal: AbortSignal) {
  return request<Page>(`/api/v1/pages/${encodeURIComponent(id)}`, 'GET', undefined, signal)
}

export function savePage(id: string, body: Schemas['UpdatePageInputBody']) {
  return request<Page>(`/api/v1/pages/${encodeURIComponent(id)}`, 'PUT', body)
}

export function setPageArchived(id: string, body: Schemas['SetPageArchivedInputBody']) {
  return request<Page>(`/api/v1/pages/${encodeURIComponent(id)}/archive`, 'PUT', body)
}

export function deletePage(id: string, revision: number) {
  return request<void>(`/api/v1/pages/${encodeURIComponent(id)}?revision=${revision}`, 'DELETE')
}

export function setFolderArchived(id: string, body: Schemas['SetFolderArchivedInputBody']) {
  return request<Folder>(`/api/v1/folders/${encodeURIComponent(id)}/archive`, 'PUT', body)
}

export function deleteFolder(id: string) {
  return request<void>(`/api/v1/folders/${encodeURIComponent(id)}`, 'DELETE')
}

export function renameFolder(id: string, body: Schemas['RenameFolderInputBody']) {
  return request<Folder>(`/api/v1/folders/${encodeURIComponent(id)}/name`, 'PUT', body)
}

export function renamePage(id: string, body: Schemas['RenamePageInputBody']) {
  return request<Page>(`/api/v1/pages/${encodeURIComponent(id)}/name`, 'PUT', body)
}
