import { currentUserScope } from '../api/sessionScope'
import { ref, computed } from 'vue'
import { courseClient, CourseSummary } from '../api/courseClient'
import { setGrammarCourse } from '../api/grammarClient'
import { ensureLearningLoaded, resetLearning } from './useLearningConfig'
import { emitAppDataEvent, setActiveCourseCodeForInvalidation } from '../api/cacheInvalidation'

const courses = ref<CourseSummary[]>([])
const currentCourse = ref<CourseSummary | null>(null)
let courseRequest: Promise<void> | null = null
let loadedOnline = false
const cacheKey = () => `linglow.courseCache.v2:${currentUserScope()}`
let loadedScope = ''

interface CourseCache {
  courses: CourseSummary[]
  currentCourseCode: string
  pendingSelection?: boolean
}

const isBrowserOffline = () => typeof navigator !== 'undefined' && navigator.onLine === false

const readCache = (): CourseCache | null => {
  if (typeof localStorage === 'undefined') return null
  try {
    const raw = localStorage.getItem(cacheKey())
    if (!raw) return null
    const parsed = JSON.parse(raw) as CourseCache
    if (!Array.isArray(parsed.courses)) return null
    return parsed
  } catch {
    return null
  }
}

const writeCache = (pendingSelection = false) => {
  if (typeof localStorage === 'undefined' || courses.value.length === 0) return
  localStorage.setItem(cacheKey(), JSON.stringify({
    courses: courses.value,
    currentCourseCode: currentCourse.value?.code || '',
    pendingSelection,
  }))
}

const hydrateFromCache = (cached: CourseCache) => {
  courses.value = cached.courses
  setCurrentCourse(
    cached.courses.find(c => c.code === cached.currentCourseCode) ||
    cached.courses.find(c => c.is_current) ||
    cached.courses[0] ||
    null,
  )
}

const setCurrentCourse = (course: CourseSummary | null) => {
  currentCourse.value = course
  const code = course?.code || ''
  courses.value = courses.value.map(c => ({ ...c, is_current: c.code === code }))
  setGrammarCourse(code)
  setActiveCourseCodeForInvalidation(code)
}

function ensureUserScope(): string {
  const scope = currentUserScope()
  if (loadedScope !== scope) {
    resetCourse()
    loadedScope = scope
  }
  return scope
}

// Serialize explicit switches with list reads so an older response cannot
// restore the course that was selected before the switch.
function runCourseRequest(work: () => Promise<void>): Promise<void> {
  const previous = courseRequest
  const request = previous ? previous.catch(() => {}).then(work) : work()
  courseRequest = request
  return request.finally(() => {
    if (courseRequest === request) courseRequest = null
  })
}

async function ensureCourseLoaded(onlineConfirmed = false): Promise<void> {
  const scope = ensureUserScope()
  if (courseRequest) return courseRequest
  if (loadedOnline) return

  const cached = readCache()
  if (!currentCourse.value && cached?.courses.length) hydrateFromCache(cached)
  if (!onlineConfirmed && isBrowserOffline()) return

  return runCourseRequest(async () => {
    try {
      const data = await courseClient.getCourses()
      if (currentUserScope() !== scope) return
      const available = data.courses || []
      let selected = available.find(c => c.is_current) || available[0] || null
      // Replay only an explicit offline switch. An ordinary cache must yield to
      // a newer selection made in Telegram or on another device.
      const pending = cached?.pendingSelection && available.find(c => c.code === cached.currentCourseCode)
      if (pending) {
        const result = await courseClient.selectCourse(pending.code)
        if (currentUserScope() !== scope) return
        resetLearning()
        void ensureLearningLoaded()
        selected = result.course
      }
      courses.value = available
      setCurrentCourse(selected)
      writeCache()
      loadedOnline = true
    } catch {
      // Keep the cached choice and any pending switch for the next online load.
    }
  })
}

export function resetCourse(): void {
  courses.value = []
  currentCourse.value = null
  courseRequest = null
  loadedOnline = false
  setGrammarCourse('')
  setActiveCourseCodeForInvalidation('')
  resetLearning()
}

export function useCourse() {
  const currentCourseCode = computed(() => currentCourse.value?.code ?? '')

  async function selectCourse(code: string): Promise<void> {
    const scope = ensureUserScope()
    return runCourseRequest(async () => {
      if (currentUserScope() !== scope) return
      if (isBrowserOffline()) {
        const course = courses.value.find(c => c.code === code)
        if (course) {
          setCurrentCourse(course)
          resetLearning()
          writeCache(true)
          loadedOnline = false
        }
        return
      }
      const result = await courseClient.selectCourse(code)
      if (currentUserScope() !== scope) return
      setCurrentCourse(result.course)
      resetLearning()
      writeCache()
      emitAppDataEvent('course-selected', result.course.code)
      loadedOnline = false
    })
  }

  return {
    courses,
    currentCourse,
    currentCourseCode,
    ensureCourseLoaded,
    selectCourse,
    resetCourse,
  }
}
