<template>
  <section class="alternative">
    <button class="toggle" type="button" :aria-expanded="open" @click="toggle">
      <LgIcon name="refresh" :s="15" />{{ t('alternative.title') }}
    </button>
    <div v-if="open" class="panel">
      <div class="version first">
        <strong>{{ t('alternative.first') }}</strong>
        <p>{{ original }}</p>
        <p v-if="saved" class="reaction">{{ npcName }} · {{ originalReply }}</p>
      </div>
      <p v-if="loading" role="status">{{ t('common.loading') }}</p>
      <template v-else-if="saved">
        <div class="version">
          <strong>{{ t('alternative.second') }}</strong>
          <p>{{ saved.text }}</p>
          <p class="reaction">{{ npcName }} · {{ saved.reply }}</p>
        </div>
      </template>
      <form v-else-if="loaded" @submit.prevent="submit">
        <label>{{ t('alternative.prompt') }}<textarea ref="field" v-model="draft" maxlength="1500" rows="2" /></label>
        <LgLumiMotion v-if="busy" scene="dialogue" :size="64" :label="t('chat.preparingReply')" />
        <button v-else type="submit" :disabled="!draft.trim() || draft.trim() === original">{{ t('alternative.compare') }}</button>
      </form>
      <p v-if="failed" role="alert">{{ t('alternative.failed') }}
        <button v-if="!loaded" type="button" @click="load">{{ t('common.retry') }}</button>
      </p>
    </div>
  </section>
</template>
<script setup lang="ts">
import LgLumiMotion from './linglow/LgLumiMotion.vue'
import { nextTick, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiClient } from '../api/client'
import LgIcon from './linglow/LgIcon.vue'
const props = defineProps<{ sessionId: number; replySeq: number; original: string; originalReply: string; npcName: string }>()
const { t } = useI18n()
const endpoint = () => `/api/linglow/conversation/sessions/${props.sessionId}/alternative?reply_seq=${props.replySeq}`
const saved = ref<{ text: string; reply: string } | null>(null)
const open = ref(false), loaded = ref(false), loading = ref(false), failed = ref(false), busy = ref(false)
const field = ref<HTMLTextAreaElement | null>(null)
const draft = ref('')
async function load() {
  loading.value = true
  failed.value = false
  try {
    saved.value = await apiClient.request(endpoint())
    loaded.value = true
  } catch { failed.value = true }
  finally { loading.value = false }
  await nextTick()
  if (open.value) field.value?.focus()
}
function toggle() {
  open.value = !open.value
  if (open.value && !loaded.value && !loading.value) void load()
}
async function submit() {
  const text = draft.value.trim()
  if (busy.value || !text || text === props.original) return
  busy.value = true
  failed.value = false
  try { saved.value = await apiClient.request(endpoint(), { method: 'POST', body: { text } }) }
  catch { failed.value = true }
  finally { busy.value = false }
}
</script>
<style scoped>
.alternative { align-self: stretch; margin: 0 0 4px 40px; }
button { font: inherit; cursor: pointer; }
.toggle { display: inline-flex; align-items: center; gap: 7px; min-height: 40px; padding: 4px 8px; color: var(--text); font-size: .85rem; background: transparent; border: 0; }
.panel { padding: 14px; border: 1px solid var(--border); border-radius: 12px; background: var(--card-bg); color: var(--text); overflow-wrap: anywhere; }
.panel p { margin: 0 0 8px; }
.version { padding: 7px 0 0; }
.version strong { display: block; color: var(--subtext); font-size: .79rem; margin-bottom: 5px; }
.first { padding: 0 0 6px; margin-bottom: 6px; border-bottom: 1px solid var(--border); }
.reaction { padding-inline-start: 10px; border-inline-start: 2px solid var(--hoja); }
textarea { display: block; width: 100%; box-sizing: border-box; padding: 10px; margin: 8px 0; resize: vertical; font: inherit; color: var(--text); background: var(--bg); border: 1px solid var(--border); border-radius: 8px; }
.panel button { border: 1px solid var(--border); border-radius: 8px; background: var(--bg); color: var(--text); padding: 8px 14px; }
button:disabled { opacity: .55; cursor: default; }
</style>
