import type { CardFact, WeekCard } from './week-card'

export type CardLook = 'light' | 'dark'

/** The shape that posts show without cutting, drawn twice as large to stay sharp. */
export const CARD = { width: 1200, height: 675, scale: 2 }

// A canvas can't read the page's tokens for the theme that isn't showing, so
// these are the values of --paper, --ink, --ink-3, --rule and --accent.
const LOOKS = {
  light: { paper: '#ffffff', ink: '#0a0a0a', quiet: '#5c5c5c', rule: '#ebebeb', brace: '#d4d4d4', accent: '#155dfc' },
  dark: { paper: '#121212', ink: '#fafafa', quiet: '#ababab', rule: '#2e2e2e', brace: '#525252', accent: '#3392ff' },
}
type Colors = (typeof LOOKS)['light']

const TEXT = "'Hanken Grotesk Variable', ui-sans-serif, system-ui, sans-serif"
const MONO = "'Martian Mono Variable', ui-monospace, Menlo, monospace"
const EDGE = 64
const MIDDLE = 384

/** Draws the card once its typefaces are there. False when this browser can't. */
export async function drawWeekCard(canvas: HTMLCanvasElement, card: WeekCard, look: CardLook) {
  const wanted = [`300 100px ${TEXT}`, `400 24px ${TEXT}`, `500 34px ${TEXT}`, `500 28px ${MONO}`]
  // Without them the card is still right, only in the computer's own typeface.
  await Promise.all(wanted.map((f) => document.fonts.load(f).catch(() => [])))
  const ctx = canvas.getContext('2d')
  if (!ctx) return false
  canvas.width = CARD.width * CARD.scale
  canvas.height = CARD.height * CARD.scale
  ctx.scale(CARD.scale, CARD.scale)
  ctx.lineCap = 'round'
  const c = LOOKS[look]
  ctx.fillStyle = c.paper
  ctx.fillRect(0, 0, CARD.width, CARD.height)
  header(ctx, c, card.dates)
  total(ctx, c, card)
  bars(ctx, c, card.bars)
  facts(ctx, c, card.facts)
  return true
}

type Ctx = CanvasRenderingContext2D
type Words = { font: string; color: string; align?: CanvasTextAlign; spacing?: number }

/** Writes words on a baseline and says how wide they came out. */
function write(ctx: Ctx, text: string, x: number, y: number, w: Words) {
  ctx.font = w.font
  ctx.fillStyle = w.color
  ctx.textAlign = w.align ?? 'left'
  // Older Safari has no letter spacing in a canvas, and does without.
  ctx.letterSpacing = `${w.spacing ?? 0}px`
  ctx.fillText(text, x, y)
  return ctx.measureText(text).width
}

const LEFT_BRACE = 'M44,14 C20,14 24,48 10,60 C24,72 20,106 44,106'
const RIGHT_BRACE = 'M76,14 C100,14 96,48 110,60 C96,72 100,106 76,106'

/** Paths on the logo's own 120 by 120 grid. */
function strokes(ctx: Ctx, x: number, y: number, size: number, paths: [d: string, color: string, width: number][]) {
  ctx.save()
  ctx.translate(x, y)
  ctx.scale(size / 120, size / 120)
  for (const [d, color, width] of paths) {
    ctx.strokeStyle = color
    ctx.lineWidth = width
    ctx.stroke(new Path2D(d))
  }
  ctx.restore()
}

function header(ctx: Ctx, c: Colors, dates: string) {
  strokes(ctx, EDGE - 4, 50, 48, [
    [LEFT_BRACE, c.ink, 10],
    [RIGHT_BRACE, c.ink, 10],
    ['M60,60 L60,32 M60,60 L79,72', c.accent, 9],
  ])
  write(ctx, 'timecodin.com', EDGE + 56, 83, { font: `500 26px ${MONO}`, color: c.ink, spacing: -2 })
  write(ctx, dates, CARD.width - EDGE, 83, { font: `400 26px ${TEXT}`, color: c.quiet, align: 'right' })
}

