import { $node, $view } from '@milkdown/kit/utils'
import { createApp, h, shallowRef, type Ref } from 'vue'
import BeyondLink from './BeyondLink.vue'
import { beyondUrl, decodePreview, encodePreview, type BeyondPreview } from './dndbeyond'

export const dndbeyondBlock = $node('dndbeyond', () => ({
  group: 'block',
  atom: true,
  attrs: { url: { default: '' }, snapshot: { default: null } },
  toDOM: (node) => ['div', { 'data-dndbeyond': node.attrs.url,
    'data-snapshot': node.attrs.snapshot ? encodePreview(node.attrs.snapshot) : null }],
  parseDOM: [{ tag: 'div[data-dndbeyond]', getAttrs: el => ({ url: beyondUrl(el.dataset.dndbeyond), snapshot: decodePreview(el.dataset.snapshot) ?? null }) }],
  parseMarkdown: {
    match: node => node.type === 'leafDirective' && node.name === 'dndbeyond',
    runner: (state, node, type) => {
      const attrs = node.attributes as Record<string, unknown> | undefined
      const url = beyondUrl(attrs?.url)
      state.addNode(type, { url, snapshot: url ? decodePreview(attrs?.snapshot) ?? null : null })
    },
  },
  toMarkdown: {
    match: node => node.type.name === 'dndbeyond',
    runner: (state, node) => {
      state.addNode('leafDirective', [], undefined, {
        name: 'dndbeyond',
        attributes: node.attrs.url ? {
          url: node.attrs.url,
          ...(node.attrs.snapshot && { snapshot: encodePreview(node.attrs.snapshot) }),
        } : {},
      })
    },
  },
}))

export function dndbeyondBlockView(editing: Ref<boolean>) {
  return $view(dndbeyondBlock, () => (node, view, getPos) => {
    const url = shallowRef<string>(node.attrs.url)
    const snapshot = shallowRef<BeyondPreview | null>(node.attrs.snapshot)
    const dom = document.createElement('div')
    dom.contentEditable = 'false'
    const app = createApp({
      setup: () => () => h(BeyondLink, {
        url: url.value,
        editing: editing.value,
        snapshot: snapshot.value,
        onChange(value: string, card: BeyondPreview | null = null) {
          const pos = getPos()
          if (editing.value && pos !== undefined) {
            view.dispatch(view.state.tr.setNodeMarkup(pos, undefined, { url: value, snapshot: card }))
          }
        },
      }),
    })
    app.mount(dom)
    return {
      dom,
      stopEvent: event => event.target !== dom,
      ignoreMutation: () => true,
      update(updated) {
        if (updated.type !== node.type) return false
        url.value = updated.attrs.url
        snapshot.value = updated.attrs.snapshot
        return true
      },
      destroy: () => app.unmount(),
    }
  })
}
