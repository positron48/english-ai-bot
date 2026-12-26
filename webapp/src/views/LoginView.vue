<template>
  <LgLoader v-if="checking" overlay scene="welcome" :label="t('auth.telegramAuthInProgress')" />
  <main v-else class="welcome">
    <header class="wrap">
      <div class="brand">Linglow<LgIcon name="sprout" :s="25" /></div>
      <nav>
        <a href="#lesson">{{ t('welcome.demo') }}</a>
        <a href="#inside">{{ t('welcome.tour') }}</a>
        <a href="#faq">{{ t('welcome.questions') }}</a>
      </nav>
      <div class="account">
        <label class="locale">
          <LgIcon name="globe" :s="17" />{{ locale.toUpperCase() }}<LgIcon name="chevron-down" :s="13" />
          <select v-model="locale" :aria-label="t('common.language')">
            <option v-for="lang in AVAILABLE_LOCALES" :key="lang.code" :value="lang.code">{{ lang.label }}</option>
          </select>
        </label>
        <button class="login" @click="open('login')">{{ t('welcome.login') }} <LgIcon name="arrow-right" :s="17" /></button>
      </div>
    </header>
    <div v-if="miniError" class="notice wrap" role="alert">
      {{ t('welcome.auth.miniError') }}
      <button class="link" @click="tryMiniApp">{{ t('common.retry') }}</button>
    </div>

    <section class="hero">
      <div class="panorama">
        <img class="coast" :src="'/app/tour/coast.webp'" alt="" fetchpriority="high" />
        <div class="guide">
          <i lang="es">¡Hola!</i>
          <img src="../assets/linglow/art/lumi-map.png" alt="Lumi" />
        </div>
      </div>
      <div class="wrap">
        <div class="intro">
          <div class="label"><span></span>{{ t('welcome.languages') }}</div>
          <h1>{{ t('welcome.heading') }}<br/><em>{{ t('welcome.accent') }}</em></h1>
          <p>{{ t('welcome.intro') }}</p>
          <div class="buttons">
            <button class="action" @click="open('login')">{{ t('welcome.start') }}<LgIcon name="arrow-right" :s="20" /></button>
            <button class="watch" @click="open('video')">
              <span><LgIcon name="play" :s="16" /></span>{{ t('welcome.watch') }} <small>0:36</small>
            </button>
          </div>
        </div>
      </div>
    </section>

    <TrialLesson ref="lesson" @start="open('login')" />

    <section id="inside" class="inside">
      <div class="wrap">
        <div>
          <h2>{{ t('welcome.screens') }}</h2>
          <div class="tabs" role="group" :aria-label="t('welcome.screens')">
            <button v-for="([, icon], i) in screens" :key="icon" :aria-pressed="screen === i" @click="screen = i">
              <span><LgIcon :name="icon" :s="20" />{{ step(i) }}</span>
              <small v-show="screen === i">{{ step(i, 1) }}</small>
            </button>
          </div>
        </div>
        <button class="screenshot" :aria-label="t('welcome.preview') + ' · ' + step(screen)" @click="open('image')">
          <img :src="currentScreen" :alt="step(screen)" loading="lazy" />
          <span><LgIcon name="maximize-2" :s="18" /></span>
        </button>
      </div>
    </section>

    <section id="faq" class="wrap faq">
      <h2>{{ t('welcome.questions') }}</h2>
      <div>
        <details v-for="(_, i) of tm('welcome.faq')" :key="i">
          <summary>{{ t('welcome.faq.' + i + '.0') }}<LgIcon name="chevron-down" :s="20" /></summary>
          <p>{{ t('welcome.faq.' + i + '.1') }}</p>
        </details>
      </div>
    </section>
    <footer>
      <div class="wrap">
        <img src="../assets/linglow/art/lumi-welcome.png" loading="lazy" alt="Lumi" />
        <h2>{{ t('welcome.closing') }}</h2>
        <button class="action" @click="open('login')">{{ t('welcome.start') }}<LgIcon name="arrow-right" :s="20" /></button>
      </div>
      <LegalLinks class="wrap" />
    </footer>

    <dialog ref="dialog" :class="panel" :aria-label="dialogTitle" @click.self="close" @close="panel = undefined">
      <div class="content">
        <button class="close" :aria-label="t('common.close')" @click="close"><LgIcon name="x" :s="20" /></button>
        <LoginOptions v-if="panel === 'login'" @signed-in="signIn" />
        <img v-if="panel === 'image'" :src="currentScreen" :alt="step(screen, 1)" />
        <template v-if="panel === 'video'">
          <video :key="mediaLocale" controls playsinline autoplay :src="'/app/tour/linglow-' + mediaLocale + '.mp4'"
            :aria-label="dialogTitle" aria-describedby="tour-copy" @error="videoFailed = true">
            <track kind="captions" :label="mediaLocale.toUpperCase()" :srclang="mediaLocale" :src="'/app/tour/linglow-' + mediaLocale + '.vtt'" />
          </video>
          <div class="media-controls">
            <button v-for="lang in videoLanguages" :key="lang.code" :aria-pressed="mediaLocale === lang.code"
              @click="mediaLocale = lang.code; videoFailed = false">{{ lang.label }}</button>
            <a v-if="videoFailed" download :href="'/app/tour/linglow-' + mediaLocale + '.mp4'">MP4 ↓</a>
          </div>
          <p id="tour-copy" class="sr-only">{{ screens.map((_, i) => step(i, 1)).join(' ') }}</p>
        </template>
      </div>
    </dialog>
  </main>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAuth } from '../composables/useAuth'
