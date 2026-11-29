<template>
  <div class="word-set-study">
    <DailyJourneyWordTopUp v-if="daily.data.value?.phase === 'add'" :done="daily.data.value.added_count" :total="daily.data.value.add_target" :busy="daily.busy.value" @back="daily.back" />
    <DailyJourneyError v-if="daily.isJourney.value && daily.error.value" :message="daily.error.value" :busy="daily.busy.value" @retry="daily.retry" @back="daily.back" />
    <div class="study-header">
      <button @click="exitStudy" class="btn-exit">
        <Icon name="close" />
      </button>
      <div class="study-progress">
        <span>{{ currentIndex + 1 }} / {{ totalWords }}</span>
      </div>
    </div>
    
    <LgLoader v-if="loading" scene="card" :label="t('wordSets.loadingWords')" />
    <div v-else-if="error" class="error">{{ error }}</div>
    <div v-else-if="currentWord" class="study-card">
      <LgLumiCardLoading
        v-if="loadingCard"
        :message="loadingCardGenerating ? t('wordSets.generatingCard') : t('wordSets.loadingCard')"
      />
      <div v-else-if="currentTrainingCard" class="word-display">
        <h2>{{ currentTrainingCard.display_target || currentTrainingCard.display_word || currentTrainingCard.word_target || currentTrainingCard.word_en || currentWord.display_target || currentWord.display_word || currentWord.word }}</h2>
        <div v-if="currentTrainingCard.transcription" class="transcription-with-audio">
          <div class="transcription">[{{ currentTrainingCard.transcription }}]</div>
          <button
            v-if="currentPronunciationURL"
            class="btn-pronunciation"
            :disabled="playingPronunciation"
            :title="t('wordSets.pronounceAria')"
            :aria-label="t('wordSets.pronounceAria')"
            @click="playCurrentPronunciation"
          >
            <Icon name="play" />
          </button>
        </div>
        <div v-if="formatMorph(currentTrainingCard.morph)" class="morph">
          {{ formatMorph(currentTrainingCard.morph) }}
        </div>
        <div v-if="currentTrainingCard.word_native || currentTrainingCard.word_ru" class="translation">
          {{ currentTrainingCard.word_native || currentTrainingCard.word_ru }}
        </div>
        <div v-if="currentTrainingCard.meaning_target || currentTrainingCard.meaning_en" class="meaning">
          {{ currentTrainingCard.meaning_target || currentTrainingCard.meaning_en }}
        </div>
        <div v-if="currentTrainingCard.example_target || currentTrainingCard.example_en" class="example">
          <strong>{{ t('wordSets.example') }}:</strong> {{ currentTrainingCard.example_target || currentTrainingCard.example_en }}
        </div>
        <div v-if="currentTrainingCard.example_native || currentTrainingCard.example_ru" class="example-ru">
          {{ currentTrainingCard.example_native || currentTrainingCard.example_ru }}
        </div>
      </div>
      <div v-else class="word-display">
        <h2>{{ currentWord.display_target || currentWord.display_word || currentWord.word }}</h2>
      </div>
      
      <div class="study-actions">
        <button @click="markKnown" class="btn btn-know" :disabled="processing || (daily.isJourney.value && (daily.busy.value || daily.hasPendingAction.value))">
          {{ t('wordSets.know') }}
        </button>
        <button @click="markLearn" class="btn btn-learn" :disabled="processing || (daily.isJourney.value && (daily.busy.value || daily.hasPendingAction.value))">
          {{ t('wordSets.learn') }}
        </button>
        <button @click="skipWord" class="btn btn-skip" :disabled="processing || (daily.isJourney.value && (daily.busy.value || daily.hasPendingAction.value))">
          {{ t('wordSets.skip') }}
        </button>
      </div>
    </div>
    <div v-else class="complete-message">
      <h2>{{ t('wordSets.studyComplete') }}</h2>
      <p>{{ t('wordSets.studyCompleteDesc') }}</p>
      <button @click="goBack" class="btn btn-primary">{{ t('wordSets.backToSet') }}</button>
    </div>
  </div>
</template>

