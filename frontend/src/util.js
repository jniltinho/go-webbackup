import { locale } from './i18n'

const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB']
export function bytes(n) {
  if (!n) return '0 B'
  const i = Math.min(units.length - 1, Math.floor(Math.log(n) / Math.log(1024)))
  return `${(n / 1024 ** i).toLocaleString(locale(), { maximumFractionDigits: i ? 1 : 0 })} ${units[i]}`
}

export const when = (s) => (s ? new Date(s).toLocaleString(locale(), { dateStyle: 'short', timeStyle: 'medium' }) : '—')

// duration between two instants (the second defaults to now), as 1h 02m 03s
export function duration(a, b) {
  if (!a) return '—'
  const s = Math.max(0, Math.round((new Date(b || Date.now()) - new Date(a)) / 1000))
  const pad = (n) => String(n).padStart(2, '0')
  if (s < 60) return `${s}s`
  if (s < 3600) return `${Math.floor(s / 60)}m ${pad(s % 60)}s`
  return `${Math.floor(s / 3600)}h ${pad(Math.floor((s % 3600) / 60))}m ${pad(s % 60)}s`
}

// the badge colour of a run, item or event status
export const tone = (status) =>
  ({
    success: 'ok',
    ok: 'ok',
    stored: 'ok',
    info: 'info',
    running: 'info',
    queued: 'info',
    partial: 'warn',
    warn: 'warn',
    cancelled: 'warn',
    denied: 'warn',
  })[status] || (['failed', 'error'].includes(status) ? 'err' : '')

export const active = (status) => status === 'queued' || status === 'running'

// the version as the screen shows it: v0.1.0
export const version = (v) => (v ? (/^\d/.test(v) ? 'v' + v : v) : '')
