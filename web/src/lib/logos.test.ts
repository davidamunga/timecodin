import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { test } from 'node:test'
import { editorName, logoNames } from './logos.ts'

const root = new URL('../logos/', import.meta.url)
const files = new Set(['color', 'mono'].flatMap((d) => readdirSync(new URL(d, root)).map((f) => f.replace('.svg', ''))))

test('names find their logo', () => {
  for (const [kind, name, logo] of [
    ['language', 'C++', 'cplusplus'],
    ['language', 'Go', 'go'],
    ['language', 'Vue.js', 'vuejs'],
    ['editor', 'vscode-insiders', 'vscode'],
    ['editor', 'IntelliJ IDEA', 'intellij'],
    ['system', 'Mac', 'apple'],
    ['system', 'darwin', 'apple'],
    ['agent', 'claude-opus-5-5', 'claude'],
  ] as const) {
    const first = logoNames(kind, name).find((n) => files.has(n))
    assert.equal(first, logo, name)
  }
})

test('names without a logo get a plain one', () => {
  assert.equal(
    logoNames('language', 'constructor').find((n) => files.has(n)),
    'file',
  )
  assert.equal(
    logoNames('editor', 'toString').find((n) => files.has(n)),
    'window',
  )
  assert.equal(
    logoNames('system', '').find((n) => files.has(n)),
    'laptop',
  )
})

test('every logo the names point to exists', () => {
  const source = readFileSync(new URL('./logos.ts', import.meta.url), 'utf8')
  const named = [...source.matchAll(/^ {2}(?:'[^']+'|\w+): (?:\['([\w]+)'|'([\w]+)')/gm)].map((m) => m[1] ?? m[2])
  assert.ok(named.length > 60)
  for (const n of named) assert.ok(files.has(n), n)
})

test('editors get their real name', () => {
  assert.equal(editorName('vscode'), 'VS Code')
  assert.equal(editorName('my-editor'), 'my-editor')
})
