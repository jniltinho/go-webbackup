<script setup>
// What an administrator changes from the console, one tab per subject, and beside it what only config.toml sets.
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { Mail, Pencil, Server, SlidersHorizontal, Timer } from 'lucide-vue-next'
import { api, loadBrand } from '../api'
import { t } from '../i18n'
import { bytes } from '../util'
import BrandingDialog from '../components/dialogs/BrandingDialog.vue'
import OperationDialog from '../components/dialogs/OperationDialog.vue'
import SmtpDialog from '../components/dialogs/SmtpDialog.vue'
import LoadingNote from '../components/LoadingNote.vue'

const tabs = [
  ['general', 'General', SlidersHorizontal],
  ['mail', 'E-mail (SMTP)', Mail],
  ['operation', 'Operation', Timer],
  ['platform', 'Platform', Server],
]
// the tab is in the address (?tab=mail): a reload and the back button keep it
const route = useRoute()
const tab = computed(() => (tabs.some(([id]) => id === route.query.tab) ? route.query.tab : 'general'))
const data = ref(null) // { settings, platform }
const smtp = ref(null)
const error = ref('')
const editing = ref('')

async function load() {
  try {
    ;[data.value, smtp.value] = await Promise.all([api('GET', '/settings'), api('GET', '/settings/smtp')])
    error.value = ''
  } catch (e) {
    error.value = e.message
  }
}
onMounted(load)
// the name saved here is the one in the header and in the browser tab at once
const saved = () => Promise.all([load(), loadBrand()])
</script>

<template>
  <div class="page-head">
    <h1 class="page-title">{{ t('Settings') }}</h1>
  </div>
  <p v-if="error" class="note err mb-4" role="alert">{{ error }}</p>
  <nav class="tabs" :aria-label="t('Settings')">
    <!-- custom: only the query changes, so a plain router-link would mark every tab as the current page -->
    <router-link v-for="[id, label, icon] in tabs" :key="id" v-slot="{ href, navigate }" :to="{ query: { tab: id } }" custom>
      <a :href="href" class="tab" :aria-current="tab === id ? 'page' : undefined" @click="navigate">
        <component :is="icon" size="1rem" aria-hidden="true" />
        {{ t(label) }}
      </a>
    </router-link>
  </nav>
  <LoadingNote v-if="!data && !error" />
  <div v-else-if="data" class="scroller cards max-w-[56rem]">
    <section v-if="tab === 'general'" class="card">
      <div class="card-head">
        {{ t('General') }}
        <button type="button" class="btn-icon" :title="t('Edit')" :aria-label="t('Edit')" @click="editing = 'general'">
          <Pencil size="1.07rem" />
        </button>
      </div>
      <dl class="facts card-body">
        <dt>{{ t('Console name') }}</dt>
        <dd class="font-semibold text-fg-strong">{{ data.settings.app_name }}</dd>
        <dt>{{ t('Sign-in headline') }}</dt>
        <dd>{{ data.settings.app_title || t('Database backup console') }}</dd>
      </dl>
      <p class="card-foot">{{ t('Shown in the header, the browser tab and the subject of every mail.') }}</p>
    </section>

    <section v-else-if="tab === 'mail'" class="card">
      <div class="card-head">
        {{ t('E-mail (SMTP)') }}
        <button type="button" class="btn-icon" :title="t('Edit')" :aria-label="t('Edit')" @click="editing = 'mail'">
          <Pencil size="1.07rem" />
        </button>
      </div>
      <dl class="facts card-body">
        <dt>{{ t('Server') }}</dt>
        <dd class="mono">{{ smtp.host ? `${smtp.host}:${smtp.port}` : '—' }}</dd>
        <dt>{{ t('User') }}</dt>
        <dd class="mono">{{ smtp.user || '—' }}</dd>
        <dt>{{ t('Password') }}</dt>
        <dd>{{ smtp.has_password ? t('stored') : '—' }}</dd>
        <dt>{{ t('Sender') }}</dt>
        <dd class="mono">{{ smtp.from || '—' }}</dd>
      </dl>
      <p v-if="!smtp.host" class="note warn m-[0.8rem] mt-0">
        {{ t('No mail server set: jobs cannot send their notifications.') }}
      </p>
    </section>

    <section v-else-if="tab === 'operation'" class="card">
      <div class="card-head">
        {{ t('Operation') }}
        <button type="button" class="btn-icon" :title="t('Edit')" :aria-label="t('Edit')" @click="editing = 'operation'">
          <Pencil size="1.07rem" />
        </button>
      </div>
      <dl class="facts card-body">
        <dt>{{ t('Session lifetime (hours)') }}</dt>
        <dd class="mono">{{ data.settings.session_hours }}</dd>
        <dt>{{ t('Run time limit (hours)') }}</dt>
        <dd class="mono">{{ data.settings.run_timeout_hours }}</dd>
        <dt>{{ t('Audit and log retention (days)') }}</dt>
        <dd class="mono">{{ data.settings.log_retention_days || t('kept forever') }}</dd>
        <dt>{{ t('S3 part size (MiB)') }}</dt>
        <dd>
          <span class="mono">{{ data.settings.s3_chunk_mb }}</span>
          <span class="ml-2 text-fg-muted">{{
            t('One file can be at most {size}.', { size: bytes(data.settings.s3_chunk_mb * 10000 * 1048576) })
          }}</span>
        </dd>
      </dl>
      <p class="card-foot">{{ t('These values start from config.toml; once saved here, the saved value is the one used.') }}</p>
    </section>

    <section v-else class="card">
      <div class="card-head">{{ t('Platform') }}</div>
      <dl class="facts card-body">
        <dt>{{ t('Version') }}</dt>
        <dd class="mono">{{ data.platform.version }}</dd>
        <dt>{{ t('Server time zone') }}</dt>
        <dd class="mono">{{ data.platform.timezone }}</dd>
        <dt>{{ t('Address') }}</dt>
        <dd class="mono">{{ data.platform.addr }}</dd>
        <dt>HTTPS</dt>
        <dd class="mono">{{ data.platform.tls_mode }}</dd>
        <dt>{{ t('Data directory') }}</dt>
        <dd class="mono">{{ data.platform.data_dir }}</dd>
        <dt>{{ t('Runs at the same time') }}</dt>
        <dd class="mono">{{ data.platform.worker_concurrency }}</dd>
        <dt>Redis</dt>
        <dd class="mono">{{ data.platform.redis_addr }}</dd>
      </dl>
      <p class="card-foot">
        {{ t('Address, HTTPS, data directory and worker settings are in config.toml or GO_WEBBACKUP_* variables.') }}
      </p>
    </section>
  </div>
  <BrandingDialog v-if="editing === 'general'" :settings="data.settings" @close="editing = ''" @saved="saved" />
  <OperationDialog v-if="editing === 'operation'" :settings="data.settings" @close="editing = ''" @saved="saved" />
  <SmtpDialog v-if="editing === 'mail'" :smtp="smtp" @close="editing = ''" @saved="load" />
</template>
