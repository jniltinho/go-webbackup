// The screens of docs/screenshots, taken from the demo (docker/demo/compose.yaml, filled by scripts/demo-seed.sh)
// with the Chrome installed on this machine, at 1600 x 900 and twice the density.
//
//   node tests/visual/docs-shots.mjs ../docs/screenshots [theme]        (default theme: steel)
//
// URL, DEMO_USER and DEMO_PASSWORD may be given in the environment; the defaults are the demo's.
import { mkdirSync } from 'node:fs'
import { chromium } from 'playwright-core'

const out = process.argv[2] || 'docs-shots'
const main = process.argv[3] || 'steel'
const URL = process.env.URL || 'http://127.0.0.1:8090'
const USER = process.env.DEMO_USER || 'admin'
const PASSWORD = process.env.DEMO_PASSWORD || 'demo-admin-2026'
mkdirSync(out, { recursive: true })

const browser = await chromium.launch({ channel: 'chrome' })
const ctx = await browser.newContext({ viewport: { width: 1600, height: 900 }, deviceScaleFactor: 2, locale: 'en-US', timezoneId: 'UTC' })
const page = await ctx.newPage()
const settle = () => page.waitForTimeout(700) // the page transition and the first poll
const shot = async (name) => {
  await settle()
  await page.screenshot({ path: `${out}/${name}.png` })
  console.log(name)
}
const open = async (path) => {
  await page.goto(URL + path, { waitUntil: 'networkidle' })
  await settle()
}
// theme, language and surface are the browser's choices: set before the page loads
const look = (theme, lang = 'en') =>
  ctx.addInitScript(
    ([t, l]) => {
      localStorage.setItem('webbackup.theme', t)
      localStorage.setItem('webbackup.lang', l)
      localStorage.removeItem('webbackup.surface')
    },
    [theme, lang],
  )
const button = (name) => page.getByRole('button', { name, exact: true })
const close = async () => {
  await page.keyboard.press('Escape')
  await page.waitForTimeout(300)
}

try {
  await look(main)
  await open('/')
  await shot('01-login')
  await page.locator('input[autocomplete="username"]').fill(USER)
  await page.locator('input[autocomplete="current-password"]').fill(PASSWORD)
  await page.locator('button[type="submit"]').click()
  await page.waitForSelector('.navlink')

  await open('/')
  await shot('02-dashboard')

  await open('/servers')
  await shot('03-servers')
  await button('New server').click()
  const server = page.locator('dialog[open]')
  await server.locator('input').nth(0).fill('db-orders-02')
  await server.locator('input.mono').nth(0).fill('db02.example.com')
  await shot('04-new-server')
  await close()

  await open('/storage')
  await shot('05-storage')
  await button('New destination').click()
  const dest = page.locator('dialog[open]')
  await dest.locator('input').nth(0).fill('offsite-sftp')
  await dest.locator('select').nth(0).selectOption('rclone')
  await page.waitForTimeout(600) // the catalog of providers
  await dest
    .locator('select')
    .nth(1)
    .selectOption('sftp')
    .catch(() => {})
  await shot('06-new-destination')
  await close()

  await open('/jobs')
  await shot('07-jobs')
  // the whole form in one picture needs a taller window
  await page.setViewportSize({ width: 1600, height: 1160 })
  await button('New job').click()
  const job = page.locator('dialog[open]')
  await job.locator('input').nth(0).fill('orders-nightly')
  await job.locator('select').nth(0).selectOption({ label: 'db-maria-01' })
  await job.locator('select').nth(1).selectOption({ label: 's3-offsite' })
  await shot('08-new-job')
  await close()
  await page.setViewportSize({ width: 1600, height: 900 })

  // a run in progress, drawn from a fixture: the demo's databases are dumped in a second or two, too fast to catch
  const running = {
    id: 99,
    job_id: 4,
    job_name: 'mysql-all-weekly',
    server_name: 'db-mysql-01',
    trigger: 'schedule',
    status: 'running',
    ok_count: 1,
    fail_count: 0,
    bytes: 0,
    error: '',
    created_by: '',
  }
  const at = () => new Date(Date.now() - 47000).toISOString()
  const patch = (url, change) =>
    page.route(url, async (route) => {
      const res = await route.fetch()
      await route.fulfill({ response: res, json: change(await res.json()) })
    })
  await patch('**/api/jobs', (jobs) =>
    jobs.map((j) =>
      j.id !== running.job_id
        ? j
        : {
            ...j,
            active: true,
            last_run: { ...running, created_at: at(), started_at: at() },
            progress: { done: 1, total: 3, current: 'inventory', bytes: 18400000 },
          },
    ),
  )
  await patch('**/api/runs?*', (runs) => ({
    ...runs,
    items: [{ ...running, created_at: at(), started_at: at() }, ...runs.items],
  }))
  // the live row says more than the others: Full HD shows it with every name whole
  await page.setViewportSize({ width: 1920, height: 1080 })
  await open('/jobs')
  await page.waitForSelector('tr.live .meter')
  await shot('09-job-running')
  await page.unrouteAll({ behavior: 'wait' })
  await page.setViewportSize({ width: 1600, height: 900 })

  // a fresh page: no toast from the lists above
  await open('/jobs')
  await page.locator('tr', { hasText: 'reports-monthly' }).last().getByRole('button', { name: 'Details and log' }).click()
  await page.waitForSelector('dialog[open]')
  await shot('10-run-detail')
  await close()

  await open('/backups')
  await shot('11-backups')

  await open('/audit')
  await shot('12-audit')
  await page.getByRole('button', { name: 'Details', exact: true }).nth(3).click()
  await page.waitForSelector('dialog[open]')
  await shot('13-audit-entry')
  await close()

  await open('/users')
  await shot('14-users')
  await open('/settings')
  await shot('15-settings')
  await open('/settings?tab=mail')
  await shot('16-settings-mail')

  await open('/')
  await button('Theme').click()
  await shot('17-themes')
  await close()

  for (const [name, theme, lang, path] of [
    ['18-portuguese', main, 'pt-BR', '/jobs'],
    ['19-theme-windows-xp', 'windows-xp', 'en', '/jobs'],
    ['20-theme-macos-dark', 'macos-dark', 'en', '/'],
    ['21-theme-matrix', 'matrix', 'en', '/backups'],
    ['22-theme-windows-98', 'windows-98', 'en', '/servers'],
  ]) {
    await look(theme, lang)
    await open(path)
    await shot(name)
  }
} finally {
  await browser.close()
}
