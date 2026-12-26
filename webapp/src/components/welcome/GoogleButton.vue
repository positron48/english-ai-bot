<template>
  <div class="google-button">
    <div v-show="!error && !busy" ref="target" class="gis"></div>
    <p v-if="busy || loading" role="status">{{ busy ? t('auth.verifying') : a('googleLoading') }}</p>
    <div v-else-if="error" role="alert">
      <p>{{ error }}</p>
      <button type="button" class="link" @click="start">{{ t('common.retry') }}</button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiClient, ApiError } from '../../api/client'
import { currentUserScope } from '../../api/sessionScope'
import { loadGoogle, type Approved, type GoogleProposal } from './google'

const props = defineProps<{ link?: boolean }>()
const emit = defineEmits<{
  disabled: []
  signedIn: [access: string, refresh: string]
  unlinked: [proposal: GoogleProposal]
}>()
const { t, locale } = useI18n()
const a = (key: string) => t('welcome.auth.' + key)
const endpoint = props.link ? '/api/auth/google/' : '/auth/google/'
const target = ref<HTMLElement>()
const busy = ref(false)
const loading = ref(false)
const error = ref('')
const owner = currentUserScope()
let generation = 0

function current(id: number) {
  if (generation !== id) return false
  if (owner === currentUserScope()) return true
  window.location.reload()
  return false
}
function fail(err: unknown) {
  busy.value = loading.value = false
  error.value = err instanceof ApiError && err.status === 409 ? a('googleConflict')
    : err instanceof ApiError && err.status === 429 ? a('limited') : a('googleFailed')
}
async function start() {
  const id = ++generation
  error.value = ''
  loading.value = true
  target.value?.replaceChildren()
  try {
    const { client_id, nonce, state } = await apiClient.request<{ client_id: string; nonce: string; state: string }>(
      endpoint + 'start', { method: 'POST', signal: AbortSignal.timeout?.(8000) })
    if (!current(id)) return
    if (!client_id && !props.link) return emit('disabled')
    if (!client_id || !nonce || !state) throw new Error('Missing Google configuration')
    const sdk = await loadGoogle()
    if (!current(id) || !target.value) return
    // Each new attempt has a fresh nonce and invalidates the previous callback.
    sdk.initialize({ client_id, nonce, callback: data => { void verify(id, state, data.credential) } })
    sdk.renderButton(target.value, {
      type: 'standard', shape: 'pill', size: 'large', text: 'continue_with',
      locale: locale.value, width: Math.min(400, target.value.parentElement?.clientWidth || 260),
    })
    loading.value = false
  } catch (err) {
    if (current(id)) fail(err)
  }
}
async function verify(id: number, state: string, credential?: string) {
  if (!current(id) || busy.value || error.value) return
  busy.value = true
  try {
    if (!credential) throw new Error('Missing Google credential')
    const result = await apiClient.request<Approved | (GoogleProposal & {status: 'unlinked'})>(endpoint + 'verify', {
      method: 'POST', body: { state, credential }, signal: AbortSignal.timeout?.(12000),
    })
    if (!current(id)) return
    if (!props.link && result.status === 'approved' && result.access_token && result.refresh_token) {
      emit('signedIn', result.access_token, result.refresh_token)
    } else if (result.status === 'unlinked' && result.email && result.ticket) {
      emit('unlinked', { email: result.email, ticket: result.ticket })
    } else throw new Error('Unexpected Google response')
  } catch (err) {
    if (current(id)) fail(err)
  }
}
onMounted(start)
onBeforeUnmount(() => { generation++ })
</script>

<style scoped>
.google-button { min-height: 40px; margin-block: 14px; }
.gis { display: flex; justify-content: center; }
.google-button p { margin: 0 0 8px; font-size: 14px; color: var(--muted); line-height: 1.5; }
[role="alert"] p { color: #983d26; }
</style>
