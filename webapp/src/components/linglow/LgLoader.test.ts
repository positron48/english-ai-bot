import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import LgLoader from './LgLoader.vue'

beforeEach(() => vi.useFakeTimers())
afterEach(() => vi.useRealTimers())

const props = { scene: 'book', label: 'Открываю текст…' } as const

it('mounts the selected picture and its label only after 300 ms', async () => {
  const loader = mount(LgLoader, { props })
  await vi.advanceTimersByTimeAsync(299)
  expect(loader.find('picture').exists()).toBe(false)
  await vi.advanceTimersByTimeAsync(1)
  expect(loader.get('[role="status"]').text()).toBe(props.label)
  const source = loader.get('source')
  expect(source.attributes('media')).toBe('(prefers-reduced-motion: no-preference)')
  expect(source.attributes('srcset')).toContain('/book.webp')
  expect(loader.get('img').attributes('src')).toContain('/book-still.webp')
  loader.unmount()
})

it('cancels a pending reveal when the content arrives', () => {
  const loader = mount(LgLoader, { props })
  loader.unmount()
  expect(vi.getTimerCount()).toBe(0)
})
