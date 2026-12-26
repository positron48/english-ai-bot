import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import i18n from '../../i18n'
import GoogleButton from './GoogleButton.vue'
import type { loadGoogle } from './google'

const challenge = { client_id: 'web.apps.googleusercontent.com', nonce: 'test-nonce', state: 'test-state' }
const credential = 'synthetic-credential'
const approval = { status: 'approved', access_token: 'new-access', refresh_token: 'new-refresh' }
const proposal = { ticket: 'pending-ticket', email: 'learner@example.test' }
const access = 'header.' + btoa(JSON.stringify({ user_id: 7 })) + '.test'
const send = vi.fn<typeof fetch>()
const script = 'script[src="https://accounts.google.com/gsi/client"]'

type SDK = Awaited<ReturnType<typeof loadGoogle>>
function installGoogle() {
  const id = { initialize: vi.fn<SDK['initialize']>(), renderButton: vi.fn<SDK['renderButton']>() }
  Object.defineProperty(window, 'google', { configurable: true, value: { accounts: { id } } })
  return id
}
function show(link = false) {
  if (link) {
    localStorage.setItem('access_token', access)
    localStorage.setItem('refresh_token', 'original')
  }
  return mount(GoogleButton, { props: { link }, global: { plugins: [i18n] } })
}

enableAutoUnmount(afterEach)
beforeEach(() => {
  localStorage.clear()
  sessionStorage.clear()
  send.mockReset()
  vi.spyOn(globalThis, 'fetch').mockImplementation(send)
})
afterEach(() => {
  Reflect.deleteProperty(window, 'google')
  document.querySelector(script)?.remove()
  vi.restoreAllMocks()
})

