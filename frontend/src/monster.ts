// Safari's innerText separates table cells with tabs and rows with line breaks.
export function monsterLines(body: string) {
  const lines = body.split(/\r?\n/).map(line => line.trim()).filter(Boolean)
  const ability = /^(STR|DEX|CON|INT|WIS|CHA)\s+(\d+)\s+([+−-]?\d+)\s+([+−-]?\d+)$/i
  const scores = lines.map(line => line.match(ability)?.slice(1)).filter(row => !!row)
  const complete = scores.length === 6 && new Set(scores.map(row => row[0])).size === 6
  let inserted = false
  let prose = false
  const result = []
  let cursor = 0
  for (const line of lines) {
    const offset = body.indexOf(line, cursor)
    cursor = offset + line.length
    if (complete && /^(mod\s+save)$/i.test(line)) continue
    if (complete && ability.test(line)) {
      if (!inserted) result.push({ kind: 'scores' as const, groups: [scores.slice(0, 3), scores.slice(3)] })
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
