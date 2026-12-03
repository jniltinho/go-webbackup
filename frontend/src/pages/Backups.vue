<script setup>
import { reactive, ref, watch } from 'vue'
import { Copy, Download, Trash2 } from 'lucide-vue-next'
import { can, query } from '../api'
import { t } from '../i18n'
import { remove, useList } from '../list'
import { toast } from '../toasts'
import { bytes, when } from '../util'
import Pager from '../components/Pager.vue'
import StatusBadge from '../components/StatusBadge.vue'
import LoadingNote from '../components/LoadingNote.vue'

const limit = 50
const f = reactive({ server: '', database: '', status: 'stored' })
const offset = ref(0)
const { items, total, loading, error, load } = useList(() => '/backups' + query({ ...f, limit, offset: offset.value }))
let typing
watch(f, () => {
  clearTimeout(typing)
  typing = setTimeout(() => ((offset.value = 0), load()), 300)
})
watch(offset, load)

const classes = () => ({ daily: t('daily'), monthly: t('monthly'), yearly: t('yearly') })
async function copy(sum) {
  try {
    await navigator.clipboard.writeText(sum)
    toast.success(t('SHA-256 copied'))
  } catch {
    toast.warn(sum)
  }
}
</script>

<template>
  <div class="page-head">
    <h1 class="page-title">{{ t('Backups') }}</h1>
    <div class="filters">
      <label><span class="lbl">{{ t('Server') }}</span><input v-model.trim="f.server" class="inp w-[11rem]" /></label>
      <label><span class="lbl">{{ t('Database') }}</span><input v-model.trim="f.database" class="inp w-[11rem]" /></label>
      <label>
        <span class="lbl">{{ t('Status') }}</span>
        <select v-model="f.status" class="inp w-auto">
          <option value="stored">{{ t('stored') }}</option>
          <option value="deleted">{{ t('deleted') }}</option>
          <option value="all">{{ t('All') }}</option>
        </select>
      </label>
    </div>
  </div>
  <div class="card scroller">
    <table class="tbl">
      <thead>
        <tr>
          <th>{{ t('Date') }}</th>
          <th class="trunc">{{ t('Server') }}</th>
          <th class="trunc w-[20%]">{{ t('Database') }}</th>
          <th class="trunc w-[40%]">{{ t('Job') }}</th>
          <th class="trunc">{{ t('Destination') }}</th>
          <th class="num">{{ t('Size') }}</th>
          <th>{{ t('Kept as') }}</th>
          <th>SHA-256</th>
          <th>{{ t('Status') }}</th>
          <th><span class="sr-only">{{ t('Actions') }}</span></th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="b in items" :key="b.id">
          <td class="mono">{{ when(b.created_at) }}</td>
          <td class="trunc" :title="b.server_name">{{ b.server_name }}</td>
          <td class="trunc mono font-semibold" :title="b.path">{{ b.database }}</td>
          <td class="trunc" :title="b.job_name">{{ b.job_name }}</td>
          <td class="trunc" :title="b.storage_name">{{ b.storage_name }}</td>
          <td class="mono num">{{ bytes(b.bytes) }}</td>
          <td class="fit">
            <span class="badge status" :class="{ info: b.class !== 'daily' }">{{ classes()[b.class] || b.class }}</span>
          </td>
          <td>
            <button
              type="button"
              class="mono inline-flex min-h-[1.75rem] cursor-pointer items-center gap-1.5 hover:text-link"
              :title="t('Copy the checksum')"
              :aria-label="t('Copy the checksum')"
              @click="copy(b.sha256)"
            >
              {{ b.sha256.slice(0, 8) }}… <Copy size="0.93rem" aria-hidden="true" />
            </button>
          </td>
          <td class="fit"><StatusBadge :status="b.status" /></td>
          <td>
            <div v-if="b.status === 'stored'" class="acts">
              <a
                v-if="can('operate')"
                class="btn-icon"
                :href="`/api/backups/${b.id}/download`"
                :title="t('Download')"
                :aria-label="t('Download')"
              >
                <Download size="1.07rem" />
              </a>
              <button
                v-if="can('manage')"
                type="button"
                class="btn-icon danger"
                :title="t('Delete')"
                :aria-label="t('Delete')"
                @click="
                  remove(
                    `/backups/${b.id}`,
                    t('Delete this backup of {db} from the destination? This cannot be undone.', { db: b.database }) + '\n' + b.path,
                    load,
                  )
                "
              >
                <Trash2 size="1.07rem" />
              </button>
            </div>
          </td>
        </tr>
        <tr v-if="!items.length">
          <td class="empty" colspan="10">
            <LoadingNote v-if="loading" /><template v-else>{{ error || t('No backup matches') }}</template>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
  <Pager v-model="offset" :total="total" :limit="limit" />
</template>
