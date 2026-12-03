import { readdirSync, readFileSync } from 'node:fs'
import { expect, test } from 'vite-plus/test'

const src = new URL('.', import.meta.url).pathname
const files = readdirSync(src, { recursive: true }).filter((f) => /\.(vue|js)$/.test(f) && !/\.test\.js$|^locales\//.test(f))

// every t('…') in the console (source strings are single-quoted literals without apostrophes)
export function sourceStrings() {
  const keys = new Set()
  for (const f of files) for (const m of readFileSync(src + f, 'utf8').matchAll(/\bt\(\s*'((?:[^'\\]|\\.)*)'/g)) keys.add(m[1])
  return [...keys].sort()
}

test('every interface string has its pt-BR translation', async () => {
  const dict = {}
  for (const f of readdirSync(src + 'locales/pt-BR')) Object.assign(dict, (await import(`./locales/pt-BR/${f.slice(0, -3)}.js`)).default)
  const keys = sourceStrings()
  expect(keys.length).toBeGreaterThan(200)
  expect(keys.filter((k) => !dict[k])).toEqual([])
  // a translation keeps the placeholders of its source
  for (const [en, pt] of Object.entries(dict)) expect((pt.match(/\{\w+\}/g) || []).sort(), en).toEqual((en.match(/\{\w+\}/g) || []).sort())
})
