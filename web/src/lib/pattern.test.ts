import assert from 'node:assert/strict'
import { test } from 'node:test'
import { patternSvg } from './pattern.ts'

test('a drawn picture is always the same for one name, and differs between names', () => {
  assert.equal(patternSvg('amina'), patternSvg('amina'))
  const names = Array.from({ length: 200 }, (_, i) => `dev${i}`)
  assert.ok(new Set(names.map(patternSvg)).size > 190)
})

test('nothing of the name ends up in the drawing', () => {
  assert.ok(!patternSvg('"><script>').includes('script'))
})