<script setup lang="ts">
import LgLoader from '../components/linglow/LgLoader.vue'
import DailyJourneyWordTopUp from '../components/DailyJourneyWordTopUp.vue'
import DailyJourneyError from '../components/DailyJourneyError.vue'
import { useDailyJourneyExercise } from '../composables/useDailyJourneyExercise'
import type { WordsJourneyExercise } from '../api/dailyJourneyClient'
import { ref, computed, onMounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { apiClient } from '../api/client'
import { getGrammarCourseCode } from '../api/grammarClient'
import { emitAppDataEvent } from '../api/cacheInvalidation'
import { showAlert } from '../composables/useDialog'
import Icon from '../components/Icon.vue'
import LgLumiCardLoading from '../components/linglow/LgLumiCardLoading.vue'
import { useAudio } from '../composables/useAudio'

interface WordInfo {
  word_card_id: number
  word: string
  display_word: string
  display_target?: string
  status: 'unknown' | 'in_vocab' | 'known'
}

interface TrainingCard {
  id: number
  word_card_id: number
  word_en: string
  word_target?: string
  transcription?: string
  sense_index: number
  word_ru?: string
  word_native?: string
  meaning_en?: string
  meaning_target?: string
  example_en?: string
  example_target?: string
  example_ru?: string
  example_native?: string
  distractors_ru?: string
  distractors_en?: string
  hint?: string
  pos?: string
  display_word?: string
  display_target?: string
  morph?: MorphInfo
}

interface MorphVerbForms {
  v1?: string
  v2?: string
  v3?: string
}

interface MorphInfo {
  pos?: string
  noun_gender?: string
  article?: string
  opposite_gender_word?: string
  verb_forms?: MorphVerbForms
}

const route = useRoute()
const daily = useDailyJourneyExercise<WordsJourneyExercise>('words')
const router = useRouter()
const { t } = useI18n()
const setId = route.params.setId as string

const loading = ref(true)
const error = ref<string | null>(null)
const words = ref<WordInfo[]>([])
const currentIndex = ref(0)
const processing = ref(false)
const loadingCard = ref(false)
// True once a card fetch has been pending longer than typical DB round-trip time — the backend
// is likely generating a brand-new training card, not just fetching an existing one.
const loadingCardGenerating = ref(false)
let loadingCardGeneratingTimer: ReturnType<typeof setTimeout> | null = null
const currentTrainingCard = ref<TrainingCard | null>(null)
const currentPronunciationURL = ref<string | null>(null)
const playingPronunciation = ref(false)
const { getWordPronunciationURL, playWordPronunciation } = useAudio()

const currentWord = computed(() => {
  if (currentIndex.value >= words.value.length) {
    return null
  }
  return words.value[currentIndex.value]
})

const totalWords = computed(() => {
  return words.value.length
})

const formatMorph = (morph?: MorphInfo): string => {
  if (!morph) return ''
  if (morph.pos === 'noun' && morph.noun_gender) {
    const core = morph.article ? `${morph.article} • ${morph.noun_gender}` : morph.noun_gender
    return morph.opposite_gender_word ? `${core} (${morph.opposite_gender_word})` : core
  }
  if ((morph.pos === 'verb' || morph.pos === 'aux') && morph.verb_forms) {
    const forms = [morph.verb_forms.v1, morph.verb_forms.v2, morph.verb_forms.v3].filter(Boolean)
    if (forms.length > 0) return forms.join(', ')
  }
  return ''
}

// Watch for current word changes and load training card
watch(currentWord, async (newWord) => {
  if (newWord) {
    await loadTrainingCard(newWord.word_card_id)
  } else {
    currentTrainingCard.value = null
    currentPronunciationURL.value = null
  }
})

onMounted(async () => {
  await loadWords()
})

const loadWords = async () => {
  loading.value = true
  error.value = null
  try {
    const data: { word_set: any; words: WordInfo[] } = 
      await apiClient.request(`/api/learning/words/sets/${setId}`)
    const state = daily.isJourney.value ? await daily.ready() : null
    words.value = (data.words || []).filter(w => w.status === 'unknown' && (!state || state.addable?.[Number(setId)]?.includes(w.word_card_id)))
    currentIndex.value = 0
  } catch (error: any) {
    console.error('Failed to load words:', error)
    error.value = error.message || t('wordSets.loadWordsFailed')
  } finally {
    loading.value = false
  }
}

let loadTrainingCardGen = 0

const loadTrainingCard = async (wordCardId: number) => {
  const gen = ++loadTrainingCardGen
  loadingCard.value = true
  loadingCardGenerating.value = false
  currentTrainingCard.value = null
  currentPronunciationURL.value = null
  if (loadingCardGeneratingTimer) clearTimeout(loadingCardGeneratingTimer)
  loadingCardGeneratingTimer = setTimeout(() => {
    if (gen === loadTrainingCardGen) loadingCardGenerating.value = true
  }, 600)
  try {
    const data: { training_card: TrainingCard } = 
      await apiClient.request(`/api/learning/words/sets/${setId}/study?word_card_id=${wordCardId}`)
    if (gen !== loadTrainingCardGen || currentWord.value?.word_card_id !== wordCardId) {
      return
    }
    currentTrainingCard.value = data.training_card
    if (currentTrainingCard.value?.transcription) {
      const pronunciationWord =
        currentTrainingCard.value.word_target ||
        currentTrainingCard.value.word_en ||
        currentWord.value?.word ||
        ''
      const url = pronunciationWord ? await getWordPronunciationURL(pronunciationWord, daily.context.value?.courseCode) : null
      if (gen !== loadTrainingCardGen || currentWord.value?.word_card_id !== wordCardId) {
        return
      }
      currentPronunciationURL.value = url
      // Auto-play the word as soon as it's shown. Guarded by the same generation check so a
      // fast word-switch never plays stale audio. May be blocked by the browser autoplay
      // policy until the user's first gesture (useAudio.unlock handles that).
      if (url && pronunciationWord) {
        playingPronunciation.value = true
        try {
          await playWordPronunciation(pronunciationWord, daily.context.value?.courseCode)
        } catch { /* autoplay may be blocked; the manual play button stays available */ }
        finally {
          playingPronunciation.value = false
        }
      }
    }
  } catch (error: any) {
    console.error('Failed to load training card:', error)
    // Don't show error to user, just continue without card
    if (gen === loadTrainingCardGen) {
      currentTrainingCard.value = null
    }
  } finally {
    if (gen === loadTrainingCardGen) {
      if (loadingCardGeneratingTimer) {
        clearTimeout(loadingCardGeneratingTimer)
        loadingCardGeneratingTimer = null
      }
      loadingCard.value = false
      loadingCardGenerating.value = false
    }
  }
}

const playCurrentPronunciation = async () => {
  if (playingPronunciation.value || !currentTrainingCard.value) return
  const pronunciationWord =
    currentTrainingCard.value.word_target ||
    currentTrainingCard.value.word_en ||
    currentWord.value?.word ||
    ''
  if (!pronunciationWord) return
  playingPronunciation.value = true
  try {
    await playWordPronunciation(pronunciationWord, daily.context.value?.courseCode)
  } finally {
    playingPronunciation.value = false
  }
}

const markKnown = async () => {
  if (!currentWord.value || processing.value) return
  
  processing.value = true
  try {
    if (daily.isJourney.value) {
      await daily.act('add_word', { set_id: Number(setId), word_card_id: currentWord.value.word_card_id, known: true })
      if (daily.error.value) throw new Error(daily.error.value)
    } else await apiClient.request(`/api/learning/words/sets/${setId}/study/know`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ word_card_id: currentWord.value.word_card_id })
    })
    const code = daily.context.value?.courseCode || getGrammarCourseCode()
    if (code) emitAppDataEvent('word-set-updated', code)
    
    // Remove word from list (it's now known, so not in unknown list)
    words.value = words.value.filter(w => w.word_card_id !== currentWord.value!.word_card_id)
    
    // Move to next word (index stays the same, but list is shorter)
    if (currentIndex.value >= words.value.length) {
      currentIndex.value = words.value.length
    }
  } catch (error: any) {
    console.error('Failed to mark as known:', error)
    await showAlert(error.message || t('wordSets.markKnownFailed'))
  } finally {
    processing.value = false
  }
}

