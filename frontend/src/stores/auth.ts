import { defineStore } from 'pinia'
import { ref } from 'vue'
import type { paths } from '../api'

type User = paths['/api/v1/auth/me']['get']['responses'][200]['content']['application/json']
type Options = paths['/api/v1/auth/options']['get']['responses'][200]['content']['application/json']
type Credentials = paths['/api/v1/auth/login']['post']['requestBody']['content']['application/json']

async function request(path: keyof paths, init?: RequestInit) {
  return fetch(path, { credentials: 'same-origin', cache: 'no-store', ...init })
}

function submit(path: '/api/v1/auth/login' | '/api/v1/auth/register', credentials: Credentials) {
  return request(path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(credentials),
  })
}

async function check(response: Response) {
  if (response.ok) return
  const problem = await response.json().catch(() => null)
  throw new Error(typeof problem?.detail === 'string' ? problem.detail : 'The request failed. Try again.')
}

export const useAuth = defineStore('auth', () => {
  const user = ref<User | null>(null)
  const registrationEnabled = ref(false)

  async function refreshSession() {
    const session = await request('/api/v1/auth/me')
    if (session.status === 401) {
      user.value = null
    } else {
      await check(session)
      user.value = await session.json() as User
    }
    return user.value
  }

  async function refresh() {
    const [, options] = await Promise.all([
      refreshSession(),
      request('/api/v1/auth/options'),
    ])
    await check(options)
    const settings: Options = await options.json()
    registrationEnabled.value = settings.registration_enabled
  }

  async function register(credentials: Credentials) {
    const response = await submit('/api/v1/auth/register', credentials)
    await check(response)
  }

  async function login(credentials: Credentials) {
    const response = await submit('/api/v1/auth/login', credentials)
    await check(response)
    user.value = await response.json() as User
  }

  async function logout() {
    const response = await request('/api/v1/auth/logout', { method: 'POST' })
    await check(response)
    user.value = null
  }

  async function logoutEverywhere() {
    const response = await request('/api/v1/auth/logout-everywhere', { method: 'POST' })
    await check(response)
    user.value = null
  }

  return { user, registrationEnabled, refreshSession, refresh, register, login, logout, logoutEverywhere }
})
