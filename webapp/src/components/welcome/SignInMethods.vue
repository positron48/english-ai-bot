<template>
  <div class="methods">
    <div class="method">
      <LgIcon name="user" :s="20" />
      <div>
        <strong>Google</strong>
        <span>{{ profile.google_email || (popup ? a('googleHint') : a('browserHint')) }}</span>
      </div>
      <LgIcon v-if="profile.google_email" name="check" :s="20" />
      <button v-else-if="popup" type="button" class="connect-google" @click="open('google')">{{ a('connect') }}</button>
    </div>
    <div class="method">
      <LgIcon name="send" :s="20" />
      <div>
        <strong>Telegram</strong>
        <span>{{ telegram || a('telegramHint') }}</span>
      </div>
      <LgIcon v-if="telegram" name="check" :s="20" />
      <button v-else type="button" class="connect-telegram" @click="open('telegram')">{{ a('connect') }}</button>
    </div>
    <p v-if="success" role="status">{{ a('linked') }}</p>
    <p v-if="conflict" role="alert">{{ a('alreadyLinked') }}</p>
  </div>
  <Teleport to="body">
    <div v-if="mode" class="welcome account-layer">
      <dialog ref="dialog" class="login" :aria-label="a(mode === 'google' ? 'linkGoogle' : 'linkTitle')" @click.self="close" @close="close">
        <div class="content">
          <button type="button" class="close" :aria-label="t('common.close')" @click="close"><LgIcon name="x" :s="20" /></button>
          <TelegramLogin v-if="mode === 'telegram'" link @linked="linked" />
          <div v-else class="google-link">
            <h2>{{ a('linkGoogle') }}</h2>
            <template v-if="proposal">
              <p>{{ a('confirmGoogle') }}</p>
              <div class="accounts">
                <span>Google</span><strong>{{ proposal.email }}</strong>
                <span>Telegram</span><strong>{{ telegram }}</strong>
              </div>
              <p>{{ a('linkEffect') }}</p>
              <button type="button" class="action confirm-google" :disabled="saving" @click="confirm">
                {{ saving ? t('auth.verifying') : a('linkGoogle') }}
              </button>
            </template>
            <template v-else>
              <p>{{ a('linkEffect') }}</p>
              <p v-if="error" role="alert">{{ error }}</p>
              <GoogleButton link @unlinked="proposal = $event" />
            </template>
            <button type="button" class="link" @click="close">{{ t('common.cancel') }}</button>
            <LegalLinks google />
          </div>
        </div>
      </dialog>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, nextTick } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiClient, ApiError } from '../../api/client'
import { currentUserScope } from '../../api/sessionScope'
import type { MeProfile } from '../../composables/useMe'
import { allowGooglePopup, takeGoogleLink, type GoogleProposal } from './google'
import LgIcon from '../linglow/LgIcon.vue'
import TelegramLogin from './TelegramLogin.vue'
import LegalLinks from './LegalLinks.vue'
import GoogleButton from './GoogleButton.vue'
import './welcome.css'

const props = defineProps<{ profile: MeProfile }>()
const emit = defineEmits<{ refresh: [] }>()
const { t } = useI18n()
const a = (key: string) => t('welcome.auth.' + key)
const owner = 'user:' + props.profile.id
const popup = allowGooglePopup()
const telegram = computed(() => {
  const { telegram_id, telegram_username } = props.profile
  if (!telegram_id) return ''
  return (telegram_username ? '@' + telegram_username + ' · ' : '') + 'ID ' + telegram_id
})
const dialog = ref<HTMLDialogElement>()
const mode = ref<'google' | 'telegram'>()
const proposal = ref<GoogleProposal>()
const saving = ref(false)
const error = ref('')
const success = ref(false)
const conflict = ref(false)
function current() {
  if (owner === currentUserScope()) return true
  window.location.reload()
  return false
}
async function open(method: 'google' | 'telegram') {
  if (!current()) return
  mode.value = method
  error.value = ''
  success.value = false
  await nextTick()
  dialog.value?.showModal()
}
function close() {
  dialog.value?.close()
  mode.value = undefined
  proposal.value = undefined
}
function linked() {
  if (!current()) return
  close()
  success.value = true
  emit('refresh')
}
async function confirm() {
  if (!proposal.value || saving.value || !current()) return
  saving.value = true
  try {
    const data = await apiClient.request<{status: string}>('/api/auth/google/link', {
      method: 'POST', body: { ticket: proposal.value.ticket }, signal: AbortSignal.timeout?.(12000),
    })
    if (data.status !== 'linked') throw new Error('Invalid confirmation')
    linked()
  } catch (e) {
    if (!current()) return
    proposal.value = undefined
    error.value = a(e instanceof ApiError && e.status === 409 ? 'googleConflict' : 'verifyAgain')
    emit('refresh')
  } finally { saving.value = false }
}
onMounted(() => {
  const pending = takeGoogleLink(owner)
  if (pending && props.profile.google_email) {
    conflict.value = true
    return
  }
  if (pending && popup && !props.profile.google_email && telegram.value) {
    proposal.value = pending
    void open('google')
  }
})
</script>

<style scoped>
.methods { border-radius: 18px; border: 1px solid var(--border); background: var(--card-bg); }
.method { display: flex; padding: 16px; gap: 12px; align-items: center; color: var(--chip-text); }
.method + .method { border-top: 1px solid var(--border); }
.method > div { flex: 1; min-width: 0; }
.method svg { flex-shrink: 0; }
.method strong { color: var(--text); font-size: 15px; }
.method span { display: block; color: var(--subtext); font-size: 13px; margin-top: 4px; line-height: 1.45; overflow-wrap: anywhere; }
.method button { padding: 10px 12px; background: var(--chip-bg); font-size: 13px; font-weight: 600; border: none; color: inherit; border-radius: 18px; cursor: pointer; }
[role="status"] { padding: 0 16px 14px; color: var(--chip-text); font-size: 14px; }
.methods [role="alert"] { padding: 0 16px 14px; color: var(--text); font-size: 14px; line-height: 1.5; }
.account-layer { display: contents; }
.google-link { padding: 44px 24px 24px; text-align: center; }
.google-link p { font-size: 15px; color: var(--muted); line-height: 1.5; margin: 16px 0; }
.google-link [role="alert"] { color: #983d26; }
.accounts { padding: 18px; border-radius: 16px; background: #edf2e1; display: grid; text-align: left; gap: 4px; overflow-wrap: anywhere; }
.accounts span { color: var(--muted); font-size: 13px; }
.accounts strong + span { margin-top: 10px; }
.google-link .action { width: 100%; margin-bottom: 16px; }
@media (max-height: 640px) {
  .google-link { padding: 40px 18px 14px; }
  .google-link p { margin-block: 8px; font-size: 14px; line-height: 1.4; }
  .accounts { padding: 12px; }
  .google-link .action { margin-bottom: 10px; }
}
</style>