/** The week's hours in the logo's braces, as on the overview. */
function total(ctx: Ctx, c: Colors, card: WeekCard) {
  // Three digits of hours are rare, and get smaller figures.
  const size = card.hours.length > 2 ? 104 : 128
  const figure: Words = { font: `300 ${size}px ${TEXT}`, color: c.ink, spacing: -size * 0.04 }
  const unit: Words = { font: `400 ${size * 0.32}px ${TEXT}`, color: c.quiet }
  const base = MIDDLE + size * 0.35
  write(ctx, 'My week in code', EDGE, 268, { font: `500 38px ${TEXT}`, color: c.ink, spacing: -0.4 })
  let x = EDGE + size * 0.52
  x += write(ctx, card.hours, x, base, figure) + size * 0.04
  x += write(ctx, 'h', x, base, unit) + size * 0.14
  x += write(ctx, card.minutes, x, base, figure) + size * 0.04
  x += write(ctx, 'm', x, base, unit)
  const tall = size * 1.18
  const top = MIDDLE - tall / 2
  // A brace takes up x 10 to 44 of its grid, and its twin 76 to 110.
  strokes(ctx, EDGE - (tall * 7) / 120, top, tall, [[LEFT_BRACE, c.brace, 6]])
  strokes(ctx, x + size * 0.2 - (tall * 76) / 120, top, tall, [[RIGHT_BRACE, c.brace, 6]])
}

function bars(ctx: Ctx, c: Colors, days: WeekCard['bars']) {
  const left = 700
  const step = (CARD.width - EDGE - left) / days.length
  const wide = 38
  const floor = 456
  const tallest = 220
  days.forEach((d, i) => {
    const middle = left + step * (i + 1) - wide / 2
    const high = d.share > 0 ? Math.max(4, d.share * tallest) : 3
    ctx.fillStyle = d.share > 0 ? c.accent : c.brace
    ctx.beginPath()
    ctx.roundRect(middle - wide / 2, floor - high, wide, high, Math.min(5, high / 2))
    ctx.fill()
    write(ctx, d.day, middle, floor + 36, { font: `400 21px ${TEXT}`, color: c.quiet, align: 'center' })
    if (d.value) {
      write(ctx, d.value, middle, floor - high - 14, { font: `500 21px ${TEXT}`, color: c.ink, align: 'center' })
    }
  })
}

function facts(ctx: Ctx, c: Colors, all: CardFact[]) {
  ctx.fillStyle = c.rule
  ctx.fillRect(EDGE, 532, CARD.width - 2 * EDGE, 1)
  const value: Words = { font: `500 32px ${TEXT}`, color: c.ink }
  const name: Words = { font: `400 21px ${TEXT}`, color: c.quiet }
  const gap = 56
  const widths = all.map((f) => Math.max(width(ctx, f.value, value), width(ctx, f.name, name)))
  // The first one, the languages, gives way when they don't all fit.
  const over = widths.reduce((n, w) => n + w, gap * (all.length - 1)) - (CARD.width - 2 * EDGE)
  let x = EDGE
  all.forEach((f, i) => {
    const room = i === 0 && over > 0 ? widths[0] - over : widths[i]
    write(ctx, f.name, x, 575, name)
    write(ctx, shorten(ctx, f.value, value, room), x, 616, value)
    x += room + gap
  })
}

function width(ctx: Ctx, text: string, w: Words) {
  ctx.font = w.font
  ctx.letterSpacing = '0px'
  return ctx.measureText(text).width
}

/** Drops whole names from the end of a list until it fits, then letters. */
function shorten(ctx: Ctx, text: string, w: Words, room: number) {
  let out = text
  while (width(ctx, out, w) > room + 0.5 && out.includes(', ')) out = out.slice(0, out.lastIndexOf(', '))
  if (width(ctx, out, w) <= room + 0.5) return out
  while (out.length > 1 && width(ctx, `${out}…`, w) > room) out = out.slice(0, -1)
  return `${out}…`
}

export const cardFile = (canvas: HTMLCanvasElement) =>
  new Promise<Blob>((resolve, reject) =>
    canvas.toBlob((blob) => (blob ? resolve(blob) : reject(new Error('no picture'))), 'image/png'),
  )
