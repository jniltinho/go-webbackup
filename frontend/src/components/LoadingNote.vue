<script setup>
// The loading sign: a turning circle (still when the system asks for less motion); "Loading…" only for screen
// readers (role="status").
import { LoaderCircle } from 'lucide-vue-next'
import { t } from '../i18n'
</script>

<template>
  <div role="status" class="flex items-center justify-center text-fg-muted">
    <LoaderCircle size="1.6rem" class="spin shrink-0" aria-hidden="true" />
    <span class="sr-only">{{ t('Loading…') }}</span>
  </div>
</template>
