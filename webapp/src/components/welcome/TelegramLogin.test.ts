import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import i18n from '../../i18n'
import TelegramLogin from './TelegramLogin.vue'

const challenge = { code: '0321', url: 'https://t.me/linglow_bot?start=login_public', secret: 'private-test', expires_in: 300 }
const approval = { status: 'approved', access_token: 'access', refresh_token: 'refresh' }
const send = vi.fn<typeof fetch>()
function json(data: unknown, status = 200) { return Response.json(data, { status }) }
function show(link = false) { return mount(TelegramLogin, { props: { link }, global: { plugins: [i18n] } }) }
function deferred() {
  let resolve!: (val: Response) => void
  const promise = new Promise<Response>(done => { resolve = done })
  return { promise, resolve }
}

enableAutoUnmount(afterEach)
beforeEach(() => {
  localStorage.clear()
  send.mockReset().mockResolvedValue(json({ status: 'cancelled' }))
  vi.spyOn(globalThis, 'fetch').mockImplementation(send)
  vi.useFakeTimers({ toFake: ['Date', 'setInterval', 'clearInterval'] })
})
afterEach(() => {
  vi.useRealTimers()
  vi.restoreAllMocks()
})

describe('Telegram sign-in', () => {
  it('keeps the secret out of the page and storage, and polls once at a time', async () => {
    const poll = deferred()
    send.mockResolvedValueOnce(json(challenge)).mockReturnValueOnce(poll.promise)
    const wrapper = show()
    await flushPromises()
    expect(wrapper.get('.number strong').text()).toBe('0321')
    expect(wrapper.get('.challenge a').attributes('href')).toBe(challenge.url)
    expect(wrapper.html() + JSON.stringify(localStorage) + JSON.stringify(sessionStorage)).not.toContain(challenge.secret)
    await vi.advanceTimersByTimeAsync(8000)
    expect(send).toHaveBeenCalledTimes(2)
    const [url, options] = send.mock.calls[1]
    expect(url).toBe('/auth/browser/poll')
    expect(options?.method).toBe('POST')
    expect((options?.body as FormData).get('secret')).toBe(challenge.secret)
    poll.resolve(json(approval))
    await flushPromises()
    await vi.advanceTimersByTimeAsync(3000)
    expect(wrapper.emitted('signedIn')).toEqual([['access', 'refresh']])
    expect(send).toHaveBeenCalledTimes(2)
  })

  it('cancels a late challenge when the dialog was already closed', async () => {
    const start = deferred()
    send.mockReturnValueOnce(start.promise)
    const wrapper = show()
    wrapper.unmount()
    start.resolve(json(challenge))
    await flushPromises()
    expect(send).toHaveBeenLastCalledWith('/auth/browser/cancel', expect.objectContaining({ keepalive: true }))
    expect((send.mock.calls[1][1]?.body as FormData).get('secret')).toBe(challenge.secret)
    expect(wrapper.emitted('signedIn')).toBeUndefined()
  })

  it('ignores a late confirmation after switching to OTP', async () => {
    const poll = deferred()
    send.mockResolvedValueOnce(json(challenge)).mockReturnValueOnce(poll.promise)
    const wrapper = show()
    await flushPromises()
    await vi.advanceTimersByTimeAsync(2000)
    await wrapper.get('.link').trigger('click')
    expect(send.mock.calls[2][0]).toBe('/auth/browser/cancel')
    poll.resolve(json(approval))
    await flushPromises()
    expect(wrapper.emitted('signedIn')).toBeUndefined()
    expect(wrapper.find('form').exists()).toBe(true)
  })

  it('expires on wall time when returning from Telegram after five minutes', async () => {
    send.mockResolvedValueOnce(json(challenge))
    const wrapper = show()
    await flushPromises()
    vi.setSystemTime(Date.now() + 301000)
    document.dispatchEvent(new Event('visibilitychange'))
    await flushPromises()
    expect(wrapper.find('.challenge').exists()).toBe(false)
    expect(wrapper.get('[role=alert]').text()).toBe(i18n.global.t('welcome.auth.expired'))
    expect(send.mock.calls[1][0]).toBe('/auth/browser/cancel')
  })

  it('supports a six-digit OTP with a leading zero when browser login is unavailable', async () => {
    send.mockResolvedValueOnce(json({}, 503)).mockResolvedValueOnce(json({ user_id: 23 })).mockResolvedValueOnce(json(approval))
    const wrapper = show()
    await flushPromises()
    await wrapper.get('.link').trigger('click')
    await wrapper.get('input').setValue('@example')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    await wrapper.get('.digits').setValue('012 345')
    await flushPromises()
    expect(send.mock.calls[2][1]?.body).toBe('user_id=23&code=012345')
    expect(wrapper.emitted('signedIn')).toEqual([['access', 'refresh']])
    expect(localStorage.getItem('access_token')).toBeNull()
  })
})

