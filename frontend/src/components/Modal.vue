<script setup>
// Form dialog in the .pnl style, 5 % below the top of the window (style.css): opens with showModal() on mount —
// the browser traps the focus inside and gives it back to the opener on close; Esc, ✕ and Cancel fade it out and
// then emit "close"; submitting emits "submit".
import { onMounted, ref, useId } from 'vue'
import { Check, LoaderCircle, X } from 'lucide-vue-next'
import { t } from '../i18n'

// size: sm 30rem, md 44rem, lg 62rem, xl 80rem (rem, so a dialog grows with the screen's step).
// ok: the submit button's text; null leaves only Close (a dialog that shows, not asks).
// locked: ✕, Esc and Cancel do nothing (a write in flight whose failure must keep the form).
const props = defineProps({
  title: String,
  size: { type: String, default: 'md' },
  busy: Boolean,
  locked: Boolean,
  ok: { type: String, default: '' },
})
const emit = defineEmits(['close', 'submit'])
const dlg = ref(null)
const id = useId() // the title names the dialog
onMounted(() => dlg.value.showModal())
function close() {
  const el = dlg.value
  if (!el || props.locked || props.busy || el.classList.contains('closing')) return
  if (matchMedia('(prefers-reduced-motion: reduce)').matches) return emit('close')
  el.classList.add('closing')
  setTimeout(() => emit('close'), 150)
}
defineExpose({ close })
const widths = { sm: 'w-[30rem]', md: 'w-[44rem]', lg: 'w-[62rem]', xl: 'w-[80rem]' }
</script>

<template>
  <dialog ref="dlg" class="pnl max-w-[94vw]" :class="widths[size]" :aria-labelledby="id" @cancel.prevent="close">
    <form novalidate :aria-busy="busy" @submit.prevent="emit('submit')">
      <div class="pnl-head on-bar">
        <h2 :id="id">{{ title }}</h2>
        <button type="button" class="pnl-x" :title="t('Close')" :aria-label="t('Close')" @click="close">
          <X size="1.29rem" />
        </button>
      </div>
      <div class="pnl-body"><slot /></div>
      <div class="pnl-foot">
        <slot name="foot" />
        <button v-if="ok !== null" type="submit" class="btn" :disabled="busy">
          <LoaderCircle v-if="busy" size="1.07rem" class="spin" aria-hidden="true" />
          <Check v-else size="1.07rem" aria-hidden="true" />
          {{ busy ? t('Please wait…') : ok || t('Save') }}
        </button>
        <button type="button" class="btn-ghost" :disabled="busy" @click="close">{{ ok === null ? t('Close') : t('Cancel') }}</button>
      </div>
    </form>
  </dialog>
</template>
