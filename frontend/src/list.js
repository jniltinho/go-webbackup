// What the list pages share: loading a list, running an action with its toast, confirming a delete.
import { onMounted, onUnmounted, ref } from 'vue'
import { api } from './api'
import { askConfirm } from './dialogs'
import { t } from './i18n'
import { toast } from './toasts'

// useList loads path() on mount and on load(); every > 0 reloads it at that interval (ms) while the page is open.
export function useList(path, every = 0) {
  const items = ref([])
  const total = ref(0)
  const loading = ref(true)
  const error = ref('')
  async function load() {
    try {
      const data = await api('GET', typeof path === 'function' ? path() : path)
      items.value = Array.isArray(data) ? data : data.items || []
      total.value = Array.isArray(data) ? data.length : data.total
      error.value = ''
    } catch (e) {
      error.value = e.message
    } finally {
      loading.value = false
    }
  }
  let timer
  onMounted(() => {
    load()
    // a hidden tab does not ask: it reads again at the first tick after it shows
    if (every) timer = setInterval(() => document.hidden || load(), every)
  })
  onUnmounted(() => clearInterval(timer))
  return { items, total, loading, error, load }
}

// act runs a request and tells its result in a toast; returns what the request returned, or false.
export async function act(fn, okMsg) {
  try {
    const out = await fn()
    if (okMsg) toast.success(okMsg)
    return out ?? true
  } catch (e) {
    toast.error(e.message)
    return false
  }
}

// remove asks first, deletes and reloads.
export async function remove(path, question, load) {
  if (!(await askConfirm(question, { ok: t('Delete'), danger: true }))) return
  if (await act(() => api('DELETE', path), t('Deleted'))) load()
}
