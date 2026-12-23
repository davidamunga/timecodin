// Writes web/public/licenses.txt: the licenses of everything inside the
// timecodin program, which most of them ask to travel with it.
//
//   pnpm --dir web build && node scripts/notices.mjs
//
// Run it after adding or updating a library, and build the web app again. With
// -check it only says whether the file is up to date (CI does this).
import { execFileSync } from 'node:child_process'
import { existsSync, readdirSync, readFileSync, realpathSync, writeFileSync } from 'node:fs'
import { basename, join } from 'node:path'

const root = join(import.meta.dirname, '..')
const out = join(root, 'web/public/licenses.txt')
const targets = ['linux/amd64', 'linux/arm64', 'darwin/amd64', 'darwin/arm64', 'windows/amd64']

const MIT = `Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.`

/** License text -> the packages under it. */
const byText = new Map()
const add = (name, text) => {
  text = text.replace(/\r\n/g, '\n').trim()
  byText.set(text, [...(byText.get(text) ?? []), name])
}

function addFolder(name, dir) {
  const files = readdirSync(dir)
    .filter((f) => /^(licen[sc]e|notice|copying)/i.test(f))
    .sort()
  if (files.length === 0) throw new Error(`${name} has no license file in ${dir}`)
  add(name, files.map((f) => readFileSync(join(dir, f), 'utf8').trim()).join('\n\n'))
}

// The Go libraries, on every system we build for, and Go itself.
const go = (args, env = {}) =>
  execFileSync('go', args, { cwd: root, encoding: 'utf8', env: { ...process.env, CGO_ENABLED: '0', ...env } }).trim()
const modules = new Map()
for (const t of targets) {
  const [GOOS, GOARCH] = t.split('/')
  const list = go(
    [
      'list',
      '-deps',
      '-f',
      '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}\t{{.Dir}}{{end}}{{end}}',
      './cmd/timecodin',
    ],
    { GOOS, GOARCH },
  )
  for (const line of list.split('\n').filter(Boolean)) modules.set(...line.split('\t'))
}
for (const [name, dir] of [...modules].sort(([a], [b]) => (a < b ? -1 : 1))) addFolder(name, dir)
const goroot = go(['env', 'GOROOT'])
addFolder('Go standard library', existsSync(join(goroot, 'LICENSE')) ? goroot : join(goroot, '..'))

// The packages the web build put in the browser's files, and what its styles use.
const bundled = join(root, 'web/node_modules/.bundled-packages.json')
if (!existsSync(bundled)) throw new Error('build the web app first: pnpm --dir web build')
const web = new Set(JSON.parse(readFileSync(bundled, 'utf8')))
for (const p of ['tailwindcss', '@fontsource-variable/hanken-grotesk', '@fontsource-variable/martian-mono'])
  web.add(realpathSync(join(root, 'web/node_modules', p))) // where the build finds it too, so it is listed once
const named = [...web].map((dir) => {
  const p = JSON.parse(readFileSync(join(dir, 'package.json'), 'utf8'))
  return [`${p.name} ${p.version}`, dir]
})
for (const [name, dir] of named.sort(([a], [b]) => (a < b ? -1 : 1))) addFolder(name, dir)
// Copied into web/src/components/base and foundations. See boardui.com/license.
add('Devicon logos (https://devicon.dev)', readFileSync(join(root, 'web/src/logos/LICENSE'), 'utf8'))
add('BoardUI components (https://www.boardui.com)', `MIT License\n\nCopyright (c) BoardUI\n\n${MIT}`)

const rule = '='.repeat(78)
const text =
  `TimeCodin is Copyright (C) 2026 David Amunga, under the GNU Affero General\nPublic License, version 3. It contains the software below, each under its own\nlicense.\n\n` +
  [...byText].map(([license, names]) => `${rule}\n${names.join('\n')}\n${rule}\n\n${license}\n`).join('\n')

if (process.argv.includes('-check')) {
  if (!existsSync(out) || readFileSync(out, 'utf8') !== text) {
    console.error(`${basename(out)} is out of date. Run: node scripts/notices.mjs`)
    process.exit(1)
  }
  console.log('licenses.txt is up to date')
} else {
  writeFileSync(out, text)
  console.log(`wrote licenses.txt: ${modules.size + 1} Go and ${named.length + 1} web packages`)
}
