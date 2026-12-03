import { createApp } from 'vue'
import { createRouter, createWebHistory } from 'vue-router'
import './style.css'
import './themes'
import App from './App.vue'
import { can, loaded, session } from './api'
import { t } from './i18n'

// path, title, permission (the server's matrix, sent with the session), component
const pages = [
  ['/', 'Dashboard', 'activity', () => import('./pages/Dashboard.vue')],
  ['/servers', 'Servers', 'config', () => import('./pages/Servers.vue')],
  ['/storage', 'Storage', 'config', () => import('./pages/Storage.vue')],
  ['/jobs', 'Jobs', 'config', () => import('./pages/Jobs.vue')],
  ['/runs', 'Runs', 'activity', () => import('./pages/Runs.vue')],
  ['/backups', 'Backups', 'activity', () => import('./pages/Backups.vue')],
  ['/audit', 'Audit', 'audit', () => import('./pages/Audit.vue')],
  ['/users', 'Users', 'admin', () => import('./pages/Users.vue')],
  ['/settings', 'Settings', 'admin', () => import('./pages/Settings.vue')],
]

const router = createRouter({
  history: createWebHistory(),
  routes: [
    ...pages.map(([path, title, perm, component]) => ({ path, component, meta: { title, perm } })),
    { path: '/:p(.*)*', redirect: '/' },
  ],
})
// a page the role cannot open goes to the dashboard (the server refuses its data anyway)
router.beforeEach(async (to) => {
  await loaded
  return !session.user || can(to.meta.perm) || '/'
})
router.afterEach((to) => (document.title = `${t(to.meta.title || '')} · go-webbackup`))

createApp(App).use(router).mount('#app')
