<template>
  <div class="sign-in">
    <h2 id="login-title">{{ a(link ? 'linkTitle' : otp ? 'otpTitle' : 'title') }}</h2>
    <template v-if="!otp">
      <div v-if="candidate" class="confirmation" aria-live="polite">
        <p>{{ a('confirmLink') }}</p>
        <div class="number">
          <div class="identity">
            <strong v-if="candidate.telegram_username">@{{ candidate.telegram_username }}</strong>
            <span>Telegram ID {{ candidate.telegram_id }}</span>
          </div>
          <time>{{ countdown }}</time>
        </div>
        <button type="button" class="action" :disabled="busy" @click="confirmLink">
          {{ busy ? t('auth.verifying') : a('linkTelegram') }}
        </button>
      </div>
      <div v-else-if="request" class="challenge">
        <p>{{ a(link ? 'linkHow' : 'how') }}</p>
        <div class="qr">
          <QrcodeSvg :value="request.url" :margin="4" :size="162" level="M" foreground="#183e30" aria-hidden="true" />
          <small>{{ a('scan') }}</small>
        </div>
        <div class="number"><span>{{ a('code') }}</span><strong>{{ request.code }}</strong>
          <time>{{ countdown }}</time>
        </div>
        <a class="action" :href="request.url" :target="isEmbeddedAndroidApp() ? '_self' : '_blank'" rel="noopener noreferrer">
          <LgIcon name="send" :s="18" />{{ a('open') }}
        </a>
        <small v-if="reconnecting" role="status">{{ a('reconnect') }}</small>
      </div>
      <p v-else-if="!error" role="status">{{ busy ? t('auth.verifying') : a('wait') }}</p>
      <template v-else>
        <p role="alert">{{ error }}</p>
        <button v-if="!accountChanged" type="button" class="action" @click="start">{{ a('retry') }}</button>
      </template>
      <button v-if="!link && !busy" class="link" @click="useCode">{{ a('otp') }}</button>
    </template>
    <form v-else @submit.prevent="submit">
      <label v-if="!userId">
        {{ a('otpLabel') }}
        <input ref="input" v-model.trim="username" type="text" autocomplete="username" autocapitalize="off" required />
        <small>{{ a('otpHint') }}
          <a class="bot" href="https://t.me/linglow_bot" :target="isEmbeddedAndroidApp() ? '_self' : '_blank'" rel="noopener noreferrer">@linglow_bot</a>
        </small>
      </label>
      <label v-else>
        {{ a('digits') }}
        <input ref="input" :value="digits" autocomplete="one-time-code" inputmode="numeric" pattern="[0-9]{6}" required
          class="digits" @input="enterCode" />
      </label>
      <p v-if="error" role="alert">{{ error }}</p>
      <button class="action" :disabled="busy || !(userId ? digits.length === 6 : username)">
        {{ busy ? t(userId ? 'auth.verifying' : 'auth.sending') : a(userId ? 'verify' : 'send') }}
      </button>
      <button type="button" class="link" :disabled="busy" @click="back">{{ t('common.back') }}</button>
    </form>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onBeforeUnmount, ref, nextTick } from 'vue'
import { useI18n } from 'vue-i18n'
import { QrcodeSvg } from 'qrcode.vue'
import { apiClient, ApiError } from '../../api/client'
import { currentUserScope } from '../../api/sessionScope'
import { isEmbeddedAndroidApp } from '../../utils/runtime'
import LgIcon from '../linglow/LgIcon.vue'

interface Challenge { url: string; secret: string; code: string; expires_in: number }
interface Candidate { status: 'confirm'; telegram_id: number; telegram_username?: string }
type Reply = Candidate | { status: 'pending' | 'cancelled' | 'expired' | 'linked' } |
  { status: 'approved'; access_token: string; refresh_token: string }
