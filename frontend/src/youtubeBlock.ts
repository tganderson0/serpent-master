import { $node, $view } from '@milkdown/kit/utils'
import { createApp, h, shallowRef, type Ref } from 'vue'
import YouTubePlayer from './YouTubePlayer.vue'
import { validId } from './youtube'

export const youtubeBlock = $node('youtube', () => ({
  group: 'block',
  atom: true,
  attrs: { id: { default: '' } },
  toDOM: (node) => ['div', { 'data-youtube': node.attrs.id }],
  parseDOM: [{ tag: 'div[data-youtube]', getAttrs: el => ({ id: validId(el.dataset.youtube) }) }],
  parseMarkdown: {
    match: node => node.type === 'leafDirective' && node.name === 'youtube',
    runner: (state, node, type) => {
      const attrs = node.attributes as Record<string, unknown> | undefined
      state.addNode(type, { id: validId(attrs?.id) })
    },
  },
  toMarkdown: {
    match: node => node.type.name === 'youtube',
    runner: (state, node) => {
      state.addNode('leafDirective', [], undefined, {
        name: 'youtube',
        attributes: node.attrs.id ? { id: node.attrs.id } : {},
      })
    },
  },
}))

export function youtubeBlockView(editing: Ref<boolean>) {
  return $view(youtubeBlock, () => (node, view, getPos) => {
    const id = shallowRef<string>(node.attrs.id)
    const dom = document.createElement('div')
    dom.contentEditable = 'false'
    const app = createApp({
      setup: () => () => h(YouTubePlayer, {
        id: id.value,
        editing: editing.value,
        onChange(value: string) {
          const pos = getPos()
          if (editing.value && pos !== undefined) {
            view.dispatch(view.state.tr.setNodeMarkup(pos, undefined, { id: value }))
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
        id.value = updated.attrs.id
        return true
      },
      destroy: () => app.unmount(),
    }
  })
}
