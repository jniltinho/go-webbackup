<script setup>
// The shell: header, role-filtered navigation, the page. Signed out, it is the sign-in page.
import { computed, ref, watch } from 'vue'
import { RouterLink, RouterView, useRouter } from 'vue-router'
import {
  Archive,
  CalendarClock,
  ChevronDown,
  CircleUserRound,
  DatabaseBackup,
  HardDrive,
  History,
  Info,
  KeyRound,
  Languages,
  LayoutDashboard,
  LogOut,
  Palette,
  ScrollText,
  Server,
  Settings,
  Users,
} from 'lucide-vue-next'
import { api, brand, can, session } from './api'
import { cancelDialogs } from './dialogs'
import { lang, languages, setLang, t } from './i18n'
import { setSurface, setTheme, surface, theme, themes } from './themes'
import { version } from './util'
import Login from './pages/Login.vue'
import MenuButton from './components/MenuButton.vue'
import PanelDialogs from './components/PanelDialogs.vue'
import Toasts from './components/Toasts.vue'
import AboutDialog from './components/dialogs/AboutDialog.vue'
import ChangePasswordDialog from './components/dialogs/ChangePasswordDialog.vue'

const router = useRouter()
const dialog = ref('') // 'password' | 'about'
const main = ref(null)

const nav = computed(() =>
  [
    ['/', t('Dashboard'), LayoutDashboard, 'activity'],
    ['/servers', t('Servers'), Server, 'config'],
    ['/storage', t('Storage'), HardDrive, 'config'],
    ['/jobs', t('Jobs'), CalendarClock, 'config'],
    ['/runs', t('Runs'), History, 'activity'],
    ['/backups', t('Backups'), Archive, 'activity'],
    ['/audit', t('Audit'), ScrollText, 'audit'],
    ['/users', t('Users'), Users, 'admin'],
    ['/settings', t('Settings'), Settings, 'admin'],
  ].filter((n) => can(n[3])),
)
const roleName = computed(
  () => ({ admin: t('Administrator'), operator: t('Operator'), read: t('Read-only'), report: t('Report') })[session.user?.role],
)

// signed out (here or by the server): nothing of the old session stays on screen
watch(
  () => session.user,
  (u) => {
    // the page in the address bar may not be for this role; judged once the router knows that page (its first
    // navigation waits for the session, so until then the current route has no permission to check)
    if (u) return router.isReady().then(() => can(router.currentRoute.value.meta.perm) || router.replace('/'))
    cancelDialogs()
    dialog.value = ''
  },
)
async function signOut() {
  try {
    await api('POST', '/auth/logout')
  } catch {
    // already signed out
  }
  session.user = null
}
</script>

