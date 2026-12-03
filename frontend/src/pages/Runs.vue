<script setup>
import { ref, watch } from 'vue'
import { Ban, Eye } from 'lucide-vue-next'
import { api, can, query } from '../api'
import { askConfirm } from '../dialogs'
import { t } from '../i18n'
import { act, useList } from '../list'
import { active, bytes, duration, when } from '../util'
import Pager from '../components/Pager.vue'
import StatusBadge from '../components/StatusBadge.vue'
import RunDetailDialog from '../components/dialogs/RunDetailDialog.vue'
import LoadingNote from '../components/LoadingNote.vue'

const limit = 50
const status = ref('')
const offset = ref(0)
const { items, total, loading, error, load } = useList(() => '/runs' + query({ status: status.value, limit, offset: offset.value }), 5000)
watch(status, () => ((offset.value = 0), load()))
watch(offset, load)
const watching = ref(0)

async function cancel(r) {
  if (
    !(await askConfirm(t('Cancel run #{id} of {job}? Databases already stored keep their files.', { id: r.id, job: r.job_name }), {
      ok: t('Cancel the run'),
      cancel: t('Keep running'),
      danger: true,
    }))
  )
    return
  if (await act(() => api('POST', `/runs/${r.id}/cancel`), t('Run #{id}: cancel requested', { id: r.id }))) load()
}
</script>

<template>
  <div class="page-head">
    <h1 class="page-title">{{ t('Runs') }}</h1>
    <label class="flex items-center gap-2.5">
      <span class="lbl mb-0">{{ t('Status') }}</span>
      <select v-model="status" class="inp w-auto">
        <option value="">{{ t('All') }}</option>
        <option value="queued">{{ t('queued') }}</option>
        <option value="running">{{ t('running') }}</option>
        <option value="success">{{ t('success') }}</option>
        <option value="partial">{{ t('partial') }}</option>
        <option value="failed">{{ t('failed') }}</option>
        <option value="cancelled">{{ t('cancelled') }}</option>
      </select>
    </label>
  </div>
  <div class="overflow-x-auto">
    <table class="tbl">
      <thead>
        <tr>
          <th>#</th>
          <th>{{ t('Job') }}</th>
          <th>{{ t('Server') }}</th>
          <th>{{ t('Trigger') }}</th>
          <th>{{ t('Status') }}</th>
          <th class="num">{{ t('Stored') }}</th>
          <th class="num">{{ t('Failed') }}</th>
          <th class="num">{{ t('Size') }}</th>
          <th>{{ t('Started') }}</th>
          <th class="num">{{ t('Duration') }}</th>
          <th><span class="sr-only">{{ t('Actions') }}</span></th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="r in items" :key="r.id">
          <td class="mono">{{ r.id }}</td>
          <td class="font-semibold">{{ r.job_name }}</td>
          <td>{{ r.server_name }}</td>
          <td>
            {{ r.trigger === 'schedule' ? t('schedule') : t('manual')
            }}<span v-if="r.created_by" class="text-fg-muted"> · {{ r.created_by }}</span>
          </td>
          <td><StatusBadge :status="r.status" /></td>
          <td class="mono num">{{ r.ok_count }}</td>
          <td class="mono num" :class="{ 'font-semibold text-err': r.fail_count }">{{ r.fail_count }}</td>
          <td class="mono num">{{ bytes(r.bytes) }}</td>
          <td>{{ when(r.started_at || r.created_at) }}</td>
          <td class="mono num">{{ duration(r.started_at, r.finished_at) }}</td>
          <td>
            <div class="acts">
              <button
                type="button"
                class="btn-icon"
                :title="t('Details and log')"
                :aria-label="t('Details and log')"
                @click="watching = r.id"
              >
                <Eye size="1.07rem" />
              </button>
              <button
                v-if="can('operate') && active(r.status)"
                type="button"
                class="btn-icon danger"
                :title="t('Cancel the run')"
                :aria-label="t('Cancel the run')"
                @click="cancel(r)"
              >
                <Ban size="1.07rem" />
              </button>
            </div>
          </td>
        </tr>
        <tr v-if="!items.length">
          <td class="empty" colspan="11"><LoadingNote v-if="loading" /><template v-else>{{ error || t('No run yet') }}</template></td>
        </tr>
      </tbody>
    </table>
  </div>
  <Pager v-model="offset" :total="total" :limit="limit" />
  <RunDetailDialog v-if="watching" :id="watching" @close="((watching = 0), load())" />
</template>
