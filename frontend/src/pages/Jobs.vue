<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { Ban, Pencil, Play, Plus, Trash2 } from 'lucide-vue-next'
import { api, can } from '../api'
import { askConfirm } from '../dialogs'
import { t } from '../i18n'
import { act, remove, useList } from '../list'
import { toast } from '../toasts'
import { bytes, duration, relative, when } from '../util'
import StatusBadge from '../components/StatusBadge.vue'
import JobDialog from '../components/dialogs/JobDialog.vue'
import RunDetailDialog from '../components/dialogs/RunDetailDialog.vue'
import LoadingNote from '../components/LoadingNote.vue'

const emit = defineEmits(['changed']) // a run started, was cancelled or ended: the list of runs reads again
const { items, loading, error, load } = useList('/jobs', 3000)
const running = computed(() => items.value.filter((j) => j.active).length)
// the clock of the runs in progress
const now = ref(Date.now())
let clock
onMounted(() => (clock = setInterval(() => (now.value = Date.now()), 1000)))
onUnmounted(() => clearInterval(clock))
// a run that ended while the page was open says how (one cancelled here was already said)
let was = new Map()
watch(items, (list) => {
  for (const j of list) {
    if (j.active || !was.has(j.id) || was.get(j.id) !== j.last_run?.id) continue
    emit('changed')
    const msg = t('{name}: the run ended as {status}', { name: j.name, status: t(j.last_run.status) })
    if (j.last_run.status === 'success') toast.success(msg)
    else if (j.last_run.status !== 'cancelled') toast.error(msg)
  }
  was = new Map(list.filter((j) => j.active).map((j) => [j.id, j.last_run.id]))
})
// the database in hand counts as half done: the bar moves while a single large one is written
const share = (j) => (j.progress?.total ? Math.round(((j.progress.done + (j.progress.current ? 0.5 : 0)) / j.progress.total) * 100) : 0)
const editing = ref(null)
const watching = ref(0) // the run shown in the detail dialog

const scope = (j) =>
  j.scope === 'all'
    ? t('All databases') + (j.exclude?.length ? ' ' + t('(except {n})', { n: j.exclude.length }) : '')
    : t('{n} selected', { n: j.databases?.length || 0 })
const retention = (j) =>
  !j.retention_days
    ? t('Keep everything')
    : [
        t('{n} d', { n: j.retention_days }),
        j.retention_months && t('{n} mo', { n: j.retention_months }),
        j.retention_years && t('{n} y', { n: j.retention_years }),
      ]
        .filter(Boolean)
        .join(' · ')

async function run(j) {
  const r = await act(() => api('POST', `/jobs/${j.id}/run`), t('{name}: run queued', { name: j.name }))
  if (!r) return
  load()
  emit('changed')
}
async function cancel(j) {
  const id = j.last_run.id
  if (
    !(await askConfirm(t('Cancel run #{id} of {job}? Databases already stored keep their files.', { id, job: j.name }), {
      ok: t('Cancel the run'),
      cancel: t('Keep running'),
      danger: true,
    }))
  )
    return
  if (await act(() => api('POST', `/runs/${id}/cancel`), t('Run #{id}: cancel requested', { id }))) load()
}
</script>

