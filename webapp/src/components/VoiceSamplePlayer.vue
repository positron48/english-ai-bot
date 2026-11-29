<template>
  <div class="sample">
    <div><strong>{{ label }}</strong><time :datetime="date">{{ formatted }}</time></div>
    <audio v-if="src" ref="player" controls :src="src" :aria-label="label + ' · ' + formatted" />
    <button v-else type="button" :disabled="busy" :aria-label="t('voice.listen') + ' · ' + formatted" @click="listen"><LgIcon name="sound" :s="16" />{{ t(busy ? 'common.loading' : 'voice.listen') }}</button>
    <small v-if="failed" role="alert">{{ t('voice.playError') }}</small>
  </div>
</template>
<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiClient } from '../api/client'
import LgIcon from './linglow/LgIcon.vue'
const props = defineProps<{ url: string; label: string; date: string }>()
const { t, locale } = useI18n()
const formatted = computed(() => new Date(props.date).toLocaleDateString(locale.value, { day: 'numeric', month: 'short', year: 'numeric' }))
const busy = ref(false), failed = ref(false), src = ref('')
const player = ref<HTMLAudioElement | null>(null)
const controller = new AbortController()
async function listen() {
  if (busy.value) return
  busy.value = true
  failed.value = false
  try {
    const blob = await apiClient.request(props.url, { signal: controller.signal }, 'blob')
    if (controller.signal.aborted) return
    src.value = URL.createObjectURL(blob)
    await nextTick()
    await player.value?.play().catch(() => {})
  } catch { failed.value = true }
  finally { busy.value = false }
}
onBeforeUnmount(() => {
  controller.abort()
  if (src.value) URL.revokeObjectURL(src.value)
})
</script>
<style scoped>
.sample { min-width: 0; padding: 12px; border-radius: 12px; background: var(--bg); }
.sample strong,.sample time { display: block; }
.sample time,small { font-size: .8rem; color: var(--subtext); }
button { display: inline-flex; align-items: center; gap: 6px; margin-top: 7px; border: 0; background: transparent; color: var(--text); min-height: 34px; font: inherit; cursor: pointer; }
audio { display: block; width: 100%; height: 36px; margin-top: 8px; }
</style>
