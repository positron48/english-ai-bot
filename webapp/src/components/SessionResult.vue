<template>
  <div :key="resultKey" class="session-result" :data-stars="stars">
    <div v-if="total > 0" class="stage" role="img" :aria-label="t('sessionResult.stars', { count: stars })">
      <svg class="backdrop" viewBox="0 0 320 192" aria-hidden="true">
        <template v-if="stars">
          <g fill="#d5a23b" opacity=".085">
            <path v-for="i in 21" :key="i" d="M160 172l-5 -170h10Z" :transform="`rotate(${(i - 11) * 9} 160 172)`" />
          </g>
          <g fill="none" stroke="#be914a" opacity=".24">
            <path d="M-20 141Q160 -38 340 141" />
            <path d="M-14 150Q160 -26 334 150" stroke-dasharray="2 6" />
          </g>
          <g fill="#c58d32" opacity=".45">
            <circle cx="27" cy="70" r="1.5" /><circle cx="278" cy="47" r="1.1" />
            <circle cx="55" cy="120" r="1.5" /><circle cx="283" cy="125" r="1.2" />
          </g>
          <g fill="#c99439">
            <path v-for="[x,y,size] in glints" :key="x" d="M0 -1Q0 0 1 0Q0 0 0 1Q0 0 -1 0Q0 0 0 -1Z" :transform="`translate(${x} ${y}) scale(${size})`" />
          </g>
          <ellipse cx="160" cy="183" rx="30" ry="4.1" fill="#9e803f" opacity=".18" />
        </template>
        <template v-else>
          <g fill="none" stroke="#95a38b" opacity=".27">
            <ellipse cx="160" cy="142" rx="111" ry="24" />
            <path d="M-8 144Q56 192 143 185M181 185Q264 189 326 137" stroke-dasharray="2 5" />
          </g>
          <ellipse cx="160" cy="175" rx="43" ry="4" fill="#758068" opacity=".17" />
        </template>
      </svg>
      <div class="lumi" aria-hidden="true">
        <template v-if="stars < 2">
          <img class="body" :src="stars ? heart : thought" alt="" />
          <img class="gesture" :src="stars ? heart : thought" alt="" />
        </template>
        <picture v-else>
          <source media="(prefers-reduced-motion: no-preference)" :srcset="stars === 2 ? clap : trophyReady ? trophy : trophyStart" />
          <img :src="stars === 2 ? clapStill : trophyStill" alt="" />
        </picture>
      </div>
      <svg v-if="stars" class="awards" viewBox="0 0 320 192" aria-hidden="true">
        <defs>
          <linearGradient :id="gradientId" x1="0" y1="0" x2=".65" y2="1">
            <stop stop-color="#fff0a5" /><stop offset=".42" stop-color="#ffd260" /><stop offset="1" stop-color="#e9ac3f" />
          </linearGradient>
        </defs>
        <g v-for="([x, y, size, tilt], i) in slots" :key="i" :transform="`translate(${x} ${y}) rotate(${tilt}) scale(${size / 44})`" :style="{ '--delay': (105 + i * 310) + 'ms' }">
          <path :d="starPath" fill="var(--result-paper)" stroke="#bba779" stroke-width="1.35" opacity=".85" />
          <template v-if="i < stars">
            <circle class="ring" r="27" stroke="#d2a24e" stroke-width="1.4" fill="none" />
            <g class="seal">
              <path :d="starPath" transform="translate(0 1.6)" fill="#ae7023" stroke="#a36d22" stroke-width="1.4" />
              <path :d="starPath" :fill="`url(#${gradientId})`" stroke="#b8872d" stroke-width=".95" />
              <path d="M0 -19L0 0 -6.5 -7.5Z" fill="#fff5bd" />
              <path d="M0 0L7 -7.5 19 -6.2Z" fill="#ffed9c" />
              <path d="M0 0L11 4.4 12.5 18.5Z" fill="#db9b36" />
              <path d="M0 0L0 13 -12 19Z" fill="#ffe38a" />
              <path d="M0 0L-10.5 4.5 -19.5 -5.5Z" fill="#f1b946" />
              <path d="M-16 -5.1L-6 -6.2 -2 -15" stroke="#fff7ce" stroke-width="1.15" stroke-linecap="round" fill="none" />
            </g>
          </template>
        </g>
      </svg>
    </div>
    <div class="copy">
      <h2>{{ t(headline) }}</h2>
      <p>{{ t(kind === 'verbs' ? 'sessionResult.unassistedRatio' : 'sessionResult.ratio', { correct, total }) }}</p>
      <p v-if="kind === 'words' && correct < total">{{ t(correct === 0 ? 'sessionResult.allWords' : 'sessionResult.missedWords') }}</p>
      <p v-if="kind === 'test' && !stars && total > 0">{{ t('sessionResult.passThreshold', { count: Math.ceil(total / 2), total }) }}</p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import thought from '../assets/linglow/art/lumi-quizzical.png'
