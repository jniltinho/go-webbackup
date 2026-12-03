// Interface language. Source strings are English; translations live in locales/<lang>/*.js as
// { 'English text': 'translated text' } and are merged here. t() is reactive: changing lang re-renders every view.
import { ref } from 'vue'

const dictionaries = { 'pt-BR': {} }
for (const mod of Object.values(import.meta.glob('./locales/pt-BR/*.js', { eager: true }))) {
  Object.assign(dictionaries['pt-BR'], mod.default)
}

export const languages = [
  ['en', 'English'],
  ['pt-BR', 'Português (Brasil)'],
]

const KEY = 'webbackup.lang'
function stored() {
  try {
    return localStorage.getItem(KEY)
  } catch {
    return null
  }
}

// lang is the user's choice in this browser, else the browser's language (Portuguese or English).
const browserLang = () => ((globalThis.navigator?.language || '').toLowerCase().startsWith('pt') ? 'pt-BR' : 'en')
export const lang = ref(stored() || browserLang())
if (globalThis.document) document.documentElement.lang = lang.value

export function setLang(l) {
  lang.value = l
  try {
    localStorage.setItem(KEY, l)
  } catch {
    // private window or blocked storage: the choice lasts until reload
  }
  document.documentElement.lang = l
}

// t translates an English source string and fills {name} placeholders.
export function t(text, vars) {
  const s = dictionaries[lang.value]?.[text] ?? text
  return vars ? s.replace(/\{(\w+)\}/g, (m, k) => (k in vars ? vars[k] : m)) : s
}

// serverText shows a message of the API (always English) in the interface language: the whole text, or each
// ": "-separated part. Unknown parts (a database's own error, a name) stay as they are.
export function serverText(s) {
  if (!s || lang.value === 'en') return s
  const d = dictionaries[lang.value]
  if (d[s]) return d[s]
  const i = s.indexOf(': ')
  return i < 0 ? s : `${serverText(s.slice(0, i))}: ${serverText(s.slice(i + 2))}`
}

// locale is the BCP 47 tag for dates and numbers.
export const locale = () => (lang.value === 'en' ? 'en-US' : 'pt-BR')
