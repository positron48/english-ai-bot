<template>
  <div class="legal-links" :class="{ 'google-notice': google }">
    <span v-if="google">{{ t('welcome.auth.googleData') }}</span>
    <a href="https://linglow.qantrix.ru/privacy" target="_blank" rel="noopener noreferrer">{{ t('welcome.privacy') }}</a>
    <a v-if="!google" href="https://linglow.qantrix.ru/terms" target="_blank" rel="noopener noreferrer">{{ t('welcome.terms') }}</a>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

defineProps<{ google?: boolean }>()
const { t } = useI18n()
</script>

<style scoped>
.legal-links { font-size: 14px; line-height: 1.5; overflow-wrap: anywhere; }
.legal-links a { display: inline-flex; align-items: center; min-height: 40px; color: inherit; text-decoration: underline; text-underline-offset: 3px; }
.legal-links a:hover { text-decoration-thickness: 2px; }
.google-notice { display: grid; justify-items: center; margin-top: 16px; border-top: 1px solid #e3dcc7; padding-top: 14px; font-size: 13px; color: var(--muted); text-wrap: pretty; }
.google-notice a { min-height: 32px; color: var(--green); }
@media (max-height: 640px) {
  .google-notice { margin-top: 10px; padding-top: 8px; }
}
</style>
