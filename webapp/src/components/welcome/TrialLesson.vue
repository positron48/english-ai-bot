<template>
  <section id="lesson" class="trial wrap" aria-labelledby="sample-title">
    <div class="label"><LgIcon name="sparkles" :s="18" />{{ t('welcome.mini.label') }}</div>
    <h2 id="sample-title">{{ t('welcome.mini.title') }}</h2>
    <div class="lesson">
      <img class="scene" src="../../assets/linglow/art/market-scene-v1.webp" loading="lazy" alt="" />
      <div class="exercise">
        <div class="tools">
          <div class="switch" role="group" :aria-label="t('common.language')">
            <button v-for="lang in languages" :key="lang" :aria-pressed="lang === course" @click="reset(lang)">
              {{ t('welcome.mini.' + lang) }}
            </button>
          </div>
          <span>{{ index + 1 }} / {{ questions[course].length }}</span>
        </div>
        <div aria-live="polite">
          <p class="prompt">{{ t('welcome.mini.prompt') }}</p>
          <p class="phrase" :lang="course">{{ question.prefix }} <strong :class="{ filled: answered }">{{ answered ? answer : '____' }}</strong>{{ question.rest }}
            <button v-if="course === 'es' && index === 0" class="listen" :aria-label="t('welcome.mini.audio')" @click="listen">
              <LgIcon name="sound" :s="19" />
            </button>
          </p>
          <p v-if="audioError" class="translation">{{ t('welcome.mini.audioError') }}</p>
          <p v-if="locale !== course" class="translation">{{ t('welcome.mini.translation.' + index) }}</p>
          <p v-else-if="index === 0" class="translation">{{ t('welcome.mini.clue') }}</p>
        </div>
        <div class="choices" :lang="course">
          <button v-for="(word, i) of question.choices" :key="index + word" :disabled="answered"
            :class="{ correct: answered && i === question.key, missed: i === selection && word !== answer }"
            @click="choose(i)">
            <LgIcon v-if="answered && i === question.key" name="check" :s="16" />
            <LgIcon v-else-if="i === selection" name="x" :s="16" />{{ word }}
          </button>
        </div>
        <div role="status">
          <div v-if="answered" class="feedback">
            <p><b>{{ t(selection === question.key ? 'welcome.mini.correct' : 'welcome.mini.incorrect') }}</b>
              {{ t('welcome.mini.hints.' + course + '.' + index) }}</p>
            <button v-if="index + 1 < questions[course].length" class="link" @click="advance">
              {{ t('welcome.mini.next') }}<LgIcon name="arrow-right" :s="18" />
            </button>
            <div v-else class="links">
              <b>{{ t('welcome.mini.result') }} · {{ score }} / {{ index + 1 }}</b>
              <button class="link" @click="reset(course)">{{ t('welcome.mini.again') }}</button>
              <button class="link" @click="$emit('start')">{{ t('welcome.login') }} <LgIcon name="arrow-right" :s="16" /></button>
            </div>
          </div>
        </div>
      </div>
    </div>
    <audio ref="narration" :src="'/app/tour/market.mp3'" preload="none" lang="es"></audio>
  </section>
</template>

<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import LgIcon from '../linglow/LgIcon.vue'

