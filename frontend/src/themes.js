// The themes of the console. Each one is a file in themes/ that gives a value to every role of the contract
// (themes/contract.css); adding a theme is adding its file, its @import in style.css and its line here.
// surface is the style a theme starts in: flat (solid fills, one-pixel lines) or volume (bevels, gradients, shadows).
import { computed, ref } from 'vue'

export const themes = [
  { id: 'steel', name: 'Steel', scheme: 'light', surface: 'flat' },
  { id: 'graphite', name: 'Graphite', scheme: 'dark', surface: 'flat' },
  { id: 'tape', name: 'Tape', scheme: 'dark', surface: 'flat' },
  { id: 'high-contrast', name: 'High contrast', scheme: 'dark', surface: 'flat' },
  { id: 'windows-xp', name: 'Windows XP', scheme: 'light', surface: 'volume' },
  { id: 'windows-98', name: 'Windows 98', scheme: 'light', surface: 'volume' },
  { id: 'macos', name: 'Mac OS', scheme: 'light', surface: 'flat' },
  { id: 'macos-dark', name: 'Mac OS Dark', scheme: 'dark', surface: 'flat' },
  { id: 'matrix', name: 'Matrix', scheme: 'dark', surface: 'flat' },
]
export const surfaces = ['flat', 'volume']

const KEY = 'webbackup.theme'
const SURFACE = 'webbackup.surface'

// firstTheme: what the browser asks for, until the user picks one
export const firstTheme = (dark) => (dark ? 'graphite' : 'steel')

function stored(key) {
  try {
    return localStorage.getItem(key)
  } catch {
    return null
  }
}
function store(key, value) {
  try {
    localStorage.setItem(key, value)
  } catch {
    // private window: the choice lasts until reload
  }
}

const known = (id) => themes.some((t) => t.id === id)
const saved = stored(KEY)
export const theme = ref(known(saved) ? saved : firstTheme(globalThis.matchMedia?.('(prefers-color-scheme: dark)').matches))

// the surface the user picked holds across themes; until then each theme shows in its own
const picked = ref(surfaces.includes(stored(SURFACE)) ? stored(SURFACE) : '')
export const surface = computed(() => picked.value || themes.find((t) => t.id === theme.value).surface)

// runs when this module is imported (main.js, before the app mounts): the first paint is already in the theme
function apply() {
  const el = globalThis.document?.documentElement
  if (!el) return
  el.dataset.theme = theme.value
  el.dataset.surface = surface.value
  el.style.colorScheme = themes.find((t) => t.id === theme.value).scheme
}
apply()

export function setTheme(id) {
  if (!known(id)) return
  theme.value = id
  apply()
  store(KEY, id)
}

export function setSurface(s) {
  if (!surfaces.includes(s)) return
  picked.value = s
  apply()
  store(SURFACE, s)
}
