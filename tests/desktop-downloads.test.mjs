import assert from 'node:assert/strict'
import test from 'node:test'
import { desktopArchitecture, desktopWebsitePlatform } from '../frontend/src/desktopDownloads.ts'

const mac = 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 Safari/605.1.15'
const windows = 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/134.0.0.0'
const linux = 'Mozilla/5.0 (X11; Linux x86_64) Firefox/135.0'

function browser(context, userAgent, { touch = 0, hints, wails, coarse, fine } = {}) {
  const navigatorProperty = Object.getOwnPropertyDescriptor(globalThis, 'navigator')
  Object.defineProperty(globalThis, 'navigator', {
    configurable: true,
    value: { userAgent, maxTouchPoints: touch, userAgentData: hints },
  })
  globalThis.window = {
    _wails: wails,
    matchMedia: query => ({ matches: query === '(pointer: coarse)' ? coarse : fine }),
  }
  context.after(() => {
    Object.defineProperty(globalThis, 'navigator', navigatorProperty)
    delete globalThis.window
  })
}

test('identifies desktop browsers even on a touchscreen laptop', context => {
  browser(context, windows, { touch: 10, coarse: true, fine: true })
  assert.equal(desktopWebsitePlatform(), 'windows')
})

test('hides downloads in the native desktop app', context => {
  browser(context, linux, { wails: { invoke() {} } })
  assert.equal(desktopWebsitePlatform(), undefined)
})

test('recognizes the native application user agent', context => {
  browser(context, mac + ' wails.io')
  assert.equal(desktopWebsitePlatform(), undefined)
})

test('hides downloads on an iPad using the desktop Safari user agent', context => {
  browser(context, mac, { touch: 5 })
  assert.equal(desktopWebsitePlatform(), undefined)
})

test('hides downloads for a phone requesting the desktop site', context => {
  browser(context, linux, { touch: 5, coarse: true })
  assert.equal(desktopWebsitePlatform(), undefined)
})

test('uses browser architecture hints before the reduced user agent', async context => {
  browser(context, windows, { hints: { getHighEntropyValues: async () => ({ architecture: 'arm', bitness: '64' }) } })
  assert.equal(await desktopArchitecture(), 'arm64')
})

test('falls back to explicit architecture tokens when hints are unavailable', async context => {
  browser(context, linux, { hints: { getHighEntropyValues: async () => { throw Error('unavailable') } } })
  assert.equal(desktopWebsitePlatform(), 'linux')
  assert.equal(await desktopArchitecture(), 'x64')
})
