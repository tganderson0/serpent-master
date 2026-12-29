<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { encounterLimit as limit, encodeEncounter, parseEncounter, recipeMaxLength, type EncounterMonster } from './encounter'
import { monsterCombatStats, rollDice } from './monster'

type Stats = ReturnType<typeof monsterCombatStats>
type Combatant = {
  id: number
  name: string
  stats: Stats
  initiative: number | null
  maxHp: number | null
  hp: number | null
}

const props = defineProps<{ monsters: EncounterMonster[]; recipe: string; editing: boolean }>()
const emit = defineEmits<{ recipeChange: [value: string] }>()
const roster = ref<Combatant[]>([])
type Player = { id: number; name: string; initiative: number }
const players = ref<Player[]>([])
const playerName = ref('')
const playerRoll = ref<number | ''>('')
const nameInput = ref<HTMLInputElement>()
let nextPlayerId = limit

function addPlayer() {
  const name = playerName.value.trim()
  const initiative = playerRoll.value
  if (!name || typeof initiative !== 'number' || !Number.isSafeInteger(initiative)) return
  players.value.push({ id: nextPlayerId++, name, initiative })
  playerName.value = ''
  playerRoll.value = ''
  nameInput.value?.focus()
}

function updatePlayer(player: Player, event: Event) {
  const input = event.currentTarget as HTMLInputElement
  if (Number.isSafeInteger(input.valueAsNumber)) player.initiative = input.valueAsNumber
  input.value = String(player.initiative)
}

function endEncounter() {
  roster.value = []
  players.value = []
  playerName.value = ''
  playerRoll.value = ''
  nextPlayerId = limit
}

const sources = computed(() => props.monsters.map(monster => ({
  ...monster,
  stats: monsterCombatStats(monster.body),
})))
const parsed = computed(() => parseEncounter(props.recipe, props.monsters))
const counts = computed(() => parsed.value.quantities)
const total = computed(() => Object.values(counts.value).reduce((sum, count) => sum + count, 0))
const selected = computed(() => sources.value.filter(source => counts.value[source.url]))
const totalXp = computed(() => {
  if (parsed.value.errors.length || selected.value.some(source => source.stats.xp === null)) return null
  return selected.value.reduce((sum, source) => sum + counts.value[source.url] * (source.stats.xp ?? 0), 0)
})
const missing = computed(() => Object.keys(counts.value).filter(url => !sources.value.some(source => source.url === url)))
const canRoll = computed(() => !props.editing && total.value > 0 && !parsed.value.errors.length)
const selectionError = ref('')

function setCount(url: string, count: number) {
  const recipe = encodeEncounter({ ...counts.value, [url]: count })
  if (recipe.length > recipeMaxLength) {
    selectionError.value = 'These monster links are too long to save together.'
    return
  }
  selectionError.value = ''
  emit('recipeChange', recipe)
}

function changeCount(url: string, event: Event) {
  const input = event.target as HTMLInputElement
  const count = input.value === '' ? 0 : input.valueAsNumber
  const max = Math.max(0, limit - total.value + (counts.value[url] ?? 0))
  if (!Number.isInteger(count) || count < 0 || count > max) {
    input.value = String(counts.value[url] ?? '')
    selectionError.value = `Choose a whole number from 0 to ${max}. The encounter limit is ${limit}.`
    return
  }
  setCount(url, count)
}

watch(() => props.recipe, endEncounter)
watch(() => selected.value.map(({ url, body }) => [url, body]), (next, previous) => {
  if (JSON.stringify(next) !== JSON.stringify(previous)) endEncounter()
})
const order = computed(() => [...roster.value, ...players.value].sort((a, b) =>
  (b.initiative ?? -Infinity) - (a.initiative ?? -Infinity) || a.id - b.id))

function rollInitiative(member: Combatant) {
  const modifier = member.stats.initiativeModifier
  member.initiative = modifier === null ? null : rollDice(1, 20, modifier).total
}

function rollHealth(member: Combatant) {
  const dice = member.stats.hpDice
  member.maxHp = dice
    ? Math.max(1, rollDice(dice.count, dice.sides, dice.modifier).total)
    : member.stats.averageHp
  member.hp = member.maxHp
}

