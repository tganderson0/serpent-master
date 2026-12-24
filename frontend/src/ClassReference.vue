<script setup lang="ts">
import { computed } from 'vue'
import ReferenceText from './ReferenceText.vue'
import type { BeyondPreview, ClassBlock } from './dndbeyond'

const { card } = defineProps<{ card: BeyondPreview }>()

const sections = computed(() => {
  const sections: { title: string, blocks: ClassBlock[] }[] = []
  let current = { title: 'Overview', blocks: [] as ClassBlock[] }
  for (const block of card.classBlocks ?? []) {
    if (block.kind === 'heading' && block.level === 3) {
      if (current.blocks.length) sections.push(current)
      current = { title: text(block), blocks: [] }
    } else if (block.kind === 'table' && block.caption.length && block.rows.some(row => row.head)) {
      if (current.blocks.length) sections.push(current)
      sections.push({ title: text(block.caption), blocks: [block] })
      current = { title: current.title, blocks: [] }
    } else {
      current.blocks.push(block)
    }
  }
  if (current.blocks.length) sections.push(current)
  return sections
})

function text({ start, length }: { start: number, length: number }) {
  return card.body.slice(start, start + length)
}
</script>

<template>
  <div class="class-reference leading-relaxed">
    <details v-for="(section, sectionIndex) in sections" :key="sectionIndex" :open="sectionIndex === 0">
      <summary>{{ section.title }}</summary>
      <div class="class-section">
        <template v-for="(block, index) in section.blocks" :key="index">
          <component v-if="block.kind === 'heading' || block.kind === 'paragraph'"
            :is="block.kind === 'heading' ? 'h' + block.level : 'p'">
            <ReferenceText :text="text(block)" :links="card.links" :offset="block.start" />
          </component>
          <component v-else-if="block.kind === 'list'" :is="block.ordered ? 'ol' : 'ul'">
            <li v-for="item in block.items" :key="item.start">
              <ReferenceText :text="text(item)" :links="card.links" :offset="item.start" />
            </li>
          </component>
          <div v-else class="class-table" tabindex="0" role="region"
            :aria-label="text(block.caption) || 'Class table'">
            <table>
              <caption v-if="block.caption.length">
                <ReferenceText :text="text(block.caption)" :links="card.links" :offset="block.caption.start" />
              </caption>
              <component v-for="head in [true, false]" :key="String(head)" :is="head ? 'thead' : 'tbody'">
                <tr v-for="(row, rowIndex) in block.rows.filter(row => row.head === head)" :key="rowIndex">
                  <component v-for="(cell, cellIndex) in row.cells" :key="cellIndex" :is="cell.header ? 'th' : 'td'"
                    :colspan="cell.colspan" :rowspan="cell.rowspan" :scope="cell.header ? (head ? 'col' : 'row') : undefined">
                    <ReferenceText :text="text(cell)" :links="card.links" :offset="cell.start" />
                  </component>
                </tr>
              </component>
            </table>
          </div>
        </template>
      </div>
    </details>
  </div>
</template>

<style scoped>
.class-reference { min-width: 0; overflow-wrap: anywhere; }
.class-reference details { border-bottom: 1px solid #8885; }
.class-reference details:last-child { border-bottom: 0; }
.class-reference summary { cursor: pointer; padding: 0.65em 0.35em; font-weight: 700; }
.class-section { padding: 0 0.35em 0.8em; }
.milkdown .class-reference :is(h4, h5, h6) {
  margin: 1.1em 0 0.35em;
  font: inherit;
  font-weight: 700;
}
.milkdown .class-reference h4 { font-size: 1.15em; }
.milkdown .class-reference :is(p, ul, ol) { margin: 0.55em 0; }
.milkdown .class-reference :is(ul, ol) { padding-inline-start: 1.6em; }
.milkdown .class-reference ul > li { display: list-item; list-style: disc; }
.milkdown .class-reference ol > li { display: list-item; list-style: decimal; }
.class-table { max-width: 100%; overflow-x: auto; margin: 1em 0; }
.class-reference .class-table table { width: 100%; margin: 0; border-collapse: collapse; table-layout: auto; }
.class-table caption { padding-bottom: 0.4em; text-align: start; font-weight: 700; font-size: 1.15em; }
.class-reference .class-table :is(th, td) {
  padding: 0.4em 0.65em;
  border: 1px solid #8885;
  text-align: start;
  vertical-align: top;
  overflow-wrap: normal;
}
.class-table thead { background: #8882; }
.class-table tbody tr:nth-child(even) { background: #8881; }
</style>
