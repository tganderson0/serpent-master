import { $node, $view } from '@milkdown/kit/utils'
import { createApp, h, shallowRef, type Ref } from 'vue'
import EncounterBuilder from './EncounterBuilder.vue'
import { recipeMaxLength, type EncounterMonster } from './encounter'

function readRecipe(value: unknown) {
  return typeof value === 'string' && value.length <= recipeMaxLength ? value : ''
}

export const encounterBlock = $node('encounter', () => ({
  group: 'block',
  atom: true,
  attrs: { roster: { default: '' } },
  toDOM: node => ['div', { 'data-encounter': node.attrs.roster }],
  parseDOM: [{ tag: 'div[data-encounter]', getAttrs: el => ({ roster: readRecipe(el.dataset.encounter) }) }],
  parseMarkdown: {
    match: node => node.type === 'leafDirective' && node.name === 'encounter',
    runner: (state, node, type) => {
      const attrs = node.attributes as Record<string, unknown> | undefined
      state.addNode(type, { roster: readRecipe(attrs?.roster) })
    },
  },
  toMarkdown: {
    match: node => node.type.name === 'encounter',
    runner: (state, node) => {
      state.addNode('leafDirective', [], undefined, {
        name: 'encounter',
        attributes: node.attrs.roster ? { roster: node.attrs.roster } : {},
      })
    },
  },
}))

export function encounterBlockView(editing: Ref<boolean>, monsters: Ref<EncounterMonster[]>) {
  return $view(encounterBlock, () => (node, view, getPos) => {
    const roster = shallowRef<string>(node.attrs.roster)
    const dom = document.createElement('div')
    dom.contentEditable = 'false'
    const app = createApp({
      setup: () => () => h(EncounterBuilder, {
        monsters: monsters.value,
        recipe: roster.value,
        editing: editing.value,
        onRecipeChange(value: string) {
          const pos = getPos()
          if (editing.value && pos !== undefined && value !== roster.value) {
            view.dispatch(view.state.tr.setNodeMarkup(pos, undefined, { roster: readRecipe(value) }))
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
        roster.value = updated.attrs.roster
        return true
      },
      destroy: () => app.unmount(),
    }
  })
}
