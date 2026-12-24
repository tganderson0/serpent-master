import { $node, $remark, $view } from '@milkdown/kit/utils'
import remarkDirective from 'remark-directive'
import { watch, type Ref } from 'vue'

export const markdownDirectives = $remark('markdownDirectives', () => remarkDirective)

export const calloutVariants = {
  callout: { label: 'Callout', icon: '◇' },
  info: { label: 'Info', icon: 'ⓘ' },
  warning: { label: 'Warning', icon: '⚠' },
  alert: { label: 'Alert', icon: '⛔' },
  success: { label: 'Success', icon: '✓' },
} as const

function isCalloutVariant(value: unknown): value is keyof typeof calloutVariants {
  return typeof value === 'string' && Object.hasOwn(calloutVariants, value)
}

export const callout = $node('callout', () => ({
  content: 'block+',
  group: 'block',
  defining: true,
  attrs: { variant: { default: 'callout' } },
  parseDOM: [{
    tag: 'aside[data-callout]',
    getAttrs: (dom) => {
      const variant = (dom as HTMLElement).getAttribute('data-callout')
      return { variant: isCalloutVariant(variant) ? variant : 'callout' }
    },
  }],
  toDOM: ({ attrs }) => {
    const variant = isCalloutVariant(attrs.variant) ? attrs.variant : 'callout'
    return ['aside', { 'data-callout': variant, 'aria-label': calloutVariants[variant].label }, 0]
  },
  parseMarkdown: {
    match: (node) => node.type === 'containerDirective' && isCalloutVariant(node.name),
    runner: (state, node, type) => {
      const attrs = { variant: node.name }
      if (!node.children?.length) {
        state.addNode(type, attrs, [type.schema.nodes.paragraph!.create()])
        return
      }

      state.openNode(type, attrs).next(node.children).closeNode()
    },
  },
  toMarkdown: {
    match: (node) => node.type.name === 'callout',
    runner: (state, node) => {
      state.openNode('containerDirective', undefined, { name: node.attrs.variant })
        .next(node.content)
        .closeNode()
    },
  },
}))

export function calloutView(editing: Ref<boolean>) {
  return $view(callout, () => (node, view, getPos) => {
    const dom = document.createElement('aside')
    const contentDOM = document.createElement('div')
    const controls = document.createElement('div')
    controls.className = 'callout-controls'
    controls.contentEditable = 'false'

    const select = document.createElement('select')
    select.setAttribute('aria-label', 'Callout type')
    for (const [variant, { label, icon }] of Object.entries(calloutVariants)) {
      select.add(new Option(`${icon} ${label}`, variant))
    }
    controls.append(select)
    dom.append(controls, contentDOM)

    function renderVariant(value: unknown) {
      const variant = isCalloutVariant(value) ? value : 'callout'
      dom.dataset.callout = variant
      dom.setAttribute('aria-label', calloutVariants[variant].label)
      select.value = variant
    }

    renderVariant(node.attrs.variant)
    const stopWatching = watch(editing, (value) => {
      controls.hidden = !value
    }, { immediate: true })

    select.addEventListener('change', () => {
      const variant = select.value
      const pos = getPos()
      if (editing.value && view.editable && pos !== undefined && isCalloutVariant(variant)) {
        view.dispatch(view.state.tr.setNodeAttribute(pos, 'variant', variant))
      }
    })

    return {
      dom,
      contentDOM,
      stopEvent: (event) => event.target instanceof Node && controls.contains(event.target),
      ignoreMutation: (mutation) => !contentDOM.contains(mutation.target),
      update(updated) {
        if (updated.type !== node.type) return false
        renderVariant(updated.attrs.variant)
        return true
      },
      destroy: stopWatching,
    }
  })
}