import heart from '../assets/linglow/art/lumi-with-heart.png'
import clap from '../assets/linglow/motion/clap.webp'
import clapStill from '../assets/linglow/motion/clap-still.webp'
import trophy from '../assets/linglow/motion/trophy.webp'
import trophyStill from '../assets/linglow/motion/trophy-still.webp'
import trophyStart from '../assets/linglow/results/trophy-start.webp'
import { playResultAudio } from '../composables/useResultAudio'
import { resultStars, type ResultKind } from '../utils/resultStars'

const props = defineProps<{ kind: ResultKind, correct: number, total: number, passed?: boolean, soundsEnabled: boolean }>()
const { t } = useI18n()
const gradientId = useId()
const stars = computed(() => resultStars(props.kind, props.correct, props.total, props.passed))
const resultKey = computed(() => [props.kind, props.correct, props.total, stars.value].join('-'))
const headline = computed(() => {
  if (props.kind === 'test') return stars.value ? 'sessionResult.passed' : 'sessionResult.failed'
  if (stars.value === 3) return props.correct === props.total ? 'sessionResult.perfect' : 'sessionResult.keepItUp'
  return stars.value === 2 ? 'sessionResult.good' : 'sessionResult.complete'
})
const slots = [[79,75,55,-13], [160,46,68,0], [241,75,55,13]]
const glints = [[43,48,5], [268,105,5], [106,104,3]]
const starPath = 'M0 -22 Q1 -22 2 -20 L7 -8 L20 -7 Q23 -7 21 -4 L11 5 L14 19 Q14 22 11 21 L0 14 L-12 21 Q-15 22 -14 18 L-11 5 L-21 -4 Q-23 -7 -20 -7 L-7 -8 L-2 -20 Q-1 -22 0 -22Z'

const trophyReady = ref(false)
onMounted(() => {
  watch(resultKey, (_result, _old, onCleanup) => {
    trophyReady.value = false
    if (stars.value === 3) {
      const timer = window.setTimeout(() => { trophyReady.value = true }, 1030)
      onCleanup(() => clearTimeout(timer))
    }
    if (props.total <= 0 || !props.soundsEnabled) return
    const controller = new AbortController()
    const stop = () => controller.abort()
    const onHide = () => { if (document.hidden) stop() }
    document.addEventListener('visibilitychange', onHide)
    const stopWatching = watch(() => props.soundsEnabled, enabled => { if (!enabled) stop() })
    onCleanup(() => {
      stopWatching()
      stop()
      document.removeEventListener('visibilitychange', onHide)
    })
    void playResultAudio(stars.value, controller.signal)
  }, { immediate: true, flush: 'post' })
})
</script>

