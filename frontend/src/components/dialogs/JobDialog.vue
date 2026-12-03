<script setup>
// Create or edit a job: what (server, scope), where (destination), when (cron), how long (retention), who is told.
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { ListChecks, X } from 'lucide-vue-next'
import { api, useSave } from '../../api'
import { locale, serverText, t } from '../../i18n'
import { toast } from '../../toasts'
import { cronOf, scheduleOf } from '../../util'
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

// the schedule is drawn as a frequency and a time; only an expression the form cannot draw is edited as cron text
const sch = reactive(scheduleOf(j.id ? j.cron : '5 3 * * *'))
watch(
  () => sch.every,
  (now, was) => now === 'custom' && (sch.cron = cronOf({ ...sch, every: was }) || '0 0 * * *'),
)
const cron = computed(() => cronOf(sch))
const weekdays = computed(() =>
  [0, 1, 2, 3, 4, 5, 6].map((d) => new Date(2023, 0, 1 + d).toLocaleDateString(locale(), { weekday: 'long' })),
)
// 0 days is how a job says "delete nothing"
const forever = ref(j.id ? !j.retention_days : false)
watch(forever, (on) => !on && !Number(f.retention_days) && (f.retention_days = 7))
// the lists of databases the form shows for the chosen scope
const lists = computed(() => [
  f.scope === 'all'
    ? ['exclude', t('Left out of the backup'), t('This job never backs these up.')]
    : ['databases', t('Databases to back up'), t('A database created later is not included until it is added here.')],
  ['critical', t('Critical databases'), t('When a critical database fails, the run deletes no old backup of any database.')],
])
const pickerTitle = computed(
  () => ({ databases: t('Databases to back up'), exclude: t('Databases to leave out'), critical: t('Critical databases') })[picking.value],
)
const drop = (list, name) => list.splice(list.indexOf(name), 1)

