import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { apiClient } from '../api/client'
import ru from '../locales/ru.json'
import { lookupURL, protectedIndices, readingLookupURL, textParts } from '../utils/wordLookupText'
import ClickableText from './ClickableText.vue'
import VocabWordCardsDetail from './VocabWordCardsDetail.vue'

vi.mock('../api/client', () => ({ apiClient: { request: vi.fn(), requestFormData: vi.fn() } }))
const global = { plugins: [createI18n({ legacy: false, locale: 'ru', messages: { ru } })] }
const url = (s: string) => new URL(s, 'https://test.invalid').searchParams
const card = { lemma: 'ser', word_card_id: 42, cards: [], has_user_cards: true, form: {
  surface: 'ha sido', translation_ru: 'был / была / было',
  readings: [{ mood: 'indicativo', tense: 'pretérito perfecto', person: '3', number: 'singular' }],
  example: { text: 'Ha sido fácil.', ru: 'Это было легко.' },
} }

describe('word form lookup', () => {
  beforeEach(() => vi.resetAllMocks())

  it.each(['.', ',', '!', '?', ';', ':', ' — ', '\n', '…', ' ___ '])('stops at %j', boundary => {
    const parts = textParts('ha' + boundary + 'sido')
    expect(url(lookupURL(parts, 0, 'es_ru')).has('after')).toBe(false)
    expect(url(lookupURL(parts, 2, 'es_ru')).has('before')).toBe(false)
    expect(protectedIndices(parts, ['ha sido']).size).toBe(0)
  })

  it('passes the correct occurrence and preserves an authored reading lemma', () => {
    const tokens = ['Ha', 'comido', ',', 'ha', 'sido'].map(surface => ({ surface, lemma: surface }))
    tokens[4].lemma = 'ser'
    const p = url(readingLookupURL(tokens, 4, 'es_ru'))
    expect(Object.fromEntries(p)).toEqual({ lemma:'ser', surface:'sido', before:'ha', course_code:'es_ru' })
    expect(url(readingLookupURL(tokens, 0, 'es_ru')).get('after')).toBe('comido')
    expect(url(readingLookupURL(tokens, 4, 'es_ru', 'Ha comido, ha. Sido.')).has('before')).toBe(false)
  })

  it('protects every target occurrence from both ends of a compound', async () => {
    let finish!: (value: string[]) => void
    vi.mocked(apiClient.request).mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    const w = mount(ClickableText, { global, props: { text:'Ha sido fácil. Antes fue difícil. Ha comido y ha sido feliz.', exclude:'ser', courseCode:'es_ru' } })
    expect(w.findAll('.ct-word')).toHaveLength(0)
    finish(['ser','fue','ha sido'])
    await flushPromises()
    expect(w.findAll('.ct-word').map(x => x.text())).toEqual(['fácil','Antes','difícil','Ha','comido','feliz'])
    expect(apiClient.request).toHaveBeenCalledTimes(1)
    w.unmount()
  })

  it('discards protection for a previous exercise when requests finish out of order', async () => {
    let first!: (value: string[]) => void
    vi.mocked(apiClient.request).mockImplementationOnce(() => new Promise(resolve => { first = resolve }))
    vi.mocked(apiClient.request).mockResolvedValueOnce(['ir','fui'])
    const w = mount(ClickableText, { global, props: {text:'Fui ayer',exclude:'ser',courseCode:'es_ru'} })
    await w.setProps({exclude:'ir'})
    await flushPromises()
    first(['ser'])
    await flushPromises()
    expect(w.findAll('.ct-word').map(x => x.text())).toEqual(['ayer'])
    w.unmount()
  })

  it('shows the form and translated example, and applies vocabulary actions to the lemma', async () => {
    const w = mount(VocabWordCardsDetail, { global, props: { lemma: 'ser', preloaded:card } })
    await flushPromises()
    expect(w.get('h3').text()).toBe('ha sido')
    for (const s of ['Начальная форма · ser','pretérito perfecto','él / ella / usted','Это было легко.']) expect(w.text()).toContain(s)
    expect(apiClient.request).not.toHaveBeenCalled()
    await w.get('.footer-actions .btn-primary').trigger('click')
    expect(vi.mocked(apiClient.requestFormData).mock.calls[0][0]).toContain('/api/vocab/ser/mark_known')
    w.unmount()
  })
})

it('renders a recognised form offline when its vocabulary record is missing', async () => {
  const w = mount(VocabWordCardsDetail, { global, props: { lemma:'ser', preloaded:{
    ...card, word_card_id:0, has_user_cards:false, form_only:true,
  } } })
  await flushPromises()
  expect(w.get('h3').text()).toBe('ha sido')
  expect(w.text()).toContain('3-е лицо, ед. ч.')
  expect(w.find('.no-cards').exists()).toBe(false)
  expect(w.find('.footer-actions').exists()).toBe(false)
  w.unmount()
})
