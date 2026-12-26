import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import { createI18n } from 'vue-i18n'
import FirstSteps from './FirstSteps.vue'
import LgWordLookup from './linglow/LgWordLookup.vue'
import { apiClient } from '../api/client'
import { setGrammarCourse } from '../api/grammarClient'
import { emitAppDataEvent } from '../api/cacheInvalidation'
import { firstStepsProgress } from '../utils/firstSteps'
import en from '../locales/en.json'
import ru from '../locales/ru.json'
import es from '../locales/es.json'

enableAutoUnmount(afterEach)
vi.mock('../api/client', () => ({ apiClient: { request: vi.fn() } }))
vi.mock('../api/cacheInvalidation', () => ({ emitAppDataEvent: vi.fn() }))

function overview(course = 'es_ru') {
  return {
    dashboard: {
      new_count: 0, learning_count: 0, review_count: 0, due_count: 0,
      grammar_stats: { passed_chapters: 0, confirmed_level: '', hide_placement_test_button: false },
    },
    progress: {
      course: { code: course },
      // The server seeds this level even before the first lesson or placement test.
      mastery: { current_level_code: 'A0' },
      summary: { attempted_items: 0, mastered_items: 0, attempt_count: 0 },
    },
  }
}

function signIn(id: number) {
  localStorage.setItem('access_token', 'test.' + btoa(JSON.stringify({ user_id: id })) + '.test')
}

beforeEach(() => {
  vi.clearAllMocks()
  localStorage.clear()
  signIn(123)
})

async function guide(data = overview(), query = {}, locale = 'en') {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/:path(.*)', component: { template: '<div />' } }],
  })
  await router.push({ path: '/dashboard', query })
  const i18n = createI18n({ legacy: false, messages: { en, ru, es }, locale })
  const progress = () => firstStepsProgress(data, data.progress.course.code)!
  const wrapper = mount(FirstSteps, {
    props: { progress: progress(), chapter: { id: '1', title: 'Test', url: '/learning/grammar/chapter/1' } },
    global: { plugins: [router, i18n] },
  })
  await flushPromises()
  return { wrapper, router, sync: () => wrapper.setProps({ progress: progress() }) }
}

