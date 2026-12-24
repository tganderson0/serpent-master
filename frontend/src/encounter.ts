export type EncounterMonster = { url: string; title: string; body: string }

export const encounterLimit = 100
export const recipeMaxLength = 256 * 1024

// Store only references and counts. A refreshed stat block supplies the next rolls.
export function encodeEncounter(counts: Record<string, number>) {
  const entries = Object.entries(counts).filter(([, count]) => count > 0)
  return entries.length ? JSON.stringify(entries) : ''
}

function nameKey(name: string) {
  return name.trim().replace(/\s+/g, ' ').toLowerCase()
}

function pluralName(name: string) {
  if (/(s|x|z|ch|sh)$/.test(name)) return name + 'es'
  if (/[^aeiou]y$/.test(name)) return name.slice(0, -1) + 'ies'
  return name + 's'
}

export function parseEncounter(recipe: string, monsters: Pick<EncounterMonster, 'url' | 'title'>[]) {
  const quantities: Record<string, number> = Object.create(null)
  const errors: string[] = []
  let total = 0
  if (recipe.startsWith('[')) {
    try {
      const entries = JSON.parse(recipe)
      if (!Array.isArray(entries)) throw new Error()
      for (const entry of entries) {
        if (!Array.isArray(entry) || entry.length !== 2) throw new Error()
        const [url, count] = entry
        if (typeof url !== 'string' || !url || !Number.isInteger(count) || count < 1 || count > encounterLimit) throw new Error()
        quantities[url] = (quantities[url] ?? 0) + count
        total += count
        if (!monsters.some(monster => monster.url === url)) errors.push('A selected monster card is missing. Restore it or remove it from the encounter.')
      }
    } catch {
      return { quantities: Object.create(null) as Record<string, number>, errors: ['Invalid encounter selection. Select the monsters again.'] }
    }
    if (total > encounterLimit) errors.push(`Use at most ${encounterLimit} creatures per encounter.`)
    return { quantities, errors }
  }

  // Older blocks used a comma-separated list of monster names.
  for (const item of recipe.split(/[,\n]/).map(item => item.trim()).filter(Boolean)) {
    const match = item.match(/^(\d+)\s+(.+)$/)
    const count = Number(match?.[1])
    if (!match || !Number.isInteger(count) || count < 1 || count > encounterLimit) {
      errors.push(`Enter a quantity from 1 to ${encounterLimit} and a monster name for “${item}”.`)
      continue
    }

    const name = nameKey(match[2])
    const exact = monsters.filter(monster => nameKey(monster.title) === name)
    const matches = exact.length ? exact : monsters.filter(monster => pluralName(nameKey(monster.title)) === name)
    if (matches.length !== 1) {
      errors.push(matches.length ? `More than one monster card matches “${match[2]}”.` : `No monster card matches “${match[2]}”.`)
      continue
    }

    const { url } = matches[0]
    quantities[url] = (quantities[url] ?? 0) + count
    total += count
  }
  if (total > encounterLimit) errors.push(`Use at most ${encounterLimit} creatures per encounter.`)
  return { quantities, errors }
}
