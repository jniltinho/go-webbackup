<script setup>
// How the console presents itself: its name (header, browser tab, mail subjects) and the sign-in headline.
import { reactive } from 'vue'
import { api, useSave } from '../../api'
import { t } from '../../i18n'
import { toast } from '../../toasts'
import Field from '../Field.vue'
import Modal from '../Modal.vue'

const props = defineProps({ settings: Object })
const emit = defineEmits(['close', 'saved'])
const f = reactive({ app_name: props.settings.app_name, app_title: props.settings.app_title })
const { busy, errs, error, save } = useSave()

async function submit() {
  if (await save(() => api('PUT', '/settings', { ...props.settings, ...f }))) {
    toast.success(t('Settings saved'))
    emit('saved')
    emit('close')
  }
}
</script>

<template>
  <Modal :title="t('General')" :busy="busy" @submit="submit" @close="emit('close')">
    <p v-if="error" class="note err mb-3" role="alert">{{ error }}</p>
    <div class="space-y-3">
      <Field
        :label="t('Console name')"
        :error="errs.app_name"
        :hint="t('Shown in the header, the browser tab and the subject of every mail.')"
      >
        <input v-model.trim="f.app_name" class="inp" maxlength="40" required autofocus />
      </Field>
      <Field
        :label="t('Sign-in headline')"
        :error="errs.app_title"
        :hint="t('Empty shows the default: {text}', { text: t('Database backup console') })"
      >
        <input v-model.trim="f.app_title" class="inp" maxlength="80" />
      </Field>
    </div>
  </Modal>
</template>
