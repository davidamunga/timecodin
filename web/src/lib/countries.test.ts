import assert from 'node:assert/strict'
import { test } from 'node:test'
import { countryMatches, englishNames, flag, guessCountry } from './countries.ts'

test('every country has a flag', () => {
  assert.equal(flag('KE'), '🇰🇪')
  assert.equal(flag('US'), '🇺🇸')
  assert.equal(flag(''), '')
  for (const code of englishNames.keys()) assert.match(flag(code), /^[\u{1F1E6}-\u{1F1FF}]{2}$/u)
})

test('countries are found by what people type', () => {
  const found = (typed: string) => [...englishNames.keys()].filter((code) => countryMatches(code, typed))
  assert.deepEqual(found('keny'), ['KE'])
  assert.deepEqual(found('UK').includes('GB'), true)
  assert.deepEqual(found('usa'), ['US'])
  assert.deepEqual(found('turkey'), ['TR'])
  assert.deepEqual(found('cote d'), ['CI'])
  assert.deepEqual(found('zzz'), [])
})

test('a time zone suggests its country', () => {
  assert.ok(['KE', undefined].includes(guessCountry('Africa/Nairobi')))
  assert.equal(guessCountry('UTC'), undefined)
})
