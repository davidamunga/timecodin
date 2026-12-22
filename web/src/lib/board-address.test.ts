import assert from 'node:assert/strict'
import { test } from 'node:test'
import { boardPath, boardSlug, boardTitle, readBoardPath } from './board-address.ts'
import { englishNames } from './countries.ts'

test('names are written in an address as the server writes them', () => {
  // The same cases as TestBoardSlug in internal/api/social_test.go.
  const cases = {
    'C++': 'cpp',
    'C#': 'csharp',
    C: 'c',
    'Objective-C++': 'objective-cpp',
    'Emacs Lisp': 'emacs-lisp',
    '.NET': 'net',
    'Côte d’Ivoire': 'cote-divoire',
    Türkiye: 'turkiye',
    '???': '',
  }
  for (const [name, slug] of Object.entries(cases)) assert.equal(boardSlug(name), slug)
})

test('every country can be reached by its address', () => {
  for (const country of englishNames.keys())
    assert.deepEqual(readBoardPath(boardPath({ country, language: 'go' })), { country, language: 'go' })
})

test('addresses with one part, none, or too much', () => {
  assert.deepEqual(readBoardPath('go'), { country: undefined, language: 'go' })
  assert.deepEqual(readBoardPath(''), { country: undefined, language: undefined })
  assert.equal(readBoardPath('go/kenya'), undefined)
  assert.equal(boardTitle('US', 'Go'), 'Go coders in the United States')
})
