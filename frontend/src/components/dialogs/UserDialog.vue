<script setup>
// Create or edit a user and its role.
import { computed, reactive } from 'vue'
import { api, useSave } from '../../api'
import { t } from '../../i18n'
import { toast } from '../../toasts'
import Field from '../Field.vue'
import Modal from '../Modal.vue'

const props = defineProps({ user: Object })
const emit = defineEmits(['close', 'saved'])
const u = props.user
const f = reactive({
  username: u.username || '',
  full_name: u.full_name || '',
  role: u.role || 'operator',
  enabled: u.id ? !!u.enabled : true,
  password: '',
})
const { busy, errs, error, save } = useSave()

const roles = computed(() => [
  ['admin', t('Administrator'), t('Everything: servers, destinations, jobs, users, settings and the audit trail.')],
  ['operator', t('Operator'), t('Runs and cancels jobs, tests connections, downloads backups. Changes no configuration.')],
  ['read', t('Read-only'), t('Sees servers, destinations, jobs, runs and backups. Changes and downloads nothing.')],
  ['report', t('Report'), t('Sees the dashboard, runs, backups and the audit trail, and exports it.')],
])

async function submit() {
  if (await save(() => api(u.id ? 'PUT' : 'POST', u.id ? `/users/${u.id}` : '/users', f))) {
    toast.success(t('User saved'))
    emit('saved')
    emit('close')
  }
}
</script>

<template>
  <Modal :title="u.id ? t('Edit user') : t('New user')" :busy="busy" @submit="submit" @close="emit('close')">
    <p v-if="error" class="note err mb-3" role="alert">{{ error }}</p>
    <div class="grid grid-cols-2 gap-x-4 gap-y-3">
      <Field :label="t('Username')" :error="errs.username" :hint="t('Lowercase letters, digits, dot, dash or underscore')">
        <input v-model.trim="f.username" class="inp mono" autocomplete="off" autofocus />
      </Field>
      <Field :label="t('Full name')" :error="errs.full_name"><input v-model.trim="f.full_name" class="inp" autocomplete="off" /></Field>
      <Field
        :label="u.id ? t('New password') : t('Password')"
        :error="errs.password"
        :hint="u.id ? t('Leave empty to keep the current one. Changing it signs the user out.') : t('At least 10 characters')"
      >
        <input v-model="f.password" type="password" class="inp" autocomplete="new-password" />
      </Field>
      <label class="check mt-7"><input v-model="f.enabled" type="checkbox" /> {{ t('Enabled (can sign in)') }}</label>
    </div>
    <div class="section">{{ t('Role') }}</div>
    <div class="space-y-1.5" role="radiogroup" :aria-label="t('Role')">
      <label
        v-for="[id, name, what] in roles"
        :key="id"
        class="flex cursor-pointer gap-3 border border-line px-3 py-2.5 hover:bg-row-hover"
        :class="{ 'border-focus bg-row-hover shadow-[inset_3px_0_0_var(--color-focus)]': f.role === id }"
      >
        <input v-model="f.role" type="radio" :value="id" class="mt-0.5" />
        <span>
          <span class="block font-semibold">{{ name }}</span>
          <span class="hint mt-0">{{ what }}</span>
        </span>
      </label>
    </div>
    <span v-if="errs.role" class="ferr" role="alert">{{ errs.role }}</span>
  </Modal>
</template>
