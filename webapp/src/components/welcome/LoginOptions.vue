<template>
  <TelegramLogin v-if="telegram" @signed-in="(access, refresh) => emit('signedIn', access, refresh, proposal)" />
  <div v-else class="login-options">
    <img src="../../assets/linglow/art/lumi-welcome.png" alt="Lumi" />
    <template v-if="proposal">
      <h2>{{ a('alreadyLearning') }}</h2>
      <p class="address">{{ proposal.email }}</p>
      <p>{{ a('keepProgress') }}</p>
      <button class="action existing" :disabled="creating" @click="telegram = true">
        <LgIcon name="send" :s="18" />{{ a('continueTelegram') }}
      </button>
      <button class="link create" :disabled="creating" @click="create">{{ creating ? t('auth.verifying') : a('createGoogle') }}</button>
      <small>{{ a('separate') }}</small>
    </template>
    <template v-else>
      <h2>{{ a('title') }}</h2>
      <p>{{ a('choose') }}</p>
      <p v-if="error" role="alert">{{ error }}</p>
      <button class="action telegram" @click="telegram = true"><LgIcon name="send" :s="18" />{{ a('continueTelegram') }}</button>
      <GoogleButton @disabled="telegram = true" @signed-in="(access, refresh) => emit('signedIn', access, refresh)"
        @unlinked="proposal = $event" />
      <small>{{ a('existingHint') }}</small>
    </template>
    <LegalLinks google />
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiClient, ApiError } from '../../api/client'
import LgIcon from '../linglow/LgIcon.vue'
import TelegramLogin from './TelegramLogin.vue'
import LegalLinks from './LegalLinks.vue'
import GoogleButton from './GoogleButton.vue'
import { allowGooglePopup, type Approved, type GoogleProposal } from './google'

const emit = defineEmits<{ signedIn: [access: string, refresh: string, proposal?: GoogleProposal] }>()
const { t } = useI18n()
const a = (key: string) => t('welcome.auth.' + key)
const telegram = ref(!allowGooglePopup())
const proposal = ref<GoogleProposal>()
const creating = ref(false)
const error = ref('')
const initial = localStorage.getItem('access_token')
let active = true
function changed() {
  if (!active) return true
  if (localStorage.getItem('access_token') === initial) return false
  window.location.reload()
  return true
}
onMounted(() => window.addEventListener('storage', changed))
onBeforeUnmount(() => {
  active = false
  window.removeEventListener('storage', changed)
})
async function create() {
  if (!proposal.value || creating.value || changed()) return
  creating.value = true
  try {
    const result = await apiClient.request<Approved>('/auth/google/create', {
      method: 'POST', body: { ticket: proposal.value.ticket }, signal: AbortSignal.timeout?.(12000),
    })
    if (changed()) return
    if (result.status !== 'approved' || !result.access_token || !result.refresh_token) throw new Error('Invalid sign-in')
    emit('signedIn', result.access_token, result.refresh_token)
  } catch (err) {
    if (changed()) return
    proposal.value = undefined
    error.value = a(err instanceof ApiError && err.status === 409 ? 'googleConflict' : 'verifyAgain')
  } finally { creating.value = false }
}
</script>

<style scoped>
.login-options { text-align: center; padding: 26px clamp(18px, 5vw, 36px) 32px; }
.login-options > img { margin: 0 auto 6px; height: 94px; }
p, small { color: var(--muted); line-height: 1.5; text-wrap: pretty; }
p { font-size: 15px; margin: 12px 0; }
small { display: block; font-size: 13px; margin-top: 16px; }
.address { overflow-wrap: anywhere; font-weight: 600; color: var(--green); }
.action { margin-top: 10px; padding: 14px; width: 100%; }
.link { margin-top: 20px; font-size: 15px; }
button:disabled { opacity: .6; }
[role="alert"] { color: #983d26; }
@media (max-height: 640px) {
  .login-options { padding-block: 14px; }
  .login-options > img { height: 60px; }
  p { margin-block: 8px; font-size: 14px; }
  small { margin-top: 10px; }
  .action { margin-top: 4px; }
  .link { margin-top: 14px; }
}
</style>
