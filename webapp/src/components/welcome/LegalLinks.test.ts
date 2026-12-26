import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import i18n from '../../i18n'
import LoginView from '../../views/LoginView.vue'
import LoginOptions from './LoginOptions.vue'
import SignInMethods from './SignInMethods.vue'
import GoogleButton from './GoogleButton.vue'

vi.mock('vue-router', () => ({ useRouter: () => ({}) }))
vi.mock('../../composables/useAuth', () => ({ useAuth: () => ({}) }))

const global = { plugins: [i18n], stubs: { TrialLesson: true, GoogleButton: true } }
const proposal = { ticket: 'private-test', email: 'learner@example.test' }
const privacy = { href: 'https://linglow.qantrix.ru/privacy', target: '_blank', rel: 'noopener noreferrer' }
const terms = { ...privacy, href: 'https://linglow.qantrix.ru/terms' }
const locale = i18n.global.locale.value

enableAutoUnmount(afterEach)
afterEach(() => {
  i18n.global.locale.value = locale
  localStorage.clear()
})

describe('Linglow document links', () => {
  it.each([
    ['ru', 'Политика конфиденциальности', 'Условия использования'],
    ['en', 'Privacy policy', 'Terms of use'],
    ['es', 'Política de privacidad', 'Condiciones de uso'],
  ] as const)('shows both documents in the public footer and the Google notice in %s', async (lang, policy, conditions) => {
    i18n.global.locale.value = lang
    const landing = mount(LoginView, { global })
    const links = landing.findAll('footer a')
    expect(links.map(link => link.text())).toEqual([policy, conditions])
    expect(links[0].attributes()).toMatchObject(privacy)
    expect(links[1].attributes()).toMatchObject(terms)

    const options = mount(LoginOptions, { global })
    const notice = options.get('.google-notice')
    expect(notice.text()).toContain('Google')
    expect(notice.text()).toContain('ID')
    expect(notice.get('a').text()).toBe(policy)
    expect(notice.get('a').attributes()).toMatchObject(privacy)
    options.getComponent(GoogleButton).vm.$emit('unlinked', proposal)
    await nextTick()
    expect(options.get('.create').isVisible()).toBe(true)
    expect(options.get('.google-notice a').attributes()).toMatchObject(privacy)
  })

  it('keeps the privacy link available through the final profile confirmation', async () => {
    const profile = { id: 7, telegram_id: 12345, telegram_username: 'learner', created_at: '', subscription_tier: 'free', features: {} }
    localStorage.setItem('access_token', 'header.' + btoa(JSON.stringify({ user_id: profile.id })) + '.test')
    const showModal = HTMLDialogElement.prototype.showModal
    HTMLDialogElement.prototype.showModal = function () { this.open = true }
    try {
      const methods = mount(SignInMethods, { props: { profile }, global })
      await methods.get('.connect-google').trigger('click')
      await nextTick()
      expect(document.querySelector('dialog[open] .google-notice a')).toMatchObject(privacy)
      methods.getComponent(GoogleButton).vm.$emit('unlinked', proposal)
      await nextTick()
      expect(document.querySelector('dialog[open] .confirm-google')).not.toBeNull()
      expect(document.querySelector('dialog[open] .google-notice a')).toMatchObject(privacy)
    } finally {
      HTMLDialogElement.prototype.showModal = showModal
    }
  })
})
