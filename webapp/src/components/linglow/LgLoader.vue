<template>
  <div class="lg-loader" :class="{ 'lg-loader--overlay': overlay, 'lg-loader--compact': compact }" role="status">
    <template v-if="visible">
      <LgLumiMotion :scene="scene" :size="size" />
      <span>{{ label }}</span>
    </template>
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import LgLumiMotion, { type LumiScene } from './LgLumiMotion.vue'

withDefaults(defineProps<{
  scene: LumiScene
  label: string
  size?: number
  compact?: boolean
  overlay?: boolean
}>(), { size: 152, compact: false, overlay: false })

const visible = ref(false)
let timer: ReturnType<typeof setTimeout>
onMounted(() => { timer = setTimeout(() => { visible.value = true }, 300) })
onBeforeUnmount(() => clearTimeout(timer))
</script>

<style scoped>
.lg-loader {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  min-height: clamp(220px, 48dvh, 400px);
  gap: 4px;
  padding: 12px 20px;
  text-align: center;
  color: var(--subtext);
  font-size: 14px;
}
.lg-loader--compact { min-height: 160px; }
.lg-loader--overlay {
  min-height: 0;
  position: absolute;
  inset: 0;
  z-index: 30;
  background: var(--bg);
}
</style>