describe('first steps', () => {
  it('only treats a complete empty dashboard for this course as a new learner', async () => {
    const data = overview()
    expect(firstStepsProgress(data, 'es_ru')?.isNew).toBe(true)
    expect(firstStepsProgress({ dashboard: data.dashboard }, 'es_ru')).toBeNull()
    expect(firstStepsProgress({ progress: data.progress }, 'es_ru')).toBeNull()
    expect(firstStepsProgress(data, 'en_ru')).toBeNull()
    const partial = JSON.parse(JSON.stringify(data))
    delete partial.progress.summary.attempt_count
    expect(firstStepsProgress(partial, 'es_ru')).toBeNull()
    const stats = JSON.parse(JSON.stringify(data))
    delete stats.dashboard.grammar_stats.confirmed_level
    expect(firstStepsProgress(stats, 'es_ru')).toBeNull()
    data.progress.summary.attempt_count = 1
    expect((await guide(data)).wrapper.find('section').exists()).toBe(false)
    data.progress.summary.attempt_count = 0
    data.dashboard.grammar_stats.confirmed_level = 'A0'
    expect((await guide(data)).wrapper.find('section').exists()).toBe(false)
    data.dashboard.grammar_stats.confirmed_level = ''
    data.dashboard.new_count = 1
    expect((await guide(data)).wrapper.find('section').exists()).toBe(false)
  })

  it('waits for real card and chapter progress, resumes, then retires on the following visit', async () => {
    const data = overview()
    const { wrapper, sync } = await guide(data, {}, 'ru')
    expect(wrapper.text()).toContain('Первые шаги')
    await wrapper.get('.primary').trigger('click')
    expect(wrapper.emitted('add')).toEqual([['mercado']])
    expect(wrapper.get('.primary').text()).toContain('Добавить')
    data.dashboard.new_count = 2
    await sync()
    expect(wrapper.get('.primary').attributes('href')).toBe('/training')
    const resumed = await guide(data)
    expect(resumed.wrapper.get('.primary').attributes('href')).toBe('/training')
    data.dashboard.learning_count = 1
    await resumed.sync()
    expect(resumed.wrapper.get('.primary').attributes('href')).toBe('/learning/grammar/chapter/1')
    data.dashboard.grammar_stats.passed_chapters = 1
    await resumed.sync()
    expect(resumed.wrapper.get('.primary').attributes('href')).toBe('/progress')
    expect((await guide(data)).wrapper.find('section').exists()).toBe(false)
  })

  it.each([true, false])('opens the actual dictionary and only offers training for a saved word (known: %s)', async known => {
    const { router } = await guide()
    const i18n = createI18n({ legacy: false, messages: { en }, locale: 'en' })
    const lookup = mount(LgWordLookup, { global: { plugins: [router, i18n], stubs: { teleport: true } } })
    vi.mocked(apiClient.request).mockResolvedValueOnce({
      word_card_id: 1, lemma: 'mercado', has_user_cards: !known, is_known: known,
      cards: [{ sense_index: 1, word_ru: 'рынок', example_target: 'Nos vemos en el mercado.' }],
    })
    setGrammarCourse('es_ru')
    try {
      lookup.vm.showSuggestedWord('mercado')
      await flushPromises()
      expect(apiClient.request).toHaveBeenCalledWith('/api/reading/word-lookup?lemma=mercado&course_code=es_ru')
      expect(lookup.get('[role="dialog"]').text()).toContain('рынок')
      expect(lookup.find('a[href="/training"]').exists()).toBe(!known)
      if (known) expect(emitAppDataEvent).not.toHaveBeenCalled()
      else expect(emitAppDataEvent).toHaveBeenCalledWith('word-set-updated')
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
      await flushPromises()
      expect(lookup.find('[role="dialog"]').exists()).toBe(false)
    } finally { setGrammarCourse('') }
  })

  it('isolates dismissal by course and account, and consumes the profile link once', async () => {
    const first = await guide()
    await first.wrapper.get('.dismiss').trigger('click')
    expect((await guide()).wrapper.find('section').exists()).toBe(false)
    const other = await guide(overview('en_ru'), {}, 'es')
    expect(other.wrapper.text()).toContain('Primeros pasos')
    await other.wrapper.get('.primary').trigger('click')
    expect(other.wrapper.emitted('add')).toEqual([['market']])
    signIn(234)
    expect((await guide()).wrapper.find('section').exists()).toBe(true)
    signIn(123)
    const reopened = await guide(overview(), { guide: '1', keep: 'yes' })
    expect(reopened.router.currentRoute.value.query).toEqual({ keep: 'yes' })
    expect(reopened.wrapper.find('section').exists()).toBe(true)
    expect((await guide()).wrapper.find('section').exists()).toBe(true)
  })

  it('respects the placement flag, supported courses, and changes of connectivity', async () => {
    const data = overview()
    const { wrapper, sync } = await guide(data)
    expect(wrapper.get('.secondary').attributes('href')).toBe('/learning/placement-test')
    data.dashboard.grammar_stats.hide_placement_test_button = true
    await sync()
    expect(wrapper.find('.secondary').exists()).toBe(false)
    expect((await guide(overview('other'))).wrapper.find('.secondary').exists()).toBe(false)
    const online = vi.spyOn(navigator, 'onLine', 'get').mockReturnValue(false)
    try {
      window.dispatchEvent(new Event('offline'))
      await flushPromises()
      expect(wrapper.find('section').exists()).toBe(false)
      online.mockReturnValue(true)
      window.dispatchEvent(new Event('online'))
      await flushPromises()
      expect(wrapper.find('section').exists()).toBe(true)
    } finally { online.mockRestore() }
  })
})
