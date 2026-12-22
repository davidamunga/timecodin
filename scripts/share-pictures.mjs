// Makes the fixed pictures that chat apps show for links to TimeCodin, in
// web/public/share. Run it after changing one, on a computer with Chrome:
//
//   node scripts/share-pictures.mjs
//
// CHROME can name another Chromium browser. Only leaderboards have pictures
// drawn by the server, in internal/card.
import { execFileSync } from 'node:child_process'
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { patternUrl } from '../web/src/lib/pattern.ts'

const chrome = process.env.CHROME ?? '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'
const web = fileURLToPath(new URL('../web/', import.meta.url))
const font = (name) =>
  `url(data:font/woff2;base64,${readFileSync(`${web}node_modules/@fontsource-variable/${name}-latin-wght-normal.woff2`, 'base64')})`

const brace = 'M44 14C20 14 24 48 10 60C24 72 20 106 44 106'
const logo = `<svg viewBox="4 8 112 104"><g fill="none" stroke-linecap="round" stroke-linejoin="round" stroke-width="10"><path stroke="#f5f6f9" d="${brace}"/><path stroke="#f5f6f9" transform="matrix(-1 0 0 1 120 0)" d="${brace}"/><path stroke="#6f9cf2" stroke-width="9" d="M60 32V60L79 72"/></g></svg>`
const side = (cls) => `<svg class="brace ${cls}" viewBox="4 8 46 104"><path d="${brace}"/></svg>`

// A year of days, busier towards the end. The same every time.
function year() {
  let seed = 7
  const next = () => {
    seed = (seed * 16807) % 2147483647
    return seed / 2147483647
  }
  const cells = Array.from({ length: 36 * 7 }, (_, i) => {
    const week = Math.floor(i / 7)
    const busy = next() * (0.35 + week / 40) * (i % 7 > 4 ? 0.45 : 1)
    return `<i style="opacity:${[0.07, 0.25, 0.5, 0.75, 1][Math.min(4, Math.floor(busy * 5))]}"></i>`
  })
  return `<div class="year">${cells.join('')}</div>`
}

const faces = (names) =>
  `<div class="faces">${names.map((n) => `<img src="${patternUrl(n)}">`).join('')}<b>you</b></div>`

const pictures = {
  home: `<main class="center"><h1>${side('left')}Where did your<br>coding time go?${side('right')}</h1>
    <p>Automatic time tracking for the editor you already use</p></main>`,
  profile: `<main class="low"><h1>Every hour of code,<br>on the record.</h1><p>See what they build with, and how often</p></main>${year()}`,
  group: `<main class="center">${side('left')}${faces(['grace', 'linus', 'otto', 'ken'])}${side('right')}
    <h1>You’re invited.</h1><p>Join the group, connect your editor, see where you stand</p></main>`,
  // For a leaderboard without anyone on it.
  open: `<main class="low"><h1>First place<br>is still open.</h1><p>Connect your editor and it could be yours</p></main>
    <ol><li><b>you</b></li><li></li><li></li></ol>`,
  invite: `<main class="split"><div><h1>Your team<br>saved you<br>a seat.</h1><p>Accept, and see your time add up</p></div>
    <div class="seats">${['mira', 'grace', 'otto', 'linus', '', 'ada', 'june', 'ken', 'zola'].map((n) => (n ? `<img src="${patternUrl(n)}">` : '<b>you</b>')).join('')}</div></main>`,
}

const css = `
@font-face { font-family: Hanken; font-weight: 100 900; src: ${font('hanken-grotesk/files/hanken-grotesk')} }
@font-face { font-family: Mono; font-weight: 100 800; src: ${font('martian-mono/files/martian-mono')} }
* { box-sizing: border-box; margin: 0 }
body { width: 1200px; height: 630px; overflow: hidden; position: relative; background: #101218; color: #f5f6f9; font-family: Hanken }
header { position: absolute; left: 72px; top: 56px; display: flex; align-items: center; gap: 14px; font: 600 29px Mono; letter-spacing: -.04em; z-index: 1 }
header svg { width: 46px }
h1 { font-size: 112px; line-height: 1; letter-spacing: -.04em; font-weight: 700; position: relative }
p { font-size: 34px; color: #a3aab8; margin-top: 36px }
.brace { fill: none; stroke: #6f9cf2; stroke-width: 7; stroke-linecap: round }
.right { transform: scaleX(-1) }
.center { position: absolute; inset: 60px 0 0; display: grid; place-content: center; justify-items: center; text-align: center }
h1 .brace { position: absolute; top: -14px; height: 256px }
h1 .left { right: calc(100% + 16px) }
h1 .right { left: calc(100% + 16px) }
.low { position: absolute; left: 72px; bottom: 60px }
.low h1 { font-size: 100px }
.low p { margin-top: 26px }
.year { position: absolute; right: -14px; top: 56px; display: grid; grid: repeat(7, 24px) / auto-flow 24px; gap: 7px; mask: linear-gradient(90deg, transparent 22%, #000 75%) }
.year i { background: #6f9cf2; border-radius: 6px }
img, b { width: 132px; height: 132px; border-radius: 50%; display: grid; place-items: center }
b { border: 5px dashed #6f9cf2; color: #6f9cf2; font-size: 38px; letter-spacing: -.02em; background: #101218 }
.faces { display: flex; padding: 0 26px }
.faces > * + * { margin-left: -20px }
.faces img { box-shadow: 0 0 0 9px #101218 }
.faces b { margin-left: 16px }
.center:has(.faces) { grid-template-columns: auto auto auto; align-items: center }
.center > .brace { height: 180px }
.center:has(.faces) :is(h1, p) { grid-column: 1 / -1 }
.center:has(.faces) h1 { margin-top: 30px }
.center:has(.faces) p { margin-top: 22px }
.split { position: absolute; inset: 0 72px 60px; display: flex; justify-content: space-between; align-items: end }
.split p { font-size: 30px; margin-top: 28px }
.split h1 { font-size: 108px }
ol { position: absolute; right: 72px; top: 60px; width: 560px; padding: 0; list-style: none; display: grid; gap: 14px }
li { height: 72px; border-radius: 16px; background: #1b1f29 }
li:first-child { border: 5px dashed #6f9cf2; background: none; padding-left: 24px; display: flex; align-items: center }
li:nth-child(2) { width: 72% }
li:nth-child(3) { width: 46% }
li b { all: unset; color: #6f9cf2; font-weight: 700; font-size: 34px }
.seats { display: grid; grid-template-columns: repeat(3, 132px); gap: 22px }
`

const tmp = mkdtempSync(join(tmpdir(), 'share-'))
try {
  for (const [name, body] of Object.entries(pictures)) {
    const page = join(tmp, `${name}.html`)
    writeFileSync(
      page,
      `<!doctype html><meta charset="utf-8"><style>${css}</style><header>${logo}timecodin</header>${body}`,
    )
    execFileSync(
      chrome,
      [
        '--headless',
        '--hide-scrollbars',
        '--force-device-scale-factor=1',
        '--window-size=1200,630',
        `--user-data-dir=${join(tmp, 'profile')}`,
        `--screenshot=${web}public/share/${name}.png`,
        `file://${page}`,
      ],
      { stdio: 'ignore', timeout: 60_000 },
    )
    console.log(`wrote web/public/share/${name}.png`)
  }
} finally {
  rmSync(tmp, { recursive: true, force: true, maxRetries: 5, retryDelay: 200 })
}
