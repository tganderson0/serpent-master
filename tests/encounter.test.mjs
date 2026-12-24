import test from 'node:test'
import assert from 'node:assert/strict'
import { encodeEncounter, parseEncounter } from '../frontend/src/encounter.ts'

const monsters = [
  { url: 'goblin', title: 'Goblin Boss' },
  { url: 'bugbear', title: 'Bugbear Warrior' },
]

test('rosters match singular and plural block titles case-insensitively and combine duplicates', () => {
  const result = parseEncounter('5 goblin bosses, 1 BUGBEAR WARRIOR, 2 Goblin Boss', monsters)
  assert.deepEqual({ ...result.quantities }, { goblin: 7, bugbear: 1 })
  assert.deepEqual(result.errors, [])
})

test('rosters report unknown titles, ambiguous cards, and invalid quantities', () => {
  const result = parseEncounter('5 goblins, 1 bugbear warrior, 0 goblin bosses', [
    ...monsters, { url: 'other-bugbear', title: 'Bugbear Warrior' },
  ])
  assert.deepEqual({ ...result.quantities }, {})
  assert.equal(result.errors.length, 3)
  assert.match(result.errors[0], /No monster card/)
  assert.match(result.errors[1], /More than one/)
  assert.match(result.errors[2], /quantity/)
  assert.match(parseEncounter('100 goblin bosses, 1 bugbear warrior', monsters).errors[0], /at most 100/)
})

test('selected counts follow the card URL even when titles are identical or change', () => {
  const cards = [...monsters, { url: 'other', title: 'Goblin Boss' }]
  const saved = encodeEncounter({ goblin: 3, other: 1, bugbear: 0 })
  cards[2].title = 'Renamed'
  const result = parseEncounter(saved, cards)
  assert.deepEqual(result.errors, [])
  assert.deepEqual({ ...result.quantities }, { goblin: 3, other: 1 })
  assert.match(parseEncounter(saved, monsters).errors[0], /missing/)
  assert.equal(encodeEncounter({ goblin: 0 }), '')
})

test('invalid or excessive saved counts cannot start an encounter', () => {
  for (const recipe of ['[', '[["goblin",-1]]', '[["bugbear",2.5]]', '[["goblin",100],["bugbear",1]]']) {
    assert.ok(parseEncounter(recipe, monsters).errors.length)
  }
})
