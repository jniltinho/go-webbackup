<script setup>
// One run: its databases and its log, refreshed every two seconds while it is queued or running.
import { nextTick, onMounted, onUnmounted, ref } from 'vue'
import { Ban } from 'lucide-vue-next'
import { api, can } from '../../api'
import { t } from '../../i18n'
import { act } from '../../list'
import { active, bytes, duration, when } from '../../util'
import Modal from '../Modal.vue'
import StatusBadge from '../StatusBadge.vue'
import LoadingNote from '../LoadingNote.vue'

const props = defineProps({ id: Number })
const emit = defineEmits(['close'])
const run = ref(null)
const error = ref('')
const log = ref(null)
let timer

async function load() {
  try {
    const pinned = !log.value || log.value.scrollTop + log.value.clientHeight >= log.value.scrollHeight - 8
    run.value = await api('GET', `/runs/${props.id}`)
    error.value = ''
    if (pinned) nextTick(() => log.value && (log.value.scrollTop = log.value.scrollHeight)) // follow the log unless the user scrolled up
    if (!active(run.value.status)) clearInterval(timer)
  } catch (e) {
    error.value = e.message
  }
}
onMounted(() => {
  load()
  timer = setInterval(load, 2000)
})
onUnmounted(() => clearInterval(timer))

const cancel = () => act(() => api('POST', `/runs/${props.id}/cancel`), t('Run #{id}: cancel requested', { id: props.id })).then(load)
</script>

<template>
  <Modal :title="t('Run #{id}', { id }) + (run ? ' · ' + run.job_name : '')" size="xl" :ok="null" @close="emit('close')">
    <p v-if="error" class="note err mb-3" role="alert">{{ error }}</p>
    <template v-if="run">
      <dl class="mb-4 grid grid-cols-3 gap-px border border-line bg-line lg:grid-cols-6">
        <div class="bg-surface px-3.5 py-2.5">
          <dt class="hint mt-0 mb-1">{{ t('Status') }}</dt>
          <dd><StatusBadge :status="run.status" /></dd>
        </div>
        <div class="bg-surface px-3.5 py-2.5">
          <dt class="hint mt-0 mb-1">{{ t('Server') }}</dt>
          <dd>{{ run.server_name }}</dd>
        </div>
        <div class="bg-surface px-3.5 py-2.5">
          <dt class="hint mt-0 mb-1">{{ t('Trigger') }}</dt>
          <dd>{{ run.trigger === 'schedule' ? t('schedule') : t('manual') }} {{ run.created_by }}</dd>
        </div>
        <div class="bg-surface px-3.5 py-2.5">
          <dt class="hint mt-0 mb-1">{{ t('Started') }}</dt>
          <dd>{{ when(run.started_at || run.created_at) }}</dd>
        </div>
        <div class="bg-surface px-3.5 py-2.5">
          <dt class="hint mt-0 mb-1">{{ t('Duration') }}</dt>
          <dd class="mono">{{ duration(run.started_at, run.finished_at) }}</dd>
        </div>
        <div class="bg-surface px-3.5 py-2.5">
          <dt class="hint mt-0 mb-1">{{ t('Size') }}</dt>
          <dd class="mono">{{ bytes(run.bytes) }}</dd>
        </div>
      </dl>
      <p v-if="run.error" class="note err mb-4">{{ run.error }}</p>
      <table class="tbl mb-4">
        <thead>
          <tr>
            <th>{{ t('Database') }}</th>
            <th>{{ t('Status') }}</th>
            <th class="num">{{ t('Size') }}</th>
            <th class="num">{{ t('Duration') }}</th>
            <th>{{ t('File or error') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="it in run.items" :key="it.id">
            <td class="mono font-semibold">{{ it.database }}</td>
            <td class="fit"><StatusBadge :status="it.status" /></td>
            <td class="mono num">{{ bytes(it.bytes) }}</td>
            <td class="mono num">{{ duration(it.started_at, it.finished_at || (it.status === 'running' ? null : it.started_at)) }}</td>
            <td class="wrap mono" :class="{ 'text-err': it.error }">{{ it.error || it.path }}</td>
          </tr>
          <tr v-if="!run.items.length">
            <td class="empty" colspan="5">{{ active(run.status) ? t('Waiting for a worker…') : t('No database was processed') }}</td>
          </tr>
        </tbody>
      </table>
      <div id="run-log" class="lbl">{{ t('Log') }}</div>
      <pre
        ref="log"
        class="mono max-h-[32vh] min-h-[6rem] overflow-auto border border-field-line bg-field px-3 py-2.5 leading-relaxed whitespace-pre-wrap"
        tabindex="0"
        role="log"
        aria-labelledby="run-log"
        >{{ run.log || '—' }}</pre>
    </template>
    <LoadingNote v-else-if="!error" class="px-6 py-10" />
    <template #foot>
      <button
        v-if="run && can('operate') && active(run.status)"
        type="button"
        class="btn-danger mr-auto"
        :disabled="run.cancel_requested"
        @click="cancel"
      >
        <Ban size="1.07rem" aria-hidden="true" /> {{ run.cancel_requested ? t('Cancelling…') : t('Cancel the run') }}
      </button>
    </template>
  </Modal>
</template>
