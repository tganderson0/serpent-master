const editorOrigins = new Set([
  'http://localhost:5173',
  'https://docs.serpentsoftheeast.com',
])

browser.runtime.onMessage.addListener((message, sender) => {
  if (!sender.tab || sender.frameId !== 0 || !sender.url) return
  const source = new URL(sender.url)
  if (!editorOrigins.has(source.origin) || !/^\/editor(?:\/|$)/.test(source.pathname)) return
  const match = /^https:\/\/(?:www\.)?dndbeyond\.com\/(spells|monsters|magic-items|classes)\/(\d+)(?:-[a-zA-Z0-9_-]+)?\/?(?:[?#].*)?$/.exec(message.url)
  if (!match) return Promise.resolve({ error: 'Use a spell, monster, magic item, or class detail link.' })
  const [, kind, id] = match
  const path = new URL(message.url).pathname
  return preview(path, kind, id)
})

async function preview(path, kind, id) {
  const tab = await browser.tabs.create({
    url: 'https://www.dndbeyond.com' + path,
    active: false,
  })
  // The content script becomes available at document_idle. Leave the tab
  // open so the user can inspect it or grant Safari access on first use.
  for (let attempt = 0; attempt < 30; attempt++) {
    await new Promise(resolve => setTimeout(resolve, 500))
    try {
      const result = await browser.tabs.sendMessage(tab.id, { kind, id })
      if (result) return result
    } catch {
      // Navigation may still be in progress.
    }
  }
  return { error: 'Check the D&D Beyond tab, sign in if needed, and allow the extension there. Then retry.' }
}
