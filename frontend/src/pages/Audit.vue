<script setup>
// Two logs kept in the application's database: what users did (audit) and what the platform did (system).
import { computed, reactive, ref, watch } from 'vue'
import { Cpu, Eye, FileDown, Users } from 'lucide-vue-next'
import { query } from '../api'
import { t } from '../i18n'
import { useList } from '../list'
import { when } from '../util'
import Pager from '../components/Pager.vue'
import StatusBadge from '../components/StatusBadge.vue'
import EventDialog from '../components/dialogs/EventDialog.vue'
import LoadingNote from '../components/LoadingNote.vue'

const limit = 100
const kind = ref('audit')
const f = reactive({ username: '', action: '', result: '', q: '', from: '', to: '' })
const offset = ref(0)
// the system log has no user and no result: what was typed for the other log does not filter it unseen
const filters = computed(() => ({ kind: kind.value, ...f, ...(kind.value === 'system' && { username: '', result: '' }) }))
const { items, total, loading, error, load } = useList(() => '/events' + query({ ...filters.value, limit, offset: offset.value }))
let typing
watch(filters, () => {
  clearTimeout(typing)
  typing = setTimeout(() => ((offset.value = 0), load()), 300)
})
watch(offset, load)
const showing = ref(null) // the entry in the detail dialog
</script>

<template>
  <div class="page-head">
    <h1 class="page-title">{{ t('Audit') }}</h1>
    <div class="filters">
      <label v-if="kind === 'audit'"
        ><span class="lbl">{{ t('User') }}</span><input v-model.trim="f.username" class="inp w-[8rem]"
      /></label>
      <label><span class="lbl">{{ t('Action') }}</span><input v-model.trim="f.action" class="inp w-[9rem]" placeholder="job.run" /></label>
      <label v-if="kind === 'audit'">
        <span class="lbl">{{ t('Result') }}</span>
        <select v-model="f.result" class="inp w-auto">
          <option value="">{{ t('All') }}</option>
          <option value="ok">{{ t('ok') }}</option>
          <option value="denied">{{ t('denied') }}</option>
          <option value="error">{{ t('error') }}</option>
        </select>
      </label>
      <label><span class="lbl">{{ t('Text') }}</span><input v-model.trim="f.q" class="inp w-[10rem]" /></label>
      <div class="pair">
        <label><span class="lbl">{{ t('From') }}</span><input v-model="f.from" type="date" class="inp w-auto" /></label>
        <label><span class="lbl">{{ t('To') }}</span><input v-model="f.to" type="date" class="inp w-auto" /></label>
      </div>
      <a class="btn-ghost" :href="'/api/events.csv' + query(filters)"
        ><FileDown size="1.07rem" aria-hidden="true" /> {{ t('Export CSV') }}</a
      >
    </div>
  </div>
  <div class="tabs" role="tablist">
    <button type="button" class="tab" role="tab" :aria-selected="kind === 'audit'" @click="kind = 'audit'">
      <Users size="1rem" aria-hidden="true" /> {{ t('User actions') }}
    </button>
    <button type="button" class="tab" role="tab" :aria-selected="kind === 'system'" @click="kind = 'system'">
      <Cpu size="1rem" aria-hidden="true" /> {{ t('System log') }}
    </button>
  </div>
  <div class="card scroller">
    <table class="tbl">
      <thead>
        <tr>
          <th>{{ t('Time') }}</th>
          <template v-if="kind === 'audit'">
            <th>{{ t('User') }}</th>
            <th>{{ t('Address') }}</th>
          </template>
          <th v-else>{{ t('Level') }}</th>
          <th>{{ t('Action') }}</th>
          <th class="trunc w-[20%]">{{ t('Target') }}</th>
          <th v-if="kind === 'audit'">{{ t('Result') }}</th>
          <th class="trunc w-[40%]">{{ t('Detail') }}</th>
          <th><span class="sr-only">{{ t('Actions') }}</span></th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="e in items" :key="e.id">
          <!-- the list shows the instant to the second in the reader's time; its title, the instant as recorded -->
          <td class="mono" :title="e.at">{{ when(e.at) }}</td>
          <template v-if="kind === 'audit'">
            <!-- a name tried at sign-in is as long as its sender wished: cut here, whole in the title and the dialog -->
            <td :title="e.username">
              <span class="mono inline-block max-w-[10rem] truncate align-bottom font-semibold">{{ e.username || '—' }}</span
              ><span v-if="e.role" class="text-fg-muted"> · {{ e.role }}</span>
            </td>
            <td class="mono">{{ e.ip || '—' }}</td>
          </template>
          <td v-else class="fit"><StatusBadge :status="e.level" /></td>
          <td class="mono">{{ e.action }}</td>
          <td class="trunc" :title="e.target">{{ e.target }}</td>
          <td v-if="kind === 'audit'" class="fit"><StatusBadge :status="e.result" /></td>
          <td class="trunc text-fg-muted" :title="e.detail">{{ e.detail }}</td>
          <td>
            <div class="acts">
              <button type="button" class="btn-icon" :title="t('Details')" :aria-label="t('Details')" @click="showing = e">
                <Eye size="1.07rem" />
              </button>
            </div>
          </td>
        </tr>
        <tr v-if="!items.length">
          <td class="empty" colspan="8"><LoadingNote v-if="loading" /><template v-else>{{ error || t('No entry matches') }}</template></td>
        </tr>
      </tbody>
    </table>
  </div>
  <Pager v-model="offset" :total="total" :limit="limit" />
  <EventDialog v-if="showing" :event="showing" @close="showing = null" />
</template>
