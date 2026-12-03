<script setup>
// One entry of the audit trail or of the system log, whole: what its row in the list cuts short is read here.
import { t } from '../../i18n'
import { when } from '../../util'
import Modal from '../Modal.vue'
import StatusBadge from '../StatusBadge.vue'

defineProps({ event: Object })
defineEmits(['close'])
</script>

<template>
  <Modal :title="t('Entry #{id}', { id: event.id })" :ok="null" @close="$emit('close')">
    <dl class="facts">
      <dt>{{ t('Time') }}</dt>
      <dd class="mono" :title="event.at">{{ when(event.at) }}</dd>
      <template v-if="event.kind === 'audit'">
        <dt>{{ t('User') }}</dt>
        <dd class="mono font-semibold wrap-anywhere">{{ event.username || '—' }}</dd>
        <dt>{{ t('Role') }}</dt>
        <dd>{{ event.role || '—' }}</dd>
        <dt>{{ t('Address') }}</dt>
        <dd class="mono">{{ event.ip || '—' }}</dd>
        <dt>{{ t('Result') }}</dt>
        <dd><StatusBadge :status="event.result" /></dd>
      </template>
      <template v-else>
        <dt>{{ t('Level') }}</dt>
        <dd><StatusBadge :status="event.level" /></dd>
      </template>
      <dt>{{ t('Action') }}</dt>
      <dd class="mono">{{ event.action }}</dd>
      <dt>{{ t('Target') }}</dt>
      <dd class="wrap-anywhere">{{ event.target || '—' }}</dd>
      <dt>{{ t('Detail') }}</dt>
      <dd class="wrap-anywhere whitespace-pre-wrap">{{ event.detail || '—' }}</dd>
    </dl>
  </Modal>
</template>
