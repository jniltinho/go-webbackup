<script setup>
// Lists the databases the server has right now and lets the user tick some. Names already chosen that the server
// no longer lists stay visible (and removable) instead of vanishing silently.
import { computed, onMounted, ref } from 'vue'
import { RefreshCw } from 'lucide-vue-next'
import { api } from '../../api'
import { t } from '../../i18n'
import Modal from '../Modal.vue'

const props = defineProps({ serverId: Number, title: String })
const emit = defineEmits(['close'])
const chosen = defineModel({ type: Array, default: () => [] })

const live = ref([])
const loading = ref(true)
const error = ref('')
const filter = ref('')
const ticked = ref(new Set(chosen.value))

async function load() {
  loading.value = true
  error.value = ''
  try {
    live.value = await api('GET', `/servers/${props.serverId}/databases`)
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}
onMounted(load)

const gone = computed(() => chosen.value.filter((n) => !live.value.includes(n)))
const shown = computed(() => [...live.value, ...gone.value].filter((n) => n.toLowerCase().includes(filter.value.toLowerCase())))
function toggle(name, on) {
  ticked.value[on ? 'add' : 'delete'](name)
}
function all(on) {
  for (const n of shown.value) toggle(n, on)
}
function done() {
  chosen.value = [...live.value, ...gone.value].filter((n) => ticked.value.has(n))
  emit('close')
}
</script>

<template>
  <Modal :title="title" size="sm" :ok="t('Use selection ({n})', { n: ticked.size })" @submit="done" @close="emit('close')">
    <p v-if="error" class="note err mb-3" role="alert">{{ error }}</p>
    <div class="mb-3 flex gap-2">
      <input v-model="filter" class="inp" :placeholder="t('Filter…')" :aria-label="t('Filter…')" autofocus />
      <button
        type="button"
        class="btn-icon shrink-0"
        :disabled="loading"
        :title="t('List again')"
        :aria-label="t('List again')"
        @click="load"
      >
        <RefreshCw size="1.07rem" />
      </button>
    </div>
    <div class="mb-2 flex gap-4">
      <button type="button" class="linkbtn" @click="all(true)">{{ t('Select all') }}</button>
      <button type="button" class="linkbtn" @click="all(false)">{{ t('Select none') }}</button>
    </div>
    <div class="max-h-[50vh] overflow-y-auto border border-field-line bg-field">
      <p v-if="loading" class="px-4 py-8 text-center text-fg-muted">{{ t('Listing the databases of the server…') }}</p>
      <p v-else-if="!shown.length" class="px-4 py-8 text-center text-fg-muted">{{ t('No database') }}</p>
      <label v-for="name in shown" v-else :key="name" class="check flex border-b border-line px-3 py-2 last:border-b-0 hover:bg-row-hover">
        <input type="checkbox" :checked="ticked.has(name)" @change="toggle(name, $event.target.checked)" />
        <span class="mono">{{ name }}</span>
        <span v-if="gone.includes(name)" class="badge warn ml-auto">{{ t('not on the server') }}</span>
      </label>
    </div>
  </Modal>
</template>