async function submit() {
  const keep = (n) => (forever.value ? 0 : Number(n) || 0)
  const body = {
    ...f,
    cron: cron.value,
    retention_days: keep(f.retention_days),
    retention_months: keep(f.retention_months),
    retention_years: keep(f.retention_years),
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

    <div class="section first"><span class="step">1</span>{{ t('What to back up') }}</div>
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
    <div class="mt-3 grid grid-cols-2 gap-x-4" role="radiogroup" :aria-label="t('Databases')">
      <label class="choice">
        <input v-model="f.scope" type="radio" value="all" />
        <span>
          <b>{{ t('All databases') }}</b>
          <span class="hint">{{ t('Whatever the server has at each run: a database created later is included.') }}</span>
        </span>
      </label>
      <label class="choice">
        <input v-model="f.scope" type="radio" value="selected" />
        <span>
          <b>{{ t('Only the ones I pick') }}</b>
          <span class="hint">{{ t('A fixed list of databases, chosen below.') }}</span>
        </span>
      </label>
    </div>
    <span v-if="errs.scope" class="ferr" role="alert">{{ serverText(errs.scope) }}</span>
    <div class="mt-3 grid grid-cols-2 gap-x-4">
      <div v-for="[key, label, hint] in lists" :key="key" class="field" :class="{ bad: errs[key] }">
        <span class="lbl">{{ label }}</span>
        <div class="flex items-start gap-2">
          <div class="picked">
            <span v-if="!f[key].length" class="px-1 text-fg-muted">{{ t('none') }}</span>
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
          </div>
          <button
            type="button"
            class="btn-ghost shrink-0"
            :disabled="!f.server_id"
            :title="f.server_id ? '' : t('Pick a server first')"
            :aria-label="`${t('Choose…')} ${label}`"
            @click="picking = key"
          >
            <ListChecks size="1.07rem" aria-hidden="true" /> {{ t('Choose…') }}
          </button>
        </div>
        <span v-if="errs[key]" class="ferr" role="alert">{{ serverText(errs[key]) }}</span>
        <span v-else class="hint">{{ hint }}</span>
      </div>
    </div>

    <div class="section"><span class="step">2</span>{{ t('When it runs') }}</div>
    <div class="flex flex-wrap items-start gap-x-4 gap-y-3">
      <Field :label="t('Frequency')" class="w-[15rem]">
        <select v-model="sch.every" class="inp">
          <option value="manual">{{ t('Manual only') }}</option>
          <option value="hours">{{ t('Hourly') }}</option>
          <option value="day">{{ t('Daily') }}</option>
          <option value="week">{{ t('Weekly') }}</option>
          <option value="month">{{ t('Monthly') }}</option>
          <option value="custom">{{ t('Custom cron expression') }}</option>
        </select>
      </Field>
      <template v-if="sch.every === 'hours'">
        <Field :label="t('Interval')" class="w-[11rem]">
          <select v-model.number="sch.n" class="inp">
            <option v-for="n in [1, 2, 3, 4, 6, 8, 12]" :key="n" :value="n">
              {{ n === 1 ? t('Every hour') : t('Every {n} hours', { n }) }}
            </option>
          </select>
        </Field>
        <Field :label="t('At minute')" class="w-[7rem]">
          <input v-model.number="sch.minute" type="number" min="0" max="59" class="inp mono" />
        </Field>
      </template>
      <Field v-if="sch.every === 'week'" :label="t('Weekday')" class="w-[11rem]">
        <select v-model.number="sch.weekday" class="inp">
          <option v-for="(name, d) in weekdays" :key="d" :value="d">{{ name }}</option>
        </select>
      </Field>
      <Field v-if="sch.every === 'month'" :label="t('Day of the month')" class="w-[11rem]" :hint="t('Up to 28: every month has it')">
        <select v-model.number="sch.day" class="inp mono">
          <option v-for="d in 28" :key="d" :value="d">{{ d }}</option>
        </select>
      </Field>
      <Field v-if="['day', 'week', 'month'].includes(sch.every)" :label="t('Time')" class="w-[8rem]">
        <input v-model="sch.time" type="time" required class="inp mono" />
      </Field>
      <Field v-if="sch.every === 'custom'" :label="t('Cron (minute hour day month weekday)')" class="min-w-[16rem] flex-1">
        <input v-model.trim="sch.cron" class="inp mono" placeholder="5 3 * * *" />
      </Field>
      <label v-if="sch.every !== 'manual'" class="check mt-7"
        ><input v-model="f.enabled" type="checkbox" /> {{ t('Schedule enabled') }}</label
      >
    </div>
    <span v-if="errs.cron" class="ferr" role="alert">{{ serverText(errs.cron) }}</span>
    <p v-else-if="sch.every === 'manual'" class="hint">{{ t('This job runs only when someone starts it in the console.') }}</p>
    <p v-else class="hint">
      {{ t('In the server time zone') }} · <span class="mono">cron {{ cron }}</span>
      <template v-if="!f.enabled"> · {{ t('paused: it runs only when started by hand') }}</template>
    </p>

    <div class="section"><span class="step">3</span>{{ t('How long backups are kept') }}</div>
    <div class="grid grid-cols-2 gap-x-4" role="radiogroup" :aria-label="t('Retention')">
      <label class="choice">
        <input v-model="forever" type="radio" :value="false" />
        <span>
          <b>{{ t('Delete old backups') }}</b>
          <span class="hint">{{ t('Keeps the recent ones and, if wanted, one per month and one per year.') }}</span>
        </span>
      </label>
      <label class="choice">
        <input v-model="forever" type="radio" :value="true" />
        <span>
          <b>{{ t('Keep every backup') }}</b>
          <span class="hint">{{ t('This job never deletes anything: the destination keeps growing.') }}</span>
        </span>
      </label>
    </div>
    <template v-if="!forever">
      <div class="mt-3 grid grid-cols-3 gap-x-4">
        <Field :label="t('Every backup of the last (days)')" :error="errs.retention_days">
          <input v-model="f.retention_days" type="number" min="1" class="inp mono" />
        </Field>
        <Field :label="t('The first of each month, for (months)')" :error="errs.retention_months" :hint="t('0 keeps none')">
          <input v-model="f.retention_months" type="number" min="0" class="inp mono" />
        </Field>
        <Field :label="t('The first of each year, for (years)')" :error="errs.retention_years" :hint="t('0 keeps none')">
          <input v-model="f.retention_years" type="number" min="0" class="inp mono" />
        </Field>
      </div>
      <p class="hint mt-2">
        {{
          t(
            'Old backups of a database are deleted only after a new one of that database was stored, and never when the run was cancelled or stored nothing.',
          )
        }}
      </p>
    </template>

    <div class="section"><span class="step">4</span>{{ t('Who is told') }}</div>
    <div class="grid grid-cols-[1fr_2fr] gap-x-4">
      <Field :label="t('Send an e-mail')" :error="errs.notify">
        <select v-model="f.notify" class="inp">
          <option value="never">{{ t('Never') }}</option>
          <option value="failure">{{ t('When a run fails or is partial') }}</option>
          <option value="always">{{ t('After every run') }}</option>
        </select>
      </Field>
      <Field v-if="f.notify !== 'never'" :label="t('Recipients')" :error="errs.recipients" :hint="t('Addresses separated by commas')">
        <input v-model.trim="f.recipients" class="inp" placeholder="dba@example.com" />
      </Field>
    </div>
  </Modal>
  <DatabasePickerDialog v-if="picking" v-model="f[picking]" :server-id="f.server_id" :title="pickerTitle" @close="picking = ''" />
</template>
