<script setup>
// A labelled control of a form dialog, with the server's message for that field under it.
import { serverText } from '../i18n'

defineProps({ label: String, error: String, hint: String })
</script>

<template>
  <label class="field block" :class="{ bad: error }">
    <span class="lbl">{{ label }}</span>
    <slot />
    <span v-if="error" class="ferr" role="alert">{{ serverText(error) }}</span>
    <span v-else-if="hint" class="hint">{{ hint }}</span>
  </label>
</template>