describe('Google sign-in', () => {
  it('lets the parent fall back to Telegram without loading the SDK when disabled', async () => {
    send.mockResolvedValueOnce(Response.json({ client_id: '' }))
    const wrapper = show()
    await flushPromises()
    expect(wrapper.emitted('disabled')).toEqual([[]])
    expect(document.querySelector(script)).toBeNull()
    expect(send).toHaveBeenCalledTimes(1)
  })

  it('recovers from a blocked SDK with a fresh challenge', async () => {
    const retry = { ...challenge, nonce: 'retry-nonce', state: 'retry-state' }
    send.mockResolvedValueOnce(Response.json(challenge)).mockResolvedValueOnce(Response.json(retry))
      .mockResolvedValueOnce(Response.json(approval))
    const wrapper = show()
    await flushPromises()
    document.querySelector(script)!.dispatchEvent(new Event('error'))
    await flushPromises()
    expect(document.querySelector(script)).toBeNull()
    expect(wrapper.get('[role=alert] p').text()).toBe(i18n.global.t('welcome.auth.googleFailed'))
    const sdk = installGoogle()
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(wrapper.find('[role=alert]').exists()).toBe(false)
    const options = sdk.initialize.mock.calls[0][0]
    expect(options.nonce).toBe(retry.nonce)
    options.callback({ credential })
    await flushPromises()
    expect(JSON.parse(send.mock.calls[2][1]?.body as string)).toEqual({ credential, state: retry.state })
    expect(wrapper.emitted('signedIn')).toEqual([['new-access', 'new-refresh']])
  })

  it('passes the nonce to Google and submits the credential with state only once', async () => {
    const sdk = installGoogle()
    send.mockResolvedValueOnce(Response.json(challenge)).mockResolvedValueOnce(Response.json(approval))
    const wrapper = show()
    await flushPromises()
    const options = sdk.initialize.mock.calls[0][0]
    expect(options).toEqual({ client_id: challenge.client_id, nonce: challenge.nonce, callback: expect.any(Function) })
    expect(sdk.renderButton).toHaveBeenCalledWith(wrapper.get('.gis').element,
      expect.objectContaining({ locale: i18n.global.locale.value }))
    options.callback({ credential })
    options.callback({ credential })
    await flushPromises()
    expect(send.mock.calls.map(([url]) => url)).toEqual(['/auth/google/start', '/auth/google/verify'])
    expect(JSON.parse(send.mock.calls[1][1]?.body as string)).toEqual({ state: challenge.state, credential })
    expect(wrapper.emitted('signedIn')).toEqual([['new-access', 'new-refresh']])
    expect(wrapper.emitted('unlinked')).toBeUndefined()
    expect(localStorage.length).toBe(0)
    expect(sessionStorage.length).toBe(0)
  })

  it.each([false, true])('emits a proposal without registering or linking automatically (link=%s)', async link => {
    const sdk = installGoogle()
    send.mockResolvedValueOnce(Response.json(challenge)).mockResolvedValueOnce(Response.json({ status: 'unlinked', ...proposal }))
    const wrapper = show(link)
    await flushPromises()
    sdk.initialize.mock.calls[0][0].callback({ credential })
    await flushPromises()
    const prefix = link ? '/api/auth/google/' : '/auth/google/'
    expect(send.mock.calls.map(([url]) => url)).toEqual([prefix + 'start', prefix + 'verify'])
    for (const [, request] of send.mock.calls) {
      expect(request?.method).toBe('POST')
      expect(new Headers(request?.headers).get('Authorization')).toBe(link ? 'Bearer ' + access : null)
    }
    expect(wrapper.emitted('unlinked')).toEqual([[proposal]])
    expect(wrapper.emitted('signedIn')).toBeUndefined()
    expect(localStorage.length).toBe(link ? 2 : 0)
    expect(sessionStorage.length).toBe(0)
    expect(localStorage.getItem('access_token')).toBe(link ? access : null)
    expect(localStorage.getItem('refresh_token')).toBe(link ? 'original' : null)
    for (const secret of [challenge.state, challenge.nonce, credential, proposal.ticket]) {
      expect(wrapper.html() + location.href).not.toContain(secret)
    }
  })

  it.each([
    { status: 409, message: 'googleConflict' },
    { status: 200, message: 'googleFailed' },
  ])('never switches accounts on a conflict or unexpected approval while linking ($status)', async ({ status, message }) => {
    const sdk = installGoogle()
    send.mockResolvedValueOnce(Response.json(challenge))
      .mockResolvedValueOnce(Response.json(status === 200 ? approval : {}, { status }))
    const wrapper = show(true)
    await flushPromises()
    sdk.initialize.mock.calls[0][0].callback({ credential })
    await flushPromises()
    expect(wrapper.get('[role=alert] p').text()).toBe(i18n.global.t('welcome.auth.' + message))
    expect(wrapper.emitted('signedIn')).toBeUndefined()
    expect(wrapper.emitted('unlinked')).toBeUndefined()
    expect(localStorage.getItem('access_token')).toBe(access)
    expect(localStorage.getItem('refresh_token')).toBe('original')
  })

  it('ignores a stale Google callback after the dialog closes', async () => {
    const sdk = installGoogle()
    send.mockResolvedValueOnce(Response.json(challenge))
    const wrapper = show()
    await flushPromises()
    wrapper.unmount()
    sdk.initialize.mock.calls[0][0].callback({ credential })
    await flushPromises()
    expect(send).toHaveBeenCalledTimes(1)
    expect(wrapper.emitted('signedIn')).toBeUndefined()
    expect(wrapper.emitted('unlinked')).toBeUndefined()
  })

  it('discards the previous callback when retrying after an empty credential', async () => {
    const sdk = installGoogle()
    send.mockResolvedValueOnce(Response.json(challenge))
      .mockResolvedValueOnce(Response.json({ ...challenge, nonce: 'next-nonce', state: 'next-state' }))
      .mockResolvedValueOnce(Response.json(approval))
    const wrapper = show()
    await flushPromises()
    const first = sdk.initialize.mock.calls[0][0]
    first.callback({})
    await flushPromises()
    expect(send).toHaveBeenCalledTimes(1)
    await wrapper.get('[role=alert] button').trigger('click')
    await flushPromises()
    first.callback({ credential: 'stale-credential' })
    sdk.initialize.mock.calls[1][0].callback({ credential })
    await flushPromises()
    expect(send).toHaveBeenCalledTimes(3)
    expect(JSON.parse(send.mock.calls[2][1]?.body as string)).toEqual({ credential, state: 'next-state' })
    expect(wrapper.emitted('signedIn')).toEqual([['new-access', 'new-refresh']])
  })
})
