import { ref } from 'vue'
import { expect, it } from 'vitest'
import { useQuestReward } from './useQuestReward'

it('keeps restored rewards still and plays an upgrade earned in the current conversation', () => {
  const passed = ref(false)
  const perfect = ref(false)
  const sending = ref(false)
  const { scene, animate } = useQuestReward(passed, perfect, sending)

  passed.value = true // Restore the completed main goal.
  expect(scene.value).toBe('clap')
  expect(animate.value).toBe(false)

  sending.value = true
  perfect.value = true // The reply awards the optional goal before send() resolves.
  sending.value = false
  expect(scene.value).toBe('trophy')
  expect(animate.value).toBe(true)

  passed.value = false
  perfect.value = false
  expect(animate.value).toBe(false)
  sending.value = true
  passed.value = true
  sending.value = false
  expect(scene.value).toBe('clap')
  expect(animate.value).toBe(true)
})
