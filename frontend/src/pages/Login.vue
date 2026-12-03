<script setup>
// The front door: the product's plate on the left, the sign-in form on the right. The panel's top edge is 10 % of
// the window below its top. Everything written sits inside the panel, so a theme may paint any wallpaper behind it.
import { nextTick, onMounted, ref } from 'vue'
import { CircleAlert, DatabaseBackup, Languages, LoaderCircle, LogIn, Palette } from 'lucide-vue-next'
import { api, session } from '../api'
import { lang, languages, setLang, t } from '../i18n'
import { setSurface, setTheme, surface, theme, themes } from '../themes'
import { version } from '../util'
import MenuButton from '../components/MenuButton.vue'

const username = ref('')
const password = ref('')
const error = ref('')
const busy = ref(false)
const pass = ref(null)

async function signIn() {
  busy.value = true
  error.value = ''
  try {
    session.user = await api('POST', '/auth/login', { username: username.value, password: password.value })
  } catch (e) {
    error.value = e.message
    password.value = ''
    nextTick(() => pass.value?.focus()) // the refused password was cleared: type it again
  } finally {
    busy.value = false
  }
}

// what the server says about itself before anyone signs in (it answers 503 with the same fields when unhealthy)
const health = ref(null)
onMounted(async () => {
  try {
    health.value = await (await fetch('/api/health')).json()
  } catch {
    // no answer: the page shows no version and the sign-in itself will tell
  }
})

// the shelf of the plate: 48 slots, the stored ones lit and the newest in the marker colour (an ornament, not data)
const slots = 48
const stored = (n) => n <= 29 && ![7, 16, 22].includes(n)
</script>

<template>
  <main class="flex min-h-screen flex-col items-center px-4 pt-[10vh] pb-8">
    <div class="door">
      <section class="plate on-bar">
        <div class="flex items-center gap-3.5">
          <span class="mark"><DatabaseBackup size="1.71rem" aria-hidden="true" /></span>
          <h1 class="text-[1.45rem] leading-none font-semibold tracking-[0.02em]">go-webbackup</h1>
        </div>
        <p class="mt-10 text-[1.9rem] leading-[1.12] font-semibold tracking-[-0.015em] min-[60rem]:whitespace-nowrap">
          {{ t('Database backup console') }}
        </p>
        <p class="mt-4 max-w-[27rem] text-[1.05rem] text-on-header-muted">
          {{ t('Backups of MySQL, MariaDB and PostgreSQL to S3, a local directory or any rclone remote.') }}
        </p>
        <div class="shelf" aria-hidden="true">
          <i v-for="n in slots" :key="n" :class="{ on: stored(n), new: n === 29 }" :style="{ '--n': n }" />
        </div>
      </section>

      <form class="flex flex-col bg-surface" :aria-busy="busy" @submit.prevent="signIn">
        <div class="flex-1 space-y-4 px-9 pt-9 pb-8">
          <h2 class="mb-5 text-[1.4rem] font-semibold text-fg-strong">{{ t('Sign in') }}</h2>
          <p v-if="health?.status === 'unhealthy'" class="note warn">{{ t('The server reports a problem. Signing in may fail.') }}</p>
          <p v-if="error" id="signin-error" class="note err flex items-start gap-2" role="alert">
            <CircleAlert size="1.21rem" class="mt-0.5 shrink-0 text-err" aria-hidden="true" />
            <span>{{ error }}</span>
          </p>
          <label class="block">
            <span class="lbl">{{ t('Username') }}</span>
            <input
              v-model.trim="username"
              class="inp login-inp"
              autocomplete="username"
              autocapitalize="none"
              spellcheck="false"
              autofocus
              required
              :aria-invalid="!!error"
              :aria-describedby="error ? 'signin-error' : null"
            />
          </label>
          <label class="block">
            <span class="lbl">{{ t('Password') }}</span>
            <input
              ref="pass"
              v-model="password"
              type="password"
              class="inp login-inp"
              autocomplete="current-password"
              required
              :aria-invalid="!!error"
              :aria-describedby="error ? 'signin-error' : null"
            />
          </label>
          <button type="submit" class="btn login-inp w-full" :disabled="busy">
            <LoaderCircle v-if="busy" size="1.21rem" class="spin" aria-hidden="true" />
            <LogIn v-else size="1.21rem" aria-hidden="true" />
            {{ busy ? t('Please wait…') : t('Sign in') }}
          </button>
        </div>
        <div class="flex flex-wrap items-center gap-2 border-t border-line bg-surface-2 px-9 py-3">
          <MenuButton
            class="btn-icon"
            :label="t('Language')"
            :groups="[{ label: t('Language'), value: lang, set: setLang, items: languages.map(([id, name]) => ({ id, name })) }]"
          >
            <Languages size="1.21rem" aria-hidden="true" />
          </MenuButton>
          <MenuButton
            class="btn-icon"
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
            <Palette size="1.21rem" aria-hidden="true" />
          </MenuButton>
          <span v-if="health?.version" class="mono ml-auto text-[0.86rem] text-fg-muted">
            <span class="sr-only">{{ t('Version') }}</span> {{ version(health.version) }}
          </span>
        </div>
      </form>
    </div>
  </main>
</template>

<style scoped>
.door {
  display: grid;
  width: 64rem;
  max-width: 100%;
  overflow: hidden;
  border: 1px solid var(--color-line-strong);
  border-top: 3px solid var(--color-header-bar);
  border-radius: var(--radius);
  box-shadow:
    0 0.25rem 0.75rem rgba(0, 0, 0, 0.12),
    0 1.75rem 4.5rem rgba(0, 0, 0, 0.28);
}
@media (min-width: 60rem) {
  .door {
    grid-template-columns: 1fr 28rem;
  }
}
.plate {
  display: flex;
  flex-direction: column;
  min-height: 31rem;
  padding: 2.5rem 2.75rem 2.25rem;
  color: var(--color-on-header);
  background: var(--color-header);
}
.mark {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2.9rem;
  height: 2.9rem;
  color: var(--color-header-bar);
  border: 1px solid var(--color-header-bar);
  border-radius: var(--radius);
}
.shelf {
  display: grid;
  grid-template-columns: repeat(16, 1fr);
  gap: 0.3rem;
  margin-top: auto;
  padding-top: 2.5rem;
}
.shelf i {
  aspect-ratio: 1.9;
  border: 1px solid color-mix(in srgb, var(--color-on-header) 28%, transparent);
}
.shelf i.on {
  background: color-mix(in srgb, var(--color-on-header) 30%, transparent);
  animation: slot-in 0.3s ease-out backwards;
  animation-delay: calc(0.25s + var(--n) * 22ms);
}
.shelf i.new {
  background: var(--color-header-bar);
  border-color: var(--color-header-bar);
}
.login-inp {
  min-height: 2.75rem;
}
@keyframes slot-in {
  from {
    background: transparent;
  }
}
</style>