defineEmits<{ start: [] }>()
const { t, locale } = useI18n()
const languages = ['es', 'en'] as const
type Language = typeof languages[number]
const questions = {
  es: [
    { prefix: 'En esta foto hay un', rest: ' al aire libre.', choices: ['jardín', 'mercado', 'puerto'], key: 1 },
    { prefix: 'Compro fruta', rest: ' el mercado.', choices: ['en', 'por', 'sin'], key: 0 },
    { prefix: '¿Cuánto', rest: ' estos tomates?', choices: ['cuesta', 'cuesto', 'cuestan'], key: 2 },
  ],
  en: [
    { prefix: 'This photo shows an open-air', rest: '.', choices: ['garden', 'market', 'theatre'], key: 1 },
    { prefix: 'I buy fruit', rest: ' the market.', choices: ['for', 'with', 'at'], key: 2 },
    { prefix: 'How', rest: ' are these tomatoes?', choices: ['much', 'many', 'long'], key: 0 },
  ],
}
const course = ref<Language>(locale.value === 'es' ? 'en' : 'es')
const index = ref(0)
const selection = ref(-1)
const score = ref(0)
const narration = ref<HTMLAudioElement>()
const audioError = ref(false)
const question = computed(() => questions[course.value][index.value])
const answer = computed(() => question.value.choices[question.value.key])
const answered = computed(() => selection.value >= 0)
function choose(i: number) {
  if (answered.value) return
  selection.value = i
  if (question.value.key === i) score.value++
}
function stop() {
  narration.value?.pause()
  audioError.value = false
}
function reset(lang: Language) {
  stop()
  course.value = lang
  index.value = score.value = 0
  selection.value = -1
}
function advance(event: Event) {
  stop()
  const panel = (event.currentTarget as HTMLElement).closest('.exercise')
  index.value++
  selection.value = -1
  nextTick(() => panel?.querySelector<HTMLButtonElement>('.choices button')?.focus())
}
async function listen() {
  if (!narration.value) return
  audioError.value = false
  narration.value.currentTime = 0
  try { await narration.value.play() } catch (error) {
    if ((error as Error).name !== 'AbortError') audioError.value = true
  }
}
defineExpose({ stop })
</script>

<style scoped>
.trial { padding-block: 70px 96px; }
.label, h2 { justify-content: center; text-align: center; }
.lesson { display: grid; grid-template-columns: 41% 1fr; border-radius: 30px; background: #fffefa; border: 1px solid #e6dfce; box-shadow: 0 16px 42px #5645160c; margin-top: 40px; overflow: hidden; }
.scene { width: 100%; height: 100%; min-height: 340px; object-fit: cover; object-position: 35% center; }
.exercise { padding: clamp(24px, 3.2vw, 52px); align-self: center; }
.tools, .choices, .links, .choices button, .switch { display: flex; align-items: center; gap: 10px; }
.tools { justify-content: space-between; font-size: 13px; font-weight: 600; color: var(--muted); }
.switch { background: #f3efe3; padding: 4px; border-radius: 22px; gap: 0; }
.switch button { border-radius: 20px; padding: 9px 16px; }
.switch [aria-pressed="true"] { color: var(--green); background: white; box-shadow: 0 2px 6px #44320e16; }
.prompt { margin-top: 28px; font-size: 14px; color: var(--muted); }
.phrase { font: 500 clamp(23px, 2.2vw, 32px)/1.4 Lora,serif; margin: 9px 0 6px; }
strong { color: var(--green); font-weight: 600; }
.filled { background: #e6f4d8; border-radius: 6px; padding: 0 3px; }
.translation { color: var(--muted); font-size: 15px; line-height: 1.6; }
.listen { display: inline-grid; place-items: center; width: 36px; height: 36px; border-radius: 100%; color: var(--green); background: #ebf1df; vertical-align: middle; }
.choices, .links { flex-wrap: wrap; margin-top: 22px; }
.choices button { border: 1px solid #dbdbca; font-weight: 550; padding: 13px 20px; border-radius: 13px; box-shadow: 0 3px #f1eddf; gap: 5px; }
.choices button:hover:not(:disabled), .choices .correct { background: #e3f2d5; border-color: #62954f; color: var(--green); }
.choices .missed { color: #983d26; background: #fbe8e0; border-color: #db977f; }
.choices button:disabled { cursor: auto; }
.feedback { margin-top: 22px; font-size: 15px; line-height: 1.55; }
.feedback b { color: var(--green); }
.feedback p + .link { margin-top: 14px; }
.links { gap: 12px 22px; }
@media (max-width: 760px) {
  .lesson { grid-template-columns: 1fr; margin-top: 24px; border-radius: 22px; }
  .scene { height: clamp(145px, 47vw, 245px); min-height: 0; object-position: 35% 44%; }
  .trial { padding-block: 40px 56px; }
  .exercise { padding: 20px 16px 26px; }
  .switch button { padding: 9px 10px; }
  .choices { gap: 8px; }
  .choices button { padding: 12px 10px; font-size: 14px; }
}
</style>
