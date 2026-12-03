<script setup>
// Two logs kept in the application's database: what users did (audit) and what the platform did (system).
import { computed, reactive, ref, watch } from 'vue'
import { FileDown } from 'lucide-vue-next'
import { query } from '../api'
import { t } from '../i18n'
import { useList } from '../list'
import { when } from '../util'
import Pager from '../components/Pager.vue'
import StatusBadge from '../components/StatusBadge.vue'
import LoadingNote from '../components/LoadingNote.vue'

const limit = 100
const kind = ref('audit')
const f = reactive({ username: '', action: '', result: '', q: '', from: '', to: '' })
const offset = ref(0)
const filters = computed(() => ({ kind: kind.value, ...f }))
const { items, total, loading, error, load } = useList(() => '/events' + query({ ...filters.value, limit, offset: offset.value }))
let typing
watch(filters, () => {
  clearTimeout(typing)
  typing = setTimeout(() => ((offset.value = 0), load()), 300)
})
watch(offset, load)
</script>

<template>
  <div class="page-head">
    <h1 class="page-title">{{ t('Audit') }}</h1>
    <a class="btn-ghost" :href="'/api/events.csv' + query(filters)"><FileDown size="1.07rem" aria-hidden="true" /> {{ t('Export CSV') }}</a>
  </div>
  <div class="tabs" role="tablist">
    <button type="button" class="tab" role="tab" :aria-selected="kind === 'audit'" @click="kind = 'audit'">{{ t('User actions') }}</button>
    <button type="button" class="tab" role="tab" :aria-selected="kind === 'system'" @click="kind = 'system'">{{ t('System log') }}</button>
  </div>
  <div class="card mb-4 flex flex-wrap items-end gap-4 border-t-0 px-4 py-3.5">
    <label v-if="kind === 'audit'"><span class="lbl">{{ t('User') }}</span><input v-model.trim="f.username" class="inp w-[10rem]" /></label>
    <label><span class="lbl">{{ t('Action') }}</span><input v-model.trim="f.action" class="inp w-[12rem]" placeholder="job.run" /></label>
    <label v-if="kind === 'audit'">
      <span class="lbl">{{ t('Result') }}</span>
      <select v-model="f.result" class="inp w-auto">
        <option value="">{{ t('All') }}</option>
        <option value="ok">{{ t('ok') }}</option>
        <option value="denied">{{ t('denied') }}</option>
        <option value="error">{{ t('error') }}</option>
      </select>
    </label>
    <label><span class="lbl">{{ t('Text') }}</span><input v-model.trim="f.q" class="inp w-[14rem]" /></label>
    <label><span class="lbl">{{ t('From') }}</span><input v-model="f.from" type="date" class="inp" /></label>
    <label><span class="lbl">{{ t('To') }}</span><input v-model="f.to" type="date" class="inp" /></label>
  </div>
  <div class="overflow-x-auto">
    <table class="tbl">
      <thead>
        <tr>
          <th>{{ t('Time') }}</th>
          <template v-if="kind === 'audit'">
            <th>{{ t('User') }}</th>
            <th>{{ t('Role') }}</th>
            <th>{{ t('Address') }}</th>
          </template>
          <th v-else>{{ t('Level') }}</th>
          <th>{{ t('Action') }}</th>
          <th>{{ t('Target') }}</th>
          <th v-if="kind === 'audit'">{{ t('Result') }}</th>
          <th>{{ t('Detail') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="e in items" :key="e.id">
          <td class="whitespace-nowrap">{{ when(e.at) }}</td>
          <template v-if="kind === 'audit'">
            <td class="mono font-semibold">{{ e.username }}</td>
            <td>{{ e.role }}</td>
            <td class="mono">{{ e.ip }}</td>
          </template>
          <td v-else><StatusBadge :status="e.level" /></td>
          <td class="mono">{{ e.action }}</td>
          <td class="break-all">{{ e.target }}</td>
          <td v-if="kind === 'audit'"><StatusBadge :status="e.result" /></td>
          <td class="break-all text-fg-muted">{{ e.detail }}</td>
        </tr>
        <tr v-if="!items.length">
          <td class="empty" colspan="8"><LoadingNote v-if="loading" /><template v-else>{{ error || t('No entry matches') }}</template></td>
        </tr>
      </tbody>
    </table>
  </div>
  <Pager v-model="offset" :total="total" :limit="limit" />
</template>
