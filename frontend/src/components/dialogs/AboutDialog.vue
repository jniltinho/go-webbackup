<script setup>
import { session } from '../../api'
import { t } from '../../i18n'
import Modal from '../Modal.vue'

defineEmits(['close'])
</script>

<template>
  <Modal :title="t('About')" size="sm" :ok="null" @close="$emit('close')">
    <p class="mb-4 text-[1.2rem] font-semibold tracking-[0.02em] text-fg-strong">go-webbackup</p>
    <dl class="facts">
      <dt>{{ t('Version') }}</dt>
      <dd class="mono">{{ session.user.version }}</dd>
      <dt>{{ t('Server time zone') }}</dt>
      <dd class="mono">{{ session.user.timezone }}</dd>
      <dt>{{ t('Signed in as') }}</dt>
      <dd class="mono">{{ session.user.username }}</dd>
    </dl>
    <p class="hint mt-4">{{ t('Backups of MySQL, MariaDB and PostgreSQL to S3, a local directory or any rclone remote.') }}</p>
  </Modal>
</template>
