import { $node, $remark } from '@milkdown/kit/utils'
import remarkDirective from 'remark-directive'

export const markdownDirectives = $remark('markdownDirectives', () => remarkDirective)

export const callout = $node('callout', () => ({
  content: 'block+',
  group: 'block',
  defining: true,
  parseDOM: [{ tag: 'aside[data-callout]' }],
  toDOM: () => ['aside', { 'data-callout': '', 'aria-label': 'Callout' }, 0],
  parseMarkdown: {
    match: (node) => node.type === 'containerDirective' && node.name === 'callout',
    runner: (state, node, type) => {
      if (!node.children?.length) {
        state.addNode(type, undefined, [type.schema.nodes.paragraph!.create()])
        return
      }

      state.openNode(type).next(node.children).closeNode()
    },
  },
  toMarkdown: {
    match: (node) => node.type.name === 'callout',
    runner: (state, node) => {
      state.openNode('containerDirective', undefined, { name: 'callout' })
        .next(node.content)
        .closeNode()
    },
  },
}))
