<template>
  <section v-if="visible && online" class="first-steps" aria-labelledby="guide-label">
    <button class="dismiss" type="button" :aria-label="t('firstSteps.hide')" :title="t('firstSteps.hide')" @click="dismiss">
      <LgIcon name="x" :s="18" aria-hidden="true" />
    </button>
    <div class="art" aria-hidden="true"><LgLumi :size="148" :pose="pose" contained /></div>
    <div class="copy" aria-live="polite">
      <div class="label">
        <span id="guide-label">{{ t('firstSteps.title') }}</span>
        <span class="meter" aria-hidden="true">
          <span v-for="i in 3" :key="i" :class="{ complete: i < step, active: i === step }" />
        </span>
        <span v-if="step <= 3">{{ t('lg.exerciseCounter', { current: step, total: 3 }) }}</span>
        <LgIcon v-else name="check" :s="16" aria-hidden="true" />
      </div>
      <h2 v-if="next === 'word' && example" :lang="example.lang">
        {{ example.start }} <em>{{ example.word }}</em>.
      </h2>
      <h2 v-else>{{ t(`firstSteps.${next}Title`) }}</h2>
      <p>
        <template v-if="next === 'word' && example && locale !== example.lang">{{ t('firstSteps.translation') }} </template>
        {{ t(`firstSteps.${next}Hint`) }}
      </p>
    </div>
    <div class="actions">
      <button v-if="next === 'word' && example" type="button" class="primary" @click="$emit('add', example.word)">
        {{ t('firstSteps.add', { word: example.word }) }} <span aria-hidden="true">→</span>
      </button>
      <router-link v-else class="primary" :to="destination">
        {{ t(`firstSteps.${next}Action`) }} <span aria-hidden="true">→</span>
      </router-link>
      <router-link v-if="progress.allowPlacement" class="secondary" to="/learning/placement-test">
        {{ t('placement.title') }}
      </router-link>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { currentUserScope } from '../api/sessionScope'
import type { FirstStepsProgress } from '../utils/firstSteps'
import type { GrammarContinueChapter } from '../utils/grammarContinueChapter'
import LgIcon from './linglow/LgIcon.vue'
import LgLumi from './linglow/LgLumi.vue'

const props = defineProps<{ progress: FirstStepsProgress; chapter: GrammarContinueChapter | null }>()
defineEmits<{ add: [word: string] }>()
const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const next = computed(() => props.progress.next)
const step = computed(() => ({ word: 1, practice: 2, grammar: 3, done: 4 })[next.value])
const pose = computed(() => ({ word: 'welcome', practice: 'pencil', grammar: 'book', done: 'clapping' } as const)[next.value])
const example = computed(() => {
  if (props.progress.course === 'es_ru') return { lang: 'es', start: 'Nos vemos en el', word: 'mercado' }
  if (props.progress.course === 'en_ru') return { lang: 'en', start: 'See you at the', word: 'market' }
  return null
})
const destination = computed(() => ({
  word: '/learning/words',
  practice: '/training',
  grammar: props.chapter?.url || '/learning/grammar',
  done: '/progress',
})[next.value])

// The dashboard keys this component by course. Store the preference only, never
// a step number: lessons, the bot and another device can all change progress.
const owner = currentUserScope()
const key = `linglow.firstSteps.v1:${owner}:${props.progress.course}`
const online = ref(navigator.onLine !== false)
const visible = ref(false)

function remember(value: 'open' | 'hidden') {
  if (owner === 'anon' || owner !== currentUserScope()) return
  try { localStorage.setItem(key, value) } catch { /* The guide still works for this visit. */ }
}
function dismiss() {
  visible.value = false
  remember('hidden')
}
function syncOnline() {
  online.value = navigator.onLine !== false
}
onMounted(() => {
  window.addEventListener('offline', syncOnline)
  window.addEventListener('online', syncOnline)
})
onUnmounted(() => {
  window.removeEventListener('offline', syncOnline)
  window.removeEventListener('online', syncOnline)
})

