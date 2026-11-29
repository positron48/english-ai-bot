<template>
  <span class="lg-lumi-motion" :role="label ? 'status' : undefined">
    <picture aria-hidden="true">
      <source v-if="!still" media="(prefers-reduced-motion: no-preference)" :srcset="imageURL(scene)" />
      <img :src="imageURL(scene.replace('-once', '') + '-still')" :width="size" :height="size" alt="" />
    </picture>
    <span v-if="label">{{ label }}</span>
  </span>
</template>

<script lang="ts">
export type LumiScene = 'card' | 'plan' | 'search' | 'check' | 'dialogue' | 'audio' | 'book' | 'journal' | 'welcome' | 'clap' | 'support' | 'trophy' | 'card-once' | 'book-once'
</script>

<script setup lang="ts">
withDefaults(defineProps<{
  scene: LumiScene
  size?: number
  still?: boolean
  label?: string
}>(), { size: 80 })

function imageURL(name: string) {
  return new URL(`../../assets/linglow/motion/${name}.webp`, import.meta.url).href
}
</script>

<style scoped>
.lg-lumi-motion { display: inline-flex; align-items: center; gap: 10px; max-width: 100%; vertical-align: middle; }
picture { display: block; flex: none; }
img { display: block; height: auto; }
</style>
