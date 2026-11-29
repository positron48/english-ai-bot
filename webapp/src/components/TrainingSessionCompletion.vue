<template>
  <div class="card completion-screen">
    <div class="completion-percentage">
      <div class="score-and-reaction">
        <div class="percentage-circle-wrapper">
          <svg class="percentage-circle" viewBox="0 0 120 120">
            <circle class="percentage-circle-bg" cx="60" cy="60" r="54" fill="none" stroke="var(--bg-secondary, rgba(0, 0, 0, 0.1))" stroke-width="8" />
            <circle class="percentage-circle-outline" cx="60" cy="60" r="54" fill="none" :stroke="percentageColor" stroke-width="8" stroke-opacity="0.2" />
            <circle
              class="percentage-circle-fill"
              cx="60"
              cy="60"
              r="54"
              fill="none"
              :stroke="percentageColor"
              stroke-width="8"
              stroke-linecap="round"
              :style="{ strokeDasharray: circumference, strokeDashoffset: percentageOffset }"
            />
          </svg>
          <div class="percentage-text">
            <span class="percentage-number">{{ animatedPercentage }}%</span>
            <span class="percentage-ratio">{{ correctCards }}/{{ totalCards }}</span>
          </div>
        </div>
        <LgLumiMotion v-if="totalCards > 0" :scene="accuracyPercentage >= 70 ? 'clap' : 'support'" :size="112" />
      </div>

      <div class="motivational-message" :class="messageClass">
        <p class="message-text">{{ motivationalMessage }}</p>
      </div>

      <div
        v-if="completionActionsVisible"
        class="completion-actions"
      >
        <div
          v-if="showWordTrainingAvailability"
          class="remaining-cards-info"
        >
          <span class="remaining-text">
            <span class="remaining-label">{{ t('training.available') }}</span>
            {{ availableForTraining }} {{ (t as any)('common.cards', availableForTraining) }}
            <span v-if="estimatedTimeForRemaining">({{ estimatedTimeForRemaining }})</span>
          </span>
        </div>
        <button
          v-if="showContinueButton && continueButtonEnabled"
          type="button"
          class="btn btn-primary btn-continue"
          @click="$emit('continue')"
        >
          {{ continueLabel || t('training.continueTraining') || 'Continue Training' }}
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAudio } from '../composables/useAudio'
import LgLumiMotion from './linglow/LgLumiMotion.vue'

const props = withDefaults(defineProps<{
  totalCards: number
  correctCards: number
  statsLoaded?: boolean
  availableForTraining?: number | null
  estimatedTimeForRemaining?: string | null
  continueLabel?: string
  showContinueButton?: boolean
  soundsEnabled?: boolean
  soundTheme?: string
  /** If true, show primary action even with 0 due word cards (e.g. restart grammar training) */
  showContinueWithoutDueCards?: boolean
}>(), {
  statsLoaded: false,
  availableForTraining: null,
  estimatedTimeForRemaining: null,
  continueLabel: '',
  showContinueButton: true,
  soundsEnabled: true,
  soundTheme: 'tick',
  showContinueWithoutDueCards: false,
})

defineEmits<{ (e: 'continue'): void }>()

const { t, tm } = useI18n()
const { playVictory, playDefeat } = useAudio()

const showWordTrainingAvailability = computed(
  () => !props.showContinueWithoutDueCards && props.statsLoaded && props.availableForTraining !== null
)

const completionActionsVisible = computed(() => {
  if (props.showContinueWithoutDueCards) {
    return true
  }
  return props.statsLoaded && props.availableForTraining !== null
})

const continueButtonEnabled = computed(() => {
  if (props.showContinueWithoutDueCards) {
    return true
  }
  return (props.availableForTraining ?? 0) > 0
})

const animatedPercentage = ref(0)
const percentageAnimationComplete = ref(false)
const animatedPercentageOffset = ref(0)

const accuracyPercentage = computed(() => {
  if (!props.totalCards) return 0
  return Math.round((props.correctCards / props.totalCards) * 100)
})
const circumference = computed(() => 2 * Math.PI * 54)
const percentageOffset = computed(() => {
  if (!percentageAnimationComplete.value) return animatedPercentageOffset.value
  return circumference.value * (1 - animatedPercentage.value / 100)
})
const percentageColor = computed(() => {
  const percent = accuracyPercentage.value
  if (percent >= 90) return '#10b981'
  if (percent >= 70) return '#3b82f6'
  if (percent >= 50) return '#f59e0b'
  return '#ef4444'
})

function phraseList(key: string): string[] {
  const raw = tm(key) as unknown
  if (!Array.isArray(raw)) return []
  return raw.filter((x): x is string => typeof x === 'string' && x.length > 0)
}

const motivationalBuckets = computed(() => ({
  excellent: phraseList('trainingFeedback.motivational.excellent'),
  great: phraseList('trainingFeedback.motivational.great'),
  good: phraseList('trainingFeedback.motivational.good'),
  okay: phraseList('trainingFeedback.motivational.okay'),
  needsWork: phraseList('trainingFeedback.motivational.needsWork'),
  poor: phraseList('trainingFeedback.motivational.poor'),
}))

