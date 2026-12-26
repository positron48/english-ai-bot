// From the repo root, after npm ci in webapp:
// dir=$(mktemp -d)
// npm install --prefix "$dir" playwright@1.64.0
// "$dir"/node_modules/.bin/playwright install chromium
// NODE_PATH="$dir/node_modules" node tools/tour/capture.mjs
// Requires cwebp. Only Vite on loopback is reachable. No backend or account needed.
import { createRequire } from 'node:module'
import { readFile, mkdir } from 'node:fs/promises'
import { fileURLToPath } from 'node:url'
import { join } from 'node:path'
import { execFileSync } from 'node:child_process'

const root = fileURLToPath(new URL('../..', import.meta.url))
const webapp = join(root, 'webapp')
const require = createRequire(join(webapp, 'package.json'))
const { chromium } = require('playwright')
const { createServer } = await import(require.resolve('vite'))
const frames = join(root, '.local/tour-frames')
const tour = join(webapp, 'public/tour')
await Promise.all([frames, tour].map(path => mkdir(path, { recursive: true })))

const bundle = join(root, 'internal/grammarbundle/es')
const lesson = JSON.parse(await readFile(join(bundle, 'reading/texts/free_es_a1_foto_del_mercado_1782925049.json'), 'utf8'))
const course = { code: 'es_ru', target_language: 'es', native_language: 'ru', city_name: 'Ciudad Luminaria', is_current: true }
const learning = { target_lang: 'es', native_lang: 'ru', target_lang_name_ru: 'испанский', target_lang_name_en: 'Spanish' }
const districts = [
  ['A0', 'a0_spark_gate', 'Puerta de la Chispa', 100, 100, 100],
  ['A1', 'a1_clear_plaza', 'Plaza Clara', 100, 100, 100],
  ['A2', 'a2_living_quarter', 'Barrio Vivo', 86, 74, 62],
  ['B1', 'b1_story_bridges', 'Puentes del Relato', 56, 32, 29],
  ['B2', 'b2_high_district', 'Distrito Alto', 0, 0, 0],
  ['C1', 'c1_mastery_campus', 'Campus de Maestría', 0, 0, 0],
]
const course_map = {
  districts: districts.map(([level_code, code, title]) => ({
    level_code, code, title,
    metadata: { desc_i18n: { ru: 'Жилые кварталы — повседневная речь, жизнь города.', en: 'Everyday conversations in a lively neighbourhood.' } },
  })),
}
const metric = percent => ({ percent, included: true })
const levels = districts.map(([level_code, , , grammar, words, reading]) => ({
  level_code, unlocked: grammar > 0, mastery_percent: (grammar + words + reading) / 3,
  metrics: { grammar: metric(grammar), words: metric(words), reading: metric(reading) },
}))
const progress = { mastery: { levels, current_level_code: 'B1' } }

function dailyRoute(reviewed) {
  const steps = ['words', 'reading', 'grammar', 'verb_forms', 'sentences'].map((mode, i) => ({
    id: 'step-' + i, mode, title: mode, required: i < 2,
    goal: i === 0 ? 'Добавь новые слова и повтори знакомые' : lesson.title,
    status: reviewed && !i ? 'completed' : 'pending',
    targetCount: 10, completedCount: reviewed && !i ? 10 : 0,
  }))
  return { enabled: true, journey: { id: 'today', courseCode: course.code, revision: reviewed ? 2 : 1, status: 'active', steps } }
}

const morph = { pos: 'noun', noun_gender: 'masculine', article: 'el' }
const transcription = '/meɾˈkado/'
const example = 'Los sábados compro fruta en el mercado.'
const wordCard = { session_id: 1, user_card_id: 1, card_index: 3, total_cards: 10 }
function fixtures(locale) {
  return {
    '/health': { learning },
    '/api/settings': { learning, settings: { autoplay_pronunciation: false } },
    '/api/courses': { courses: [course] },
    '/api/access/me': { categories: [], permissions: [] },
    '/api/me': { id: 1, subscription_tier: 'free', features: {} },
    '/api/overview/city': { course_map, progress },
    '/api/linglow/city': course_map,
    '/api/linglow/progress': progress,
    '/api/linglow/lumi-fact': { body: locale === 'ru'
      ? '«На рынок» по-испански — al mercado. Предлог a и артикль el сливаются в одно слово.'
      : 'To say “to the market”, use al mercado. The preposition a and the article el join to form al.' },
    '/api/linglow/daily-journey': dailyRoute(false),
    '/api/dashboard': { due_count: 10 },
    '/api/training/upcoming': {},
    '/api/training/current': {
      ...wordCard, type: 'card', question: '<strong>mercado</strong>', direction: 'en_ru',
      word_target: 'mercado', example_target: example, morph, transcription, delay_ms: 0,
    },
    '/api/training/prefetch-next': { active: false },
    '/api/training/reveal': { ...wordCard, options: ['площадь', 'рынок', 'вокзал', 'магазин'] },
    '/api/training/answer': { is_correct: true, correct_answer: 'рынок', example },
    '/api/tts/word': { available: false },
    '/api/reading/protected-forms': ['mercado', 'mercados'],
    ['/api/learning/reading/categories/' + lesson.category_id + '/texts']: { texts: [{ text_id: lesson.id, is_read: false }] },
    ['/api/learning/reading/texts/' + lesson.id]: {
      block: lesson, category_id: lesson.category_id, cover_hero_rel_path: lesson.cover_hero_rel_path,
    },
    '/api/reading/word-lookup': {
      lemma: 'mercado', word_card_id: 1, pos: 'noun', morph, has_user_cards: true,
      cards: [{
        word_native: 'рынок', sense_index: 1, pos: 'noun', transcription,
        meaning_target: 'Lugar donde se venden alimentos y otros productos.', example_target: example,
      }],
    },
  }
}

