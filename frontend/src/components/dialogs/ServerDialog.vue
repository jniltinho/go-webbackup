<script setup>
// Create or edit a database server: engine, address, credentials, TLS, and how to reach it (direct or SSH).
import { computed, reactive } from 'vue'
import { api, useSave } from '../../api'
import { askConfirm } from '../../dialogs'
import { serverText, t } from '../../i18n'
import { act } from '../../list'
import { toast } from '../../toasts'
import Field from '../Field.vue'
import Modal from '../Modal.vue'

const props = defineProps({ server: Object })
const emit = defineEmits(['close', 'saved'])
const s = props.server
const f = reactive({
  name: s.name || '',
  engine: s.engine || 'mysql',
  host: s.host || '',
  port: s.port || '',
  db_user: s.db_user || '',
  db_password: '',
  tls: s.tls || 'default',
  mode: s.mode || 'direct',
  ssh_host: s.ssh_host || '',
  ssh_port: s.ssh_port || '',
  ssh_user: s.ssh_user || '',
  ssh_auth: s.ssh_auth || 'key',
  ssh_password: '',
  ssh_key: '',
  ssh_passphrase: '',
})
const { busy, errs, error, save } = useSave()
const kept = (has) => (has ? t('Leave empty to keep the stored one') : '')
const defaultPort = computed(() => (f.engine === 'postgres' ? 5432 : 3306))

async function submit() {
  const body = { ...f, port: Number(f.port) || 0, ssh_port: Number(f.ssh_port) || 0 }
  if (await save(() => api(s.id ? 'PUT' : 'POST', s.id ? `/servers/${s.id}` : '/servers', body))) {
    toast.success(t('Server saved'))
    emit('saved')
    emit('close')
  }
}
async function resetKey() {
  if (!(await askConfirm(t('Forget the recorded SSH host key? The server must be tested again before its next backup.')))) return
  if (await act(() => api('POST', `/servers/${s.id}/reset-hostkey`), t('Host key forgotten'))) {
    emit('saved')
    emit('close')
  }
}
</script>

