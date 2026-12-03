<script setup>
import { ref } from 'vue'
import { Pencil, Play, Plus, Trash2 } from 'lucide-vue-next'
import { api, can } from '../api'
import { t } from '../i18n'
import { act, remove, useList } from '../list'
import { when } from '../util'
import StatusBadge from '../components/StatusBadge.vue'
import JobDialog from '../components/dialogs/JobDialog.vue'
import RunDetailDialog from '../components/dialogs/RunDetailDialog.vue'
import LoadingNote from '../components/LoadingNote.vue'

const { items, loading, error, load } = useList('/jobs', 10000)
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
  watching.value = r.id
}
</script>

<template>
  <div class="page-head">
    <h1 class="page-title">{{ t('Jobs') }}</h1>
    <button v-if="can('manage')" type="button" class="btn" @click="editing = {}"><Plus size="1.07rem" /> {{ t('New job') }}</button>
  </div>
  <div class="overflow-x-auto">
    <table class="tbl">
      <thead>
        <tr>
          <th>{{ t('Name') }}</th>
          <th>{{ t('Server') }}</th>
          <th>{{ t('Databases') }}</th>
          <th>{{ t('Destination') }}</th>
          <th>{{ t('Schedule') }}</th>
          <th>{{ t('Next run') }}</th>
          <th>{{ t('Retention') }}</th>
          <th>{{ t('Last run') }}</th>
          <th><span class="sr-only">{{ t('Actions') }}</span></th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="j in items" :key="j.id">
          <td class="font-semibold">{{ j.name }} <span v-if="!j.enabled" class="badge ml-1">{{ t('disabled') }}</span></td>
          <td>{{ j.server_name }}</td>
          <td>{{ scope(j) }}</td>
          <td>{{ j.storage_name }}</td>
          <td class="mono">{{ j.cron || '—' }}</td>
          <td>{{ j.enabled && j.next_run ? when(j.next_run) : '—' }}</td>
          <td>{{ retention(j) }}</td>
          <td>
            <button v-if="j.last_run" type="button" class="lastrun" :title="t('Open the run')" @click="watching = j.last_run.id">
              <StatusBadge :status="j.last_run.status" />
              <span class="text-fg-muted">{{ when(j.last_run.created_at) }}</span>
            </button>
            <span v-else class="text-fg-muted">{{ t('never') }}</span>
          </td>
          <td>
            <div class="acts">
              <button
                v-if="can('operate')"
                type="button"
                class="btn-icon"
                :disabled="j.active"
                :title="j.active ? t('Already running') : t('Run now')"
                :aria-label="t('Run now')"
                @click="run(j)"
              >
                <Play size="1.07rem" />
              </button>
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
  <RunDetailDialog v-if="watching" :id="watching" @close="((watching = 0), load())" />
</template>

<style scoped>
.lastrun {
  display: inline-flex;
  align-items: center;
  gap: 0.6rem;
  min-height: 1.75rem;
  cursor: pointer;
}
.lastrun:hover span:last-child {
  color: var(--color-fg-strong);
  text-decoration: underline;
}
</style>
