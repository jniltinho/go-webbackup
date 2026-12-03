<script setup>
// Create or edit a job: what (server, scope), where (destination), when (cron), how long (retention), who is told.
import { computed, onMounted, reactive, ref } from 'vue'
import { ListChecks, X } from 'lucide-vue-next'
import { api, useSave } from '../../api'
import { serverText, t } from '../../i18n'
import { toast } from '../../toasts'
import Field from '../Field.vue'
import Modal from '../Modal.vue'
import DatabasePickerDialog from './DatabasePickerDialog.vue'

const props = defineProps({ job: Object })
const emit = defineEmits(['close', 'saved'])
const j = props.job
const f = reactive({
  name: j.name || '',
  server_id: j.server_id || 0,
  storage_id: j.storage_id || 0,
  scope: j.scope || 'all',
  databases: [...(j.databases || [])],
  exclude: [...(j.exclude || [])],
  critical: [...(j.critical || [])],
  cron: j.cron ?? '5 3 * * *',
  retention_days: j.retention_days ?? 7,
  retention_months: j.retention_months ?? 0,
  retention_years: j.retention_years ?? 0,
  enabled: j.id ? !!j.enabled : true,
  notify: j.notify || 'failure',
  recipients: j.recipients || '',
})
const { busy, errs, error, save } = useSave()
const servers = ref([])
const storages = ref([])
const picking = ref('') // which list the picker edits: databases | exclude | critical
onMounted(async () => {
  try {
    ;[servers.value, storages.value] = await Promise.all([api('GET', '/servers'), api('GET', '/storages')])
  } catch (e) {
    error.value = e.message
  }
})

const presets = computed(() => [
  ['', t('Manual only')],
  ['5 3 * * *', t('Every day at 03:05')],
  ['0 */6 * * *', t('Every 6 hours')],
  ['0 * * * *', t('Every hour')],
  ['30 2 * * 0', t('Sundays at 02:30')],
  ['0 4 1 * *', t('First day of the month at 04:00')],
])
const custom = computed(() => !presets.value.some(([v]) => v === f.cron))
const pickerTitle = computed(
  () => ({ databases: t('Databases to back up'), exclude: t('Databases to leave out'), critical: t('Critical databases') })[picking.value],
)
const drop = (list, name) => list.splice(list.indexOf(name), 1)

async function submit() {
  const body = {
    ...f,
    retention_days: Number(f.retention_days) || 0,
    retention_months: Number(f.retention_months) || 0,
    retention_years: Number(f.retention_years) || 0,
  }
  if (await save(() => api(j.id ? 'PUT' : 'POST', j.id ? `/jobs/${j.id}` : '/jobs', body))) {
    toast.success(t('Job saved'))
    emit('saved')
    emit('close')
  }
}
</script>

