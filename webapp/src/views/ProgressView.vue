<template>
  <div class="journal">
    <header class="page-head">
      <h1>{{ t('progress.title') }}</h1>
      <span v-if="overview?.progress?.course.title">{{ overview.progress.course.title }}</span>
      <a v-if="isAdmin" href="/app/admin">{{ t('navigation.admin') }}</a>
    </header>
    <LgLoader v-if="loadingInitial" scene="journal" :label="t('screenLoading.journal')" />
    <template v-else>
      <div v-if="error || !stats" class="notice" role="status">
        {{ t('journal.loadError') }} <button type="button" @click="load(true)">{{ t('common.retry') }}</button>
      </div>
      <template v-if="stats">
        <section class="month">
          <h2>{{ monthLabel }}</h2>
          <dl><div v-for="metric in metrics" :key="metric.label">
            <dt>{{ t(metric.label) }}</dt><dd>{{ metric.value }}</dd>
          </div></dl>
        </section>
        <section v-if="week.length" class="card rhythm">
          <div class="section-head"><h2>{{ t('journal.week') }}</h2><span v-if="stats.streak.current_days" class="streak"><LgIcon name="flame" :s="16" />{{ stats.streak.current_days }} {{ t('progress.daysRow', stats.streak.current_days) }}</span></div>
          <div class="days">
            <button v-for="d in week" :key="d.date" type="button" :aria-label="daySummary(d)" :aria-pressed="d.date === activeDay?.date" @click="selectedDay = d.date">
              <span class="bar-space"><span class="bar" :style="{ height: (d.attempt_count ? 8 + 92 * d.attempt_count / maxAttempts : 3) + '%' }" /></span>
              <span>{{ dateLabel(d.date, { weekday: 'short' }) }}</span>
            </button>
          </div>
          <p v-if="activeDay" class="day-summary" aria-live="polite">{{ daySummary(activeDay) }}</p>
        </section>
      </template>

      <ProgressVoiceComparison v-if="isAuthenticated && currentCourseCode" :key="currentCourseCode" :course="currentCourseCode" />

      <section v-if="actions.length" class="card">
        <h2>{{ t('journal.nextSteps') }}</h2>
        <RouterLink v-for="action in actions" :key="action.to" class="action" :to="action.to">
          <span><strong>{{ action.label }}</strong><small>{{ action.tip }}</small></span><LgIcon name="chevron-right" :s="18" />
        </RouterLink>
      </section>
      <section v-if="skills.length" class="card">
        <div class="section-head"><h2>{{ t('journal.accuracy') }}</h2><small>{{ stats?.skills_period === 'all' ? t('journal.allTime') : monthLabel }}</small></div>
        <div v-for="skill in skills" :key="skill.label" class="skill">
          <div><b>{{ t(skill.label) }}</b><span>{{ skill.correct }} / {{ skill.attempts }} · <b>{{ skill.pct }}%</b></span></div>
          <progress :value="skill.pct" max="100" :aria-label="t(skill.label)" />
        </div>
      </section>
      <details v-if="districts.length" class="card fold">
        <summary>{{ t('progress.districtsTitle') }}</summary>
        <div v-for="d in districts" :key="d.code" class="detail-row">
          <span>{{ d.level }} · {{ d.title }}</span><LgIcon v-if="d.locked" name="lock" :s="16" :aria-label="t('chat.locked')" /><b v-else>{{ d.pct }}%</b>
        </div>
      </details>
      <details v-if="achievements.length" class="card fold">
        <summary>{{ t('progress.achievements') }}</summary>
        <div v-for="a in achievements" :key="a.code" class="detail-row">
          <span><LgIcon :name="a.unlocked ? 'check' : 'lock'" :s="15" /> {{ t(a.title) }}</span><b v-if="a.unlocked">{{ a.value }}</b>
        </div>
      </details>
      <details v-if="overview?.dashboard || overview?.history" class="card fold" @toggle="detailsOpen = ($event.currentTarget as HTMLDetailsElement).open">
        <summary>{{ t('journal.wordHistory') }}</summary>
        <p v-if="overview?.vocab_summary" class="vocab">{{ t('journal.mastered', { n: overview.vocab_summary.mastered ?? overview.vocab_summary.known ?? 0 }) }}</p>
        <LgProgressCharts v-if="detailsOpen" :dashboard="overview?.dashboard" :history="overview?.history" external />
      </details>
      <small v-if="refreshing" role="status">{{ t('common.updating') }}</small>
    </template>
  </div>
