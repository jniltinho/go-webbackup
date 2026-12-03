// Console toasts: top right, slide in, hide after 4 s (errors after 8 s), click to close.
import { reactive } from 'vue'
import { t } from './i18n'

export const toastState = reactive({ items: [] })

let seq = 0

function push(kind, head, msg, ms = 4000) {
  const id = ++seq
  toastState.items.push({ id, kind, head, msg, show: false })
  const set = (show) => {
    const it = toastState.items.find((x) => x.id === id)
    if (it) it.show = show
  }
  setTimeout(() => set(true), 30) // slide in on the next frame
  setTimeout(() => set(false), ms)
  setTimeout(() => closeToast(id), ms + 400)
}

export function closeToast(id) {
  const i = toastState.items.findIndex((x) => x.id === id)
  if (i >= 0) toastState.items.splice(i, 1)
}

export const toast = {
  success: (msg) => push('', t('Success'), msg),
  error: (msg) => push('err', t('Error'), msg, 8000),
  warn: (msg) => push('warn', t('Attention'), msg, 6000),
}
