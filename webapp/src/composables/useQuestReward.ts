import { computed, ref, watch, type Ref } from 'vue'

export function useQuestReward(passed: Ref<boolean>, perfect: Readonly<Ref<boolean>>, sending: Ref<boolean>) {
  const scene = computed<'clap' | 'trophy'>(() => perfect.value ? 'trophy' : 'clap')
  const animate = ref(false)
  // Capture the server-confirmed transition before send() releases its busy flag.
  // Loading a previously completed session shows the final pose immediately.
  watch([passed, perfect], () => {
    animate.value = passed.value && sending.value
  }, { flush: 'sync' })
  return { scene, animate }
}