<template>
  <Modal :title="j.id ? t('Edit job') : t('New job')" size="lg" :busy="busy" @submit="submit" @close="emit('close')">
    <p v-if="error" class="note err mb-3" role="alert">{{ error }}</p>
    <div class="grid grid-cols-3 gap-x-4 gap-y-3">
      <Field :label="t('Name')" :error="errs.name"><input v-model.trim="f.name" class="inp" autofocus /></Field>
      <Field :label="t('Server')" :error="errs.server_id">
        <select v-model.number="f.server_id" class="inp">
          <option :value="0" disabled>{{ t('Pick a server') }}</option>
          <option v-for="s in servers" :key="s.id" :value="s.id">{{ s.name }}</option>
        </select>
      </Field>
      <Field :label="t('Destination')" :error="errs.storage_id">
        <select v-model.number="f.storage_id" class="inp">
          <option :value="0" disabled>{{ t('Pick a destination') }}</option>
          <option v-for="s in storages" :key="s.id" :value="s.id">{{ s.name }}</option>
        </select>
      </Field>
    </div>

    <div class="section">{{ t('Databases') }}</div>
    <div class="flex flex-wrap gap-x-8 gap-y-1" role="radiogroup" :aria-label="t('Databases')">
      <label class="check"
        ><input v-model="f.scope" type="radio" value="all" /> {{ t('All databases of the server, as they are at each run') }}</label
      >
      <label class="check"><input v-model="f.scope" type="radio" value="selected" /> {{ t('Only the selected databases') }}</label>
    </div>
    <span v-if="errs.scope" class="ferr" role="alert">{{ serverText(errs.scope) }}</span>
    <div
      v-for="[key, label, empty] in f.scope === 'all'
        ? [
            ['exclude', t('Left out'), t('none')],
            ['critical', t('Critical'), t('none')],
          ]
        : [
            ['databases', t('Selected'), t('none yet')],
            ['critical', t('Critical'), t('none')],
          ]"
      :key="key"
      class="mt-3 flex items-start gap-3"
    >
      <button
        type="button"
        class="btn-ghost"
        :disabled="!f.server_id"
        :title="f.server_id ? '' : t('Pick a server first')"
        @click="picking = key"
      >
        <ListChecks size="1.07rem" /> {{ label }}
      </button>
      <div class="flex min-h-[2.25rem] flex-1 flex-wrap items-center gap-1.5">
        <span v-if="!f[key].length" class="text-fg-muted">{{ empty }}</span>
        <span v-for="name in f[key]" :key="name" class="chip mono">
          {{ name }}
          <button
            type="button"
            :title="t('Remove {name}', { name })"
            :aria-label="t('Remove {name}', { name })"
            @click="drop(f[key], name)"
          >
            <X size="0.93rem" />
          </button>
        </span>
        <span v-if="errs[key]" class="ferr w-full" role="alert">{{ serverText(errs[key]) }}</span>
      </div>
    </div>
    <p class="hint mt-2">{{ t('When a critical database fails, the run deletes no old backup of any database.') }}</p>

    <div class="section">{{ t('Schedule') }}</div>
    <div class="grid grid-cols-[1fr_1fr_auto] items-start gap-x-4">
      <Field :label="t('When')">
        <select
          class="inp"
          :value="custom ? '*' : f.cron"
          @change="f.cron = $event.target.value === '*' ? '0 0 * * *' : $event.target.value"
        >
          <option v-for="[v, label] in presets" :key="v" :value="v">{{ label }}</option>
          <option value="*">{{ t('Custom cron expression') }}</option>
        </select>
      </Field>
      <Field :label="t('Cron (minute hour day month weekday)')" :error="errs.cron" :hint="t('In the server time zone')">
        <input v-model.trim="f.cron" class="inp mono" placeholder="5 3 * * *" />
      </Field>
      <label class="check mt-7"><input v-model="f.enabled" type="checkbox" /> {{ t('Schedule enabled') }}</label>
    </div>

    <div class="section">{{ t('Retention') }}</div>
    <div class="grid grid-cols-3 gap-x-4">
      <Field :label="t('Daily: keep (days)')" :error="errs.retention_days" :hint="t('0 keeps every backup forever')">
        <input v-model="f.retention_days" type="number" min="0" class="inp mono" />
      </Field>
      <Field :label="t('Monthly: keep (months)')" :error="errs.retention_months" :hint="t('The first backup of each month')">
        <input v-model="f.retention_months" type="number" min="0" class="inp mono" :disabled="!Number(f.retention_days)" />
      </Field>
      <Field :label="t('Yearly: keep (years)')" :error="errs.retention_years" :hint="t('The first backup of each year')">
        <input v-model="f.retention_years" type="number" min="0" class="inp mono" :disabled="!Number(f.retention_days)" />
      </Field>
    </div>
    <p class="hint mt-2">
      {{
        t(
          'Old backups of a database are deleted only after a new one of that database was stored, and never when the run was cancelled or stored nothing.',
        )
      }}
    </p>

    <div class="section">{{ t('Notification') }}</div>
    <div class="grid grid-cols-[1fr_2fr] gap-x-4">
      <Field :label="t('Send an e-mail')" :error="errs.notify">
        <select v-model="f.notify" class="inp">
          <option value="never">{{ t('Never') }}</option>
          <option value="failure">{{ t('When a run fails or is partial') }}</option>
          <option value="always">{{ t('After every run') }}</option>
        </select>
      </Field>
      <Field :label="t('Recipients')" :error="errs.recipients" :hint="t('Addresses separated by commas')">
        <input v-model.trim="f.recipients" class="inp" :disabled="f.notify === 'never'" placeholder="dba@example.com" />
      </Field>
    </div>
  </Modal>
  <DatabasePickerDialog v-if="picking" v-model="f[picking]" :server-id="f.server_id" :title="pickerTitle" @close="picking = ''" />
</template>