function build() {
  if (!canRoll.value) return

  const next: Combatant[] = []
  const names = new Map<string, number>()
  for (const source of selected.value) {
    const quantity = counts.value[source.url] || 0
    if (!Number.isInteger(quantity) || quantity < 0 || quantity > limit) return
    for (let i = 0; i < quantity; i++) {
      const number = (names.get(source.title) ?? 0) + 1
      names.set(source.title, number)
      const member: Combatant = { id: next.length, name: `${source.title} ${number}`, stats: source.stats,
        initiative: null, maxHp: null, hp: null }
      rollInitiative(member)
      rollHealth(member)
      next.push(member)
    }
  }
  roster.value = next
}

function setHp(member: Combatant, event: Event) {
  const input = event.currentTarget as HTMLInputElement
  const value = input.valueAsNumber
  if (member.maxHp !== null && Number.isFinite(value)) {
    member.hp = Math.min(member.maxHp, Math.max(0, Math.trunc(value)))
  }
  input.value = String(member.hp ?? '')
}
</script>

<template>
  <section aria-label="Encounter" class="encounter">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <strong class="text-lg">Encounter</strong>
      <span class="text-sm tabular-nums" aria-live="polite">
        {{ total }} {{ total === 1 ? 'monster' : 'monsters' }} · Total XP {{ totalXp?.toLocaleString() ?? 'unavailable' }}
        <template v-if="!editing && players.length"> · {{ players.length }} {{ players.length === 1 ? 'player' : 'players' }}</template>
      </span>
    </div>
    <div v-if="!sources.length" class="text-sm">
      Add a D&amp;D Beyond monster to this page and choose Show inline in Edit mode.
    </div>
    <template v-if="editing">
      <div v-if="sources.length" class="text-sm">Choose monsters from this page. Leave the count at zero to skip a monster.</div>
      <label v-for="source in sources" :key="source.url" class="choice">
        <span class="min-w-0">
          <b class="block break-words">{{ source.title }}</b>
          <span v-if="sources.some(other => other.title === source.title && other.url !== source.url)"
            class="block break-all text-xs">{{ source.url }}</span>
          <span class="text-xs opacity-80">
            AC {{ source.stats.ac ?? '—' }} · HP {{ source.stats.hpDice?.label ?? source.stats.averageHp ?? '—' }}
            · Initiative {{ source.stats.initiativeModifier ?? '—' }}
          </span>
        </span>
        <span class="flex items-center gap-2 text-sm">Count
          <input type="number" min="0" step="1" :max="limit - total + (counts[source.url] ?? 0)"
            :value="counts[source.url] ?? ''" placeholder="0" :aria-label="source.title + ' count'"
            @input="changeCount(source.url, $event)">
        </span>
      </label>
      <div v-for="url in missing" :key="url" class="choice">
        <span class="break-all text-sm">{{ counts[url] }} × {{ url }}</span>
        <button type="button" class="encounter-action" @click="setCount(url, 0)">Remove</button>
      </div>
      <div v-if="selectionError" role="alert">{{ selectionError }}</div>
    </template>
    <template v-else-if="!roster.length && sources.length">
      <div v-if="!total" class="text-sm">Edit this page to select monsters and counts.</div>
      <div v-for="source in selected" :key="source.url" class="choice">
        <span>{{ source.title }}</span><b>× {{ counts[source.url] }}</b>
      </div>
      <button v-if="total" type="button" class="start" :disabled="!canRoll" @click="build">Start encounter</button>
    </template>
    <div v-for="(error, i) in parsed.errors" :key="i" role="alert" class="text-sm">{{ error }}</div>

    <div v-if="!editing && roster.length" class="space-y-2">
      <form class="player-entry" @submit.prevent="addPlayer">
        <label class="min-w-0 flex-1">Player name
          <input ref="nameInput" v-model="playerName" type="text" maxlength="80" autocomplete="off" required>
        </label>
        <label>Initiative
          <input v-model.number="playerRoll" type="number" step="1" required>
        </label>
        <button type="submit" class="start" :disabled="!playerName.trim() || !Number.isSafeInteger(playerRoll)">Add player</button>
      </form>
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h4 class="font-semibold">Initiative order</h4>
        <button type="button" class="encounter-action" @click="roster.forEach(rollInitiative)">Reroll monster initiative</button>
      </div>
      <div class="overflow-x-auto">
        <table class="w-full text-left text-sm">
          <thead class="border-b border-slate-300 dark:border-slate-700">
            <tr><th scope="col" class="p-2">Name</th><th scope="col" class="p-2">Initiative</th><th scope="col" class="p-2">AC</th><th scope="col" class="p-2">HP</th></tr>
          </thead>
          <tbody>
            <tr v-for="member in order" :key="member.id" class="border-b border-slate-200 dark:border-slate-800">
              <th scope="row" class="p-2 font-medium">{{ member.name }}
                <span v-if="!('stats' in member)" class="ml-1 text-xs opacity-70">Player</span>
              </th>
              <template v-if="'stats' in member">
                <td class="whitespace-nowrap p-2 tabular-nums">
                  {{ member.initiative ?? '—' }}
                  <button v-if="member.initiative !== null" type="button" class="encounter-action ml-2"
                    :aria-label="`Reroll initiative for ${member.name}`" @click="rollInitiative(member)">Reroll</button>
                </td>
                <td class="p-2 tabular-nums">{{ member.stats.ac ?? '—' }}</td>
                <td class="whitespace-nowrap p-2 tabular-nums">
                  <input v-if="member.hp !== null" :value="member.hp" type="number" min="0" :max="member.maxHp ?? undefined"
                    class="w-18 rounded-md border border-slate-400 px-2 py-1" :aria-label="`Current HP for ${member.name}`"
                    @change="setHp(member, $event)">
                  {{ member.hp !== null ? `/ ${member.maxHp}` : '—' }}
                  <button v-if="member.stats.hpDice" type="button" class="encounter-action ml-2"
                    :aria-label="`Reroll and reset HP for ${member.name}`" @click="rollHealth(member)">Reroll HP</button>
                </td>
              </template>
              <template v-else>
                <td>
                  <input type="number" step="1" :value="member.initiative" :aria-label="`Initiative for ${member.name}`"
                    @change="updatePlayer(member, $event)" @keydown.enter.prevent="($event.target as HTMLInputElement).blur()">
                </td>
                <td colspan="2">
                  <button type="button" class="encounter-action" :aria-label="`Remove ${member.name} from encounter`"
                    @click="players = players.filter(player => player.id !== member.id)">Remove</button>
                </td>
              </template>
            </tr>
          </tbody>
        </table>
      </div>
      <button type="button" class="encounter-action" @click="endEncounter">End encounter</button>
    </div>
  </section>
