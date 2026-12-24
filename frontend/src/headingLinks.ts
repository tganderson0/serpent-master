import type { Node } from '@milkdown/kit/prose/model'
import { Plugin } from '@milkdown/kit/prose/state'
import { Decoration, DecorationSet } from '@milkdown/kit/prose/view'
import { headingIdGenerator } from '@milkdown/kit/preset/commonmark'
import { $prose } from '@milkdown/kit/utils'

export interface HeadingLink {
  id: string
  title: string
  level: number
}

function copyButton(heading: HeadingLink, copy: (id: string) => void) {
  const button = document.createElement('button')
  button.type = 'button'
  button.className = 'copy-heading-link'
  button.dataset.tooltip = 'Copy link to heading'
  button.setAttribute('aria-label', `Copy link to heading: ${heading.title}`)
  button.innerHTML = `<svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor"
    stroke-width="1.75" stroke-linecap="round" width="16" height="16">
    <path d="M10 13a4 4 0 0 0 6 .5l4-4a4 4 0 0 0-5.7-5.7L12 6m0 12-2.3 2.2a4 4 0 0 1-5.7-5.7l4-4a4 4 0 0 1 6 .5" />
  </svg>`
  button.addEventListener('click', () => copy(heading.id))
  return button
}

export function headingLinks(update: (headings: HeadingLink[]) => void, copy: (id: string) => void) {
  return $prose((ctx) => {
    const getId = ctx.get(headingIdGenerator.key)

    function collect(doc: Node) {
      const source: { heading: HeadingLink; pos: number; size: number }[] = []
      doc.descendants((node, pos) => {
        if (node.type.name !== 'heading') return
        const title = node.textContent.trim()
        if (title) source.push({ heading: { id: getId(node), title, level: node.attrs.level }, pos, size: node.nodeSize })
        return false
      })

      const reserved = new Set(source.map(({ heading }) => heading.id))
      const used = new Set<string>()
      const suffixes = new Map<string, number>()
      const decorations = []
      for (const { heading, pos, size } of source) {
        const base = heading.id
        if (used.has(base)) {
          let suffix = suffixes.get(base) ?? 2
          while (reserved.has(`${base}-${suffix}`)) suffix++
          heading.id = `${base}-${suffix}`
          suffixes.set(base, suffix + 1)
        }
        used.add(heading.id)

        decorations.push(Decoration.node(pos, pos + size, { id: heading.id, 'aria-label': heading.title, 'data-heading-link': '' }))
        decorations.push(Decoration.widget(pos + size - 1, () => copyButton(heading, copy), {
          key: JSON.stringify([heading.id, heading.title]),
          stopEvent: () => true,
        }))
      }
      return {
        headings: source.map(({ heading }) => heading),
        decorations: DecorationSet.create(doc, decorations),
      }
    }

    const plugin: Plugin<ReturnType<typeof collect>> = new Plugin({
      state: {
        init: (_, state) => collect(state.doc),
        apply: (transaction, value) => transaction.docChanged ? collect(transaction.doc) : value,
      },
      props: {
        decorations: (state) => plugin.getState(state)?.decorations,
      },
      view: (view) => {
        update(plugin.getState(view.state)?.headings ?? [])
        return {
          update(view, previous) {
            const current = plugin.getState(view.state)
            if (current && current !== plugin.getState(previous)) update(current.headings)
          },
        }
      },
    })
    return plugin
  })
}
