<script setup>
// The limits the platform works with: session lifetime, how long a run may take, how long the audit trail is
// kept, the part size of an S3 upload. They start from config.toml; what is saved here is used from then on.
import { computed, reactive } from 'vue'
import { api, useSave } from '../../api'
import { t } from '../../i18n'
import { toast } from '../../toasts'
import { bytes } from '../../util'
import Field from '../Field.vue'
import Modal from '../Modal.vue'

const props = defineProps({ settings: Object })
const emit = defineEmits(['close', 'saved'])
const names = ['session_hours', 'run_timeout_hours', 'log_retention_days', 's3_chunk_mb']
const f = reactive(Object.fromEntries(names.map((k) => [k, props.settings[k]])))
const { busy, errs, error, save } = useSave()
// an S3 upload is cut in at most 10 000 parts
const largest = computed(() => bytes((Number(f.s3_chunk_mb) || 0) * 10000 * 1048576))

async function submit() {
  const numbers = Object.fromEntries(names.map((k) => [k, Number(f[k])]))
  if (await save(() => api('PUT', '/settings', { ...props.settings, ...numbers }))) {
    toast.success(t('Settings saved'))
    emit('saved')
    emit('close')
  }
}
</script>

<template>
  <Modal :title="t('Operation')" :busy="busy" @submit="submit" @close="emit('close')">
    <p v-if="error" class="note err mb-3" role="alert">{{ error }}</p>
    <div class="grid grid-cols-2 gap-x-4 gap-y-3">
      <Field
        :label="t('Session lifetime (hours)')"
        :error="errs.session_hours"
        :hint="t('Without activity for this long, a user is signed out.')"
      >
        <input v-model="f.session_hours" class="inp mono" inputmode="numeric" autofocus />
      </Field>
      <Field
        :label="t('Run time limit (hours)')"
        :error="errs.run_timeout_hours"
        :hint="t('A run still going after this long is stopped as failed.')"
      >
        <input v-model="f.run_timeout_hours" class="inp mono" inputmode="numeric" />
      </Field>
      <Field :label="t('Audit and log retention (days)')" :error="errs.log_retention_days" :hint="t('0 keeps every entry.')">
        <input v-model="f.log_retention_days" class="inp mono" inputmode="numeric" />
      </Field>
      <Field :label="t('S3 part size (MiB)')" :error="errs.s3_chunk_mb" :hint="t('One file can be at most {size}.', { size: largest })">
        <input v-model="f.s3_chunk_mb" class="inp mono" inputmode="numeric" />
      </Field>
    </div>
  </Modal>
</template>