</template>

<style scoped>
@reference "./style.css";
.milkdown .encounter {
  @apply my-4 grid min-w-0 grid-cols-1 gap-3 rounded-lg border border-slate-300 bg-slate-50 p-4 dark:border-slate-700 dark:bg-slate-900;
  white-space: normal;
}
.encounter .choice {
  @apply flex flex-wrap items-center justify-between gap-3 border-t border-slate-300 pt-2 dark:border-slate-700;
}
.encounter input {
  @apply w-18 rounded-md border border-slate-400 px-2 py-1 tabular-nums;
}
.encounter .player-entry {
  @apply mb-4 flex flex-wrap items-end gap-3 border-b border-slate-300 pb-4 text-sm dark:border-slate-700;
}
.player-entry label { @apply grid gap-1; }
.player-entry label:first-child { flex-basis: 10rem; }
.encounter .player-entry input[type="text"] { width: 100%; min-width: 0; }
.encounter .start {
  @apply w-fit rounded-md bg-violet-700 px-4 py-2 text-sm font-semibold text-white hover:bg-violet-800 disabled:opacity-50;
}
.encounter button { cursor: pointer; }
.encounter th, .encounter td { padding: .5rem; }
.encounter button:focus-visible, .encounter input:focus-visible { outline: 2px solid #8b5cf6; }

.encounter-action {
  border: 1px solid #94a3b8;
  border-radius: .375rem;
  padding: .25rem .5rem;
}
.encounter-action:hover { background: #94a3b826; }
</style>