describe('Telegram profile linking', () => {
  const link = { ...challenge, url: 'https://t.me/linglow_bot?start=link_public' }
  const candidate = { status: 'confirm', telegram_id: 5400012345, telegram_username: 'my_profile' }
  const token = (id: number) => 'header.' + btoa(JSON.stringify({ user_id: id })) + '.test'
  beforeEach(() => {
    localStorage.setItem('access_token', token(7))
    localStorage.setItem('refresh_token', 'original')
  })

  it('previews the approved Telegram identity and waits for a single explicit browser confirmation', async () => {
    const result = deferred()
    send.mockResolvedValueOnce(json(link)).mockResolvedValueOnce(json(candidate)).mockReturnValueOnce(result.promise)
    const wrapper = show(true)
    await flushPromises()
    expect(send.mock.calls[0][0]).toBe('/api/auth/telegram/start')
    expect(wrapper.get('.challenge a').attributes('href')).toBe(link.url)
    expect(wrapper.find('.link').exists()).toBe(false)
    expect(wrapper.html()).not.toContain(link.secret)
    await vi.advanceTimersByTimeAsync(2000)
    await flushPromises()
    expect(wrapper.get('.identity').text()).toContain('@my_profile')
    expect(wrapper.get('.identity').text()).toContain('5400012345')
    expect(wrapper.find('.challenge').exists()).toBe(false)
    expect((send.mock.calls[1][1]?.body as FormData).has('confirm')).toBe(false)
    await vi.advanceTimersByTimeAsync(10000)
    document.dispatchEvent(new Event('visibilitychange'))
    expect(send).toHaveBeenCalledTimes(2)
    expect(wrapper.emitted('linked')).toBeUndefined()
    const confirm = wrapper.get('.confirmation button')
    await confirm.trigger('click')
    await confirm.trigger('click')
    expect(send).toHaveBeenCalledTimes(3)
    expect(send.mock.calls[2][0]).toBe('/api/auth/telegram/poll')
    const body = send.mock.calls[2][1]?.body as FormData
    expect(body.get('secret')).toBe(link.secret)
    expect(body.get('confirm')).toBe('5400012345')
    for (const [, options] of send.mock.calls) {
      expect(options?.method).toBe('POST')
      expect(new Headers(options?.headers).get('Authorization')).toBe('Bearer ' + token(7))
    }
    result.resolve(json({ status: 'linked' }))
    await flushPromises()
    await vi.advanceTimersByTimeAsync(4000)
    expect(send).toHaveBeenCalledTimes(3)
    expect(wrapper.emitted('linked')).toEqual([[]])
    expect(wrapper.emitted('signedIn')).toBeUndefined()
    expect(localStorage.getItem('access_token')).toBe(token(7))
    expect(localStorage.getItem('refresh_token')).toBe('original')
  })

  it('shows conflicts without signing in or offering OTP', async () => {
    send.mockResolvedValueOnce(json(link)).mockResolvedValueOnce(json(candidate)).mockResolvedValueOnce(json({}, 409))
    const wrapper = show(true)
    await flushPromises()
    await vi.advanceTimersByTimeAsync(2000)
    await wrapper.get('.confirmation button').trigger('click')
    await flushPromises()
    expect(send).toHaveBeenCalledTimes(3)
    expect(wrapper.get('[role=alert]').text()).toBe(i18n.global.t('welcome.auth.telegramConflict'))
    expect(wrapper.find('.link').exists()).toBe(false)
    expect(wrapper.emitted('linked')).toBeUndefined()
    expect(wrapper.emitted('signedIn')).toBeUndefined()
    expect(localStorage.getItem('access_token')).toBe(token(7))
    expect(localStorage.getItem('refresh_token')).toBe('original')
  })

  it('expires the identity preview instead of confirming it after the browser was suspended', async () => {
    send.mockResolvedValueOnce(json(link)).mockResolvedValueOnce(json(candidate))
    const wrapper = show(true)
    await flushPromises()
    await vi.advanceTimersByTimeAsync(2000)
    vi.setSystemTime(Date.now() + 301000)
    await wrapper.get('.confirmation button').trigger('click')
    expect(send.mock.calls[2][0]).toBe('/api/auth/telegram/cancel')
    expect(wrapper.get('[role=alert]').text()).toBe(i18n.global.t('welcome.auth.expired'))
    expect(wrapper.emitted('linked')).toBeUndefined()
  })

  it('accepts a confirmation that reached the server just before expiry', async () => {
    const result = deferred()
    send.mockResolvedValueOnce(json({ ...link, expires_in: 3 })).mockResolvedValueOnce(json(candidate)).mockReturnValueOnce(result.promise)
    const wrapper = show(true)
    await flushPromises()
    await vi.advanceTimersByTimeAsync(2000)
    await wrapper.get('.confirmation button').trigger('click')
    await vi.advanceTimersByTimeAsync(2000)
    expect(send).toHaveBeenCalledTimes(3)
    result.resolve(json({ status: 'linked' }))
    await flushPromises()
    expect(wrapper.emitted('linked')).toEqual([[]])
  })

  it('does not send confirmation or cancellation under another account', async () => {
    send.mockResolvedValueOnce(json(link)).mockResolvedValueOnce(json(candidate))
    const wrapper = show(true)
    await flushPromises()
    await vi.advanceTimersByTimeAsync(2000)
    localStorage.setItem('access_token', token(8))
    await wrapper.get('.confirmation button').trigger('click')
    await flushPromises()
    expect(send).toHaveBeenCalledTimes(2)
    expect(wrapper.find('.identity').exists()).toBe(false)
    expect(wrapper.emitted('linked')).toBeUndefined()
    expect(localStorage.getItem('access_token')).toBe(token(8))
  })

  it('ignores a late result after switching accounts', async () => {
    const result = deferred()
    send.mockResolvedValueOnce(json(link)).mockResolvedValueOnce(json(candidate)).mockReturnValueOnce(result.promise)
    const wrapper = show(true)
    await flushPromises()
    await vi.advanceTimersByTimeAsync(2000)
    await wrapper.get('.confirmation button').trigger('click')
    localStorage.setItem('access_token', token(8))
    result.resolve(json({ status: 'linked' }))
    await flushPromises()
    expect(send).toHaveBeenCalledTimes(3)
    expect(wrapper.emitted('linked')).toBeUndefined()
    expect(wrapper.emitted('signedIn')).toBeUndefined()
    expect(localStorage.getItem('access_token')).toBe(token(8))
  })

  it('keeps the preview across token refreshes and cancels an unconfirmed link when closed', async () => {
    send.mockResolvedValueOnce(json(link)).mockResolvedValueOnce(json({ ...candidate, telegram_username: '' }))
    const wrapper = show(true)
    await flushPromises()
    localStorage.setItem('access_token', token(7) + 'refreshed')
    await vi.advanceTimersByTimeAsync(2000)
    expect(wrapper.get('.identity').text()).toBe('Telegram ID 5400012345')
    wrapper.unmount()
    expect(send).toHaveBeenLastCalledWith('/api/auth/telegram/cancel', expect.objectContaining({ keepalive: true }))
    expect((send.mock.calls[2][1]?.body as FormData).get('secret')).toBe(link.secret)
    expect(wrapper.emitted('linked')).toBeUndefined()
  })

  it('never accepts a login URL in a link dialog', async () => {
    send.mockResolvedValueOnce(json(challenge))
    const wrapper = show(true)
    await flushPromises()
    expect(wrapper.find('a').exists()).toBe(false)
    expect(wrapper.find('.link').exists()).toBe(false)
    expect(wrapper.get('[role=alert]').text()).toBe(i18n.global.t('welcome.auth.failed'))
  })

  it.each([approval, { status: 'linked' }, { ...candidate, telegram_id: 0 }])('rejects unexpected pre-confirmation response %j', async reply => {
    send.mockResolvedValueOnce(json(link)).mockResolvedValueOnce(json(reply))
    const wrapper = show(true)
    await flushPromises()
    await vi.advanceTimersByTimeAsync(2000)
    expect(wrapper.find('.confirmation').exists()).toBe(false)
    expect(wrapper.emitted('linked')).toBeUndefined()
    expect(wrapper.emitted('signedIn')).toBeUndefined()
    expect(localStorage.getItem('access_token')).toBe(token(7))
  })
})
