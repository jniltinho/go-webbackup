import { readFileSync } from 'node:fs'
import { expect, test } from 'vite-plus/test'
import { firstTheme, surfaces, themes } from './themes'

const read = (f) => readFileSync(new URL(`./themes/${f}`, import.meta.url), 'utf8')
// the roles of the contract: colours, the wallpaper, the typefaces and the corner radius
const roles = (css) => [...new Set([...css.matchAll(/^\s*(--(?:(?:color|paint|font)-[\w-]+|radius)):/gm)].map((m) => m[1]))].sort()

test('every theme sets every role of the contract and nothing else', () => {
  const contract = roles(read('contract.css'))
  expect(contract.length).toBeGreaterThan(30)
  const style = readFileSync(new URL('./style.css', import.meta.url), 'utf8')
  for (const { id } of themes) {
    const css = read(`${id}.css`)
    expect(css).toContain(`:root[data-theme='${id}']`)
    expect(roles(css), id).toEqual(contract)
    expect(css.replace(/\/\*[\s\S]*?\*\//g, '').match(/\{/g), `${id}: one rule only`).toHaveLength(1)
    expect(style).toContain(`./themes/${id}.css`)
  }
})

test('the first visit follows the browser', () => {
  expect(themes.find((t) => t.id === firstTheme(true)).scheme).toBe('dark')
  expect(themes.find((t) => t.id === firstTheme(false)).scheme).toBe('light')
})

// WCAG 2.2 relative luminance and contrast ratio of two #rrggbb colours
const luminance = (hex) => {
  const [r, g, b] = [1, 3, 5]
    .map((i) => parseInt(hex.slice(i, i + 2), 16) / 255)
    .map((c) => (c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4))
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}
const contrast = (a, b) => {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x)
  return (hi + 0.05) / (lo + 0.05)
}

// "text/background" pairs the console really draws. Text: AAA (7:1). Lines that tell a control apart and the
// focus ring: 3:1. A new way of putting one role on another goes here.
const text = `
  fg/page fg/surface fg/surface-2 fg/row-alt fg/row-hover fg/field fg/info-soft fg/err-soft fg/warn-soft
  fg-strong/page fg-strong/surface fg-strong/surface-2 fg-strong/row-hover
  fg-muted/page fg-muted/surface fg-muted/surface-2 fg-muted/row-alt fg-muted/row-hover fg-muted/field
  link/page link/surface link/info-soft
  on-action/action on-action/action-hover on-action-2/action-2 on-action-2/action-2-hover
  on-danger/danger on-danger/danger-hover
  on-header/header on-header-muted/header on-nav/nav on-header/nav on-nav-active/nav-active
  ok/ok-soft err/err-soft warn/warn-soft info/info-soft
  ok/surface err/surface warn/surface info/surface ok/row-alt err/row-alt warn/row-alt info/row-alt
  err/surface-2 err/row-hover err/field`
const lines = `
  field-line/field field-line/surface field-line/surface-2 field-line/page line-strong/surface line-strong/page
  focus/page focus/surface focus/surface-2 focus/field action/surface header-bar/header header-bar/nav`
const pairs = (s) => s.trim().split(/\s+/)

// the fills the volume style lays a gradient on: their text must still read where the shade is whole (the foot)
const shaded = `
  on-action/action on-action/action-hover on-action-2/action-2 on-action-2/action-2-hover
  on-danger/danger on-danger/danger-hover on-header/header on-header-muted/header on-nav/nav on-header/nav
  fg/surface-2 fg-muted/surface-2`
// "rgba(r, g, b, a)" laid over a #rrggbb colour
const over = (rgba, hex) => {
  const [r, g, b, a] = rgba.match(/[\d.]+/g).map(Number)
  const mix = (c, i) => Math.round(c * a + parseInt(hex.slice(i, i + 2), 16) * (1 - a))
  return '#' + [mix(r, 1), mix(g, 3), mix(b, 5)].map((c) => c.toString(16).padStart(2, '0')).join('')
}

test('every theme keeps AAA contrast for text and 3:1 for control lines and the focus ring', () => {
  for (const { id } of themes) {
    const css = read(`${id}.css`)
    const value = Object.fromEntries([...css.matchAll(/--color-([\w-]+):\s*(#[0-9a-f]{6})\s*;/gi)].map((m) => [m[1], m[2]]))
    const shade = css.match(/--color-shade:\s*(rgba\([^)]+\))/)?.[1]
    expect(shade, `${id}: shade is an rgba() colour`).toBeTruthy()
    for (const [list, min, under] of [
      [text, 7],
      [lines, 3],
      [shaded, 7, shade],
    ]) {
      for (const pair of pairs(list)) {
        const [fg, bg] = pair.split('/')
        expect(value[fg], `${id}: ${fg} is a #rrggbb colour`).toBeTruthy()
        expect(value[bg], `${id}: ${bg} is a #rrggbb colour`).toBeTruthy()
        const fill = under ? over(under, value[bg]) : value[bg]
        expect(contrast(value[fg], fill), `${id}: ${pair}${under ? ' under the shade' : ''}`).toBeGreaterThanOrEqual(min)
      }
    }
  }
})

test('a theme starts in a surface style the console has', () => {
  for (const t of themes) expect(surfaces, t.id).toContain(t.surface)
  expect(over('rgba(0, 0, 0, 0.5)', '#ffffff')).toBe('#808080')
})

test('the contrast ratio is the WCAG one', () => {
  expect(contrast('#000000', '#ffffff')).toBeCloseTo(21, 5)
  expect(contrast('#777777', '#ffffff')).toBeCloseTo(4.48, 2)
})
