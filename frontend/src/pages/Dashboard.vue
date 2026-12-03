<script setup>
import { onMounted, onUnmounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { api } from '../api'
import { t } from '../i18n'
import { bytes, duration, when } from '../util'
import StatusBadge from '../components/StatusBadge.vue'
import RunDetailDialog from '../components/dialogs/RunDetailDialog.vue'
import LoadingNote from '../components/LoadingNote.vue'

const d = ref(null)
const error = ref('')
const watching = ref(0)
async function load() {
  try {
    d.value = await api('GET', '/dashboard')
    error.value = ''
  } catch (e) {
    error.value = e.message
  }
}
let timer
onMounted(() => {
  load()
  timer = setInterval(load, 10000)
})
onUnmounted(() => clearInterval(timer))

const day = ['success', 'partial', 'failed', 'cancelled', 'running', 'queued']
</script>

<template>
  <div class="page-head">
    <h1 class="page-title">{{ t('Dashboard') }}</h1>
    <span v-if="d" class="flex items-center gap-2.5">
      <span class="text-fg-muted">{{ t('Worker') }}</span>
      <span class="badge" :class="d.worker_up ? 'ok' : 'err'">{{ d.worker_up ? t('running') : t('stopped') }}</span>
    </span>
  </div>
  <p v-if="error" class="note err mb-4" role="alert">{{ error }}</p>
  <p v-if="d && !d.worker_up" class="note err mb-4">{{ t('No worker is running: runs stay queued and schedules do not fire.') }}</p>
  <LoadingNote v-if="!d && !error" class="py-16" />
  <template v-if="d">
    <div class="mb-5 grid grid-cols-2 gap-4 lg:grid-cols-5">
      <RouterLink
        v-for="[to, label, value] in [
          ['/servers', t('Servers'), d.servers],
          ['/jobs', t('Jobs'), d.jobs],
          ['/storage', t('Destinations'), d.storages],
          ['/backups', t('Stored backups'), d.backups],
          ['/backups', t('Stored size'), bytes(d.bytes)],
        ]"
        :key="label"
        :to="to"
        class="stat card"
      >
        <div class="text-fg-muted">{{ label }}</div>
        <div class="mt-1 font-mono text-[1.9rem] leading-tight font-medium text-fg-strong tabular-nums">{{ value }}</div>
      </RouterLink>
    </div>
    <div class="grid items-start gap-5 xl:grid-cols-[2fr_1fr]">
      <section>
        <div class="card-head border border-b-0 border-line">{{ t('Latest runs') }}</div>
        <table class="tbl">
          <thead>
            <tr>
              <th>#</th>
              <th>{{ t('Job') }}</th>
              <th>{{ t('Status') }}</th>
              <th class="num">{{ t('Stored') }}</th>
              <th class="num">{{ t('Failed') }}</th>
              <th class="num">{{ t('Size') }}</th>
              <th>{{ t('Started') }}</th>
              <th class="num">{{ t('Duration') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="r in d.latest"
              :key="r.id"
              tabindex="0"
              :aria-label="t('Open the run') + ' #' + r.id"
              @click="watching = r.id"
              @keydown.enter="watching = r.id"
            >
              <td class="mono">{{ r.id }}</td>
              <td class="font-semibold">{{ r.job_name }}</td>
              <td><StatusBadge :status="r.status" /></td>
              <td class="mono num">{{ r.ok_count }}</td>
              <td class="mono num" :class="{ 'font-semibold text-err': r.fail_count }">{{ r.fail_count }}</td>
              <td class="mono num">{{ bytes(r.bytes) }}</td>
              <td>{{ when(r.started_at || r.created_at) }}</td>
              <td class="mono num">{{ duration(r.started_at, r.finished_at) }}</td>
            </tr>
            <tr v-if="!d.latest?.length">
              <td class="empty" colspan="8">{{ t('No run yet') }}</td>
            </tr>
          </tbody>
        </table>
      </section>
      <div class="space-y-5">
        <section class="card">
          <div class="card-head">{{ t('Last 24 hours') }}</div>
          <div class="grid grid-cols-3 gap-px bg-line">
            <div v-for="s in day" :key="s" class="bg-surface px-4 py-3">
              <StatusBadge :status="s" />
              <div class="mt-1.5 font-mono text-[1.5rem] leading-tight font-medium text-fg-strong tabular-nums">
                {{ d.last_24h[s] || 0 }}
              </div>
            </div>
          </div>
        </section>
        <section class="card">
          <div class="card-head">{{ t('Next scheduled runs') }}</div>
          <ul>
            <li
              v-for="u in d.upcoming"
              :key="u.job_id"
              class="flex items-center justify-between gap-4 border-b border-line px-4 py-2.5 last:border-b-0"
            >
              <span class="font-semibold">{{ u.job }}</span>
              <span class="mono text-fg-muted">{{ when(u.at) }}</span>
            </li>
            <li v-if="!d.upcoming?.length" class="px-4 py-6 text-center text-fg-muted">{{ t('No job is scheduled') }}</li>
          </ul>
          <div class="hint mt-0 border-t border-line bg-surface-2 px-4 py-2">{{ t('Server time zone') }}: {{ d.timezone }}</div>
        </section>
      </div>
    </div>
  </template>
  <RunDetailDialog v-if="watching" :id="watching" @close="((watching = 0), load())" />
</template>

<style scoped>
/* a count that is also the way to its page */
.stat {
  display: block;
  padding: 0.9rem 1.1rem 1rem;
  border-left: 3px solid var(--color-header-bar);
  color: var(--color-fg);
  text-decoration: none;
  transition: background-color 0.12s ease;
}
.stat:hover {
  background: var(--color-row-hover);
  border-color: var(--color-line-strong);
  border-left-color: var(--color-header-bar);
}
</style>
