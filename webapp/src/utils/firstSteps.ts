import type { CourseProgress, DailyRoute } from '../api/courseClient'

interface DashboardOverview {
  dashboard?: {
    new_count: number
    learning_count: number
    review_count: number
    due_count: number
    grammar_stats?: {
      confirmed_level: string
      passed_chapters: number
      hide_placement_test_button?: boolean
    }
  }
  progress?: {
    course: Pick<CourseProgress['course'], 'code'>
    summary: Pick<CourseProgress['summary'], 'attempt_count' | 'attempted_items' | 'mastered_items'>
  }
  daily_route?: Pick<DailyRoute, 'today'>
}

export interface FirstStepsProgress {
  course: string
  isNew: boolean
  allowPlacement: boolean
  next: 'word' | 'practice' | 'grammar' | 'done'
}

// Overview sections can be omitted on a partial failure. Never treat missing data,
// offline estimates or a response from the previous course as a new learner.
export function firstStepsProgress(overview: DashboardOverview | null, course: string): FirstStepsProgress | null {
  const counts = overview?.dashboard
  const grammar = counts?.grammar_stats
  const summary = overview?.progress?.summary
  if (!counts || typeof grammar?.confirmed_level !== 'string' || !summary || overview?.progress?.course?.code !== course) return null
  if (![counts.new_count, counts.learning_count, counts.review_count, counts.due_count, grammar.passed_chapters,
    summary.attempt_count, summary.attempted_items, summary.mastered_items].every(Number.isInteger)) return null

  const today = overview.daily_route?.today
  const practised = counts.learning_count > 0 || counts.review_count > 0 || (today?.words_done ?? 0) > 0
  const saved = practised || counts.new_count > 0 || counts.due_count > 0
  const passed = grammar.passed_chapters > 0
  return {
    course,
    isNew: !saved && !passed && !grammar.confirmed_level && !today?.reading_done && !today?.chat_done &&
      summary.attempt_count === 0 && summary.attempted_items === 0 && summary.mastered_items === 0,
    allowPlacement: ['en_ru', 'es_ru'].includes(course) && grammar.hide_placement_test_button === false,
    next: !saved ? 'word' : !practised ? 'practice' : !passed ? 'grammar' : 'done',
  }
}
