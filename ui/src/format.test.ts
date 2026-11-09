import { test } from 'node:test'
import assert from 'node:assert/strict'
import { setLocale, t } from './i18n'
import { byDay, dayName, seconds, when } from './format'

test('sessions group under today / yesterday / earlier with a clock time for the recent ones', () => {
  setLocale('zh')
  const now = new Date(2026, 10, 8, 12, 0)
  const at = (d: Date) => d.toISOString()
  const items = [new Date(2026, 10, 8, 9, 5), new Date(2026, 10, 7, 16, 48), new Date(2026, 10, 7, 0, 10), new Date(2026, 9, 20, 10, 0)]
  const groups = byDay(items, at, now)
  assert.deepEqual(
    groups.map((g) => [dayName(g.day), g.items.map((i) => i.label)]),
    [
      ['今天', ['09:05']],
      ['昨天', ['16:48', '00:10']],
      ['更早', ['10月20日']],
    ],
  )
})

test('dates, durations and day names follow the chosen language', () => {
  const day = new Date(2026, 9, 20, 10, 0).toISOString()
  const now = new Date(2026, 10, 8, 12, 0)
  setLocale('en')
  assert.deepEqual([when(day, now), seconds(1400), seconds(23_400), dayName('yesterday')], ['20 Oct', '1.4 s', '23 s', 'Yesterday'])
  setLocale('sv')
  assert.deepEqual([when(day, now), seconds(1400), dayName('yesterday')], ['20 okt.', '1,4 s', 'Igår'])
  setLocale('zh')
  assert.deepEqual([when(day, now), seconds(1400)], ['10月20日', '1.4 秒'])
})

test('t fills placeholders', () => {
  setLocale('en')
  assert.equal(t('common.matchOther', { n: 8 }), 'Type 8')
  setLocale('zh')
})