async function capture(browser, origin, locale) {
  const page = await browser.newPage({
    locale, colorScheme: 'light', reducedMotion: 'reduce', serviceWorkers: 'block',
    viewport: { width: 1440, height: 940 }, deviceScaleFactor: 1.5,
  })
  page.setDefaultTimeout(10000)
  const mocks = fixtures(locale)
  const errors = []
  page.on('pageerror', err => errors.push(err.message))
  page.on('console', msg => { if (msg.type() === 'error') errors.push(msg.text()) })
  await page.route('**/*', route => {
    const url = new URL(route.request().url())
    const path = url.pathname
    if (url.origin !== origin) return route.abort()
    if (path.startsWith('/app/')) return route.continue()
    if (path === '/api/learning/reading/image') return route.fulfill({ path: join(bundle, lesson.cover_hero_rel_path) })
    if (path in mocks) return route.fulfill({ json: mocks[path] })
    errors.push('Unmocked: ' + path)
    return route.fulfill({ json: {} })
  })
  await page.addInitScript(lang => {
    localStorage.setItem('locale', lang)
    localStorage.setItem('app-theme', 'light')
    localStorage.setItem('app-settings', JSON.stringify({ soundsEnabled: false, autoplayPronunciation: false }))
    localStorage.setItem('access_token', 'tour.' + btoa(JSON.stringify({ user_id: 1 })) + '.mock')
  }, locale)

  async function visit(path) {
    await page.goto(origin + '/app/' + path)
  }
  async function shoot(name, selector, gallery = name) {
    await page.waitForSelector(selector)
    await page.mouse.move(0, 0)
    await page.evaluate(async () => {
      await document.fonts.ready
      await Promise.all([...document.images].map(image => image.decode()))
    })
    if (errors.length) throw new Error(errors.join('\n'))
    const id = locale + '-' + name
    const path = join(frames, id + '.png')
    await page.screenshot({ path, animations: 'disabled' })
    if (gallery) {
      execFileSync('cwebp', ['-quiet', '-q', '90', '-sharp_yuv', path, '-o', join(tour, locale + '-' + gallery + '.webp')])
    }
    console.log(id)
  }

  await visit('city/daily-route')
  await shoot('journey', '.stop-detail')
  mocks['/api/linglow/daily-journey'] = dailyRoute(true)
  await page.reload()
  await shoot('journey-after', '.journey-map .completed', null)

  await visit('training')
  await shoot('words', '.option-btn', null)
  // Keep the congratulation consistent across captures of the same answer.
  await page.evaluate(positive => { Math.random = () => positive }, locale === 'ru' ? 0.1 : 0.9)
  await page.getByText('рынок', { exact: true }).click()
  await shoot('words-after', '.option-correct', null)
  // A tighter desktop viewport makes the complete card legible in the gallery.
  await page.setViewportSize({ width: 936, height: 611 })
  await shoot('words-gallery', '.option-correct', 'words')
  await page.setViewportSize({ width: 1440, height: 940 })

  await visit('learning/reading/text/' + lesson.id)
  await shoot('reading', '.sentence-row')
  await page.getByText('mercado', { exact: true }).click()
  await shoot('reading-after', '.sense-info-simple', null)

  await visit('city')
  await page.waitForFunction(() => {
    const canvas = document.querySelector('.city-map-canvas')
    return canvas && canvas.width > 1000 && canvas.getContext('2d').getImageData(50, 50, 1, 1).data[3]
  })
  await shoot('city', '.district-label')
  await page.getByText('Barrio Vivo', { exact: true }).click()
  await shoot('city-after', '.lg-lumi-fact', null)
  await page.close()
}

const vite = await createServer({
  root: webapp, server: { host: '127.0.0.1', port: 5187, strictPort: true, hmr: false },
})
let browser
try {
  await vite.listen()
  browser = await chromium.launch()
  for (const locale of ['ru', 'en']) await capture(browser, 'http://127.0.0.1:5187', locale)
} finally {
  await browser?.close()
  await vite.close()
}
