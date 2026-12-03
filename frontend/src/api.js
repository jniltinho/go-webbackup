// The console's only door to the server: JSON over /api with the session cookie. Every call carries
// X-Requested-With, which the server demands on writes (a foreign page cannot add it).
import { reactive, ref } from 'vue'
import { serverText } from './i18n'

// session.user is the signed-in user (GET /api/auth/me), null when signed out; ready turns true after the first check.
export const session = reactive({ user: null, ready: false })
export const can = (perm) => !!session.user?.perms.includes(perm)

export class ApiError extends Error {
  constructor(message, status, fields) {
    super(message)
    this.status = status
    this.fields = fields // { field: message } of a refused form
  }
}

export async function api(method, path, body) {
  let r
  try {
    r = await fetch('/api' + path, {
      method,
      headers: { 'X-Requested-With': 'webbackup', ...(body === undefined ? {} : { 'Content-Type': 'application/json' }) },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch {
    throw new ApiError(serverText('the server did not answer'), 0, {})
  }
  if (r.status === 204) return null
  const data = (r.headers.get('Content-Type') || '').includes('json') ? await r.json() : null
  if (r.ok) return data
  if (r.status === 401 && !path.startsWith('/auth/login')) session.user = null // the session ended: back to sign-in
  const fields = Object.fromEntries((data?.errors || []).map((e) => [e.field, e.message]))
  throw new ApiError(serverText(data?.detail || data?.title || r.statusText), r.status, fields)
}

// brand is how the console presents itself — its name and the sign-in headline, set in Settings — with what the
// server says of its health; anyone may read it, the sign-in page first.
export const brand = reactive({ name: 'go-webbackup', title: '', version: '', status: '' })
export async function loadBrand() {
  try {
    Object.assign(brand, await (await fetch('/api/health')).json()) // 503 carries the same fields when unhealthy
  } catch {
    // no answer: the default name stays and the sign-in itself will tell
  }
}
loadBrand()

// loaded settles when the first session check answered: the router waits for it, so a page opened by its address
// is judged with the user's role and not as signed out.
export const loaded = api('GET', '/auth/me')
  .then((u) => (session.user = u))
  .catch(() => (session.user = null))
  .finally(() => (session.ready = true))

// useSave is what every form dialog does around its request: busy flag, field errors, the general error.
export function useSave() {
  const busy = ref(false)
  const errs = ref({})
  const error = ref('')
  async function save(fn) {
    busy.value = true
    errs.value = {}
    error.value = ''
    try {
      await fn()
      return true
    } catch (e) {
      errs.value = e.fields || {}
      error.value = Object.keys(errs.value).length ? '' : e.message
      return false
    } finally {
      busy.value = false
    }
  }
  return { busy, errs, error, save }
}

// query builds "?a=1&b=2" from the filled values of an object.
export function query(params) {
  const q = new URLSearchParams()
  for (const [k, v] of Object.entries(params)) if (v !== '' && v != null) q.set(k, v)
  const s = q.toString()
  return s ? '?' + s : ''
}
