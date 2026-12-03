<script setup>
import { ref } from 'vue'
import { Pencil, PlugZap, Plus, Trash2 } from 'lucide-vue-next'
import { api, can } from '../api'
import { t } from '../i18n'
import { act, remove, useList } from '../list'
import { bytes } from '../util'
import StorageDialog from '../components/dialogs/StorageDialog.vue'
import LoadingNote from '../components/LoadingNote.vue'

const { items, loading, error, load } = useList('/storages')
const editing = ref(null)
const testing = ref(0)

const kinds = () => ({ s3: 'S3', local: t('Local directory'), rclone: 'rclone' })
const where = (s) =>
  s.kind === 's3' ? `${s.endpoint || 'AWS ' + s.region} · ${[s.bucket, s.prefix].filter(Boolean).join('/')}` : s.path || '/'

async function test(s) {
  testing.value = s.id
  await act(() => api('POST', `/storages/${s.id}/test`), t('{name}: a test file was written, read and removed', { name: s.name }))
  testing.value = 0
}
</script>

<template>
  <div class="page-head">
    <h1 class="page-title">{{ t('Storage') }}</h1>
    <button v-if="can('manage')" type="button" class="btn" @click="editing = {}"><Plus size="1.07rem" /> {{ t('New destination') }}</button>
  </div>
  <div class="card scroller">
    <table class="tbl">
      <thead>
        <tr>
          <th>{{ t('Name') }}</th>
          <th>{{ t('Kind') }}</th>
          <th class="trunc w-[45%]">{{ t('Location') }}</th>
          <th class="num">{{ t('Backups') }}</th>
          <th class="num">{{ t('Size') }}</th>
          <th class="num">{{ t('Jobs') }}</th>
          <th><span class="sr-only">{{ t('Actions') }}</span></th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="s in items" :key="s.id">
          <td class="font-semibold">{{ s.name }}</td>
          <td class="fit">
            <span class="badge status" :class="{ info: s.kind === 's3' }">{{ s.rclone_provider || kinds()[s.kind] }}</span>
          </td>
          <td class="trunc mono" :title="where(s)">{{ where(s) }}</td>
          <td class="mono num">{{ s.backups }}</td>
          <td class="mono num">{{ bytes(s.bytes) }}</td>
          <td class="mono num">{{ s.jobs }}</td>
          <td>
            <div class="acts">
              <button
                v-if="can('operate')"
                type="button"
                class="btn-icon"
                :disabled="testing === s.id"
                :title="t('Test destination')"
                :aria-label="t('Test destination')"
                @click="test(s)"
              >
                <PlugZap size="1.07rem" />
              </button>
              <template v-if="can('manage')">
                <button type="button" class="btn-icon" :title="t('Edit')" :aria-label="t('Edit')" @click="editing = s">
                  <Pencil size="1.07rem" />
                </button>
                <button
                  type="button"
                  class="btn-icon danger"
                  :title="t('Delete')"
                  :aria-label="t('Delete')"
                  @click="
                    remove(
                      `/storages/${s.id}`,
                      t('Delete the destination {name}? The files stored there are not touched.', { name: s.name }),
                      load,
                    )
                  "
                >
                  <Trash2 size="1.07rem" />
                </button>
              </template>
            </div>
          </td>
        </tr>
        <tr v-if="!items.length">
          <td class="empty" colspan="7">
            <LoadingNote v-if="loading" /><template v-else>{{
              error || t('No destination yet. A destination is where the backup files are kept.')
            }}</template>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
  <StorageDialog v-if="editing" :storage="editing" @close="editing = null" @saved="load" />
</template>
