<script setup lang="ts">
import ReferenceText from './ReferenceText.vue'
import { computed, ref, watch } from 'vue'
import { localArtwork, type BeyondPreview } from './dndbeyond'
import { monsterLines } from './monster'

const props = defineProps<{ card: BeyondPreview, url: string }>()
const lines = computed(() => monsterLines(props.card.body))
const failed = ref(false)
watch(() => props.card, () => { failed.value = false })
const art = computed(() => {
  const image = props.card.image
  if (localArtwork(image) && !failed.value) return image
})
</script>

<template>
  <article class="monster">
    <div class="sheet">
      <a class="name" :href="url" target="_blank" rel="noopener noreferrer">{{ card.title }}</a>
      <div class="columns">
        <div v-for="(row, i) in lines" :key="i" :class="row.kind">
          <template v-if="row.kind === 'scores'">
            <table v-for="(group, n) in row.groups" :key="n" class="grid-stats">
              <caption class="sr-only">Ability scores ({{ group.map(cells => cells[0]).join(', ') }})</caption>
              <thead>
                <tr>
                  <th scope="col">Ability</th>
                  <th scope="col">Score</th>
                  <th scope="col">Mod</th>
                  <th v-if="row.hasSaves" scope="col">Save</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="cells in group" :key="cells[0]">
                  <th scope="row">{{ cells[0] }}</th>
                  <td v-for="(cell, j) in cells.slice(1)" :key="j">{{ cell }}</td>
                </tr>
              </tbody>
            </table>
          </template>
          <template v-else-if="row.kind === 'stat'">
            <b>{{ row.label }}</b> <ReferenceText :text="row.value" :links="card.links" :offset="row.offset" />
            <template v-if="row.initiative"><b class="initiative">Initiative</b> <ReferenceText :text="row.initiative" :links="card.links" :offset="row.initiativeOffset" /></template>
          </template>
          <template v-else-if="row.kind === 'heading'"><ReferenceText :text="row.line" :links="card.links" :offset="row.offset" /></template>
          <template v-else><b v-if="row.name"><i><ReferenceText :text="row.name" :links="card.links" :offset="row.offset" /></i></b><ReferenceText :text="row.value" :links="card.links" :offset="row.offset + row.name.length" /></template>
        </div>
      </div>
    </div>
    <img v-if="art" :src="art" :alt="card.title" referrerpolicy="no-referrer" @error="failed = true">
    <div v-if="card.lore || card.habitat || card.treasure || card.source" class="details">
      <div v-if="card.lore" class="lore"><ReferenceText :text="card.lore" :links="card.links" section="lore" /></div>
      <div v-if="card.habitat"><b>Habitat</b> <ReferenceText :text="card.habitat" :links="card.links" section="habitat" /></div>
      <div v-if="card.treasure"><b>Treasure</b> <ReferenceText :text="card.treasure" :links="card.links" section="treasure" /></div>
      <div v-if="card.source" class="source"><ReferenceText :text="card.source" :links="card.links" section="source" /></div>
    </div>
  </article>
</template>

<style scoped>
.milkdown .monster {
  container-type: inline-size;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  grid-auto-columns: max-content;
  gap: 16px;
  align-items: start;
  font: 15px/1.43 "Avenir Next", system-ui, sans-serif;
  overflow-wrap: anywhere;
  --ink: #721f12;
}
.monster .sheet {
  min-width: 0;
  container: sheet / inline-size;
  padding: 14px 16px 16px;
  border-radius: 6px;
  background: #f6f4ed;
  color: #211c19;
  border: 1px solid #bba57c;
  box-shadow: inset 0 0 0 3px #fff9, 0 1px 5px #0004;
}
.milkdown .monster .name, .monster .heading {
  display: block;
  color: var(--ink);
  font: small-caps bold 26px/1.2 Georgia, serif;
  letter-spacing: .02em;
  text-decoration: none;
  border-bottom: 1px solid;
  padding-bottom: 3px;
  margin-bottom: 9px;
}
.monster .name:hover { text-decoration: underline; }
.monster .heading { font-size: 20px; margin-top: 16px; break-after: avoid; }
.monster .columns { columns: 305px 2; column-gap: 20px; }
.monster .columns > div { break-inside: avoid; }
.monster b { font-weight: 700; }
.monster i { font-style: italic; }
.monster .meta { font-style: italic; color: #536169; margin-bottom: 10px; }
.monster .stat { color: var(--ink); margin-bottom: 3px; }
.monster .initiative { margin-left: 12px; }
.monster .text { margin-bottom: 9px; white-space: pre-line; }
.monster .scores { display: grid; grid-template-columns: repeat(2, 1fr); gap: 8px; margin: 10px 0; }
.monster table.grid-stats {
  width: 100%;
  table-layout: auto;
  border-collapse: separate;
  border-spacing: 0 1px;
  text-align: center;
  color: var(--ink);
  font-size: 14px;
  font-variant-numeric: tabular-nums;
}
.monster .grid-stats thead th {
  text-transform: uppercase;
  color: #536169;
  font-size: 11px;
  font-weight: normal;
}
.monster .grid-stats tbody :is(th, td) { background: #efe4d6; padding: 3px 4px; }
.monster .grid-stats:last-child tbody :is(th, td) { background: #dadbd1; }
.monster .grid-stats tbody td:nth-child(n+3) { box-shadow: inset 0 0 0 50px #58334817; }
.monster img { width: 100%; max-height: 440px; object-fit: contain; border-radius: 6px; }
.monster .details { grid-column: 1; font-size: 14px; line-height: 1.6; }
.monster .lore { white-space: pre-line; margin-bottom: 12px; }
.monster .source { text-align: right; font-style: italic; font-size: 13px; }
@container (min-width: 850px) {
  .monster img { grid-column: 2; grid-row: 1 / span 2; width: min(24cqw, 310px); }
}
@container (max-width: 849px) {
  .monster img { max-height: 260px; }
}
@container sheet (max-width: 290px) {
  .monster .scores { grid-template-columns: 1fr; }
}
</style>
