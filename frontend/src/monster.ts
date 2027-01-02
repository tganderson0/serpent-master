const abilities = ['STR', 'DEX', 'CON', 'INT', 'WIS', 'CHA']
const modernAbility = /^(STR|DEX|CON|INT|WIS|CHA)\s+(\d+)\s+([+−-]?\d+)\s+([+−-]?\d+)$/i
const classicAbility = /^(STR|DEX|CON|INT|WIS|CHA)\s+(\d+)\s*\(([+−-]?\d+)\)$/i
const classicScore = /^(\d+)\s*\(([+−-]?\d+)\)$/

function classicScores(lines: string[]) {
  const start = lines.findIndex(line => /^STR(?:$|\s+\d+\s*\()/i.test(line))
  if (start < 0) return
  let end = start
  const rows: string[][] = []
  for (const ability of abilities) {
    const line = lines[end] ?? ''
    const joined = line.match(classicAbility)
    if (joined?.[1].toUpperCase() === ability) {
      rows.push([ability, joined[2], joined[3]])
      end++
    } else if (line.toUpperCase() === ability) {
      const next = lines[end + 1]?.match(classicScore)
      if (!next) return
      rows.push([ability, next[1], next[2]])
      end += 2
    } else return
  }
  return { start, end, rows }
}

// Safari's innerText can separate table cells with tabs or line breaks.
export function monsterLines(body: string) {
  const lines = body.split(/\r?\n/).map(line => line.trim()).filter(Boolean)
  const modern = lines.flatMap(line => {
    const row = line.match(modernAbility)
    return row ? [[row[1].toUpperCase(), ...row.slice(2)]] : []
  })
  const hasSaves = modern.length === 6 && new Set(modern.map(row => row[0])).size === 6
  const classic = hasSaves ? undefined : classicScores(lines)
  const scores = hasSaves ? modern : classic?.rows
  let inserted = false
  let prose = false
  const result = []
  let cursor = 0
  for (const [index, line] of lines.entries()) {
    const offset = body.indexOf(line, cursor)
    cursor = offset + line.length
    if (hasSaves && /^mod\s+save$/i.test(line)) continue
    const inClassicTable = classic && index >= classic.start && index < classic.end
    if (scores && ((hasSaves && modernAbility.test(line)) || inClassicTable)) {
      if (!inserted) result.push({ kind: 'scores' as const, groups: [scores.slice(0, 3), scores.slice(3)], hasSaves })
      inserted = true
      continue
    }
    if (/^(traits|actions|bonus actions|reactions|legendary actions|mythic actions|lair actions|regional effects|villain actions)$/i.test(line)) {
      result.push({ kind: 'heading' as const, line, offset })
      prose = true
      continue
    }
    const stat = line.match(/^(Armor Class|Hit Points|AC|HP|Speed|Initiative|Saving Throws|Skills|Gear|Damage Vulnerabilities|Damage Resistances|Damage Immunities|Condition Immunities|Immunities|Resistances|Vulnerabilities|Senses|Languages|Challenge|Proficiency Bonus|CR)\s+(.+)$/i)
    if (!prose && stat) {
      const [value, initiative] = stat[2].split(/\s+Initiative\s+/i)
      result.push({ kind: 'stat' as const, label: stat[1], value, initiative, offset: cursor - stat[2].length, initiativeOffset: cursor - (initiative?.length ?? 0) })
      continue
    }
    const name = line.match(/^(.{1,65}?\.)(?:\s|$)/)?.[1] || ''
    result.push({ kind: result.length ? 'text' as const : 'meta' as const, name, offset, value: line.slice(name.length) })
  }
  return result
}

export function monsterCombatStats(body: string) {
  const rows = monsterLines(body.replaceAll('−', '-'))
  const stats = rows.filter(row => row.kind === 'stat')
  const armor = stats.find(row => /^(AC|Armor Class)$/i.test(row.label))
  const health = stats.find(row => /^(HP|Hit Points)$/i.test(row.label))?.value
  const challenge = stats.find(row => /^(CR|Challenge)$/i.test(row.label))?.value
  const xp = challenge?.match(/\(\s*(?:XP\s+([\d,]+)|([\d,]+)\s+XP)\b/i)
  const experience = Number((xp?.[1] ?? xp?.[2])?.replaceAll(',', ''))
  const initiative = stats.find(row => /^Initiative$/i.test(row.label))?.value ?? armor?.initiative
  const dex = body.match(/^\s*DEX\s+(\d+)\s+\(?\s*([+−-]?\d+)\s*\)?(?:[ \t]+[+−-]?\d+)?[ \t]*$/im)
  const dexModifier = dex && Number(dex[2].replace('−', '-'))
  const initiativeModifier = initiative?.match(/^[+-]?\d+(?=\s|\(|$)/)?.[0]
  const hpDice = health?.match(/\(\s*(\d+)d(\d+)\s*(?:([+-])\s*(\d+))?\s*\)/i)
  const count = Number(hpDice?.[1])
  const sides = Number(hpDice?.[2])
  const modifier = Number(hpDice?.[4] ?? 0) * (hpDice?.[3] === '-' ? -1 : 1)
  const validDice = count >= 1 && count <= 1000 && sides >= 2 && sides <= 1000 && Number.isSafeInteger(modifier)

  return {
    ac: leadingNumber(armor?.value),
    averageHp: leadingNumber(health),
    xp: Number.isSafeInteger(experience) ? experience : null,
    initiativeModifier: initiativeModifier === undefined ? dexModifier : Number(initiativeModifier),
    hpDice: hpDice && validDice ? { count, sides, modifier, label: hpDice[0].slice(1, -1).trim() } : null,
  }
}

function leadingNumber(value: string | undefined) {
  const match = value?.match(/^\d+(?=\s|\(|$)/)
  return match ? Number(match[0]) : null
}

export function rollDice(count: number, sides: number, modifier: number, random = Math.random) {
  const dice = Array.from({ length: count }, () => 1 + Math.floor(random() * sides))
  return { dice, total: dice.reduce((total, die) => total + die, modifier) }
}
