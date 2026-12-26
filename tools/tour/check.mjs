// Run after npm run build, using the Playwright install from capture.mjs.
// Tests the compiled UI with synthetic sessions. Never contacts Telegram or Google.
import { strict as assert } from 'node:assert'
import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'
import { join } from 'node:path'

const webapp = fileURLToPath(new URL('../../webapp', import.meta.url))
const require = createRequire(join(webapp, 'package.json'))
const { chromium } = require('playwright')
const { preview } = await import(require.resolve('vite'))
const vite = await preview({
  root: webapp, build: { outDir: process.env.TOUR_DIST || 'dist' },
  preview: { host: '127.0.0.1', port: 5198, strictPort: true },
})
const origin = 'http://127.0.0.1:5198'
const previews = process.env.TOUR_PREVIEWS
const url = origin + '/app/'
const token = user_id => 'tour.' + btoa(JSON.stringify({ user_id })) + '.test'
const session = { success: true, access_token: token(22), refresh_token: 'refresh' }
const newSession = { success: true, access_token: token(33), refresh_token: 'new-refresh' }
const gisUrl = 'https://accounts.google.com/gsi/client'
const challenge = { client_id: 'web.apps.googleusercontent.com', nonce: 'login-nonce', state: 'login-state' }
const proposal = { status: 'unlinked', email: 'learner@example.test', ticket: 'login-ticket' }
const telegram = { telegram_id: 5400012345, telegram_username: 'learner' }
function mockGoogle(clientID) {
  let signIn
  window.google = { accounts: { id: {
    initialize({ client_id, nonce, callback }) {
      if (client_id !== clientID || !nonce) throw new Error('Invalid Google initialization')
      signIn = () => callback({ credential: 'synthetic.' + nonce })
    },
    renderButton(el, opts) {
      const button = document.createElement('button')
      button.type = 'button'
      button.lang = opts.locale
      button.textContent = 'Google'
      button.onclick = signIn
      el.replaceChildren(button)
    },
  } } }
}
const course = { code: 'es_ru', title: 'Español', is_current: true, target_language: 'es' }
const dashboard = {
  new_count: 0, learning_count: 0, review_count: 0, due_count: 0, available_for_training: 0,
  grammar_stats: { confirmed_level: '', passed_chapters: 0, hide_placement_test_button: false },
}
const fixtures = {
  '/api/access/me': { categories: [], permissions: [] },
  '/api/dashboard': dashboard,
  '/api/me': { id: 22 },
  '/api/courses': { courses: [course] },
  '/api/linglow/stats': { streak: { current_days: 0 } },
  '/api/settings': { settings: {}, learning: { target_lang: 'es', native_lang: 'ru', target_lang_name_ru: 'испанский', target_lang_name_en: 'Spanish' } },
  '/api/overview/dashboard': { dashboard, progress: { course, summary: { attempt_count: 0, attempted_items: 0, mastered_items: 0, progress_percent: 0 } } },
  '/auth/browser/start': { code: '0342', secret: 'private-test', url: 'https://t.me/linglow_bot?start=login_test', expires_in: 300 },
  '/auth/browser/cancel': { status: 'cancelled' },
  '/auth/request_otp': { success: true, user_id: 22 },
  '/auth/otp': session,
  '/auth/telegram': session,
  '/auth/google/start': { client_id: '' },
}
const failures = []
let browser
async function open(locale, width, launch = false) {
  const context = await browser.newContext({ locale, viewport: { width, height: 840 }, serviceWorkers: 'block', reducedMotion: 'reduce' })
  const page = await context.newPage()
  page.setDefaultTimeout(7500)
  const calls = []
  page.on('pageerror', e => failures.push(e.message))
  page.on('console', m => { if (m.text().includes('[Vue warn]')) failures.push(m.text()) })
  const mock = { ...fixtures, '/auth/browser/poll': { status: 'pending' } }
  await page.route('**/*', route => {
    const req = route.request()
    const { origin: host, pathname } = new URL(req.url())
    if (req.url() === gisUrl) {
      calls.push(gisUrl)
      if (!mock['/auth/google/start'].client_id) failures.push('Loaded Google before opt-in')
      return route.fulfill({ contentType: 'application/javascript', body: `(${mockGoogle})('${challenge.client_id}')` })
    }
    if (host !== origin) return route.abort()
    calls.push(pathname)
    if (pathname.startsWith('/app/')) return route.continue()
    if (req.headers().authorization === 'Bearer ' + token(11)) failures.push('Previous account used: ' + pathname)
    if (pathname.startsWith('/api/auth/') && req.headers().authorization !== 'Bearer ' + token(mock['/api/me'].id)) {
      failures.push('Linking with the wrong account: ' + pathname)
    }
    if (pathname.includes('/auth/') && req.method() !== 'POST') failures.push('Expected POST: ' + pathname)
    if ((pathname.startsWith('/auth/browser/') || pathname.startsWith('/api/auth/telegram/')) && !pathname.endsWith('/start') &&
      !req.postData()?.includes('private-test')) failures.push('Missing browser secret')
    const result = mock[pathname]
    return result === false ? route.fulfill({ status: 401, json: {} }) : route.fulfill({ json: result || {} })
  })
  if (launch) await page.addInitScript(old => localStorage.setItem('access_token', old), token(11))
  if (launch === 'reject') mock['/auth/telegram'] = false
  await page.goto(url + (launch ? '#tgWebAppData=synthetic&tgWebAppVersion=7.1&tgWebAppPlatform=android' : ''))
  if (!launch) await page.locator('.intro').waitFor()
  return { page, calls, mock }
}
async function checkSession(page, expected) {
  assert.deepEqual(await page.evaluate(() => [localStorage.access_token, localStorage.refresh_token]),
    [expected.access_token, expected.refresh_token])
}
async function dashboardVisible(page, expected = session) {
  await page.locator('.first-steps').waitFor()
  await checkSession(page, expected)
  assert.match(await page.locator('.first-steps h2').innerText(), /mercado/)
  if (previews && page.viewportSize().width === 1200) {
    await page.evaluate(() => document.fonts.ready)
    await page.screenshot({ path: join(previews, 'first-steps.png') })
  }
}
async function guest(locale, width) {
  const { page, calls } = await open(locale, width)
  assert(!calls.some(path => path.endsWith('.mp4') || path.startsWith('/auth/') || path.startsWith('/api/')))
  assert.equal(await page.locator('html').getAttribute('lang'), locale)
  assert(await page.locator('header').evaluate(el => el.scrollWidth <= el.clientWidth))
  assert(await page.locator('.coast').evaluate(img => img.decode().then(() => true)))
  if (previews) {
    await page.evaluate(async () => {
      for (const img of document.images) img.loading = 'eager'
      await Promise.all([document.fonts.ready, ...Array.from(document.images, img => img.decode())])
    })
    await page.screenshot({ path: join(previews, locale + '-' + width + '.png'), fullPage: true })
  }
  if (width > 930) {
    await page.locator('nav a').first().click()
    await page.waitForFunction(() => window.scrollY > 0)
  }
  await page.locator('.switch button').first().click()
  await page.locator('.listen').click()
  await page.waitForFunction(() => document.querySelector('audio').currentTime > 0)
  for (const [i, choice] of [1, 0, 0].entries()) {
    await page.locator('.choices button').nth(choice).click()
    assert.equal(await page.locator('.choices .correct').count(), 1)
    if (i !== 2) await page.locator('.feedback .link').click()
  }
  assert.match(await page.locator('.links').innerText(), /2 \/ 3/)
  await page.locator('.switch button').last().click()
  assert.match(await page.locator('.phrase').innerText(), /photo/)
  for (let i = 0; i < 4; i++) {
    await page.locator('.tabs button').nth(i).click()
    await page.locator('.screenshot').click()
    await page.locator('dialog[open] img').evaluate(img => img.decode())
    await page.keyboard.press('Escape')
    await page.locator('dialog[open]').waitFor({ state: 'detached' })
  }
  await page.locator('header select').selectOption(locale === 'ru' ? 'en' : 'ru')
  const lang = locale === 'ru' ? 'en' : 'ru'
  await page.locator('.watch').click()
  await page.waitForFunction(() => document.querySelector('video')?.currentTime > 0)
  assert.match(await page.locator('video').getAttribute('src'), new RegExp(lang + '.mp4$'))
  await page.locator('.media-controls button[aria-pressed=false]').click()
  await page.waitForFunction(() => document.querySelector('video')?.currentTime > 0)
  assert.equal(await page.locator('video').evaluate(video => video.duration), 36)
  await page.locator('video').evaluate(video => { video.currentTime = 27 })
  await page.waitForFunction(() => document.querySelector('video').currentTime > 27)
  await page.keyboard.press('Escape')
  await page.locator('video').waitFor({ state: 'detached' })
  assert.equal(await page.evaluate(() => localStorage.getItem('locale')), lang)
  assert(!calls.some(path => path.startsWith('/api/')))
  await page.close()
}

