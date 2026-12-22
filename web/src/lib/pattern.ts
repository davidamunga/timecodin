// The picture of someone without one: four tiles drawn from their username,
// so it is always the same, needs no request and gives nothing away.

const PALETTES = [
  ['#dbe6ff', '#3563e9', '#93b1fb'],
  ['#d9f0ee', '#1f7f78', '#8accc5'],
  ['#fbe7d3', '#b4581a', '#eeb27d'],
  ['#ece4fb', '#6b4bc3', '#bba5ee'],
  ['#fbe0e6', '#b23a5c', '#eea0b4'],
  ['#e6ecd6', '#566f1f', '#b3c67f'],
]

/** Numbers that look random and are always the same for one text. */
function* numbers(text: string) {
  let h = 0x811c9dc5
  for (const c of text) h = Math.imul(h ^ (c.codePointAt(0) ?? 0), 0x01000193)
  for (;;) {
    h = Math.imul(h ^ (h >>> 15), 0x2c1b3c6d)
    h = Math.imul(h ^ (h >>> 12), 0x297a2d39)
    h ^= h >>> 15
    yield h >>> 0
  }
}

const SHAPES = [
  'M0 0H8A8 8 0 0 1 0 8Z', // quarter circle
  'M0 0H8A4 4 0 0 1 0 0Z', // half circle
  'M0 0H8V8Z', // triangle
  'M4 0A4 4 0 1 1 4 8A4 4 0 1 1 4 0Z', // circle
]

export function patternSvg(name: string) {
  const next = numbers(name)
  const pick = (n: number) => (next.next().value as number) % n
  const [ground, strong, soft] = PALETTES[pick(PALETTES.length)]
  const tiles = [0, 1, 2, 3].map((i) => {
    const shape = SHAPES[pick(SHAPES.length)]
    const fill = pick(3) === 0 ? soft : strong
    return `<path transform="translate(${(i % 2) * 8} ${i > 1 ? 8 : 0}) rotate(${pick(4) * 90} 4 4)" fill="${fill}" d="${shape}"/>`
  })
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16"><path fill="${ground}" d="M0 0h16v16H0z"/>${tiles.join('')}</svg>`
}

export const patternUrl = (name: string) => `data:image/svg+xml,${encodeURIComponent(patternSvg(name))}`
