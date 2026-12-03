<script setup>
// Create or edit a destination: S3 (the default: AWS, RustFS, MinIO…), a local directory, or a storage provider
// through rclone — picked from the catalog of the installed rclone, or written by hand as a custom configuration.
import { computed, reactive, ref, watch } from 'vue'
import { api, useSave } from '../../api'
import { serverText, t } from '../../i18n'
import { toast } from '../../toasts'
import Field from '../Field.vue'
import Modal from '../Modal.vue'

const props = defineProps({ storage: Object })
const emit = defineEmits(['close', 'saved'])
const s = props.storage
const f = reactive({
  name: s.name || '',
  kind: s.kind || 's3',
  endpoint: s.endpoint || '',
  region: s.region || '',
  bucket: s.bucket || '',
  prefix: s.prefix || '',
  access_key: s.access_key || '',
  secret_key: '',
  path_style: s.id ? !!s.path_style : true,
  path: s.path || '',
  rclone_config: '',
})

// rclone: the provider picked, the values of its fields, and its other options as "name = value" lines
const providers = ref(null)
const catalogError = ref('')
const provider = ref(s.kind === 'rclone' ? s.rclone_provider || 'custom' : '')
const opts = reactive({})
const extra = ref('')
const current = computed(() => providers.value?.find((p) => p.name === provider.value))
const stored = (o) => provider.value === s.rclone_provider && (s.rclone_secrets || []).includes(o.name)

watch(
  () => f.kind,
  async (kind) => {
    if (kind !== 'rclone' || providers.value) return
    try {
      providers.value = await api('GET', '/storages/providers')
    } catch (e) {
      providers.value = []
      catalogError.value = e.message
    }
    // SFTP is what a new destination most often is; without a catalog only the custom configuration is left
    if (!provider.value) provider.value = providers.value.some((p) => p.name === 'sftp') ? 'sftp' : 'custom'
  },
  { immediate: true },
)
watch(current, (p) => {
  for (const k of Object.keys(opts)) delete opts[k]
  extra.value = ''
  if (!p) return
  const had = p.name === s.rclone_provider ? s.rclone_options || {} : {}
  for (const o of p.options) opts[o.name] = o.bool ? (had[o.name] ?? o.default) === 'true' : had[o.name] || ''
  extra.value = Object.keys(had)
    .filter((k) => !(k in opts))
    .map((k) => `${k} = ${had[k]}`)
    .join('\n')
})

function hint(o) {
  if (stored(o)) return t('Leave empty to keep the stored one')
  if (o.name === 'token' && current.value.oauth) {
    return t('Run rclone authorize "{type}" on a computer with a browser and paste the JSON it prints.', { type: current.value.name })
  }
  const values = o.exclusive ? '' : (o.examples || []).map((e) => e.value).join(', ')
  return values ? `${o.help} (${values})` : o.help
}

function body() {
  if (f.kind !== 'rclone' || provider.value === 'custom') return { ...f, rclone_provider: '' }
  const options = {}
  for (const o of current.value.options) options[o.name] = o.bool ? String(opts[o.name]) : opts[o.name]
  for (const line of extra.value.split('\n').filter((l) => l.trim())) {
    const i = line.indexOf('=')
    // only the blank after "=" is dropped: a password may begin or end with one (the server trims the other values)
    options[(i < 0 ? line : line.slice(0, i)).trim()] = i < 0 ? '' : line.slice(i + 1).replace(/^ /, '')
  }
  return { ...f, rclone_config: '', rclone_provider: current.value.name, rclone_options: options }
}

const { busy, errs, error, save } = useSave()
const kept = (has) => (has ? t('Leave empty to keep the stored one') : '')
// refusals of options that are not fields of the form (the lines of "Other options")
const otherErrs = computed(() =>
  Object.entries(errs.value)
    .filter(([k]) => k.startsWith('rclone_options.') && !current.value?.options.some((o) => !o.bool && k === 'rclone_options.' + o.name))
    .map(([k, v]) => `${k.slice('rclone_options.'.length)}: ${serverText(v)}`)
    .join(' · '),
)

// a provider whose form did not load is not saved: neither blind, nor as a custom configuration
// nor is one that was listed while rclone could not describe its provider (the server says so): every option
// was then withheld as a secret, and the form would send them all back empty
const withheld = computed(() => !!s.rclone_withheld && provider.value === s.rclone_provider)
const unloaded = computed(() => f.kind === 'rclone' && provider.value !== 'custom' && (!current.value || withheld.value))

async function submit() {
  if (unloaded.value) return
  if (await save(() => api(s.id ? 'PUT' : 'POST', s.id ? `/storages/${s.id}` : '/storages', body()))) {
    toast.success(t('Destination saved'))
    emit('saved')
    emit('close')
  }
}
</script>