</template>
<script setup lang="ts">
import LgLoader from '../components/linglow/LgLoader.vue'
import { computed, defineAsyncComponent, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiClient } from '../api/client'
import type { CourseProgress, LinglowHistory } from '../api/courseClient'
import type { LinglowStats, StatsDay } from '../api/statsClient'
import { useCourse } from '../composables/useCourse'
import { useAuth } from '../composables/useAuth'
import { useMe } from '../composables/useMe'
import { useCachedOverviewScreen } from '../composables/useCachedOverviewScreen'
import { masteryLevelByCode } from '../utils/masteryDisplay'
import LgIcon from '../components/linglow/LgIcon.vue'
import ProgressVoiceComparison from '../components/ProgressVoiceComparison.vue'

const LgProgressCharts = defineAsyncComponent(() => import('../components/linglow/LgProgressCharts.vue'))

interface Overview {
  stats?: LinglowStats
  progress?: CourseProgress
  dashboard?: Record<string, unknown>
  history?: LinglowHistory
  vocab_summary?: { known?: number; mastered?: number }
}
const { t, locale } = useI18n()
const { currentCourseCode } = useCourse()
const { isAuthenticated, isAdmin } = useAuth()
const { ensureMe, hasFeature } = useMe()
const overview = ref<Overview | null>(null)
const stats = computed(() => overview.value?.stats)
const selectedDay = ref('')
const detailsOpen = ref(false)
const { loadingInitial, refreshing, load, error } = useCachedOverviewScreen<Overview>({
  screenKey: 'progress', courseCode: currentCourseCode, locale,
  fetcher: () => apiClient.request('/api/overview/progress?course_code=' + encodeURIComponent(currentCourseCode.value)),
  applyPayload: data => { overview.value = data },
})
watch([isAuthenticated, currentCourseCode, locale], ([authenticated, course]) => {
  overview.value = null
  selectedDay.value = ''
  if (authenticated && course) { void ensureMe(); void load() }
}, { immediate: true })

