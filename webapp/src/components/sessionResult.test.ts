import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { afterEach, expect, it, vi } from 'vitest'
import SessionResult from './SessionResult.vue'
import { playResultAudio } from '../composables/useResultAudio'
import { resultStars } from '../utils/resultStars'
import ru from '../locales/ru.json'

vi.mock('../composables/useResultAudio', () => ({ playResultAudio: vi.fn() }))
const global = { plugins: [createI18n({ legacy: false, locale: 'ru', messages: { ru } })] }

afterEach(() => { vi.clearAllMocks(); vi.useRealTimers() })

it('uses the unrounded score and the pass threshold for chapter tests', () => {
  const scores = Array.from({ length: 11 }, (_, i) => i)
  expect(scores.map(correct => resultStars('test', correct, 10))).toEqual([0,0,0,0,0,1,2,2,3,3,3])
  for (const kind of ['grammar', 'verbs', 'words'] as const) {
    expect(scores.map(correct => resultStars(kind, correct, 10))).toEqual([0,1,1,1,1,2,2,2,3,3,3])
  }
  expect(resultStars('test', 4, 5, false)).toBe(0)
  expect(resultStars('words', 79, 99)).toBe(2)
})

it('plays the cue for the awarded stars and raises the trophy on the third impression', async () => {
  vi.useFakeTimers()
  const wrapper = mount(SessionResult, { props: { kind: 'test', total: 10, correct: 5, passed: true, soundsEnabled: true }, global })
  try {
    expect(wrapper.findAll('.seal')).toHaveLength(1)
    expect(vi.mocked(playResultAudio).mock.calls[0][0]).toBe(1)
    await wrapper.setProps({ correct: 7 })
    expect(wrapper.findAll('.seal')).toHaveLength(2)
    expect(vi.mocked(playResultAudio).mock.calls[1][0]).toBe(2)
    await wrapper.setProps({ correct: 8 })
    expect(wrapper.findAll('.seal')).toHaveLength(3)
    expect(wrapper.get('picture source').attributes('srcset')).toContain('trophy-start.webp')
    await vi.advanceTimersByTimeAsync(1030)
    expect(wrapper.get('picture source').attributes('srcset')).toContain('/trophy.webp')
    const [stars, signal] = vi.mocked(playResultAudio).mock.calls[2]
    expect(stars).toBe(3)
    expect(signal.aborted).toBe(false)
    await wrapper.setProps({ soundsEnabled: false })
    expect(signal.aborted).toBe(true)
    await wrapper.setProps({ correct: 0, passed: false })
    expect(wrapper.find('.awards').exists()).toBe(false)
    expect(playResultAudio).toHaveBeenCalledTimes(3)
  } finally { wrapper.unmount() }
})

it('gives zero correct words the quiet cue and practice hint, and skips audio for an empty session', async () => {
  const wrapper = mount(SessionResult, { props: { kind: 'words', total: 10, correct: 0, soundsEnabled: true }, global })
  const [stars, signal] = vi.mocked(playResultAudio).mock.calls[0]
  expect(stars).toBe(0)
  expect(wrapper.find('.awards').exists()).toBe(false)
  expect(wrapper.text()).toContain(ru.sessionResult.allWords)
  await wrapper.setProps({ total: 0 })
  expect(signal.aborted).toBe(true)
  expect(playResultAudio).toHaveBeenCalledTimes(1)
  wrapper.unmount()
})
