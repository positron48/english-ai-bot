<template>
  <div class="reading-chapters">
    <div class="page-heading">
      <button
        type="button"
        class="back-levels-btn"
        :aria-label="t('common.back')"
        @click="fromDistrict ? router.back() : router.push('/learning/reading')"
      >
        <Icon name="arrow-left" />
        <span>{{ t('common.back') }}</span>
      </button>
      <h1 class="page-title">{{ pageHeading }}</h1>
      <button
        v-if="!loading && !error && pagedTexts.length > 0"
        type="button"
        class="random-unread-btn"
        :aria-label="t('reading.randomUnread')"
        :title="t('reading.randomUnread')"
        @click="openRandomUnread"
      >
        <Icon name="dice" />
      </button>
    </div>
    <LgLoader v-if="loading" scene="book" :label="t('screenLoading.library')" />
    <div v-else-if="error">{{ error }}</div>
    <div v-else-if="total === 0 && !loadingMore" class="all-read-hint">
      {{ t('reading.allReadInCategory') }}
      <router-link :to="`/learning/reading/category/${categoryId}/archive`" class="archive-link">
        {{ t('reading.viewArchive') }}
      </router-link>
    </div>
    <div v-else class="list">
      <router-link
        v-for="text in pagedTexts"
        :key="text.text_id"
        :to="`/learning/reading/text/${text.text_id}`"
        class="item"
      >
        <div class="item-main">
          <strong>{{ getLocalizedTitle(text.title, text.title_translations) }}</strong>
          <span class="level-pill">{{ text.level }}</span>
        </div>
        <img
          v-if="text.cover_thumb_rel_path"
          class="item-thumb"
          :src="readingImageUrl(text.cover_thumb_rel_path)"
          alt=""
          loading="lazy"
        />
      </router-link>
    </div>
    <div v-if="!loading && !error" class="footer-row">
      <button
        v-if="hasMore"
        type="button"
        class="load-more-btn"
        :disabled="loadingMore"
        @click="loadMore"
      >
        {{ loadingMore ? t('common.loading') : t('reading.loadMore') }}
      </button>
      <router-link
        v-if="total > 0"
        :to="`/learning/reading/category/${categoryId}/archive`"
        class="archive-link"
      >
        {{ t('reading.viewArchive') }}
      </router-link>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { apiClient } from '../api/client'
import Icon from '../components/Icon.vue'
import LgLoader from '../components/linglow/LgLoader.vue'
import { getGrammarCourseCode } from '../api/grammarClient'

const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const categoryId = computed(() => route.params.categoryId as string)
const fromDistrict = computed(() => route.query.from_district === '1')
const loading = ref(true)
const loadingMore = ref(false)
const error = ref<string | null>(null)
const pagedTexts = ref<any[]>([])
const total = ref(0)
const page = ref(1)
const perPage = 20
const categoryLevel = ref('')
const categoryTitleFallback = ref('Reading')

const hasMore = computed(() => pagedTexts.value.length < total.value)

const pageHeading = computed(() => {
  const lv = categoryLevel.value.trim()
  if (lv) return lv
  return categoryTitleFallback.value
})

const getLocalizedTitle = (value: string, translations?: Record<string, string>) => {
  const currentLocale = locale.value
  if (currentLocale && currentLocale !== 'en' && translations?.[currentLocale]) {
    return translations[currentLocale]
  }
  return value
}

const readingImageUrl = (relPath: string) => {
  const courseCode = getGrammarCourseCode()
  const courseParam = courseCode ? `&course_code=${encodeURIComponent(courseCode)}` : ''
  return `/api/learning/reading/image?path=${encodeURIComponent(relPath)}${courseParam}`
}

const openRandomUnread = () => {
  const pool = pagedTexts.value
  if (!pool.length) return
  const pick = pool[Math.floor(Math.random() * pool.length)]
  router.push(`/learning/reading/text/${pick.text_id}`)
}

