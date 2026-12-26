import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import i18n from '../../i18n'
import TrialLesson from './TrialLesson.vue'

enableAutoUnmount(afterEach)
beforeEach(() => {
  vi.spyOn(HTMLMediaElement.prototype, 'pause').mockImplementation(() => {})
  i18n.global.locale.value = 'ru'
})
afterEach(() => vi.restoreAllMocks())

function show() { return mount(TrialLesson, { global: { plugins: [i18n] } }) }

describe('trial lesson', () => {
  it.each([
    { lang: 'es', button: 0, choices: [1, 0, 2], word: 'mercado' },
    { lang: 'en', button: 1, choices: [1, 2, 0], word: 'market' },
  ] as const)('shows hints and completes the $lang sample without signing in', async ({ lang, button, choices, word }) => {
    i18n.global.locale.value = lang
    const lesson = show()
    await lesson.findAll('.switch button')[button].trigger('click')
    expect(lesson.get('.translation').text()).not.toContain(word)
    for (const [i, answer] of choices.entries()) {
      const buttons = lesson.findAll('.choices button')
      await buttons[answer].trigger('click')
      expect(lesson.get('.choices .correct').text()).toBe(lesson.get('.phrase strong').text())
      expect(buttons.every(b => b.attributes('disabled') !== undefined)).toBe(true)
      if (i < 2) await lesson.get('.feedback .link').trigger('click')
    }
    expect(lesson.get('.links').text()).toContain('3 / 3')
    expect(lesson.emitted('start')).toBeUndefined()
    await lesson.findAll('.links button')[1].trigger('click')
    expect(lesson.emitted('start')).toHaveLength(1)
    await lesson.get('.links button').trigger('click')
    expect(lesson.find('.feedback').exists()).toBe(false)
    expect(lesson.get('.tools').text()).toContain('1 / 3')
  })

  it('lets the learner continue without sound and start over on the other course', async () => {
    vi.spyOn(HTMLMediaElement.prototype, 'play').mockRejectedValue(new Error('Audio unavailable'))
    const lesson = show()
    await lesson.get('.listen').trigger('click')
    await flushPromises()
    expect(lesson.text()).toContain('Аудио недоступно')
    await lesson.get('.choices button').trigger('click')
    expect(lesson.get('.choices .missed').text()).toBe('jardín')
    expect(lesson.get('.phrase strong').text()).toBe('mercado')
    await lesson.get('.feedback .link').trigger('click')
    await lesson.findAll('.switch button')[1].trigger('click')
    expect(lesson.find('.feedback').exists()).toBe(false)
    expect(lesson.text()).not.toContain('Аудио недоступно')
    expect(lesson.get('.phrase').text()).toContain('photo')
  })
})
