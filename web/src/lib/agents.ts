/** Dollars, as precise as they are worth being. */
export function money(n: number) {
  if (n <= 0) return '$0'
  if (n < 0.01) return '<$0.01'
  return n >= 100 ? `$${Math.round(n).toLocaleString()}` : `$${n.toFixed(2)}`
}

export function tokens(n: number) {
  if (n >= 1e9) return `${(n / 1e9).toFixed(1)}B`
  if (n >= 1e6) return `${(n / 1e6).toFixed(1)}M`
  if (n >= 1e3) return `${Math.round(n / 1e3)}k`
  return String(n)
}

/** What an AI spend figure means, and what it leaves out. */
export function spendNote(unpriced = 0) {
  const missing = unpriced > 0 ? ` ${tokens(unpriced)} tokens from models without a known price are left out.` : ''
  return `What your coding agents’ tokens would cost at list API prices. On a subscription you pay a flat fee instead.${missing}`
}
