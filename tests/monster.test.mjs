import test from 'node:test'
import assert from 'node:assert/strict'
import { monsterLines } from '../frontend/src/monster.ts'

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