const markLearn = async () => {
  if (!currentWord.value || processing.value) return
  
  processing.value = true
  try {
    if (daily.isJourney.value) {
      await daily.act('add_word', { set_id: Number(setId), word_card_id: currentWord.value.word_card_id })
      if (daily.error.value) throw new Error(daily.error.value)
    } else await apiClient.request(`/api/learning/words/sets/${setId}/study/learn`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ word_card_id: currentWord.value.word_card_id })
    })
    const code = daily.context.value?.courseCode || getGrammarCourseCode()
    if (code) emitAppDataEvent('word-set-updated', code)
    
    // Remove word from list (it's now in vocab, so not in unknown list)
    words.value = words.value.filter(w => w.word_card_id !== currentWord.value!.word_card_id)
    
    // Move to next word (index stays the same, but list is shorter)
    if (currentIndex.value >= words.value.length) {
      currentIndex.value = words.value.length
    }
  } catch (error: any) {
    console.error('Failed to add to learning:', error)
    await showAlert(error.message || t('wordSets.addLearningFailed'))
  } finally {
    processing.value = false
  }
}

const skipWord = () => {
  nextWord()
}

const nextWord = () => {
  if (currentIndex.value < words.value.length - 1) {
    currentIndex.value++
  } else {
    // All words reviewed
    currentIndex.value = words.value.length
  }
}