<style scoped>
.session-result {
  --result-paper: #fff9ed;
  --stage-top: #ffedba;
  --stage-bottom: #fff4d8;
  --quiet-start: #e1e7d6;
  --quiet-end: #f3eddc;
  width: min(100%, 380px);
  margin-inline: auto;
  text-align: center;
}
:root[data-theme="dark"] .session-result {
  --result-paper: #13231a;
  --stage-top: #4f4326;
  --stage-bottom: #2f3322;
  --quiet-start: #1f3026;
  --quiet-end: #233328;
}
.stage { position: relative; width: 100%; aspect-ratio: 320 / 192; overflow: hidden; border-radius: 16px; background: linear-gradient(var(--stage-top), var(--stage-bottom) 80%, var(--result-paper)); }
[data-stars="0"] .stage { background: radial-gradient(ellipse at 50% 45%, var(--result-paper), transparent 70%), linear-gradient(135deg, var(--quiet-start), var(--quiet-end)); }
.backdrop, .awards, .lumi img { position: absolute; inset: 0; width: 100%; height: 100%; }
.lumi { position: absolute; width: 39%; height: 65%; left: 30.5%; top: 43%; transform-origin: 50% 85%; }
.lumi img { object-fit: contain; }
[data-stars="0"] .lumi { top: auto; height: auto; aspect-ratio: 382 / 374; width: 52%; left: 24%; bottom: 5%; }
[data-stars="0"] .body { clip-path: polygon(30% 0,100% 0,100% 100%,0 100%,0 55%,30% 55%); transform-origin: 52% 85%; }
[data-stars="0"] .gesture { clip-path: polygon(0 0,30% 0,30% 55%,0 55%); transform-origin: 27% 49%; }
[data-stars="1"] .lumi { top: auto; height: auto; aspect-ratio: 344 / 405; width: 27%; left: 36.5%; bottom: -1.5%; }
[data-stars="1"] .gesture { clip-path: polygon(14% 60%,16% 54%,21% 52%,28% 52%,32% 55%,36% 53%,41% 53%,45% 55%,47% 60%,46% 65%,41% 70%,32% 75%,27% 73%,21% 69%,17% 66%); transform-origin: 31% 64%; }
.copy { padding: 14px 10px 4px; }
.copy h2 { margin: 0; color: var(--text-primary); font: 650 clamp(22px, 5vw, 27px)/1.16 'Lora', Georgia, serif; }
.copy p { margin: 6px auto 0; color: var(--text-secondary); font-size: 14px; line-height: 1.45; }
.seal, .ring { transform-origin: 0 0; }
.seal { filter: drop-shadow(0 2px 1px #70460955); }
.ring { opacity: 0; }
@media (prefers-reduced-motion: no-preference) {
  .seal { animation: stamp 480ms linear var(--delay) both; }
  .ring { animation: ripple 340ms linear calc(var(--delay) + 265ms) both; }
  [data-stars="0"] .body { animation: think 1120ms ease-in-out 85ms both; }
  [data-stars="0"] .gesture { animation: bubble 590ms ease-out 350ms both; }
  [data-stars="1"] .lumi { animation: hug 1160ms ease-in-out 65ms both; }
  [data-stars="1"] .gesture { animation: heartbeat 820ms ease-in-out 245ms both; }
}
@keyframes stamp {
  0% { opacity: 0; transform: rotate(-22deg) scale(2.15); }
  33% { opacity: .94; transform: rotate(-13deg) scale(1.65); }
  64% { opacity: 1; transform: translateY(2px) rotate(3deg) scale(.86); }
  82% { transform: translateY(-1px) rotate(-1deg) scale(1.06); }
  100% { opacity: 1; transform: none; }
}
@keyframes ripple {
  0% { transform: scale(.42); opacity: 0; }
  19% { transform: scale(.67); opacity: .77; }
  100% { transform: scale(1.25); opacity: 0; }
}
@keyframes think { 34% { transform: rotate(-6deg) translateY(1.5px); } 62% { transform: rotate(-5deg); } }
@keyframes bubble { 0% { opacity: 0; transform: scale(.18); } 52% { opacity: 1; transform: scale(1.07); } 100% { transform: scale(1); } }
@keyframes hug { 39% { transform: rotate(-3deg) scale(.99,1.02); } 64% { transform: rotate(-2deg); } }
@keyframes heartbeat { 23% { transform: scale(1.13); } 42% { transform: scale(1.025); } 64% { transform: scale(1.1); } }
</style>