<template>
  <div class="page-head">
    <h1 class="page-title">
      {{ t('Jobs') }}
      <span v-if="running" class="badge status info live">{{ t('{n} running now', { n: running }) }}</span>
    </h1>
    <button v-if="can('manage')" type="button" class="btn" @click="editing = {}"><Plus size="1.07rem" /> {{ t('New job') }}</button>
  </div>
  <div class="card scroller jobs">
    <table class="tbl">
      <thead>
        <tr>
          <th class="trunc w-[50%]">{{ t('Name') }}</th>
          <th class="trunc">{{ t('Server') }}</th>
          <th>{{ t('Databases') }}</th>
          <th class="trunc">{{ t('Destination') }}</th>
          <th>{{ t('Schedule') }}</th>
          <th>{{ t('Next run') }}</th>
          <th>{{ t('Retention') }}</th>
          <th>{{ t('Last run') }}</th>
          <th><span class="sr-only">{{ t('Actions') }}</span></th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="j in items" :key="j.id" :class="{ live: j.active }">
          <td class="trunc font-semibold" :title="j.name">{{ j.name }}</td>
          <td class="trunc" :title="j.server_name">{{ j.server_name }}</td>
          <td>{{ scope(j) }}</td>
          <td class="trunc" :title="j.storage_name">{{ j.storage_name }}</td>
          <!-- "disabled" is the schedule's state (the job still runs by hand), so it is said beside the schedule -->
          <td>
            <span class="mono">{{ j.cron || '—' }}</span>
            <span v-if="j.cron && !j.enabled" class="badge ml-2">{{ t('disabled') }}</span>
          </td>
          <!-- how soon or how long ago, then when: the instant is beside it where the window is wide enough for
               every column, and in the cell's title everywhere (as in the dashboard) -->
          <td v-if="j.enabled && j.next_run" :title="when(j.next_run)">
            {{ relative(j.next_run) }}
            <time class="mono ml-2 text-fg-muted max-[110rem]:hidden" :datetime="j.next_run">{{ when(j.next_run) }}</time>
          </td>
          <td v-else>—</td>
          <td>{{ retention(j) }}</td>
          <td>
            <!-- a run in progress: how far, on what, how much and for how long, read again every few seconds -->
            <button v-if="j.active" type="button" class="lastrun" :title="t('Open the run')" @click="watching = j.last_run.id">
              <StatusBadge :status="j.last_run.status" />
              <span class="meter" aria-hidden="true"><i :style="{ width: share(j) + '%' }" /></span>
              <span class="mono">{{ j.progress?.done || 0 }}/{{ j.progress?.total || '…' }}</span>
              <span v-if="j.progress?.current" class="mono font-semibold">{{ j.progress.current }}</span>
              <span class="mono text-fg-muted"
                >{{ bytes(j.progress?.bytes) }} · {{ duration(j.last_run.started_at || j.last_run.created_at, now) }}</span
              >
            </button>
            <button v-else-if="j.last_run" type="button" class="lastrun" :title="t('Open the run')" @click="watching = j.last_run.id">
              <StatusBadge :status="j.last_run.status" />
              <span>{{ relative(j.last_run.created_at) }}</span>
              <time class="mono text-fg-muted max-[110rem]:hidden" :datetime="j.last_run.created_at">{{
                when(j.last_run.created_at)
              }}</time>
            </button>
            <span v-else class="text-fg-muted">{{ t('never') }}</span>
          </td>
          <td>
            <div class="acts">
              <template v-if="can('operate')">
                <button
                  v-if="j.active"
                  type="button"
                  class="btn-icon danger"
                  :title="t('Cancel the run')"
                  :aria-label="t('Cancel the run')"
                  @click="cancel(j)"
                >
                  <Ban size="1.07rem" />
                </button>
                <button v-else type="button" class="btn-icon" :title="t('Run now')" :aria-label="t('Run now')" @click="run(j)">
                  <Play size="1.07rem" />
                </button>
              </template>
              <template v-if="can('manage')">
                <button type="button" class="btn-icon" :title="t('Edit')" :aria-label="t('Edit')" @click="editing = j">
                  <Pencil size="1.07rem" />
                </button>
                <button
                  type="button"
                  class="btn-icon danger"
                  :title="t('Delete')"
                  :aria-label="t('Delete')"
                  @click="remove(`/jobs/${j.id}`, t('Delete the job {name}? Its backups and history stay.', { name: j.name }), load)"
                >
                  <Trash2 size="1.07rem" />
                </button>
              </template>
            </div>
          </td>
        </tr>
        <tr v-if="!items.length">
          <td class="empty" colspan="9">
            <LoadingNote v-if="loading" /><template v-else>{{
              error || t('No job yet. A job says which databases of a server go where, when, and for how long.')
            }}</template>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
  <JobDialog v-if="editing" :job="editing" @close="editing = null" @saved="load" />
  <RunDetailDialog v-if="watching" :id="watching" @close="((watching = 0), load(), emit('changed'))" />
</template>

<style scoped>
/* the jobs are the upper list of the screen: as tall as they are, up to less than half, the runs take the rest */
.jobs {
  flex: none;
  max-height: 45%;
}
tr.live td:first-child {
  box-shadow: inset 0.25rem 0 0 var(--color-info);
}
.meter {
  width: 5rem;
  height: 0.5rem;
  background: var(--color-surface-2);
  border: 1px solid var(--color-line-strong);
}
.meter i {
  display: block;
  min-width: 0.3rem;
  height: 100%;
  background: var(--color-info);
  transition: width 0.4s ease;
}
.lastrun {
  display: inline-flex;
  align-items: center;
  gap: 0.6rem;
  min-height: 1.75rem;
  cursor: pointer;
}
.lastrun:hover span:last-of-type {
  color: var(--color-fg-strong);
  text-decoration: underline;
}
</style>
