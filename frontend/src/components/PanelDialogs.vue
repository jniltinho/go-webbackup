<script setup>
// The global confirm, typed confirm and alert, using <dialog> with showModal (backdrop and focus trap).
import { computed, ref, watch, nextTick } from 'vue'
import { dialogState } from '../dialogs'
import { t } from '../i18n'

const typedInput = ref(null)
const dlgConfirm = ref(null)
const dlgTyped = ref(null)
const dlgAlert = ref(null)

const open = (key, dlg, then) =>
  watch(
    () => dialogState[key],
    async (v) => {
      if (!v) return
      await nextTick()
      dlg.value?.showModal()
      then?.()
    },
  )
open('confirm', dlgConfirm)
open('alert', dlgAlert)
open('typed', dlgTyped, () => typedInput.value?.focus())

// the typed-confirm button only enables when the text matches
const typedOk = computed(() => {
  const d = dialogState.typed
  return !!d && d.value.trim().toLowerCase() === d.expected.trim().toLowerCase()
})

function closeConfirm(ok) {
  dialogState.confirm.resolve(ok)
  dialogState.confirm = null
}
function closeTyped(ok) {
  dialogState.typed.resolve(ok && typedOk.value)
  dialogState.typed = null
}
function closeAlert() {
  dialogState.alert.resolve()
  dialogState.alert = null
}
</script>

<template>
  <dialog
    v-if="dialogState.confirm"
    ref="dlgConfirm"
    class="pnl w-fit max-w-[min(44rem,92vw)] min-w-[min(26rem,92vw)]"
    aria-labelledby="dlg-confirm"
    @cancel.prevent="closeConfirm(false)"
  >
    <h2 id="dlg-confirm" class="pnl-head">{{ dialogState.confirm.title }}</h2>
    <div class="pnl-body whitespace-pre-line">{{ dialogState.confirm.msg }}</div>
    <div class="pnl-foot">
      <button type="button" :class="dialogState.confirm.danger ? 'btn-danger' : 'btn'" @click="closeConfirm(true)">
        {{ dialogState.confirm.ok }}
      </button>
      <button type="button" class="btn-ghost" @click="closeConfirm(false)">{{ dialogState.confirm.cancel }}</button>
    </div>
  </dialog>

  <dialog
    v-if="dialogState.typed"
    ref="dlgTyped"
    class="pnl w-[32rem] max-w-[92vw]"
    aria-labelledby="dlg-typed"
    @cancel.prevent="closeTyped(false)"
  >
    <form @submit.prevent="closeTyped(true)">
      <h2 id="dlg-typed" class="pnl-head">{{ dialogState.typed.title }}</h2>
      <div class="pnl-body">
        <p class="note err mb-4 font-semibold">{{ dialogState.typed.msg }}</p>
        <label>
          <span class="lbl font-normal">
            {{ t('Type') }} <strong class="mono">{{ dialogState.typed.expected }}</strong> {{ t('to confirm:') }}
          </span>
          <input ref="typedInput" v-model="dialogState.typed.value" class="inp" autocomplete="off" />
        </label>
      </div>
      <div class="pnl-foot">
        <button type="submit" class="btn-danger" :disabled="!typedOk">{{ t('Delete') }}</button>
        <button type="button" class="btn-ghost" @click="closeTyped(false)">{{ t('Cancel') }}</button>
      </div>
    </form>
  </dialog>

  <dialog
    v-if="dialogState.alert"
    ref="dlgAlert"
    class="pnl w-fit max-w-[min(44rem,92vw)] min-w-[min(26rem,92vw)]"
    aria-labelledby="dlg-alert"
    @cancel.prevent="closeAlert"
  >
    <form @submit.prevent="closeAlert">
      <h2 id="dlg-alert" class="pnl-head">{{ dialogState.alert.title }}</h2>
      <div class="pnl-body whitespace-pre-line">{{ dialogState.alert.msg }}</div>
      <div class="pnl-foot">
        <button type="submit" class="btn">{{ dialogState.alert.ok }}</button>
      </div>
    </form>
  </dialog>
</template>