import { AVAILABLE_LOCALES } from '../i18n'
import LgLoader from '../components/linglow/LgLoader.vue'
import LgIcon from '../components/linglow/LgIcon.vue'
import TrialLesson from '../components/welcome/TrialLesson.vue'
import LegalLinks from '../components/welcome/LegalLinks.vue'
import LoginOptions from '../components/welcome/LoginOptions.vue'
import { proposeGoogleLink, type GoogleProposal } from '../components/welcome/google'
import { currentUserScope } from '../api/sessionScope'
import '../components/welcome/welcome.css'

const { t, tm, locale } = useI18n()
const router = useRouter()
const { login, tryTelegramAuth } = useAuth()
const screens = [['journey', 'map-pin'], ['words', 'book'], ['reading', 'book-open'], ['city', 'message-circle']] as const
const screen = ref(0)
const step = (i: number, part = 0) => t('welcome.steps.' + i + '.' + part)
const currentScreen = computed(() => '/app/tour/' + (locale.value === 'ru' ? 'ru' : 'en') + '-' + screens[screen.value][0] + '.webp')
const videoLanguages = AVAILABLE_LOCALES.filter(lang => lang.code !== 'es')
const mediaLocale = ref('en')
const videoFailed = ref(false)
const dialog = ref<HTMLDialogElement>()
const lesson = ref<InstanceType<typeof TrialLesson>>()
type Panel = 'image' | 'video' | 'login'
const panel = ref<Panel>()
const dialogTitle = computed(() => panel.value === 'image' ? step(screen.value) : t(panel.value === 'login' ? 'welcome.auth.title' : 'welcome.watch'))
const checking = ref(Boolean((window as any).Telegram?.WebApp?.initData))
const miniError = ref(false)

async function open(mode: Panel) {
  lesson.value?.stop()
  mediaLocale.value = locale.value === 'ru' ? 'ru' : 'en'
  videoFailed.value = false
  panel.value = mode
  await nextTick()
  dialog.value?.showModal()
}
function close() {
  dialog.value?.close()
  panel.value = undefined
}
async function signIn(access: string, refresh: string, proposal?: GoogleProposal) {
  close()
  checking.value = true
  await login(access, refresh)
  if (localStorage.getItem('access_token') !== access) return window.location.reload()
  if (proposal) {
    proposeGoogleLink(proposal, currentUserScope())
    return router.replace('/settings')
  }
  await router.replace('/dashboard')
}
async function tryMiniApp() {
  checking.value = true
  try {
    if (await tryTelegramAuth()) {
      await router.replace('/dashboard')
      return
    }
  } catch { /* The browser and code paths remain available. */ }
  miniError.value = true
  checking.value = false
}
onMounted(() => { if (checking.value) void tryMiniApp() })
</script>
