<template>
  <div class="card completion-screen">
    <SessionResult :kind="kind" :correct="correctCards" :total="totalCards" :sounds-enabled="soundsEnabled" />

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
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import SessionResult from './SessionResult.vue'

const props = withDefaults(defineProps<{
  totalCards: number
  correctCards: number
  statsLoaded?: boolean
  availableForTraining?: number | null
  estimatedTimeForRemaining?: string | null
  continueLabel?: string
  showContinueButton?: boolean
  soundsEnabled?: boolean
  kind?: 'words' | 'grammar'
  /** If true, show primary action even with 0 due word cards (e.g. restart grammar training) */
  showContinueWithoutDueCards?: boolean
}>(), {
  statsLoaded: false,
  availableForTraining: null,
  estimatedTimeForRemaining: null,
  continueLabel: '',
  showContinueButton: true,
  soundsEnabled: true,
  kind: 'words',
  showContinueWithoutDueCards: false,
})

defineEmits<{ (e: 'continue'): void }>()

const { t } = useI18n()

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

</script>

<style scoped>
.completion-screen { display: grid; justify-items: center; gap: 16px; padding: 18px; text-align: center; }
.completion-actions { width: 100%; max-width: 420px; display: flex; flex-direction: column; gap: 12px; }
.remaining-cards-info { padding: 10px 14px; border-radius: 10px; background: var(--bg-secondary); color: var(--text-secondary); }
.remaining-label { font-weight: 600; margin-right: 6px; }
.btn-continue { width: 100%; }
</style>
