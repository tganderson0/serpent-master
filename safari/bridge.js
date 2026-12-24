// Only accept a real click on a reference button in the configured editor.
document.addEventListener('click', async event => {
  if (!event.isTrusted || !(event.target instanceof Element)) return
  const button = event.target.closest('button[data-beyond-preview]')
  if (!button) return
  const url = button.dataset.beyondPreview
  const reply = detail => button.dispatchEvent(new CustomEvent('beyond-result', {
    detail: JSON.stringify(detail),
  }))
  reply({ pending: true })
  try {
    reply(await browser.runtime.sendMessage({ url }))
  } catch {
    reply({ error: 'Check Safari extension permissions and try again.' })
  }
}, true)
