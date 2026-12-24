import { $node, $view } from '@milkdown/kit/utils'
import { createApp, h, shallowRef, type Ref } from 'vue'
import JellyfinPlayer from './JellyfinPlayer.vue'

export type JellyfinSelection = {
  id: string
  kind: 'song' | 'playlist'
  label: string
  repeat: boolean
  repeatOne: boolean
  shuffle: boolean
}

const idPattern = /^(?:[a-f\d]{32}|[a-f\d]{8}(?:-[a-f\d]{4}){3}-[a-f\d]{12})$/i

export const jellyfinBlock = $node('jellyfin', () => ({
  group: 'block',
  atom: true,
  attrs: {
    id: { default: '' },
    kind: { default: 'song' },
    label: { default: '' },
    repeat: { default: false },
    repeatOne: { default: false },
    shuffle: { default: false },
  },
  toDOM: () => ['div', { 'data-jellyfin': '' }],
  parseMarkdown: {
    match: (node) => node.type === 'containerDirective' && node.name === 'jellyfin',
    runner: (state, node, type) => {
      const attributes = node.attributes as Record<string, unknown> | undefined
      const id = attributes?.id
      state.addNode(type, {
        id: typeof id === 'string' && idPattern.test(id) ? id : '',
        kind: attributes?.kind === 'playlist' ? 'playlist' : 'song',
        label: typeof attributes?.label === 'string' ? attributes.label : '',
        repeat: attributes?.repeat === 'true',
        repeatOne: attributes?.kind === 'playlist' && attributes?.['repeat-one'] === 'true',
        shuffle: attributes?.kind === 'playlist' && attributes?.shuffle === 'true',
      })
    },
  },
  toMarkdown: {
    match: (node) => node.type.name === 'jellyfin',
    runner: (state, node) => {
      const { id, kind, label, repeat, repeatOne, shuffle } = node.attrs as JellyfinSelection
      state.addNode('containerDirective', [], undefined, {
        name: 'jellyfin',
        attributes: {
          ...(id ? { id, kind, label } : {}),
          ...(repeat ? { repeat: 'true' } : {}),
          ...(kind === 'playlist' && repeatOne ? { 'repeat-one': 'true' } : {}),
          ...(kind === 'playlist' && shuffle ? { shuffle: 'true' } : {}),
        },
      })
    },
  },
}))

export function jellyfinBlockView(editing: Ref<boolean>) {
  return $view(jellyfinBlock, () => (node, view, getPos) => {
    const selection = shallowRef(node.attrs as JellyfinSelection)
    const dom = document.createElement('div')
    dom.dataset.jellyfin = ''
    dom.contentEditable = 'false'

    const app = createApp({
      setup: () => () => h(JellyfinPlayer, {
        selection: selection.value,
        editing: editing.value,
        onChange: (attrs: JellyfinSelection) => {
          const pos = getPos()
          if (editing.value && pos !== undefined) {
            view.dispatch(view.state.tr.setNodeMarkup(pos, undefined, attrs))
          }
        },
      }),
    })
    app.mount(dom)

    return {
      dom,
      stopEvent: (event) => event.target !== dom,
      ignoreMutation: () => true,
      update(updated) {
        if (updated.type !== node.type) return false
        selection.value = updated.attrs as JellyfinSelection
        return true
      },
      destroy: () => app.unmount(),
    }
  })
}
