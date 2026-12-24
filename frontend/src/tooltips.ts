const triggerSelector = '[data-tooltip]'
const gap = 6

export function installTooltips() {
  const tooltip = document.createElement('div')
  tooltip.className = 'app-tooltip'
  tooltip.popover = 'manual'
  tooltip.setAttribute('aria-hidden', 'true')
  document.body.append(tooltip)

  let active: HTMLElement | null = null
  const observer = new MutationObserver(() => {
    if (!active?.isConnected || !active.getClientRects().length) hide()
    else show(active)
  })

  function hide() {
    active = null
    observer.disconnect()
    tooltip.hidePopover()
  }

  function show(trigger: HTMLElement) {
    const label = trigger.dataset.tooltip
    if (!label) {
      hide()
      return
    }

    if (active !== trigger) {
      active = trigger
      observer.disconnect()
      observer.observe(trigger, { attributes: true, attributeFilter: ['data-tooltip'] })
      // A route change or dialog close can hide the trigger without a leave event.
      for (let parent = trigger.parentElement; parent; parent = parent.parentElement) {
        observer.observe(parent, { childList: true, attributes: true, attributeFilter: ['open', 'hidden'] })
      }
    }

    tooltip.textContent = label
    tooltip.showPopover()
    const anchor = trigger.getBoundingClientRect()
    const { width, height } = tooltip.getBoundingClientRect()
    const left = anchor.left + (anchor.width - width) / 2
    const above = anchor.top - height - gap
    const top = above >= gap ? above : anchor.bottom + gap
    tooltip.style.left = `${Math.max(gap, Math.min(left, document.documentElement.clientWidth - width - gap))}px`
    tooltip.style.top = `${Math.max(gap, Math.min(top, document.documentElement.clientHeight - height - gap))}px`
  }

  function showFrom(target: EventTarget | null) {
    const trigger = target instanceof Element ? target.closest(triggerSelector) : null
    if (trigger instanceof HTMLElement) show(trigger)
  }

  document.addEventListener('pointerover', (event) => {
    if (event.pointerType !== 'touch') showFrom(event.target)
  })
  document.addEventListener('pointerout', (event) => {
    const { target, relatedTarget } = event
    if (!(target instanceof Node) || !active?.contains(target)) return
    if (!(relatedTarget instanceof Node) || !active.contains(relatedTarget)) hide()
  })
  document.addEventListener('focusin', (event) => {
    if (event.target instanceof Element && event.target.matches(':focus-visible')) showFrom(event.target)
  })
  document.addEventListener('focusout', (event) => {
    if (active === event.target) hide()
  })
  document.addEventListener('keydown', (event) => {
    if (event.key === 'Escape' && active) hide()
  }, true)
  document.addEventListener('scroll', () => { if (active) hide() }, true)
  window.addEventListener('resize', () => { if (active) show(active) })
}
