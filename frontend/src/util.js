import { locale } from './i18n'

const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB']
export function bytes(n) {
  if (!n) return '0 B'
  const i = Math.min(units.length - 1, Math.floor(Math.log(n) / Math.log(1024)))
  return `${(n / 1024 ** i).toLocaleString(locale(), { maximumFractionDigits: i ? 1 : 0 })} ${units[i]}`
}

// every field two digits wide: a column of instants in the mono face lines up, in either language
const stamp = { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit' }
export const when = (s) => (s ? new Date(s).toLocaleString(locale(), stamp) : '—')

// duration between two instants (the second defaults to now), as 1h 02m 03s
export function duration(a, b) {
  if (!a) return '—'
  const s = Math.max(0, Math.round((new Date(b || Date.now()) - new Date(a)) / 1000))
  const pad = (n) => String(n).padStart(2, '0')
  if (s < 60) return `${s}s`
  if (s < 3600) return `${Math.floor(s / 60)}m ${pad(s % 60)}s`
  return `${Math.floor(s / 3600)}h ${pad(Math.floor((s % 3600) / 60))}m ${pad(s % 60)}s`
}

// how far an instant is from now, in words: "in 18 hours", "5 minutes ago", "now"
export function relative(at, now = Date.now()) {
  const s = (new Date(at) - now) / 1000
  const [unit, size] = [
    ['day', 86400],
    ['hour', 3600],
    ['minute', 60],
  ].find(([, n]) => Math.abs(s) >= n) || ['second', 1]
  return new Intl.RelativeTimeFormat(locale(), { numeric: 'auto' }).format(Math.trunc(s / size), unit)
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

// The schedules the job form can draw. Any other cron expression is 'custom' and is edited as text.
export function scheduleOf(cron) {
  const s = { every: 'day', n: 1, minute: 0, time: '03:05', weekday: 0, day: 1, cron: cron || '' }
  if (!cron) return { ...s, every: 'manual' }
  const m = cron.match(/^([0-5]?\d) (\*|\*\/\d+|[01]?\d|2[0-3]) (\*|[1-9]|[12]\d) \* (\*|[0-6])$/)
  if (!m) return { ...s, every: 'custom' }
  const [, min, hour, day, weekday] = m
  if (/\D/.test(hour)) {
    const n = Number(hour.slice(2)) || 1
    return day + weekday === '**' && [1, 2, 3, 4, 6, 8, 12].includes(n)
      ? { ...s, every: 'hours', n, minute: Number(min) }
      : { ...s, every: 'custom' }
  }
  const time = `${hour.padStart(2, '0')}:${min.padStart(2, '0')}`
  if (day === '*' && weekday === '*') return { ...s, time }
  if (day === '*') return { ...s, every: 'week', time, weekday: Number(weekday) }
  return weekday === '*' && day <= 28 ? { ...s, every: 'month', time, day: Number(day) } : { ...s, every: 'custom' }
}
export function cronOf(s) {
  const [hour, min] = (s.time || '00:00').split(':').map(Number)
  return {
    manual: '',
    custom: s.cron,
    hours: `${Number(s.minute) || 0} ${s.n > 1 ? '*/' + s.n : '*'} * * *`,
    day: `${min} ${hour} * * *`,
    week: `${min} ${hour} * * ${s.weekday}`,
    month: `${min} ${hour} ${s.day} * *`,
  }[s.every]
}
