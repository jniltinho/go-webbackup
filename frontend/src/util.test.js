import { expect, test } from 'vite-plus/test'
import { bytes, duration, tone, version } from './util'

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