function dateLabel(iso: string, format: Intl.DateTimeFormatOptions) {
  return new Date(iso + 'T12:00:00').toLocaleDateString(locale.value, format)
}
const monthLabel = computed(() => stats.value?.month.month ? dateLabel(stats.value.month.month + '-01', { month: 'long', year: 'numeric' }) : '')
const metrics = computed(() => {
  const m = stats.value?.month
  return [
    { label: 'journal.activeDays', value: m?.active_days }, { label: 'journal.minutes', value: m?.active_minutes },
    { label: 'journal.texts', value: m?.texts_read }, { label: 'journal.messages', value: m?.chat_messages },
  ]
})
const week = computed(() => stats.value?.week || [])
const maxAttempts = computed(() => Math.max(1, ...week.value.map(d => d.attempt_count)))
const activeDay = computed(() => week.value.find(d => d.date === selectedDay.value) || week.value[week.value.length - 1])
function daySummary(d: StatsDay) {
  return t('journal.day', { date: dateLabel(d.date, { day: 'numeric', month: 'short' }), n: d.attempt_count, minutes: Math.round(d.active_seconds / 60) })
}
const gradedModes: Record<string, { label: string; to: string; feature?: string }> = {
  sentences: { label: 'dailyJourney.modes.sentences', to: '/training/sentences', feature: 'sentence_composition' },
  verb_training: { label: 'verbTraining.title', to: '/training/verbs' },
  speaking: { label: 'progress.speakingLabel', to: '/learning/speaking', feature: 'speaking' },
  word_training: { label: 'progress.wordsLabel', to: '/training' },
  grammar_training: { label: 'progress.grammarLabel', to: '/learning/grammar/training' },
  grammar_test: { label: 'progress.grammarLabel', to: '/learning/grammar' },
}
const skills = computed(() => {
  const groups = new Map<string, { attempts: number; correct: number }>()
  for (const row of stats.value?.skills || []) {
    const label = gradedModes[row.mode]?.label
    if (!label || !row.attempt_count) continue
    const group = groups.get(label) || { attempts: 0, correct: 0 }
    group.attempts += row.attempt_count
    group.correct += row.correct_count
    groups.set(label, group)
  }
  return Array.from(groups, ([label, group]) => ({ label, ...group, pct: Math.round(100 * group.correct / group.attempts) }))
})
const districts = computed(() => {
  const progress = overview.value?.progress
  return [...(progress?.by_district || [])].sort((a, b) => a.level_code.localeCompare(b.level_code)).map(d => {
    const level = masteryLevelByCode(progress?.mastery, d.level_code)
    return { code: d.district_code, title: d.title, level: d.level_code, locked: !level?.unlocked, pct: Math.round(level?.mastery_percent || 0) }
  })
})
const actions = computed(() => {
  const result: { label: string; tip: string; to: string }[] = []
  for (const imp of stats.value?.improvements || []) {
    let label = ''
    let tip = ''
    let to = ''
    const mode = gradedModes[imp.mode || '']
    if (imp.kind === 'due_backlog') {
      label = t('journal.review')
      tip = t('journal.dueCount', { n: imp.count })
      to = '/training'
    } else if (imp.kind === 'mode_accuracy' && mode && (!mode.feature || hasFeature(mode.feature))) {
      label = t(mode.label)
      tip = t('progress.impModeAccuracy', { pct: Math.round(imp.accuracy || 0) })
      to = mode.to
    } else if (imp.kind === 'weak_district' && imp.district_code && districts.value.some(d => d.code === imp.district_code && !d.locked)) {
      label = imp.title || t('progress.districtsTitle')
      tip = t('journal.districtPractice')
      to = '/city/district/' + encodeURIComponent(imp.district_code)
    } else if (imp.kind === 'no_reading') {
      label = t('progress.readingLabel')
      tip = t('progress.impNoReading')
      to = '/learning/reading'
    } else if (imp.kind === 'no_chat' && hasFeature('conversation')) {
      label = t('progress.chatLabel')
      tip = t('progress.impNoChat')
      to = '/learning/conversations'
    }
    if (to && !result.some(a => a.to === to)) result.push({ label, tip, to })
  }
  if (stats.value && !result.length) result.push({ label: t('journal.route'), tip: t('journal.routeTip'), to: '/city/daily-route' })
  return result
})
const achievementLabels: Record<string, string> = { streak: 'achStreak', reader: 'achReader', collector: 'achCollector', explorer: 'achExplorer', expert: 'achExpert' }
const achievements = computed(() => (stats.value?.achievements || []).filter(a => achievementLabels[a.code]).map(a => ({ ...a, title: 'progress.' + achievementLabels[a.code] })))
</script>
<style scoped>
.journal { display: grid; gap: 14px; padding: 18px 0 36px; color: var(--text); }
.page-head,.section-head,.detail-row,.action,.skill > div { display: flex; align-items: center; justify-content: space-between; gap: 10px; }
.page-head { justify-content: flex-start; flex-wrap: wrap; padding: 2px 3px; }
.page-head span,.section-head small,small,.day-summary { color: var(--subtext); font-size: .84rem; }
.page-head a { margin-left: auto; font-size: .82rem; color: var(--text); }
h1,h2 { font-family: 'Lora',Georgia,serif; letter-spacing: -.025em; line-height: 1.16; }
h1 { font-size: clamp(30px,6vw,42px); }
h2,summary { font-size: clamp(19px,3vw,24px); }
.month,.card,.notice { border: 1px solid var(--border); border-radius: 18px; padding: clamp(16px,3vw,24px); background: var(--card-bg); }
.month { background: #284e3c; color: #fff9ed; }
.journal > .card { margin: 0; }
.month h2::first-letter { text-transform: uppercase; }
.month h2 { color: inherit; font-size: clamp(20px,3vw,26px); }
.month dl { display: grid; grid-template-columns: repeat(4,1fr); gap: 12px; margin: 20px 0 0; }
.month dl div { display: flex; flex-direction: column-reverse; justify-content: flex-end; gap: 4px; border-inline-start: 1px solid #ffffff38; padding-inline-start: 12px; }
.month dl div:first-child { padding-inline-start: 0; border: 0; }
dd { font: 500 clamp(26px,5vw,42px)/1 'Lora',Georgia,serif; font-variant-numeric: tabular-nums; }
dt { color: #e0eadc; font-size: .83rem; }
.streak,.due { display: inline-flex; align-items: center; gap: 5px; font-size: .8rem; }
.days { display: grid; grid-template-columns: repeat(7,1fr); gap: 5px; margin: 15px 0 8px; }
.days button { display: grid; justify-items: center; gap: 7px; padding: 6px 0; border: 1px solid transparent; border-radius: 8px; font: inherit; font-size: .78rem; color: var(--subtext); background: transparent; cursor: pointer; }
.days button[aria-pressed=true] { border-color: var(--border-green); color: var(--text); background: var(--chip-bg); }
.bar-space { height: 44px; width: min(55%,36px); display: flex; align-items: flex-end; }
.bar { width: 100%; background: var(--hoja); border-radius: 4px 4px 0 0; min-height: 2px; }
.day-summary { text-align: end; }
.action,.detail-row { padding: 13px 0; border-bottom: 1px solid var(--border); color: var(--text); text-decoration: none; }
.action:last-child,.detail-row:last-child { padding-bottom: 0; border: 0; }
.action:hover strong { text-decoration: underline; }
.action small { display: block; margin-top: 3px; }
.skill { margin-top: 14px; }
.skill span { font-size: .85rem; color: var(--subtext); }
progress { display: block; width: 100%; height: 7px; margin-top: 6px; appearance: none; border: 0; border-radius: 5px; overflow: hidden; background: var(--progress-track); }
progress::-webkit-progress-bar { background: var(--progress-track); } progress::-webkit-progress-value { background: var(--hoja); } progress::-moz-progress-bar { background: var(--hoja); }
.fold { padding-block: 12px; }
summary { cursor: pointer; padding-block: 4px; font: 600 1.05rem 'Lora', Georgia, serif; }
.fold[open] summary { margin-bottom: 10px; }
.notice button { padding: 5px 10px; color: inherit; background: var(--bg); border: 1px solid var(--border); cursor: pointer; }
@media (min-width: 720px) {
  .journal { grid-template-columns: repeat(2, minmax(0,1fr)); }
  .journal > * { grid-column: 1 / -1; }
  .journal > .month { grid-column: 1; }
  .journal > .rhythm { grid-column: 2; }
  .month dl { grid-template-columns: repeat(2,1fr); }
  .month dl div:nth-child(3) { padding-inline-start: 0; border: 0; }
  .bar-space { height: 72px; }
}
@media (max-width: 440px) {
  .month dl { grid-template-columns: repeat(2,1fr); gap: 16px; }
  .month dl div:nth-child(3) { padding-inline-start: 0; border: 0; }
  .section-head { flex-wrap: wrap; }
}
</style>
