import test from 'node:test'
import assert from 'node:assert/strict'
import { monsterCombatStats, monsterLines, rollDice } from '../frontend/src/monster.ts'

test('Goblin Boss stats, tables and actions survive Safari text extraction', () => {
  const rows = monsterLines(`Small Fey (Goblinoid), Chaotic Neutral
AC 17\tInitiative +2 (12)
HP 21 (6d6)
Speed 30 ft.
MOD   SAVE
STR 10 +0 +0
DEX 15 +2 +2
CON 10 +0 +0
MOD\tSAVE
INT 10 +0 +0
WIS\t8\t−1\t−1
CHA 10 +0 +0
Skills Stealth +6
Actions

Multiattack. The goblin makes two attacks.
Bonus Actions
Nimble Escape. The goblin takes the Hide action.
Reactions
Redirect Attack. Trigger: An attack.`)
  assert.equal(rows[1].initiative, '+2 (12)')
  assert.deepEqual(rows[4].groups[1][1], ['WIS', '8', '−1', '−1'])
  assert.equal(rows[5].label, 'Skills')
  assert.deepEqual(rows.filter(row => row.kind === 'heading').map(row => row.line),
    ['Actions', 'Bonus Actions', 'Reactions'])
  assert.equal(rows.at(-1).name, 'Redirect Attack.')
})

test('unrecognized ability layouts preserve the original text', () => {
  const rows = monsterLines('Medium Beast\nSTR 10 +0 +0')
  assert.equal(rows[1].value, 'STR 10 +0 +0')
})

test('encounters use explicit initiative and roll HP from the captured 2024 stat block', () => {
  const stats = monsterCombatStats('AC 14   Initiative +2 (12)\nHP 33 (6d8 + 6)\nDEX\t16\t+3\t+3')
  assert.deepEqual(stats, {
    ac: 14, averageHp: 33, initiativeModifier: 2,
    hpDice: { count: 6, sides: 8, modifier: 6, label: '6d8 + 6' },
  })
  assert.equal(rollDice(1, 20, stats.initiativeModifier, () => 0).total, 3)
  assert.equal(rollDice(stats.hpDice.count, stats.hpDice.sides, stats.hpDice.modifier, () => 0.99).total, 54)
})

test('legacy creatures use Dexterity and keep listed HP when no dice are provided', () => {
  assert.deepEqual(monsterCombatStats('Armor Class 12 (natural armor)\nHit Points 9\nDEX 8 (−1)'), {
    ac: 12, averageHp: 9, initiativeModifier: -1, hpDice: null,
  })
  assert.deepEqual(monsterCombatStats('Medium Beast'), {
    ac: null, averageHp: null, initiativeModifier: null, hpDice: null,
  })
})

test('standalone initiative and negative HP modifiers are supported', () => {
  const stats = monsterCombatStats('Initiative −1 (9)\nHit Points 6 (2d8 − 3)')
  assert.equal(stats.initiativeModifier, -1)
  assert.equal(stats.hpDice.modifier, -3)
})
