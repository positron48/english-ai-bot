<template>
  <section class="voice-card">
    <div class="voice-head">
      <div><h2>{{ t('voice.title') }}</h2><p>{{ t('voice.intro') }}</p></div>
      <img v-if="!editing" :src="market" alt="" width="122" height="92" />
    </div>
    <div v-if="!timeline">
      <span v-if="loading" role="status">{{ t('common.loading') }}</span>
      <button v-else type="button" @click="refresh">{{ t('common.retry') }}</button>
    </div>
    <template v-else>
      <template v-if="editing">
        <img class="scene" :src="market" :alt="t('voice.scene')" />
        <p class="prompt">{{ t('voice.prompt') }}</p>
        <SpeakingRecordingPanel v-if="!preview" :recorder="recorder" :submitting="false"
          @start="start" @stop="recorder.stopRecording" @retry="recorder.resetRecording" />
        <p v-if="recorder.state.value === 'error'" role="alert">{{ t('voice.micError') }}</p>
        <template v-if="preview">
          <audio controls :src="preview" :aria-label="t('voice.preview')" />
          <button class="primary" type="button" :disabled="saving" @click="save">{{ t(saving ? 'common.loading' : 'voice.save') }}</button>
          <button type="button" :disabled="saving" @click="recorder.resetRecording">{{ t('voice.redo') }}</button>
        </template>
        <button type="button" :disabled="saving" @click="cancel">{{ t('common.cancel') }}</button>
      </template>
      <button v-else-if="due" class="primary" type="button" @click="editing = true"><LgIcon name="mic" :s="16" />{{ t(timeline.samples.length ? 'voice.repeat' : 'voice.begin') }}</button>
      <p v-else-if="timeline.next_at" class="due"><LgIcon name="clock" :s="16" />{{ t('voice.next', { date: formatDate(timeline.next_at) }) }}</p>
      <div v-if="timeline.samples.length" class="recordings">
        <VoiceSamplePlayer v-for="(sample, index) in pair" :key="sample.id" :url="endpoint + '&id=' + sample.id" :date="sample.recorded_at"
          :label="t(pair.length === 1 ? 'voice.baseline' : index === 0 ? 'voice.before' : 'voice.after')" />
      </div>
      <details v-if="timeline.samples.length > 2">
        <summary>{{ t('voice.archive') }}</summary>
        <div class="recordings"><VoiceSamplePlayer v-for="sample in timeline.samples.slice(2)" :key="sample.id" :url="endpoint + '&id=' + sample.id" :date="sample.recorded_at" :label="t('voice.sample')" /></div>
      </details>
      <p v-if="pair.length === 2" class="compare-tip">{{ t('voice.compareTip') }}</p>
    </template>
    <p v-if="error" role="alert">{{ error }}</p>
  </section>
</template>
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ApiError, apiClient } from '../api/client'
import { useAudioRecorder } from '../composables/useAudioRecorder'
import market from '../assets/linglow/art/market-scene-v1.webp'
import SpeakingRecordingPanel from './SpeakingRecordingPanel.vue'
import VoiceSamplePlayer from './VoiceSamplePlayer.vue'
import LgIcon from './linglow/LgIcon.vue'
type Sample = { id: number; recorded_at: string }
type Timeline = { samples: Sample[]; next_at: string | null }
const props = defineProps<{ course: string }>()
const { t, locale } = useI18n()
const endpoint = computed(() => '/api/linglow/progress/voice-samples?course_code=' + encodeURIComponent(props.course))
const recorder = useAudioRecorder()
const preview = ref('')
const timeline = ref<Timeline | null>(null)
const loading = ref(true), editing = ref(false), saving = ref(false)
const error = ref('')
const now = ref(Date.now())
let timer: ReturnType<typeof setTimeout> | undefined
const controller = new AbortController()
const pair = computed(() => timeline.value?.samples.slice(0, 2).reverse() || [])
const due = computed(() => !timeline.value?.next_at || now.value >= Date.parse(timeline.value.next_at))
const formatDate = (date: string) => new Date(date).toLocaleDateString(locale.value, { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' })
function updateClock() {
  clearTimeout(timer)
  now.value = Date.now()
  if (!timeline.value?.next_at || due.value) return
  timer = setTimeout(updateClock, Math.min(2147483647, Date.parse(timeline.value.next_at) - now.value + 1))
}
async function refresh() {
  loading.value = true
  error.value = ''
  try {
    timeline.value = await apiClient.request<Timeline>(endpoint.value, { signal: controller.signal })
    if (!controller.signal.aborted) updateClock()
  } catch { error.value = t('voice.loadError') }
  finally { loading.value = false }
}
function start() {
  void recorder.startRecording({ maxDurationMs: 30000, voiceSample: true })
}
function cancel() {
  editing.value = false
  error.value = ''
  recorder.resetRecording()
}
watch(recorder.blob, blob => {
  if (preview.value) URL.revokeObjectURL(preview.value)
  preview.value = blob ? URL.createObjectURL(blob) : ''
})
async function save() {
  const audio = recorder.blob.value
  if (!audio || !timeline.value || saving.value) return
  saving.value = true
  error.value = ''
  try {
    const previous = timeline.value.samples[0]?.id || 0
    const saved = await apiClient.request<Sample & { next_at: string }>(endpoint.value + '&previous_id=' + previous, {
      method: 'POST', body: audio, headers: { 'Content-Type': 'audio/wav' }, signal: controller.signal,
    })
    timeline.value = { samples: [saved, ...timeline.value.samples], next_at: saved.next_at }
    cancel()
    if (!controller.signal.aborted) updateClock()
  } catch (err) {
    if (err instanceof ApiError && err.status === 409) {
      await refresh()
      if (!due.value) cancel()
    } else error.value = t('voice.saveError')
  } finally { saving.value = false }
}
onMounted(refresh)
onBeforeUnmount(() => {
  controller.abort()
  clearTimeout(timer)
  if (preview.value) URL.revokeObjectURL(preview.value)
})
</script>
<style scoped>
.voice-card { padding: clamp(18px,4vw,28px); border: 1px solid var(--border); border-radius: 20px; background: var(--card-bg); color: var(--text); }
.voice-head { display: flex; gap: 16px; align-items: center; justify-content: space-between; margin-bottom: 12px; }
.voice-head img { width: clamp(72px,18vw,122px); height: auto; border-radius: 12px; }
h2 { font: 600 clamp(21px,3vw,28px)/1.15 'Lora', Georgia, serif; margin: 0; }
p { margin: 8px 0; }
.voice-head p,.due,.compare-tip { color: var(--subtext); font-size: .88rem; line-height: 1.5; }
.scene { width: 100%; max-height: 380px; object-fit: contain; background: var(--bg); border-radius: 14px; }
.prompt { font-weight: 600; }
button { display: inline-flex; gap: 7px; justify-content: center; align-items: center; min-height: 40px; margin: 6px 6px 0 0; padding: 8px 13px; font: inherit; font-size: .875rem; cursor: pointer; color: var(--text); background: var(--bg); border: 1px solid var(--border); border-radius: 10px; }
.primary { color: #fff; background: #305941; border-color: #305941; font-weight: 600; }
button:disabled { opacity: .55; }
.due { display: flex; align-items: center; gap: 7px; }
audio { display: block; max-width: 100%; margin: 10px 0; }
.recordings { display: grid; grid-template-columns: repeat(auto-fit,minmax(min(100%,200px),1fr)); gap: 8px; margin-top: 12px; }
details { margin-top: 12px; }
summary { cursor: pointer; }
</style>
