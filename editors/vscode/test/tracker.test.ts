import assert from 'node:assert/strict'
import { test } from 'node:test'
import {
  candidates,
  editorSlug,
  privateError,
  RESEND_MS,
  signInLink,
  statusText,
  Tracker,
  trackable,
} from '../src/tracker.ts'

test('a save, a new file, or two minutes in one file send a heartbeat', () => {
  const t = new Tracker()
  const a = { file: '/a.go', write: false, now: 1000 }
  assert.equal(t.shouldSend(a), true)
  t.sent(a)
  assert.equal(t.shouldSend({ ...a, now: 1000 + 30_000 }), false, 'typing in the same file soon after')
  assert.equal(t.shouldSend({ ...a, now: 1000 + 30_000, write: true }), true, 'a save')
  assert.equal(t.shouldSend({ ...a, file: '/b.go', now: 1000 + 30_000 }), true, 'another file')
  assert.equal(t.shouldSend({ ...a, now: 1000 + RESEND_MS }), true, 'two minutes later')
})

test('editor names', () => {
  assert.equal(editorSlug('Visual Studio Code'), 'vscode')
  assert.equal(editorSlug('Visual Studio Code - Insiders'), 'vscode-insiders')
  assert.equal(editorSlug('Cursor'), 'cursor')
  assert.equal(editorSlug('Windsurf'), 'windsurf')
  assert.equal(editorSlug('VSCodium'), 'vscodium')
})

test('only files on disk are tracked', () => {
  assert.equal(trackable('file', '/src/main.go'), true)
  assert.equal(trackable('untitled', 'Untitled-1'), false)
  assert.equal(trackable('output', 'extension-output'), false)
  assert.equal(trackable('git', '/src/main.go'), false)
})

test('status bar text', () => {
  assert.equal(statusText({ text: '', total_seconds: 0 }), '0 mins')
  assert.equal(statusText({ text: '', total_seconds: 61 }), '1 min')
  assert.equal(statusText({ text: '', total_seconds: 3600 + 5 * 60 }), '1 hr 5 mins')
  assert.equal(statusText({ text: '', total_seconds: 2 * 3600 }), '2 hrs 0 mins')
})

test('the program is looked for on PATH, then in install folders', () => {
  const c = candidates('/Users/me', 'darwin', '/usr/bin:/custom/bin')
  assert.equal(c[0], '/usr/bin/timecodin')
  assert.ok(c.includes('/custom/bin/timecodin'))
  assert.ok(c.includes('/Users/me/go/bin/timecodin'))
  assert.ok(c.includes('/opt/homebrew/bin/timecodin'))
  assert.equal(c.filter((p) => p === '/usr/bin/timecodin').length, 1, 'no duplicates')
  assert.ok(candidates('C:\\Users\\me', 'win32', 'C:\\bin')[0].endsWith('timecodin.exe'))
})

test('the sign-in page is found in what timecodin login prints', () => {
  const out =
    'Open this page, check that it shows BCDF-GHJK, and allow this computer:\n\n  https://time.example.com/device?code=BCDF-GHJK\n\n'
  assert.deepEqual(signInLink(out), { url: 'https://time.example.com/device?code=BCDF-GHJK', code: 'BCDF-GHJK' })
  assert.equal(signInLink('Open this page, check that it shows BC'), undefined, 'not printed in full yet')
})

test('an old program says it needs an update', () => {
  assert.match(privateError('usage:\n  timecodin serve\n  timecodin today'), /too old/)
  assert.equal(privateError('the list can\u2019t be read'), 'the list can\u2019t be read')
})
