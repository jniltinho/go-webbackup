<script setup>
import { reactive } from 'vue'
import { api, useSave } from '../../api'
import { t } from '../../i18n'
import { toast } from '../../toasts'
import Field from '../Field.vue'
import Modal from '../Modal.vue'

const emit = defineEmits(['close'])
const f = reactive({ current: '', password: '', again: '' })
const { busy, errs, error, save } = useSave()

async function submit() {
  if (f.password !== f.again) return (errs.value = { again: t('The two passwords differ') })
  if (await save(() => api('POST', '/auth/password', { current: f.current, password: f.password }))) {
    toast.success(t('Password changed'))
    emit('close')
  }
}
</script>

<template>
  <Modal :title="t('Change password')" size="sm" :busy="busy" @submit="submit" @close="emit('close')">
    <p v-if="error" class="note err mb-3" role="alert">{{ error }}</p>
    <div class="space-y-3">
      <Field :label="t('Current password')" :error="errs.current">
        <input v-model="f.current" type="password" class="inp" autocomplete="current-password" autofocus />
      </Field>
      <Field :label="t('New password')" :error="errs.password" :hint="t('At least 10 characters')">
        <input v-model="f.password" type="password" class="inp" autocomplete="new-password" />
      </Field>
      <Field :label="t('New password again')" :error="errs.again">
        <input v-model="f.again" type="password" class="inp" autocomplete="new-password" />
      </Field>
    </div>
  </Modal>
</template>