const props = defineProps<{ link?: boolean }>()
const emit = defineEmits<{ signedIn: [access: string, refresh: string]; linked: [] }>()
const endpoint = props.link ? '/api/auth/telegram/' : '/auth/browser/'
const { t } = useI18n()
const a = (key: string) => t('welcome.auth.' + key)
const request = ref<Challenge>()
const candidate = ref<Candidate>()
const remaining = ref(0)
const countdown = computed(() => Math.floor(remaining.value / 60) + ':' + String(remaining.value % 60).padStart(2, '0'))
const reconnecting = ref(false)
const error = ref('')
const busy = ref(false)
const otp = ref(false)
const username = ref('')
const userId = ref('')
const digits = ref('')
const input = ref<HTMLInputElement>()
let timer: ReturnType<typeof setInterval>
let deadline = 0
let nextPoll = 0
let checking = false
let generation = 0
const initialSession = localStorage.getItem('access_token')
const owner = currentUserScope()
const accountChanged = ref(false)
// Access tokens can refresh during a link, but the account must stay the same.
function sameSession() {
  if (props.link && owner !== 'anon') return owner === currentUserScope()
  return initialSession === localStorage.getItem('access_token')
}
function sessionChanged() {
  if (sameSession()) return false
  invalidate()
  if (props.link) {
    accountChanged.value = true
    error.value = a('telegramConflict')
  } else window.location.reload()
  return true
}

function post<T>(action: 'poll' | 'cancel', secret: string, confirm?: number) {
  const body = new FormData()
  body.set('secret', secret)
  if (confirm !== undefined) body.set('confirm', String(confirm))
  return apiClient.request<T>(endpoint + action, {
    method: 'POST', body, keepalive: action === 'cancel', signal: AbortSignal.timeout?.(12000),
  })
}
function cancelChallenge(secret: string) {
  if (!props.link || sameSession()) void post('cancel', secret).catch(() => undefined)
}
function invalidate(cancel = true) {
  generation++
  clearInterval(timer)
  const pending = request.value
  request.value = undefined
  candidate.value = undefined
  checking = reconnecting.value = false
  if (pending && cancel) cancelChallenge(pending.secret)
}
function failure(err: unknown) {
  if (props.link && err instanceof ApiError && err.status === 409) return a('telegramConflict')
  if (err instanceof ApiError && err.status === 429) return a('limited')
  if (err instanceof ApiError && err.status === 404 && otp.value) return a('missing')
  if (err instanceof ApiError && err.status === 401 && userId.value) return t('auth.otpInvalid')
  return a('failed')
}
async function start() {
  if (sessionChanged()) return
  invalidate()
  const id = generation
  error.value = ''
  otp.value = false
  try {
    const data = await apiClient.request<Challenge>(endpoint + 'start', { method: 'POST', signal: AbortSignal.timeout?.(12000) })
    if (id !== generation || sessionChanged()) {
      cancelChallenge(data.secret)
      return
    }
    const mode = /^https:\/\/t\.me\/\w+\?start=(login|link)_[\w-]+$/.exec(data.url)?.[1]
    if (mode !== (props.link ? 'link' : 'login') || !data.secret || !/^\d{4}$/.test(data.code) || !(data.expires_in > 0)) {
      throw new Error('Invalid challenge')
    }
    request.value = data
    remaining.value = data.expires_in
    deadline = Date.now() + data.expires_in * 1000
    nextPoll = Date.now() + 2000
    timer = setInterval(tick, 1000)
  } catch (err) {
    if (id === generation && !sessionChanged()) error.value = failure(err)
  }
}
function tick() {
  if (!request.value) return
  remaining.value = Math.max(0, Math.ceil((deadline - Date.now()) / 1000))
  if (sessionChanged()) return
  // Once submitted, the server decides whether confirmation arrived in time.
  if (candidate.value && busy.value) return
  if (remaining.value === 0) {
    invalidate()
    error.value = a('expired')
  } else if (!candidate.value && !document.hidden && !checking && Date.now() >= nextPoll) {
    void poll(request.value.secret, generation)
  }
}
async function confirmLink() {
  if (!props.link || checking || busy.value || !candidate.value) return
  tick()
  if (!request.value || !candidate.value) return
  busy.value = true
  try {
    await poll(request.value.secret, generation, candidate.value.telegram_id)
  } finally { busy.value = false }
}
async function poll(secret: string, id: number, confirm?: number) {
  checking = true
  try {
    const result = await post<Reply>('poll', secret, confirm)
    if (id !== generation || sessionChanged()) return
    reconnecting.value = false
    if (result.status === 'pending') return
    if (props.link && result.status === 'confirm') {
      if (!Number.isSafeInteger(result.telegram_id) || result.telegram_id <= 0) throw new Error('Invalid Telegram ID')
      candidate.value = result
      return
    }
    invalidate(false)
    if (props.link && confirm && result.status === 'linked') {
      emit('linked')
    } else if (!props.link && result.status === 'approved' && result.access_token && result.refresh_token) {
      busy.value = true
      emit('signedIn', result.access_token, result.refresh_token)
    } else {
      error.value = a(result.status === 'cancelled' ? 'cancelled' : 'expired')
    }
  } catch (err) {
    if (id !== generation || sessionChanged()) return
    if (!confirm && ((err instanceof ApiError && err.isNetworkError) || (err as Error).name === 'TimeoutError')) {
      reconnecting.value = true
    } else {
      // Link conflicts have already consumed the challenge on the server.
      invalidate(!(props.link && err instanceof ApiError && err.status === 409))
      error.value = failure(err)
    }
  } finally {
    if (id === generation) {
      nextPoll = Date.now() + (reconnecting.value ? 5000 : 2000)
      checking = false
    }
  }
}