const fetchPage = async (pg: number) => {
  const courseCode = getGrammarCourseCode()
  const params = new URLSearchParams({ page: String(pg), per_page: String(perPage) })
  if (courseCode) params.set('course_code', courseCode)
  const data: { category?: any; texts?: any[]; total?: number } = await apiClient.request(
    `/api/learning/reading/categories/${categoryId.value}/texts?${params}`
  )
  return data
}

onMounted(async () => {
  loading.value = true
  try {
    const data = await fetchPage(1)
    pagedTexts.value = data.texts || []
    total.value = data.total ?? pagedTexts.value.length
    page.value = 1
    if (data.category?.level) {
      categoryLevel.value = String(data.category.level).trim()
    }
    if (data.category?.title) {
      categoryTitleFallback.value = getLocalizedTitle(
        data.category.title,
        data.category.title_translations
      )
    }
  } catch (e: any) {
    error.value = e?.message || 'Failed to load reading texts'
  } finally {
    loading.value = false
  }
})

const loadMore = async () => {
  if (loadingMore.value || !hasMore.value) return
  loadingMore.value = true
  try {
    const nextPage = page.value + 1
    const data = await fetchPage(nextPage)
    pagedTexts.value = [...pagedTexts.value, ...(data.texts || [])]
    total.value = data.total ?? total.value
    page.value = nextPage
  } catch (e: any) {
    error.value = e?.message || 'Failed to load more texts'
  } finally {
    loadingMore.value = false
  }
}
</script>

<style scoped>
.reading-chapters { max-width: 900px; margin: 0 auto; padding: 20px; }
.page-heading {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 1rem;
}
.page-title { margin: 0; flex: 1; min-width: 0; }
.back-levels-btn {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 42px;
  padding: 0 12px;
  border: 2px solid var(--border-primary);
  border-radius: 10px;
  background: var(--card-bg);
  color: var(--text-primary);
  cursor: pointer;
  font: inherit;
}
.back-levels-btn:hover {
  border-color: var(--accent-primary, #3b82f6);
  color: var(--accent-primary, #3b82f6);
}
.random-unread-btn {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 42px;
  height: 42px;
  padding: 0;
  border: 2px solid var(--border-primary);
  border-radius: 10px;
  background: var(--card-bg);
  color: var(--text-primary);
  cursor: pointer;
  font-size: 1.35rem;
}
.random-unread-btn:hover {
  border-color: var(--accent-primary, #3b82f6);
  color: var(--accent-primary, #3b82f6);
}
.list { display: flex; flex-direction: column; gap: 10px; }
.item {
  border: 2px solid var(--border-primary);
  border-radius: 8px;
  padding: 14px;
  text-decoration: none;
  color: var(--text-primary);
  background: var(--card-bg);
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
}
.item-main {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 10px;
  flex: 1;
  min-width: 0;
}
.item-thumb {
  width: 100px;
  height: 72px;
  object-fit: cover;
  border-radius: 8px;
  flex-shrink: 0;
  background: var(--bg-tertiary);
}
.level-pill {
  flex-shrink: 0;
  font-size: 0.85rem;
  color: var(--text-secondary);
}
.all-read-hint {
  margin: 0 0 0.5rem;
  color: var(--text-secondary);
  font-size: 0.95rem;
}
.footer-row {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 16px;
  margin-top: 20px;
  flex-wrap: wrap;
}
.load-more-btn {
  padding: 10px 24px;
  border: 2px solid var(--border-primary);
  border-radius: 10px;
  background: var(--card-bg);
  color: var(--text-primary);
  cursor: pointer;
  font: inherit;
  font-size: 0.95rem;
}
.load-more-btn:hover:not(:disabled) {
  border-color: var(--accent-primary, #3b82f6);
  color: var(--accent-primary, #3b82f6);
}
.load-more-btn:disabled { opacity: 0.5; cursor: default; }
.archive-link {
  font-size: 0.9rem;
  color: var(--text-secondary);
  text-decoration: underline;
}
.empty { color: var(--text-secondary); }
</style>