const generateMessageWeights = (count: number) => {
  if (count <= 0) return []
  if (count === 1) return [100]
  const weights: number[] = []
  for (let i = 0; i < count; i++) {
    const ratio = i / (count - 1)
    weights.push(30 * Math.pow(1 / 30, ratio))
  }
  const sum = weights.reduce((a, b) => a + b, 0)
  return weights.map((w) => (w * 100) / sum)
}
const getWeightedMessage = (messages: string[]) => {
  if (!messages.length) return ''
  if (messages.length === 1) return messages[0]
  const cumulative: number[] = []
  let sum = 0
  for (const weight of generateMessageWeights(messages.length)) {
    sum += weight
    cumulative.push(sum)
  }
  const random = Math.random() * 100
  for (let i = 0; i < cumulative.length; i++) {
    if (random <= cumulative[i]) return messages[i]
  }
  return messages[0]
}
const pickNonEmpty = (preferred: string[], fallback: string[]) => (preferred.length > 0 ? preferred : fallback)
const motivationalMessage = computed(() => {
  const percent = accuracyPercentage.value
  const b = motivationalBuckets.value
  const messages = percent >= 95 ? pickNonEmpty(b.excellent, b.great)
    : percent >= 90 ? pickNonEmpty(b.great, b.good)
      : percent >= 80 ? pickNonEmpty(b.good, b.okay)
        : percent >= 70 ? pickNonEmpty(b.okay, b.needsWork)
          : percent >= 50 ? pickNonEmpty(b.needsWork, b.poor)
            : pickNonEmpty(b.poor, b.needsWork)
  return getWeightedMessage(messages)
})
const messageClass = computed(() => {
  const percent = accuracyPercentage.value
  if (percent >= 90) return 'message-excellent'
  if (percent >= 70) return 'message-good'
  if (percent >= 50) return 'message-okay'
  return 'message-needs-improvement'
})

watch([() => props.totalCards, () => props.correctCards], (_result, _previous, onCleanup) => {
  animatedPercentage.value = 0
  animatedPercentageOffset.value = circumference.value
  percentageAnimationComplete.value = false
  const target = accuracyPercentage.value
  const duration = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ? 0 : 1500
  let frame: number
  const startTime = Date.now()
  const animate = () => {
    const progress = duration ? Math.min((Date.now() - startTime) / duration, 1) : 1
    const eased = 1 - Math.pow(1 - progress, 3)
    animatedPercentage.value = Math.round(target * eased)
    animatedPercentageOffset.value = circumference.value * (1 - (eased * target) / 100)
    if (progress < 1) frame = requestAnimationFrame(animate)
    else {
      animatedPercentage.value = target
      animatedPercentageOffset.value = circumference.value * (1 - target / 100)
      percentageAnimationComplete.value = true
    }
  }
  frame = requestAnimationFrame(animate)
  onCleanup(() => cancelAnimationFrame(frame))
}, { immediate: true })

watch([() => percentageAnimationComplete.value, () => accuracyPercentage.value], ([complete, percentage]) => {
  if (!complete || !props.soundsEnabled) return
  if (percentage > 90) playVictory(props.soundTheme)
  else if (percentage < 10) playDefeat(props.soundTheme)
})
</script>

<style scoped>
.completion-screen { text-align: center; position: relative; overflow: hidden; padding: 40px 20px; }
.completion-percentage { margin: 20px 0; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 24px; }
.score-and-reaction { display: flex; align-items: center; justify-content: center; gap: 4px; flex-wrap: wrap; max-width: 100%; }
.percentage-circle-wrapper { position: relative; width: clamp(132px, 38vw, 200px); aspect-ratio: 1; flex-shrink: 0; }
.percentage-circle { width: 100%; height: 100%; transform: rotate(-90deg); }
.percentage-circle-bg { opacity: 0.2; }
.percentage-circle-fill { transition: stroke 0.3s ease; }
.percentage-text { position: absolute; top: 50%; left: 50%; transform: translate(-50%, -50%); text-align: center; display: flex; flex-direction: column; align-items: center; gap: 4px; }
.percentage-number { font-size: 48px; font-weight: 700; color: var(--text-primary); line-height: 1; }
.percentage-ratio { font-size: 20px; font-weight: 500; color: var(--text-secondary); opacity: 0.85; line-height: 1; }
.motivational-message { padding: 18px 28px; border-radius: 12px; max-width: 600px; width: 100%; text-align: center; }
.message-text { margin: 0; font-size: 18px; font-weight: 500; line-height: 1.5; }
.message-excellent { background: linear-gradient(135deg, rgba(16, 185, 129, 0.15) 0%, rgba(5, 150, 105, 0.15) 100%); color: var(--color-success, #10b981); border: 2px solid rgba(16, 185, 129, 0.3); }
.message-good { background: linear-gradient(135deg, rgba(59, 130, 246, 0.15) 0%, rgba(37, 99, 235, 0.15) 100%); color: #3b82f6; border: 2px solid rgba(59, 130, 246, 0.3); }
.message-okay { background: linear-gradient(135deg, rgba(245, 158, 11, 0.15) 0%, rgba(217, 119, 6, 0.15) 100%); color: #f59e0b; border: 2px solid rgba(245, 158, 11, 0.3); }
.message-needs-improvement { background: linear-gradient(135deg, rgba(239, 68, 68, 0.15) 0%, rgba(220, 38, 38, 0.15) 100%); color: #ef4444; border: 2px solid rgba(239, 68, 68, 0.3); }
.completion-actions { width: 100%; max-width: 420px; display: flex; flex-direction: column; gap: 12px; }
.remaining-cards-info { padding: 10px 14px; border-radius: 10px; background: var(--bg-secondary); color: var(--text-secondary); }
.remaining-label { font-weight: 600; margin-right: 6px; }
.btn-continue { width: 100%; }
</style>