<template>
  <Modal :title="s.id ? t('Edit server') : t('New server')" size="lg" :busy="busy" @submit="submit" @close="emit('close')">
    <p v-if="error" class="note err mb-3" role="alert">{{ error }}</p>
    <div class="grid grid-cols-2 gap-x-4 gap-y-3">
      <Field :label="t('Name')" :error="errs.name" :hint="t('Letters, digits, dot, dash and underscore. It names the backup folder.')">
        <input v-model.trim="f.name" class="inp" autofocus />
      </Field>
      <Field :label="t('Engine')" :error="errs.engine">
        <select v-model="f.engine" class="inp">
          <option value="mysql">MySQL / MariaDB</option>
          <option value="postgres">PostgreSQL</option>
        </select>
      </Field>
    </div>

    <div class="section">{{ t('Database') }}</div>
    <div class="grid grid-cols-[1fr_8rem] gap-x-4 gap-y-3">
      <Field :label="t('Host')" :error="errs.host" :hint="f.mode === 'ssh' ? t('As seen from the SSH host: often 127.0.0.1') : ''">
        <input v-model.trim="f.host" class="inp mono" />
      </Field>
      <Field :label="t('Port')" :error="errs.port">
        <input v-model="f.port" class="inp mono" inputmode="numeric" :placeholder="String(defaultPort)" />
      </Field>
    </div>
    <div class="mt-3 grid grid-cols-3 gap-x-4 gap-y-3">
      <Field :label="t('User')" :error="errs.db_user">
        <input v-model.trim="f.db_user" class="inp mono" autocomplete="off" />
      </Field>
      <Field :label="t('Password')" :error="errs.db_password" :hint="kept(s.has_db_password)">
        <input v-model="f.db_password" type="password" class="inp" autocomplete="new-password" />
      </Field>
      <Field :label="t('Encryption (TLS/SSL)')" :error="errs.tls">
        <select v-model="f.tls" class="inp">
          <option value="default">{{ t('Client default') }}</option>
          <option value="disable">{{ t('Disabled') }}</option>
          <option value="require">{{ t('Required') }}</option>
          <option value="verify">{{ t('Required, certificate verified') }}</option>
        </select>
      </Field>
    </div>

    <div class="section">{{ t('Access') }}</div>
    <div class="flex flex-wrap gap-x-8 gap-y-1" role="radiogroup" :aria-label="t('Access')">
      <label class="check"
        ><input v-model="f.mode" type="radio" value="direct" /> {{ t('Direct: this platform connects to the database port') }}</label
      >
      <label class="check"
        ><input v-model="f.mode" type="radio" value="ssh" /> {{ t('SSH: the dump runs on the server and comes back through SSH') }}</label
      >
    </div>
    <span v-if="errs.mode" class="ferr" role="alert">{{ serverText(errs.mode) }}</span>

    <template v-if="f.mode === 'ssh'">
      <p class="hint mb-3">{{ t('The server needs its own mysqldump or pg_dump. Nothing is installed or written there.') }}</p>
      <div class="grid grid-cols-[1fr_8rem_1fr] gap-x-4 gap-y-3">
        <Field :label="t('SSH host')" :error="errs.ssh_host"><input v-model.trim="f.ssh_host" class="inp mono" /></Field>
        <Field :label="t('SSH port')" :error="errs.ssh_port"
          ><input v-model="f.ssh_port" class="inp mono" inputmode="numeric" placeholder="22"
        /></Field>
        <Field :label="t('SSH user')" :error="errs.ssh_user"><input v-model.trim="f.ssh_user" class="inp mono" autocomplete="off" /></Field>
      </div>
      <div class="mt-3 flex flex-wrap gap-x-8 gap-y-1" role="radiogroup" :aria-label="t('SSH authentication')">
        <label class="check"><input v-model="f.ssh_auth" type="radio" value="key" /> {{ t('Private key') }}</label>
        <label class="check"><input v-model="f.ssh_auth" type="radio" value="password" /> {{ t('Login and password') }}</label>
      </div>
      <span v-if="errs.ssh_auth" class="ferr" role="alert">{{ serverText(errs.ssh_auth) }}</span>
      <div v-if="f.ssh_auth === 'key'" class="mt-3 grid grid-cols-[2fr_1fr] gap-x-4">
        <Field :label="t('Private key (OpenSSH or PEM)')" :error="errs.ssh_key" :hint="kept(s.has_ssh_key)">
          <textarea v-model="f.ssh_key" class="inp" rows="5" spellcheck="false" placeholder="-----BEGIN OPENSSH PRIVATE KEY-----" />
        </Field>
        <Field
          :label="t('Key passphrase')"
          :error="errs.ssh_passphrase"
          :hint="kept(s.has_ssh_passphrase) || t('Only for a protected key')"
        >
          <input v-model="f.ssh_passphrase" type="password" class="inp" autocomplete="new-password" />
        </Field>
      </div>
      <div v-else class="mt-3 w-1/2">
        <Field :label="t('SSH password')" :error="errs.ssh_password" :hint="kept(s.has_ssh_password)">
          <input v-model="f.ssh_password" type="password" class="inp" autocomplete="new-password" />
        </Field>
      </div>
      <div v-if="s.id" class="note mt-3">
        <template v-if="s.ssh_fingerprint">
          {{ t('Recorded host key:') }} <span class="mono">{{ s.ssh_fingerprint }}</span>
          <button type="button" class="linkbtn ml-2" @click="resetKey">{{ t('Forget it') }}</button>
        </template>
        <template v-else>{{ t('No host key recorded yet: test the connection after saving. Backups do not run before that.') }}</template>
      </div>
    </template>
  </Modal>
</template>
