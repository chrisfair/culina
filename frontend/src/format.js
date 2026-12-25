const FRACTIONS = [
  [1 / 8, '1/8'],
  [1 / 6, '1/6'],
  [1 / 4, '1/4'],
  [1 / 3, '1/3'],
  [3 / 8, '3/8'],
  [1 / 2, '1/2'],
  [5 / 8, '5/8'],
  [2 / 3, '2/3'],
  [3 / 4, '3/4'],
  [5 / 6, '5/6'],
  [7 / 8, '7/8'],
]

export function formatQty(q) {
  if (q === null || q === undefined || !Number.isFinite(Number(q)) || Number(q) <= 0) return ''
  const num = Number(q)
  const whole = Math.floor(num + 1e-9)
  const rem = num - whole
  if (rem < 0.04) return String(whole)
  if (rem > 0.96) return String(whole + 1)
  let best = ''
  let bestDiff = 0.025
  for (const [val, label] of FRACTIONS) {
    const d = Math.abs(rem - val)
    if (d < bestDiff) {
      bestDiff = d
      best = label
    }
  }
  if (best) return whole > 0 ? `${whole} ${best}` : best
  return String(Number(num.toFixed(2)))
}

export function formatIngredient(ing, factor = 1) {
  if (ing.quantity && ing.quantity > 0) {
    const qStr = formatQty(ing.quantity * factor)
    const parts = [qStr]
    if (ing.unit) parts.push(ing.unit)
    parts.push(ing.item || ing.raw_text)
    let out = parts.join(' ')
    if (ing.note) out += `, ${ing.note}`
    return out
  }
  return ing.raw_text || ing.item || ''
}

export function formatTimer(sec) {
  const s = Math.max(0, Math.floor(sec))
  const m = Math.floor(s / 60)
  const r = s % 60
  return `${m}:${String(r).padStart(2, '0')}`
}

export function toISODate(d) {
  const y = d.getFullYear()
  const m = String(d.getMonth() + 1).padStart(2, '0')
  const day = String(d.getDate()).padStart(2, '0')
  return `${y}-${m}-${day}`
}

export function startOfWeekMonday(date) {
  const d = new Date(date.getFullYear(), date.getMonth(), date.getDate())
  const day = d.getDay()
  const diff = day === 0 ? -6 : 1 - day
  d.setDate(d.getDate() + diff)
  return d
}

export function addDays(date, n) {
  const d = new Date(date.getFullYear(), date.getMonth(), date.getDate())
  d.setDate(d.getDate() + n)
  return d
}