<template>
  <Modal :title="s.id ? t('Edit destination') : t('New destination')" size="lg" :busy="busy" @submit="submit" @close="emit('close')">
    <p v-if="error" class="note err mb-3" role="alert">{{ error }}</p>
    <p v-if="s.backups" class="note warn mb-3">
      {{ t('This destination holds backups: where it points to can no longer change, only its credentials.') }}
    </p>
    <div class="grid grid-cols-2 gap-x-4 gap-y-3">
      <Field :label="t('Name')" :error="errs.name"><input v-model.trim="f.name" class="inp" autofocus /></Field>
      <Field :label="t('Kind')" :error="errs.kind">
        <select v-model="f.kind" class="inp">
          <option value="s3">{{ t('S3 (AWS, RustFS, MinIO and compatible)') }}</option>
          <option value="local">{{ t('Local directory') }}</option>
          <option value="rclone">{{ t('rclone provider: SFTP, Google Drive, Azure, B2…') }}</option>
        </select>
      </Field>
    </div>

    <template v-if="f.kind === 's3'">
      <div class="section">S3</div>
      <div class="grid grid-cols-[2fr_1fr] gap-x-4 gap-y-3">
        <Field :label="t('Endpoint')" :error="errs.endpoint" :hint="t('Empty for AWS. RustFS or MinIO: http://host:9000')">
          <input v-model.trim="f.endpoint" class="inp mono" placeholder="https://s3.example.com" />
        </Field>
        <Field :label="t('Region')" :error="errs.region"><input v-model.trim="f.region" class="inp mono" placeholder="us-east-1" /></Field>
        <Field :label="t('Bucket')" :error="errs.bucket" :hint="t('It must already exist')"
          ><input v-model.trim="f.bucket" class="inp mono"
        /></Field>
        <Field :label="t('Prefix')" :error="errs.prefix" :hint="t('Optional folder inside the bucket')">
          <input v-model.trim="f.prefix" class="inp mono" />
        </Field>
        <Field :label="t('Access key')" :error="errs.access_key"
          ><input v-model.trim="f.access_key" class="inp mono" autocomplete="off"
        /></Field>
        <Field :label="t('Secret key')" :error="errs.secret_key" :hint="kept(s.has_secret_key)">
          <input v-model="f.secret_key" type="password" class="inp" autocomplete="new-password" />
        </Field>
      </div>
      <label class="check mt-3"
        ><input v-model="f.path_style" type="checkbox" />
        {{ t('Path-style addresses (RustFS, MinIO and most self-hosted servers)') }}</label
      >
    </template>

    <template v-else-if="f.kind === 'local'">
      <div class="section">{{ t('Local directory') }}</div>
      <Field
        :label="t('Directory')"
        :error="errs.path"
        :hint="t('Absolute path as the platform sees it; in the container, a mounted volume such as /data/backups')"
      >
        <input v-model.trim="f.path" class="inp mono" placeholder="/data/backups" />
      </Field>
    </template>

    <template v-else>
      <div class="section">rclone</div>
      <p v-if="withheld" class="note warn mb-3">
        {{
          t('This destination was read while rclone could not list its providers. Close this window and reload the page before editing it.')
        }}
      </p>
      <p v-if="catalogError" class="note warn mb-3">
        {{ t('The provider list could not be read ({error}). A custom configuration can still be used.', { error: catalogError }) }}
      </p>
      <Field :label="t('Provider')" :error="errs.rclone_provider">
        <select v-model="provider" class="inp">
          <option v-for="p in providers || []" :key="p.name" :value="p.name">{{ p.description }}</option>
          <option value="custom">{{ t('Custom configuration (rclone.conf)') }}</option>
        </select>
      </Field>

      <template v-if="current">
        <div class="mt-3 grid grid-cols-2 gap-x-4 gap-y-3">
          <template v-for="o in current.options" :key="o.name">
            <label v-if="o.bool" class="check col-span-2">
              <input v-model="opts[o.name]" type="checkbox" />
              <span><span class="mono">{{ o.name }}</span> <span class="hint">{{ o.help }}</span></span>
            </label>
            <Field
              v-else
              :label="o.required ? `${o.name} *` : o.name"
              :error="errs['rclone_options.' + o.name]"
              :hint="hint(o)"
              :class="{ 'col-span-2': o.name === 'token' }"
            >
              <select v-if="o.exclusive" v-model="opts[o.name]" class="inp">
                <option value="">{{ o.default || t('Default') }}</option>
                <option v-for="e in o.examples.filter((e) => e.value !== o.default)" :key="e.value" :value="e.value">
                  {{ e.help ? `${e.value} — ${e.help}` : e.value }}
                </option>
              </select>
              <textarea
                v-else-if="o.name === 'token'"
                v-model.trim="opts[o.name]"
                class="inp mono"
                rows="3"
                spellcheck="false"
                autocomplete="off"
                placeholder='{"access_token":"…","refresh_token":"…","expiry":"…"}'
              />
              <input
                v-else
                v-model="opts[o.name]"
                :type="o.secret ? 'password' : 'text'"
                class="inp mono"
                :placeholder="o.secret ? '' : o.default"
                :autocomplete="o.secret ? 'new-password' : 'off'"
              />
            </Field>
          </template>
        </div>
        <div class="mt-3">
          <Field
            :label="t('Other options')"
            :error="otherErrs"
            :hint="t('Advanced options of this provider, one per line as name = value, with the names rclone gives them.')"
          >
            <textarea v-model="extra" class="inp mono" rows="3" spellcheck="false" placeholder="known_hosts_file = /data/known_hosts" />
          </Field>
        </div>
      </template>

      <div v-else-if="provider === 'custom'" class="mt-3">
        <Field
          :label="t('rclone configuration')"
          :error="errs.rclone_config"
          :hint="kept(s.has_rclone_config) || t('The section of rclone.conf for one remote. The first section is the destination.')"
        >
          <textarea
            v-model="f.rclone_config"
            class="inp mono"
            rows="7"
            spellcheck="false"
            placeholder="[remote]&#10;type = sftp&#10;host = backup.example.com&#10;user = backup"
          />
        </Field>
      </div>

      <div class="mt-3">
        <Field
          :label="t('Path inside the remote')"
          :error="errs.path"
          :hint="t('A folder; for object storage, the bucket or container and a folder inside it.')"
          ><input v-model.trim="f.path" class="inp mono" placeholder="backups/db"
        /></Field>
      </div>
    </template>
  </Modal>
</template>
