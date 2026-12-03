<script setup>
// Previous / next over a list the server pages ({items, total}).
import { ChevronLeft, ChevronRight } from 'lucide-vue-next'
import { t } from '../i18n'

const props = defineProps({ total: Number, limit: Number })
const offset = defineModel({ type: Number, default: 0 })
const go = (d) => (offset.value = Math.max(0, offset.value + d * props.limit))
</script>

<template>
  <div class="mt-3 flex items-center justify-end gap-2 text-fg-muted">
    <span class="mono mr-1">{{
      t('{from}–{to} of {total}', { from: total ? offset + 1 : 0, to: Math.min(offset + limit, total), total })
    }}</span>
    <button type="button" class="btn-icon" :disabled="offset === 0" :title="t('Previous')" :aria-label="t('Previous')" @click="go(-1)">
      <ChevronLeft size="1.14rem" />
    </button>
    <button type="button" class="btn-icon" :disabled="offset + limit >= total" :title="t('Next')" :aria-label="t('Next')" @click="go(1)">
      <ChevronRight size="1.14rem" />
    </button>
  </div>
</template>