const exitStudy = () => {
  goBack()
}

const goBack = () => {
  router.push({ path: `/learning/words/${setId}`, query: daily.context.value ? { journey_id: daily.context.value.journeyId, journey_step_id: daily.context.value.stepId, course_code: daily.context.value.courseCode } : undefined })
}
</script>

<style scoped>
.word-set-study {
  max-width: 600px;
  margin: 0 auto;
  padding: 20px;
  min-height: 60vh;
  display: flex;
  flex-direction: column;
}

.study-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 32px;
}

.btn-exit {
  background: transparent;
  border: none;
  font-size: 24px;
  cursor: pointer;
  color: var(--text-primary);
  padding: 8px;
  border-radius: 4px;
  transition: background 0.2s;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 40px;
  height: 40px;
}

.btn-exit:hover {
  background: var(--bg-hover);
}

.study-progress {
  font-size: 16px;
  font-weight: 600;
  color: var(--text-secondary);
}

.study-card {
  flex: 1;
  display: flex;
  flex-direction: column;
  justify-content: center;
  align-items: center;
  gap: 48px;
}

.word-display {
  text-align: center;
  overflow-x: auto;
  overflow-y: visible;
  width: 100%;
}

.word-display h2 {
  font-size: 48px;
  margin: 0;
  color: var(--text-primary);
  white-space: nowrap;
}

.transcription {
  font-size: 18px;
  color: var(--text-secondary);
  white-space: nowrap;
  font-family: 'Arial Unicode MS', 'Lucida Sans Unicode', 'Charis SIL', 'Doulos SIL', 'Gentium Plus', 'DejaVu Sans', Arial, sans-serif;
  font-style: italic;
}

.transcription-with-audio {
  margin-top: 8px;
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.btn-pronunciation {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  border-radius: 50%;
  border: 1px solid var(--border-color);
  background: var(--bg-secondary);
  color: var(--text-primary);
  cursor: pointer;
  padding: 0;
}

.btn-pronunciation:hover:not(:disabled) {
  background: var(--bg-hover, rgba(0, 0, 0, 0.06));
}

.btn-pronunciation:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}

.translation {
  font-size: 24px;
  color: var(--text-primary);
  margin-top: 16px;
  font-weight: 600;
}

.morph {
  margin-top: 8px;
  font-size: 13px;
  color: var(--text-secondary);
}

.meaning {
  font-size: 16px;
  color: var(--text-secondary);
  margin-top: 16px;
  font-style: italic;
}

.example {
  font-size: 16px;
  color: var(--text-primary);
  margin-top: 24px;
  padding: 16px;
  background: var(--bg-hover, rgba(0, 0, 0, 0.05));
  border-radius: 8px;
}

.example-ru {
  font-size: 14px;
  color: var(--text-secondary);
  margin-top: 8px;
  padding: 0 16px;
}

.study-actions {
  display: flex;
  gap: 16px;
  flex-wrap: wrap;
  justify-content: center;
}

.btn {
  padding: 16px 32px;
  border: none;
  border-radius: 8px;
  font-size: 16px;
  font-weight: 600;
  cursor: pointer;
  transition: all 0.2s;
  min-width: 120px;
}

.btn:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.btn-know {
  background-color: var(--color-success, #10b981);
  color: white;
}

.btn-know:hover:not(:disabled) {
  background-color: #059669;
}

.btn-learn {
  background-color: var(--color-primary, #3b82f6);
  color: white;
}

.btn-learn:hover:not(:disabled) {
  background-color: #2563eb;
}

.btn-skip {
  background-color: var(--color-secondary, #6b7280);
  color: white;
}

.btn-skip:hover:not(:disabled) {
  background-color: #4b5563;
}

.complete-message {
  flex: 1;
  display: flex;
  flex-direction: column;
  justify-content: center;
  align-items: center;
  text-align: center;
  gap: 24px;
}

.complete-message h2 {
  margin: 0;
  font-size: 32px;
}

.complete-message p {
  font-size: 18px;
  color: var(--text-secondary);
}

.loading, .error {
  text-align: center;
  padding: 40px;
  color: var(--text-secondary);
}

.error {
  color: var(--color-danger, #ef4444);
}

@media (max-width: 768px) {
  .word-display h2 {
    font-size: 36px;
  }
  
  .study-actions {
    flex-direction: column;
    width: 100%;
  }
  
  .btn {
    width: 100%;
  }
}
</style>
