<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { Archive, ArrowRight, CalendarClock, HardDrive, Server, Weight } from 'lucide-vue-next'
import { api } from '../api'
import { locale, t } from '../i18n'
import { bytes, duration, relative, when } from '../util'
import StatusBadge from '../components/StatusBadge.vue'
import RunDetailDialog from '../components/dialogs/RunDetailDialog.vue'
import LoadingNote from '../components/LoadingNote.vue'

const d = ref(null)
const runs = ref([])
const error = ref('')
const updated = ref('')
const watching = ref(0)
async function load() {
  try {
    // the overview carries ten runs; a tall screen shows more of them, so the list comes from the runs themselves
    const [dash, list] = await Promise.all([api('GET', '/dashboard'), api('GET', '/runs?limit=30')])
    d.value = dash
    runs.value = list.items
    updated.value = new Date().toLocaleTimeString(locale())
    error.value = ''
  } catch (e) {
    error.value = e.message
  }
}

// One clock: each second the running durations and the countdowns move, each fifth the data is read again.
// A hidden tab does neither, and reads again when it shows.
const now = ref(Date.now())
let timer
let ticks = 0
function tick() {
  if (document.hidden) return
  now.value = Date.now()
  if (++ticks % 5 === 0) load()
}
const shown = () => document.hidden || load()
onMounted(() => {
  load()
  timer = setInterval(tick, 1000)
  document.addEventListener('visibilitychange', shown)
})
onUnmounted(() => {
  clearInterval(timer)
  document.removeEventListener('visibilitychange', shown)
})

const stats = computed(() => [
  ['/servers', t('Servers'), Server, d.value.servers],
  ['/jobs', t('Jobs'), CalendarClock, d.value.jobs],
  ['/storage', t('Destinations'), HardDrive, d.value.storages],
  ['/backups', t('Stored backups'), Archive, d.value.backups],
  ['/backups', t('Stored size'), Weight, bytes(d.value.bytes)],
])
const running = computed(() => runs.value.filter((r) => r.status === 'running').length)

const day = ['success', 'partial', 'failed', 'cancelled', 'running', 'queued']
const count = (s) => d.value.last_24h[s] || 0
const total = computed(() => day.reduce((n, s) => n + count(s), 0))
// of the runs that ended, the share that stored every database
const rate = computed(() => {
  const ended = total.value - count('running') - count('queued')
  return ended ? (count('success') / ended).toLocaleString(locale(), { style: 'percent' }) : '—'
})
</script>

