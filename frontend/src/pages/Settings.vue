<script setup>
import { onMounted, ref } from 'vue'
import { Pencil } from 'lucide-vue-next'
import { api, session } from '../api'
import { t } from '../i18n'
import SmtpDialog from '../components/dialogs/SmtpDialog.vue'

const smtp = ref(null)
const error = ref('')
const editing = ref(false)
async function load() {
  try {
    smtp.value = await api('GET', '/settings/smtp')
  } catch (e) {
    error.value = e.message
  }
}
onMounted(load)
</script>

<template>
  <h1 class="page-title mb-4">{{ t('Settings') }}</h1>
  <p v-if="error" class="note err mb-4" role="alert">{{ error }}</p>
  <div class="grid max-w-[84rem] items-start gap-5 lg:grid-cols-2">
    <section class="card">
      <div class="card-head">
        {{ t('E-mail (SMTP)') }}
        <button type="button" class="btn-icon" :title="t('Edit')" :aria-label="t('Edit')" :disabled="!smtp" @click="editing = true">
          <Pencil size="1.07rem" />
        </button>
      </div>
      <dl v-if="smtp" class="facts p-4">
        <dt>{{ t('Server') }}</dt>
        <dd class="mono">{{ smtp.host ? `${smtp.host}:${smtp.port}` : '—' }}</dd>
        <dt>{{ t('User') }}</dt>
        <dd class="mono">{{ smtp.user || '—' }}</dd>
        <dt>{{ t('Password') }}</dt>
        <dd>{{ smtp.has_password ? t('stored') : '—' }}</dd>
        <dt>{{ t('Sender') }}</dt>
        <dd class="mono">{{ smtp.from || '—' }}</dd>
      </dl>
      <p v-if="smtp && !smtp.host" class="note warn m-4 mt-0">{{ t('No mail server set: jobs cannot send their notifications.') }}</p>
    </section>
    <section class="card">
      <div class="card-head">{{ t('Platform') }}</div>
      <dl class="facts p-4">
        <dt>{{ t('Version') }}</dt>
        <dd class="mono">{{ session.user.version }}</dd>
        <dt>{{ t('Server time zone') }}</dt>
        <dd class="mono">{{ session.user.timezone }}</dd>
      </dl>
      <p class="hint m-4 mt-0">
        {{ t('Address, HTTPS, data directory and worker settings are in config.toml or GO_WEBBACKUP_* variables.') }}
      </p>
    </section>
  </div>
  <SmtpDialog v-if="editing" :smtp="smtp" @close="editing = false" @saved="load" />
</template>
