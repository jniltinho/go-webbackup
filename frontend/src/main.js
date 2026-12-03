import { createApp, watchEffect } from 'vue'
import { createRouter, createWebHistory } from 'vue-router'
import './index.css'
import './themes'
import App from './App.vue'
import { brand, can, loaded, session } from './api'
import { t } from './i18n'

// path, title, permission (the server's matrix, sent with the session), component
const pages = [
  ['/', 'Dashboard', 'activity', () => import('./pages/Dashboard.vue')],
  ['/servers', 'Servers', 'config', () => import('./pages/Servers.vue')],
  ['/storage', 'Storage', 'config', () => import('./pages/Storage.vue')],
  // jobs and their runs are one screen; a role without 'config' sees the runs alone
  ['/jobs', 'Jobs', 'activity', () => import('./pages/Activity.vue')],
  ['/backups', 'Backups', 'activity', () => import('./pages/Backups.vue')],
  ['/audit', 'Audit', 'audit', () => import('./pages/Audit.vue')],
  ['/users', 'Users', 'admin', () => import('./pages/Users.vue')],
  ['/settings', 'Settings', 'admin', () => import('./pages/Settings.vue')],
]

const router = createRouter({
  history: createWebHistory(),
  routes: [
    ...pages.map(([path, title, perm, component]) => ({ path, component, meta: { title, perm } })),
    { path: '/runs', redirect: '/jobs' }, // the address the runs had
    { path: '/:p(.*)*', redirect: '/' },
  ],
})
// a page the role cannot open goes to the dashboard (the server refuses its data anyway)
router.beforeEach(async (to) => {
  await loaded
  return !session.user || can(to.meta.perm) || '/'
})
// the tab's title follows the page, the language and the console's name
watchEffect(() => (document.title = `${t(router.currentRoute.value.meta.title || '')} · ${brand.name}`))

createApp(App).use(router).mount('#app')