<template>
  <template v-if="session.ready">
    <Login v-if="!session.user" />
    <div v-else class="grid h-screen grid-cols-[15rem_minmax(0,1fr)] grid-rows-[3.5rem_minmax(0,1fr)]">
      <header class="shell-head on-bar col-span-2">
        <button type="button" class="skip" @click="main.focus()">{{ t('Skip to content') }}</button>
        <DatabaseBackup size="1.57rem" class="text-header-bar" aria-hidden="true" />
        <span class="text-[1.1rem] font-semibold tracking-[0.04em]">{{ brand.name }}</span>
        <span class="flex-1" />
        <MenuButton
          class="btn-bar"
          :label="t('Language')"
          :groups="[{ label: t('Language'), value: lang, set: setLang, items: languages.map(([id, name]) => ({ id, name })) }]"
        >
          <Languages size="1.29rem" aria-hidden="true" />
        </MenuButton>
        <MenuButton
          class="btn-bar"
          :label="t('Theme')"
          :groups="[
            { label: t('Theme'), value: theme, set: setTheme, items: themes.map((th) => ({ id: th.id, name: th.name, swatch: true })) },
            {
              label: t('Surface'),
              value: surface,
              set: setSurface,
              items: [
                { id: 'flat', name: t('Flat') },
                { id: 'volume', name: t('With volume') },
              ],
            },
          ]"
        >
          <Palette size="1.29rem" aria-hidden="true" />
        </MenuButton>
        <span class="mx-2 h-6 w-px bg-on-header-muted/40" aria-hidden="true" />
        <!-- who is signed in, and behind it what belongs to the account: one button, not a row of icons -->
        <MenuButton
          class="btn-user"
          :label="t('Account')"
          :groups="[
            {
              label: session.user.username,
              items: [
                { id: 'password', name: t('Change password'), icon: KeyRound, run: () => (dialog = 'password') },
                { id: 'about', name: t('About'), icon: Info, run: () => (dialog = 'about') },
              ],
            },
            { label: t('Sign out'), head: false, items: [{ id: 'out', name: t('Sign out'), icon: LogOut, run: signOut }] },
          ]"
        >
          <CircleUserRound size="1.6rem" class="text-on-header-muted" aria-hidden="true" />
          <span>
            <span class="block font-semibold">{{ session.user.full_name || session.user.username }}</span>
            <span class="block text-[0.86rem] text-on-header-muted">{{ roleName }}</span>
          </span>
          <ChevronDown size="1rem" class="text-on-header-muted" aria-hidden="true" />
        </MenuButton>
      </header>
      <div class="shell-nav on-bar">
        <nav class="flex-1 overflow-y-auto py-3" :aria-label="t('Main')">
          <RouterLink v-for="[to, label, icon] in nav" :key="to" :to="to" class="navlink" active-class="" exact-active-class="on">
            <component :is="icon" size="1.21rem" aria-hidden="true" /> {{ label }}
          </RouterLink>
        </nav>
        <p class="mono border-t border-on-nav/25 px-4 py-2.5 text-[0.86rem]">
          <span class="sr-only">{{ t('Version') }}</span> {{ version(session.user.version) }}
        </p>
      </div>
      <!-- the page area never scrolls: a page is a column that fits it and scrolls inside its cards (style.css, .page) -->
      <main ref="main" tabindex="-1" class="overflow-hidden bg-page px-6 py-5 outline-none">
        <!-- a page leaves fading and the next one comes in rising a little, as in ad-manager -->
        <RouterView v-slot="{ Component, route }">
          <Transition name="page" mode="out-in">
            <!-- keyed wrapper: a page may have more than one root element -->
            <div :key="route.path" class="page">
              <component :is="Component" />
            </div>
          </Transition>
        </RouterView>
      </main>
    </div>
    <ChangePasswordDialog v-if="dialog === 'password'" @close="dialog = ''" />
    <AboutDialog v-if="dialog === 'about'" @close="dialog = ''" />
  </template>
  <PanelDialogs />
  <Toasts />
</template>

<style scoped>
.shell-head {
  display: flex;
  align-items: center;
  gap: 0.75rem;
  padding: 0 0.5rem 0 1.1rem;
  color: var(--color-on-header);
  /* the colour only: the volume style (style.css) lays its gradient over it */
  background-color: var(--color-header);
  border-bottom: 3px solid var(--color-header-bar);
}
/* shown only to the keyboard: the first Tab stop jumps over the bar and the navigation */
.skip {
  position: absolute;
  left: -100rem;
  padding: 0.4rem 0.8rem;
  color: var(--color-on-header);
  background: var(--color-header);
  font-weight: 600;
}
.skip:focus-visible {
  left: 0.6rem;
  z-index: 1;
}
.shell-nav {
  display: flex;
  flex-direction: column;
  min-height: 0;
  color: var(--color-on-nav);
  background-color: var(--color-nav);
  border-right: 1px solid var(--color-line);
}
.navlink {
  display: flex;
  align-items: center;
  gap: 0.75rem;
  min-height: 2.75rem;
  padding: 0 1.1rem;
  border-left: 3px solid transparent;
  color: var(--color-on-nav);
  font-weight: 500;
  text-decoration: none;
}
.navlink:hover {
  color: var(--color-on-header);
  border-left-color: var(--color-header-bar);
}
.navlink.on {
  color: var(--color-on-nav-active);
  background: var(--color-nav-active);
  border-left-color: var(--color-header-bar);
  font-weight: 600;
}
/* the ring is drawn inside the link, with the bar's colour under it so it also shows on the selected item */
.navlink:focus-visible {
  outline-offset: -3px;
  box-shadow: inset 0 0 0 5px var(--color-nav);
}
</style>