async function googlePreview(page, name) {
  if (!previews || await page.locator('html').getAttribute('lang') !== 'ru') return
  await page.evaluate(() => document.fonts.ready)
  await page.screenshot({ path: join(previews, 'google-' + name + '-' + page.viewportSize().width + '.png') })
}
async function loginChoices(locale, width) {
  const test = await open(locale, width)
  const { page, calls, mock } = test
  assert(!calls.some(path => path === gisUrl || path.startsWith('/auth/') || path.startsWith('/api/')))
  assert.equal(await page.evaluate(() => typeof window.google?.accounts?.id), 'undefined')
  mock['/auth/google/start'] = challenge
  mock['/auth/google/verify'] = proposal
  mock['/auth/browser/poll'] = { status: 'approved', ...session }
  mock['/api/me'] = { id: 22, ...telegram, google_enabled: true, google_email: '' }
  await page.locator('.intro .action').click()
  await page.locator('.login-options button.telegram').waitFor()
  await page.getByRole('button', { name: 'Google', exact: true }).waitFor()
  assert.deepEqual(calls.filter(path => path === gisUrl || path.startsWith('/auth/')), ['/auth/google/start', gisUrl])
  await googlePreview(page, 'choices')
  return test
}
async function submit(page, button, path) {
  const [req] = await Promise.all([page.waitForRequest(origin + path), button.click()])
  return req.postDataJSON()
}
async function chooseGoogle({ page, calls, mock }, profile = false) {
  const path = profile ? '/api/auth/google/' : '/auth/google/'
  const { nonce, state } = mock[path + 'start']
  const body = await submit(page, page.getByRole('button', { name: 'Google', exact: true }), path + 'verify')
  assert.deepEqual(body, { state, credential: 'synthetic.' + nonce })
  if (profile || mock[path + 'verify'].status === 'approved') return
  await page.locator('.login-options .existing').waitFor()
  await page.locator('.login-options .create').waitFor()
  assert.equal(await page.locator('.login-options .address').innerText(), proposal.email)
  await googlePreview(page, 'existing')
  assert(!calls.some(path => path.endsWith('/create') || path.startsWith('/auth/browser/')))
  assert.equal(await page.evaluate(() => localStorage.getItem('access_token')), null)
}
async function linkedProfile(page, expected) {
  const methods = page.locator('.methods')
  await methods.getByText(proposal.email, { exact: true }).waitFor()
  await methods.getByText('@' + telegram.telegram_username + ' · ID ' + telegram.telegram_id).waitFor()
  assert.equal(await methods.locator('button').count(), 0)
  await checkSession(page, expected)
  await googlePreview(page, 'profile')
  await page.close()
}
async function confirmGoogle({ page, calls, mock }, ticket) {
  const confirm = page.locator('dialog[open] .confirm-google')
  await confirm.waitFor()
  assert.equal(new URL(page.url()).pathname, '/app/settings')
  const identities = await page.locator('dialog[open] .accounts').innerText()
  assert(identities.includes(proposal.email) && identities.includes(String(telegram.telegram_id)))
  assert(!calls.includes('/api/auth/google/link'))
  assert(!calls.includes('/auth/google/create'))
  assert(!await page.evaluate(ticket => JSON.stringify([location.href, localStorage, sessionStorage]).includes(ticket), ticket))
  await checkSession(page, session)
  await googlePreview(page, 'confirm')
  mock['/api/auth/google/link'] = { status: 'linked' }
  mock['/api/me'].google_email = proposal.email
  assert.deepEqual(await submit(page, confirm, '/api/auth/google/link'), { ticket })
  await confirm.waitFor({ state: 'hidden' })
  await linkedProfile(page, session)
}
async function linkTelegram({ page, calls, mock }) {
  mock['/api/auth/telegram/start'] = { ...fixtures['/auth/browser/start'], url: 'https://t.me/linglow_bot?start=link_test' }
  mock['/api/auth/telegram/poll'] = { status: 'confirm', ...telegram }
  await page.goto(url + 'settings')
  await page.locator('.connect-telegram').click()
  const identity = page.locator('.confirmation .identity')
  assert((await identity.innerText()).includes('@' + telegram.telegram_username))
  assert.equal(calls.filter(path => path === '/api/auth/telegram/poll').length, 1)
  await checkSession(page, newSession)
  mock['/api/auth/telegram/poll'] = { status: 'linked' }
  Object.assign(mock['/api/me'], telegram)
  const [req] = await Promise.all([
    page.waitForRequest(origin + '/api/auth/telegram/poll'),
    page.locator('.confirmation .action').click(),
  ])
  assert(req.postData().includes(String(telegram.telegram_id)))
  await identity.waitFor({ state: 'hidden' })
  await linkedProfile(page, newSession)
}
async function googleSignIn() {
  {
    const test = await loginChoices('en', 390)
    test.mock['/auth/google/verify'] = { status: 'approved', ...session }
    test.mock['/api/me'].google_email = proposal.email
    await chooseGoogle(test)
    await dashboardVisible(test.page)
    assert(!test.calls.includes('/auth/google/create'))
    assert(!test.calls.includes('/auth/browser/start'))
    await test.page.close()
  }
  {
    const test = await loginChoices('ru', 1100)
    await chooseGoogle(test)
    await test.page.locator('.login-options .existing').click()
    await test.page.locator('.challenge').waitFor()
    await confirmGoogle(test, proposal.ticket)
  }
  {
    const test = await loginChoices('en', 390)
    await chooseGoogle(test)
    test.mock['/auth/google/create'] = { status: 'approved', ...newSession }
    test.mock['/api/me'] = { id: 33, telegram_id: 0, google_enabled: true, google_email: proposal.email }
    const body = await submit(test.page, test.page.locator('.login-options .create'), '/auth/google/create')
    assert.deepEqual(body, { ticket: proposal.ticket })
    await dashboardVisible(test.page, newSession)
    await linkTelegram(test)
  }
  {
    const test = await loginChoices('ru', 390)
    await test.page.locator('.login-options button.telegram').click()
    await dashboardVisible(test.page)
    test.mock['/api/auth/google/start'] = { ...challenge, nonce: 'profile-nonce', state: 'profile-state' }
    test.mock['/api/auth/google/verify'] = { ...proposal, ticket: 'profile-ticket' }
    await test.page.goto(url + 'settings')
    await test.page.locator('.connect-google').click()
    await chooseGoogle(test, true)
    await confirmGoogle(test, 'profile-ticket')
  }
  {
    // Blocking third-party scripts must still leave Telegram available.
    const { page, calls, mock } = await open('en', 320)
    mock['/auth/google/start'] = challenge
    await page.route(gisUrl, route => route.abort())
    await page.locator('.intro .action').click()
    await page.locator('.google-button [role=alert]').waitFor()
    await page.locator('.login-options button.telegram').click()
    await page.locator('.challenge').waitFor()
    assert(!calls.includes('/auth/google/verify'))
    await page.close()
  }
}