function useCode() {
  invalidate()
  otp.value = true
  error.value = ''
  nextTick(() => input.value?.focus())
}
function back() {
  if (!userId.value) return start()
  userId.value = digits.value = error.value = ''
  nextTick(() => input.value?.focus())
}
function enterCode(event: Event) {
  const field = event.target as HTMLInputElement
  digits.value = field.value = field.value.replace(/\D/g, '').slice(0, 6)
  if (digits.value.length === 6) void submit()
}
async function submit() {
  if (busy.value || !username.value || (userId.value && digits.value.length !== 6)) return
  busy.value = true
  error.value = ''
  const id = generation
  try {
    if (!userId.value) {
      const result = await apiClient.requestOTP(username.value)
      if (id !== generation) return
      userId.value = String(result.user_id)
      await nextTick()
      input.value?.focus()
    } else {
      const result = await apiClient.verifyOTP(userId.value, digits.value)
      if (id === generation && !sessionChanged()) emit('signedIn', result.access_token, result.refresh_token)
    }
  } catch (err) {
    error.value = failure(err)
    digits.value = ''
    input.value?.focus()
  } finally { busy.value = false }
}
onMounted(() => {
  window.addEventListener('storage', sessionChanged)
  document.addEventListener('visibilitychange', tick)
  void start()
})
onBeforeUnmount(() => {
  window.removeEventListener('storage', sessionChanged)
  document.removeEventListener('visibilitychange', tick)
  invalidate()
})
</script>

<style scoped>
.sign-in { text-align: center; padding: 38px 28px 26px; }
h2 { margin: 0 0 15px; }
p, label { font-size: 15px; line-height: 1.55; color: var(--muted); }
small { display: block; font-size: 13px; line-height: 1.4; color: var(--muted); }
.qr { margin-top: 12px; }
.qr svg { display: block; margin: 0 auto 6px; border-radius: 16px; }
.number { display: flex; align-items: center; justify-content: space-between; gap: 8px; background: #edf2e1; border-radius: 14px; padding: 14px; margin-top: 20px; font-size: 13px; }
.number strong { letter-spacing: .12em; font-size: 24px; }
.identity { display: grid; gap: 4px; text-align: left; overflow-wrap: anywhere; font-variant-numeric: tabular-nums; }
.identity strong { font-size: 18px; letter-spacing: normal; }
time { font-variant-numeric: tabular-nums; }
.action { width: 100%; margin: 18px 0; }
.link { font-size: 14px; }
[role="alert"] { color: #983d26; }
input { font: inherit; color: var(--ink); width: 100%; background: white; border: 1px solid #c8caba; border-radius: 12px; padding: 12px; margin: 12px 0; font-size: 17px; }
.bot { text-decoration: underline; font-weight: 600; }
.digits { font-size: 24px; letter-spacing: .3em; text-align: center; }
button:disabled { opacity: .6; }
@media (max-width: 640px), (max-height: 600px) {
  .qr { display: none; }
  .sign-in { padding-inline: 18px; }
}
</style>
