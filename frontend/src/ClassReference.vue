<script setup lang="ts">
import ReferenceText from './ReferenceText.vue'
import type { BeyondPreview } from './dndbeyond'

const { card } = defineProps<{ card: BeyondPreview }>()
</script>

<template>
  <div class="class-reference leading-relaxed">
    <template v-for="(block, index) in card.classBlocks" :key="index">
      <component v-if="block.kind === 'heading' || block.kind === 'paragraph'"
        :is="block.kind === 'heading' ? 'h' + block.level : 'p'">
        <ReferenceText :text="card.body.slice(block.start, block.start + block.length)"
          :links="card.links" :offset="block.start" />
      </component>
      <component v-else-if="block.kind === 'list'" :is="block.ordered ? 'ol' : 'ul'">
        <li v-for="item in block.items" :key="item.start">
          <ReferenceText :text="card.body.slice(item.start, item.start + item.length)"
            :links="card.links" :offset="item.start" />
        </li>
      </component>
      <div v-else class="class-table">
        <table>
          <caption v-if="block.caption.length">
            <ReferenceText :text="card.body.slice(block.caption.start, block.caption.start + block.caption.length)"
              :links="card.links" :offset="block.caption.start" />
          </caption>
          <component v-for="head in [true, false]" :key="String(head)" :is="head ? 'thead' : 'tbody'">
            <tr v-for="(row, rowIndex) in block.rows.filter(row => row.head === head)" :key="rowIndex">
              <component v-for="(cell, cellIndex) in row.cells" :key="cellIndex" :is="cell.header ? 'th' : 'td'"
                :colspan="cell.colspan" :rowspan="cell.rowspan" :scope="cell.header ? (head ? 'col' : 'row') : undefined">
                <ReferenceText :text="card.body.slice(cell.start, cell.start + cell.length)"
                  :links="card.links" :offset="cell.start" />
              </component>
            </tr>
          </component>
        </table>
      </div>
    </template>
  </div>
</template>

<style scoped>
.class-reference { overflow-wrap: anywhere; }
.class-reference :is(h3, h4, h5, h6) { margin: 1.1em 0 0.35em; font-weight: 700; }
.class-reference h3 { font-size: 1.3em; }
.class-reference h4 { font-size: 1.15em; }
.class-reference :is(p, ul, ol) { margin: 0.55em 0; }
.class-reference :is(ul, ol) { padding-inline-start: 1.6em; }
.class-reference ul { list-style: disc; }
.class-reference ol { list-style: decimal; }
.class-table { overflow-x: auto; margin: 1em 0; }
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
