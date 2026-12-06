<template>
  <span class="ct" :class="{ 'ct--subtle-underline': subtleUnderline }">
    <template v-for="(tk, i) in tokens" :key="i">
      <span
        v-if="tk.word && clickable(i)"
        class="ct-word"
        :class="{ 'ct-word--selected': selectedIdx === i }"
        @click.stop="onWordClick(tk.text, i)"
      >{{ tk.text }}</span>
      <template v-else>{{ tk.text }}</template>
    </template>
  </span>
  <Teleport to="body">
    <div v-if="modalVisible" class="ct-modal-overlay" :style="props.modalZIndex ? { zIndex: props.modalZIndex } : undefined" @click.self="closeModal">
      <div class="ct-modal-panel">
        <LgLumiCardLoading
          v-if="lookupLoading"
          :scene="lookupGenerating ? 'card' : 'search'"
          :message="lookupGenerating ? t('reading.wordGenerating') : t('reading.wordSearching')"
        />
        <div v-else-if="lookupError" class="ct-modal-error">
          <p class="ct-modal-error-text">{{ lookupError }}</p>
          <button type="button" class="ct-modal-close-btn" @click="closeModal">{{ t('common.close') }}</button>
        </div>
        <VocabWordCardsDetail
          v-else
          :lemma="modalLemma"
          :course-code="props.courseCode"
          :preloaded="modalPreloaded"
          @close="closeModal"
        />
      </div>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiClient } from '../api/client'
import LgLumiCardLoading from './linglow/LgLumiCardLoading.vue'
import VocabWordCardsDetail, { type VocabCardsAPIResponse } from './VocabWordCardsDetail.vue'

import { fetchProtectedForms, lookupURL, protectedIndices, textParts } from '../utils/wordLookupText'

const props = defineProps<{ text: string; exclude?: string; subtleUnderline?: boolean; modalZIndex?: number; courseCode?: string }>()

const { t } = useI18n()

const tokens = computed(() => textParts(props.text || ''))
const protectedForms = ref<string[] | null>(null)
const protectedWords = computed(() => protectedIndices(tokens.value, protectedForms.value ?? []))

watch(() => [props.exclude, props.text, props.courseCode] as const, async ([exclude, text, course], _, onCleanup) => {
  protectedForms.value = null
  if (!exclude) return
  let active = true
  onCleanup(() => { active = false })
  try {
    const forms = await fetchProtectedForms(exclude, text, course)
    if (active && Array.isArray(forms)) protectedForms.value = [exclude, ...forms]
  } catch {
    // Keep an exercise hint plain while its answer cannot be protected.
  }
}, { immediate: true, flush: 'sync' })

const clickable = (index: number) =>
  (!props.exclude || (protectedForms.value !== null && !protectedWords.value.has(index))) &&
  /[\p{L}].*[\p{L}]/u.test(tokens.value[index].text)

const selectedIdx = ref(-1)
const modalVisible = ref(false)
const modalLemma = ref('')
const modalPreloaded = ref<VocabCardsAPIResponse | null>(null)
const lookupLoading = ref(false)
const lookupGenerating = ref(false)
const lookupError = ref('')
let lookupSequence = 0
let generatingTimer: ReturnType<typeof setTimeout> | null = null

const closeModal = () => {
  modalVisible.value = false
  selectedIdx.value = -1
}

const modalKeydown = (event: KeyboardEvent) => {
  if (event.key === 'Escape') closeModal()
}
watch(modalVisible, (open) => {
  if (open) window.addEventListener('keydown', modalKeydown)
  else window.removeEventListener('keydown', modalKeydown)
})
onUnmounted(() => {
  window.removeEventListener('keydown', modalKeydown)
  if (generatingTimer) clearTimeout(generatingTimer)
})

const onWordClick = async (word: string, idx: number) => {
  const sequence = ++lookupSequence
  selectedIdx.value = idx
  modalVisible.value = true
  lookupLoading.value = true
  lookupGenerating.value = false
  lookupError.value = ''
  modalPreloaded.value = null
  modalLemma.value = word

  if (generatingTimer) clearTimeout(generatingTimer)
  generatingTimer = setTimeout(() => { lookupGenerating.value = true }, 600)

  try {
    const data: VocabCardsAPIResponse = await apiClient.request(
      lookupURL(tokens.value, idx, props.courseCode),
    )
    if (sequence !== lookupSequence) return
    modalLemma.value = data.lemma || word
    modalPreloaded.value = data
  } catch (error: any) {
    if (sequence !== lookupSequence) return
    console.error('Word lookup failed', error)
    modalPreloaded.value = null
    const status = typeof error?.status === 'number' ? error.status : 0
    if (error?.isNetworkError) {
      lookupError.value = t('reading.wordLookupNetwork')
    } else if (status === 404) {
      lookupError.value = t('reading.wordNotFound')
    } else if (status >= 500) {
      lookupError.value = t('reading.wordLookupServerError')
    } else {
      lookupError.value = t('reading.wordLookupFailed')
    }
  } finally {
    if (sequence === lookupSequence) {
      if (generatingTimer) clearTimeout(generatingTimer)
      generatingTimer = null
      lookupLoading.value = false
      lookupGenerating.value = false
    }
  }
}
</script>

<style scoped>
.ct-word {
  cursor: pointer;
  border-bottom: 1px dashed currentColor;
}
.ct--subtle-underline .ct-word {
  border-bottom-color: color-mix(in srgb, currentColor 22%, transparent);
}
.ct-word:hover,
.ct-word--selected {
  opacity: 0.75;
}
.ct-modal-overlay {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.5);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 1200;
  padding: 16px;
}
.ct-modal-panel {
  background: var(--card-bg, #fff);
  color: var(--text, inherit);
  border-radius: 14px;
  width: 100%;
  max-width: 560px;
  max-height: 88vh;
  overflow: auto;
  padding: 16px;
}
.ct-modal-loading,
.ct-modal-error {
  padding: 24px 8px;
  text-align: center;
}
.ct-modal-error-text {
  margin: 0 0 12px;
}
.ct-modal-close-btn {
  border: 1px solid var(--border, rgba(0, 0, 0, 0.15));
  background: transparent;
  color: inherit;
  border-radius: 10px;
  padding: 8px 14px;
  cursor: pointer;
}
</style>
