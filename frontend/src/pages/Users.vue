<script setup>
import { ref } from 'vue'
import { Pencil, Plus, Trash2 } from 'lucide-vue-next'
import { session } from '../api'
import { t } from '../i18n'
import { remove, useList } from '../list'
import { when } from '../util'
import UserDialog from '../components/dialogs/UserDialog.vue'
import LoadingNote from '../components/LoadingNote.vue'

const { items, loading, error, load } = useList('/users')
const editing = ref(null)
const roles = () => ({ admin: t('Administrator'), operator: t('Operator'), read: t('Read-only'), report: t('Report') })
</script>

<template>
  <div class="page-head">
    <h1 class="page-title">{{ t('Users') }}</h1>
    <button type="button" class="btn" @click="editing = {}"><Plus size="1.07rem" /> {{ t('New user') }}</button>
  </div>
  <div class="card scroller">
    <table class="tbl">
      <thead>
        <tr>
          <th>{{ t('Username') }}</th>
          <th>{{ t('Full name') }}</th>
          <th>{{ t('Role') }}</th>
          <th>{{ t('State') }}</th>
          <th>{{ t('Last sign-in') }}</th>
          <th>{{ t('Created') }}</th>
          <th><span class="sr-only">{{ t('Actions') }}</span></th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="u in items" :key="u.id">
          <td class="mono font-semibold">{{ u.username }}</td>
          <td>{{ u.full_name }}</td>
          <td class="fit">
            <span class="badge status" :class="{ info: u.role === 'admin' }">{{ roles()[u.role] }}</span>
          </td>
          <td class="fit">
            <span class="badge status" :class="u.enabled ? 'ok' : 'warn'">{{ u.enabled ? t('enabled') : t('disabled') }}</span>
          </td>
          <td v-if="u.last_login_at" class="mono">{{ when(u.last_login_at) }}</td>
          <td v-else class="text-fg-muted">{{ t('never') }}</td>
          <td class="mono">{{ when(u.created_at) }}</td>
          <td>
            <div class="acts">
              <button type="button" class="btn-icon" :title="t('Edit')" :aria-label="t('Edit')" @click="editing = u">
                <Pencil size="1.07rem" />
              </button>
              <button
                type="button"
                class="btn-icon danger"
                :disabled="u.id === session.user.id"
                :title="u.id === session.user.id ? t('You cannot delete your own user') : t('Delete')"
                :aria-label="t('Delete')"
                @click="remove(`/users/${u.id}`, t('Delete the user {name}?', { name: u.username }), load)"
              >
                <Trash2 size="1.07rem" />
              </button>
            </div>
          </td>
        </tr>
        <tr v-if="!items.length">
          <td class="empty" colspan="7"><LoadingNote v-if="loading" /><template v-else>{{ error }}</template></td>
        </tr>
      </tbody>
    </table>
  </div>
  <UserDialog v-if="editing" :user="editing" @close="editing = null" @saved="load" />
</template>