<template>
  <div class="page-head">
    <h1 class="page-title">{{ t('Dashboard') }}</h1>
    <span v-if="d" class="flex items-center gap-2.5">
      <span class="mono mr-3 text-fg-muted">{{ t('Updated {time}', { time: updated }) }}</span>
      <span class="text-fg-muted">{{ t('Worker') }}</span>
      <span class="badge" :class="d.worker_up ? 'ok' : 'err'">{{ d.worker_up ? t('running') : t('stopped') }}</span>
    </span>
  </div>
  <p v-if="error" class="note err mb-4" role="alert">{{ error }}</p>
  <p v-if="d && !d.worker_up" class="note err mb-4">{{ t('No worker is running: runs stay queued and schedules do not fire.') }}</p>
  <LoadingNote v-if="!d && !error" class="py-16" />
  <div v-if="d" class="scroller cards dash">
    <div class="stats">
      <RouterLink v-for="([to, label, icon, value], i) in stats" :key="label" :to="to" class="stat card rise" :style="{ '--i': i }">
        <span class="stat-label">{{ label }}</span>
        <component :is="icon" size="1.29rem" aria-hidden="true" />
        <span class="stat-value">{{ value }}</span>
      </RouterLink>
    </div>
    <div class="board">
      <section class="card rise" style="--i: 5">
        <div class="card-head">
          <h2>{{ t('Latest runs') }}</h2>
          <span class="flex items-center gap-4">
            <span v-if="running" class="badge info live">{{ running }} {{ t('running') }}</span>
            <RouterLink to="/runs" class="inline-flex items-center gap-1.5">
              {{ t('All runs') }} <ArrowRight size="1rem" aria-hidden="true" />
            </RouterLink>
          </span>
        </div>
        <div class="scroller">
          <table class="tbl">
            <thead>
              <tr>
                <th>#</th>
                <th class="trunc w-[40%]">{{ t('Job') }}</th>
                <th>{{ t('Status') }}</th>
                <th class="num">{{ t('Stored') }}</th>
                <th class="num">{{ t('Failed') }}</th>
                <th class="num max-2xl:hidden">{{ t('Size') }}</th>
                <th class="num">{{ t('Started') }}</th>
                <th class="num">{{ t('Duration') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="r in runs"
                :key="r.id"
                tabindex="0"
                :aria-label="t('Open the run') + ' #' + r.id"
                @click="watching = r.id"
                @keydown.enter="watching = r.id"
              >
                <td class="mono">{{ r.id }}</td>
                <td class="trunc font-semibold" :title="r.job_name">{{ r.job_name }}</td>
                <td class="fit"><StatusBadge :status="r.status" /></td>
                <td class="mono num">{{ r.ok_count }}</td>
                <td class="mono num" :class="{ 'font-semibold text-err': r.fail_count }">{{ r.fail_count }}</td>
                <!-- the narrowest screens have no room for every column: the size is in the run and in Runs -->
                <td class="mono num max-2xl:hidden">{{ bytes(r.bytes) }}</td>
                <td class="num">
                  <time :datetime="r.started_at || r.created_at" :title="when(r.started_at || r.created_at)">
                    {{ relative(r.started_at || r.created_at, now) }}
                  </time>
                </td>
                <td class="mono num">{{ duration(r.started_at, r.finished_at || now) }}</td>
              </tr>
              <tr v-if="!runs.length">
                <td class="empty" colspan="8">{{ t('No run yet') }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
      <div class="side">
        <section class="card rise" style="--i: 6">
          <div class="card-head">
            <h2>{{ t('Last 24 hours') }}</h2>
          </div>
          <div class="card-body">
            <dl class="flex items-end justify-between gap-4">
              <div>
                <dt class="stat-label">{{ t('Success rate') }}</dt>
                <dd class="stat-value">{{ rate }}</dd>
              </div>
              <div class="text-right">
                <dt class="stat-label">{{ t('Runs') }}</dt>
                <dd class="stat-value">{{ total }}</dd>
              </div>
            </dl>
            <!-- the same six counts as below, as shares of one bar: said in words there, so hidden from a reader -->
            <div class="bar" aria-hidden="true">
              <i v-for="s in day" v-show="count(s)" :key="s" :class="s" :style="{ flexGrow: count(s) }" />
            </div>
          </div>
          <ul class="counts">
            <li v-for="s in day" :key="s">
              <StatusBadge :status="s" />
              <span class="mono" :class="count(s) ? 'font-semibold text-fg-strong' : 'text-fg-muted'">{{ count(s) }}</span>
            </li>
          </ul>
        </section>
        <section class="card rise" style="--i: 7">
          <div class="card-head">
            <h2>{{ t('Next scheduled runs') }}</h2>
          </div>
          <div class="scroller">
            <table class="tbl">
              <thead>
                <tr>
                  <th class="trunc w-full">{{ t('Job') }}</th>
                  <th class="num">{{ t('Next run') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="u in d.upcoming" :key="u.job_id">
                  <td class="trunc font-semibold" :title="u.job">{{ u.job }}</td>
                  <!-- how soon, then when: the instant is beside it where the card is wide enough for both and the
                       name, and in the cell's title everywhere -->
                  <td class="num" :title="when(u.at)">
                    {{ relative(u.at, now) }}
                    <time class="mono ml-3 text-fg-muted max-[110rem]:hidden" :datetime="u.at">{{ when(u.at) }}</time>
                  </td>
                </tr>
                <tr v-if="!d.upcoming?.length">
                  <td class="empty" colspan="2">{{ t('No job is scheduled') }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <div class="card-foot">{{ t('Server time zone') }}: {{ d.timezone }}</div>
        </section>
      </div>
    </div>
  </div>
  <RunDetailDialog v-if="watching" :id="watching" @close="((watching = 0), load())" />
</template>

<style scoped>
/* Only the layout is the dashboard's own (the cards and tables are the shared ones of style.css): the figures, then
   a board that takes the rest of the page — the runs beside a column whose last card takes what the first leaves. */
.dash {
  display: flex;
  flex-direction: column;
  flex-grow: 1;
  gap: 1.25rem;
}
.dash > * {
  flex: none;
}
.stats {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(11rem, 1fr));
  gap: 1rem;
}
.board,
.side {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 1.25rem;
}
@media (min-width: 80rem) {
  /* under this height the cards would be crushed: the page of cards scrolls instead */
  .board {
    flex: 1 0 29rem;
    min-height: 0;
    grid-template-columns: minmax(0, 2fr) minmax(0, 1fr);
    grid-template-rows: minmax(0, 1fr);
  }
  .side {
    grid-template-rows: auto minmax(0, 1fr);
    min-height: 0;
  }
  /* a card taller than its table: the last row keeps its line */
  .board .tbl tbody tr:last-child td:not(.empty) {
    border-bottom: 1px solid var(--color-line);
  }
}
.card-head a {
  color: inherit;
  text-decoration: none;
}
.card-head a:hover {
  color: var(--color-fg-strong);
  text-decoration: underline;
}

/* the last day as one bar: a share per status, in the order and the colours of the counts under it; the two that
   share a tone with another (cancelled, queued) are its lighter half */
.bar {
  display: flex;
  gap: 2px;
  height: 0.9rem;
  margin-top: 0.75rem;
  background: var(--color-surface-2);
  border: 1px solid var(--color-line);
}
.bar i {
  min-width: 0.4rem;
  transition: flex-grow 0.4s ease;
}
.bar .success {
  background: var(--color-ok);
}
.bar .partial {
  background: var(--color-warn);
}
.bar .failed {
  background: var(--color-err);
}
.bar .cancelled {
  background: color-mix(in srgb, var(--color-warn) 45%, var(--color-surface));
}
.bar .running {
  background: var(--color-info);
  animation: lamp 1.2s steps(2, jump-none) infinite;
}
.bar .queued {
  background: color-mix(in srgb, var(--color-info) 45%, var(--color-surface));
}
.counts {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 1px;
  overflow: hidden;
  background: var(--color-line);
  border-top: 1px solid var(--color-line);
}
.counts li {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  min-height: 2.75rem;
  padding: 0.3rem 0.8rem;
  background: var(--color-surface);
}

/* the cards come in one after the other, once */
.rise {
  animation: rise 0.3s ease-out backwards;
  animation-delay: calc(var(--i) * 35ms);
}
@keyframes rise {
  from {
    opacity: 0;
    transform: translateY(0.4rem);
  }
}
</style>