let preference: string | null = null
try { preference = localStorage.getItem(key) } catch { /* Optional browser preference. */ }
visible.value = owner !== 'anon' && (preference === 'open' || (!preference && props.progress.isNew))
watch(() => route.query.guide, requested => {
  if (requested !== '1') return
  visible.value = true
  void router.replace({ query: { ...route.query, guide: undefined } })
}, { immediate: true })

// Show the congratulations once, then retire the guide on the next visit.
watch([visible, next], () => {
  if (visible.value) remember(next.value === 'done' ? 'hidden' : 'open')
}, { immediate: true })
</script>

<style scoped>
.first-steps {
  display: grid;
  position: relative;
  grid-template-columns: minmax(0, 1fr) 156px;
  align-items: center;
  gap: 14px 20px;
  padding: 22px 34px 22px 26px;
  border: 1px solid var(--border-green);
  border-radius: 22px;
  background: radial-gradient(ellipse at 92% 70%, color-mix(in srgb, var(--luz) 26%, transparent), transparent 60%), var(--card-bg);
  box-shadow: var(--shadow-soft);
}
.dismiss {
  position: absolute;
  top: 3px;
  right: 3px;
  display: grid;
  place-items: center;
  width: 40px;
  height: 40px;
  cursor: pointer;
  border: none;
  border-radius: 50%;
  color: var(--subtext);
  background: transparent;
}
.dismiss:hover { background: var(--chip-bg); }
.art { grid-column: 2; grid-row: 1 / 3; display: flex; justify-content: center; pointer-events: none; }
.label { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; font-size: 12px; font-weight: 600; color: var(--chip-text); }
.meter { display: flex; gap: 4px; }
.meter span { width: 18px; height: 5px; background: var(--progress-track); border-radius: 6px; }
.meter .complete { background: var(--chip-text); }
.meter .active { background: var(--dorado); }
h2 { font-size: clamp(22px, 3vw, 29px); line-height: 1.2; margin: 10px 0 7px; text-wrap: balance; }
em { color: var(--chip-text); font-style: normal; box-shadow: inset 0 -0.22em color-mix(in srgb, var(--luz) 45%, transparent); }
p { max-width: 56ch; color: var(--subtext); line-height: 1.55; font-size: 14px; }
.actions { display: flex; align-items: center; gap: 6px 20px; flex-wrap: wrap; }
.actions > * {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 12px;
  min-height: 44px;
  font: inherit;
  font-size: 14px;
  font-weight: 600;
  text-decoration: none;
  cursor: pointer;
  color: var(--chip-text);
}
.actions .primary {
  background: var(--btn-gradient);
  color: #fff;
  border-radius: 13px;
  padding: 10px 16px;
  border: 1px solid var(--btn-border);
  box-shadow: var(--btn-shadow);
}
.primary span { font-size: 18px; }
.primary:hover { filter: brightness(1.1); }
.secondary:hover { text-decoration: underline; text-underline-offset: 3px; }
.first-steps :focus-visible { outline: 3px solid var(--hoja); outline-offset: 2px; }
@media (max-width: 640px) {
  .first-steps { grid-template-columns: minmax(0, 1fr) 92px; gap: 13px 0; padding: 17px; }
  .art { grid-row: 1; align-self: end; }
  .art :deep(img) { width: 106px !important; }
  .actions { grid-column: 1 / -1; gap: 4px 14px; }
  .actions > * { font-size: 13px; }
  .actions .primary { padding-inline: 12px; }
  .label { font-size: 11px; gap: 6px; }
  .meter span { width: 10px; }
  p { font-size: 13px; }
}
@media (max-width: 420px) {
  .first-steps { grid-template-columns: minmax(0, 1fr) 76px; }
  .label { margin-right: -38px; }
  .art { align-self: center; margin-top: 20px; }
  .art :deep(img) { width: 86px !important; }
  .actions > * { width: 100%; }
  .actions .secondary { min-height: 40px; }
}
</style>
