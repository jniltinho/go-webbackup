<script setup>
// The mail server used for job notifications, and a test message through the saved settings.
import { reactive, ref } from 'vue'
import { Send } from 'lucide-vue-next'
import { api, useSave } from '../../api'
import { t } from '../../i18n'
import { act } from '../../list'
import { toast } from '../../toasts'
import Field from '../Field.vue'
import Modal from '../Modal.vue'

const props = defineProps({ smtp: Object })
const emit = defineEmits(['close', 'saved'])
const f = reactive({
  host: props.smtp.host || '',
  port: props.smtp.port || 587,
  user: props.smtp.user || '',
  password: '',
  from: props.smtp.from || '',
})
const { busy, errs, error, save } = useSave()
const to = ref('')
const sending = ref(false)

async function submit() {
  if (await save(() => api('PUT', '/settings/smtp', { ...f, port: Number(f.port) || 0 }))) {
    toast.success(t('Mail settings saved'))
    emit('saved')
    emit('close')
  }
}
async function test() {
  sending.value = true
  await act(() => api('POST', '/settings/smtp/test', { to: to.value }), t('Test message sent to {to}', { to: to.value }))
  sending.value = false
}
</script>

<template>
  <Modal :title="t('E-mail (SMTP)')" :busy="busy" @submit="submit" @close="emit('close')">
    <p v-if="error" class="note err mb-3" role="alert">{{ error }}</p>
    <div class="grid grid-cols-[1fr_8rem] gap-x-4 gap-y-3">
      <Field :label="t('Server')" :error="errs.host" :hint="t('Empty turns notifications off')">
        <input v-model.trim="f.host" class="inp mono" placeholder="smtp.example.com" autofocus />
      </Field>
      <Field :label="t('Port')" :error="errs.port" :hint="t('587 STARTTLS, 465 TLS')"
        ><input v-model="f.port" class="inp mono" inputmode="numeric"
      /></Field>
    </div>
    <div class="mt-3 grid grid-cols-2 gap-x-4 gap-y-3">
      <Field :label="t('User')" :error="errs.user" :hint="t('Empty for a relay without authentication')">
        <input v-model.trim="f.user" class="inp mono" autocomplete="off" />
      </Field>
      <Field :label="t('Password')" :error="errs.password" :hint="smtp.has_password ? t('Leave empty to keep the stored one') : ''">
        <input v-model="f.password" type="password" class="inp" autocomplete="new-password" />
      </Field>
      <Field :label="t('Sender')" :error="errs.from"><input v-model.trim="f.from" class="inp" placeholder="backup@example.com" /></Field>
    </div>
    <div class="section">{{ t('Test with the saved settings') }}</div>
    <div class="flex items-end gap-3">
      <Field :label="t('Send a test message to')" class="flex-1"><input v-model.trim="to" type="email" class="inp" /></Field>
      <button type="button" class="btn-ghost" :disabled="!to || sending || !smtp.host" @click="test">
        <Send size="1rem" /> {{ t('Send test') }}
      </button>
    </div>
  </Modal>
</template>
