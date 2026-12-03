import { expect, test } from 'vite-plus/test'
import { bytes, duration, relative, tone, version, cronOf, scheduleOf } from './util'

test('bytes', () => {
  expect(bytes(0)).toBe('0 B')
  expect(bytes(1023)).toMatch(/^1[.,]?023 B$/)
  expect(bytes(1536)).toMatch(/^1[.,]5 KiB$/)
  expect(bytes(5 * 1024 ** 3)).toBe('5 GiB')
})

test('duration', () => {
  expect(duration('2026-12-03T03:05:00Z', '2026-12-03T03:05:42Z')).toBe('42s')
  expect(duration('2026-12-03T03:05:00Z', '2026-12-03T03:07:05Z')).toBe('2m 05s')
  expect(duration('2026-12-03T03:05:00Z', '2026-12-03T05:06:07Z')).toBe('2h 01m 07s')
  expect(duration(null)).toBe('—')
})

test('relative', () => {
  const now = Date.parse('2026-12-03T09:05:00Z')
  expect(relative('2026-12-04T03:05:00Z', now)).toMatch(/18 (hours|horas)/)
  expect(relative('2026-12-06T09:05:00Z', now)).toMatch(/3 (days|dias)/)
  expect(relative('2026-12-03T09:35:00Z', now)).toMatch(/30 (minutes|minutos)/)
  expect(relative('2026-12-03T09:05:20Z', now)).toMatch(/20 (seconds|segundos)/)
  expect(relative('2026-12-03T08:05:00Z', now)).toMatch(/1 (hour ago|hora)/)
  expect(relative('2026-12-03T09:05:00.400Z', now)).toMatch(/^(now|agora)$/)
})

test('tone', () => {
  expect(tone('success')).toBe('ok')
  expect(tone('partial')).toBe('warn')
  expect(tone('failed')).toBe('err')
})

test('version', () => {
  expect(version('0.1.0')).toBe('v0.1.0')
  expect(version('v0.1.0')).toBe('v0.1.0')
  expect(version('dev')).toBe('dev')
  expect(version(undefined)).toBe('')
})

test('schedule', () => {
  // what the form can draw comes back as the same expression; anything else stays text
  for (const c of ['', '5 3 * * *', '0 * * * *', '15 */6 * * *', '30 2 * * 0', '0 4 1 * *', '0 23 28 * *'])
    expect(cronOf(scheduleOf(c)), c).toBe(c)
  expect(scheduleOf('').every).toBe('manual')
  expect(scheduleOf('5 3 * * *')).toMatchObject({ every: 'day', time: '03:05' })
  expect(scheduleOf('15 */6 * * *')).toMatchObject({ every: 'hours', n: 6, minute: 15 })
  expect(scheduleOf('30 2 * * 0')).toMatchObject({ every: 'week', weekday: 0, time: '02:30' })
  for (const c of ['*/5 * * * *', '0 4 31 * *', '0 4 1 1 *', '0 4 1 * 1', '0 */5 * * *', '0 9-17 * * 1-5', '@daily', '0 */6 * * 1'])
    expect(scheduleOf(c), c).toMatchObject({ every: 'custom', cron: c })
  expect(cronOf(scheduleOf('*/5 * * * *'))).toBe('*/5 * * * *')
})
