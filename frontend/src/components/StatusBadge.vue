<script setup>
import { t } from '../i18n'
import { tone } from '../util'

defineProps({ status: String })
// the statuses the server uses, named here so the catalogue test sees them
const names = () => ({
  queued: t('queued'),
  running: t('running'),
  success: t('success'),
  partial: t('partial'),
  failed: t('failed'),
  cancelled: t('cancelled'),
  stored: t('stored'),
  deleted: t('deleted'),
  ok: t('ok'),
  denied: t('denied'),
  error: t('error'),
  info: t('info'),
  warn: t('warning'),
  pending: t('pending'),
})
</script>

<template>
  <span class="badge status" :class="[tone(status), { live: status === 'running' }]">{{ names()[status] || status }}</span>
</template>