try {
  browser = await chromium.launch({ channel: process.env.TOUR_BROWSER || 'chrome' })
  for (const [lang, width] of [['ru', 1440], ['en', 390], ['es', 320]]) await guest(lang, width)
  if (previews) await guest('ru', 390)
  console.log('Guest layouts, languages, trial lesson, gallery and bilingual video passed')
  {
    const { page, calls, mock } = await open('ru', 1200)
    await page.locator('.intro .action').click()
    await page.locator('.qr svg').waitFor()
    assert.equal(await page.locator('.number strong').innerText(), '0342')
    assert.equal(await page.locator('.challenge a').getAttribute('href'), mock['/auth/browser/start'].url)
    await page.mouse.wheel(0, 480)
    await Promise.all([page.waitForResponse('**/auth/browser/cancel'), page.keyboard.press('Escape')])
    assert.equal(await page.evaluate(() => window.scrollY), 0)
    assert(calls.includes('/auth/browser/cancel'))
    mock['/auth/browser/poll'] = { status: 'expired' }
    await page.locator('header .login').click()
    await page.locator('.sign-in [role=alert]').waitFor()
    mock['/auth/browser/poll'] = { status: 'approved', ...session }
    await page.locator('.sign-in .action').click()
    await dashboardVisible(page)
    await page.close()
  }
  {
    const { page } = await open('en', 390)
    await page.locator('header .login').click()
    await page.locator('.sign-in .link').click()
    await page.locator('.sign-in input').fill('@example')
    await page.locator('.sign-in .action').click()
    await page.locator('.digits').fill('012 345')
    await dashboardVisible(page)
    await page.close()
  }
  {
    const { page } = await open('ru', 850)
    await page.locator('header .login').click()
    await page.locator('.challenge').waitFor()
    const other = await page.context().newPage()
    await other.route('**/*', route => route.fulfill({ contentType: 'text/html', body: 'test' }))
    await other.goto(url)
    await other.evaluate(s => {
      localStorage.setItem('access_token', s.access_token)
      localStorage.setItem('refresh_token', s.refresh_token)
    }, session)
    await dashboardVisible(page)
    await page.close()
    await other.close()
  }
  for (const result of ['approved', 'reject']) {
    const { page, calls } = await open('ru', 390, result)
    if (result === 'approved') await dashboardVisible(page)
    else {
      await page.locator('.notice').waitFor()
      assert(!page.url().includes('tgWebAppData'))
      await page.reload()
      await page.locator('.notice').waitFor()
      assert(!calls.some(url => url.startsWith('/api/')))
      assert.equal(calls.filter(url => url === '/auth/telegram').length, 2)
    }
    assert(calls.includes('/auth/telegram'))
    await page.close()
  }
  console.log('Cancellation, expiry, retry, approval, OTP, second tab and Mini App account switching passed')
  await googleSignIn()
  assert.deepEqual(failures, [])
  console.log('Google sign-in, explicit signup, keeping Telegram progress and both profile links passed')
} finally {
  await browser?.close()
  await vite.close()
}
