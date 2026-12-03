<script setup>
import { ref } from 'vue'
import { Pencil, PlugZap, Plus, Trash2 } from 'lucide-vue-next'
import { api, can } from '../api'
import { showAlert } from '../dialogs'
import { t } from '../i18n'
import { act, remove, useList } from '../list'
import { toast } from '../toasts'
import ServerDialog from '../components/dialogs/ServerDialog.vue'
import LoadingNote from '../components/LoadingNote.vue'

const { items, loading, error, load } = useList('/servers')
const editing = ref(null) // the server in the dialog, {} for a new one
const testing = ref(0)

const engines = () => ({ mysql: 'MySQL / MariaDB', postgres: 'PostgreSQL' })
const tls = () => ({
  default: t('Client default'),
  disable: t('Disabled'),
  require: t('Required'),
  verify: t('Required, certificate verified'),
})

async function test(s) {
  testing.value = s.id
  const res = await act(() => api('POST', `/servers/${s.id}/test`))
  testing.value = 0
  if (!res) return
  toast.success(t('{name}: connected, {version}', { name: s.name, version: res.version }))
  if (res.host_key_new) {
    await showAlert(
      t('The SSH host key was recorded. Compare this fingerprint with the server before trusting it:') + '\n\n' + res.ssh_fingerprint,
      {
        title: t('SSH host key'),
      },
    )
    load()
  }
}
</script>

<template>
  <div class="page-head">
    <h1 class="page-title">{{ t('Servers') }}</h1>
    <button v-if="can('manage')" type="button" class="btn" @click="editing = {}"><Plus size="1.07rem" /> {{ t('New server') }}</button>
  </div>
  <div class="card scroller">
    <table class="tbl">
      <thead>
        <tr>
          <th>{{ t('Name') }}</th>
          <th>{{ t('Engine') }}</th>
          <th class="trunc w-[45%]">{{ t('Database address') }}</th>
          <th>{{ t('Access') }}</th>
          <th>{{ t('Encryption') }}</th>
          <th class="num">{{ t('Jobs') }}</th>
          <th><span class="sr-only">{{ t('Actions') }}</span></th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="s in items" :key="s.id">
          <td class="font-semibold">{{ s.name }}</td>
          <td>{{ engines()[s.engine] }}</td>
          <td class="trunc mono" :title="`${s.db_user}@${s.host}:${s.port}`">{{ s.db_user }}@{{ s.host }}:{{ s.port }}</td>
          <td>
            <span v-if="s.mode === 'ssh'" class="badge status info">SSH</span>
            <span v-else class="badge status">{{ t('Direct') }}</span>
            <span v-if="s.mode === 'ssh'" class="mono ml-2">{{ s.ssh_user }}@{{ s.ssh_host }}:{{ s.ssh_port }}</span>
            <span v-if="s.mode === 'ssh' && !s.ssh_fingerprint" class="badge warn ml-2">{{ t('not tested') }}</span>
          </td>
          <td>{{ tls()[s.tls] }}</td>
          <td class="mono num">{{ s.jobs }}</td>
          <td>
            <div class="acts">
              <button
                v-if="can('operate')"
                type="button"
                class="btn-icon"
                :disabled="testing === s.id"
                :title="t('Test connection')"
                :aria-label="t('Test connection')"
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
                  @click="remove(`/servers/${s.id}`, t('Delete the server {name}?', { name: s.name }), load)"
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
              error || t('No server yet. A server is a database host to back up.')
            }}</template>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
  <ServerDialog v-if="editing" :server="editing" @close="editing = null" @saved="load" />
</template>
