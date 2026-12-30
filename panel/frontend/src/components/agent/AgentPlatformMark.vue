<template>
  <span class="agent-platform" :data-platform="system" :title="platform || undefined">
    <span :class="icon" aria-hidden="true"></span>
    <span v-if="platform" class="visually-hidden">{{ platform }}</span>
  </span>
</template>

<script setup>
import { computed } from 'vue'
import { agentOperatingSystem, agentPlatform } from './agentPresentation'

const props = defineProps({ agent: { type: Object, required: true } })
const platform = computed(() => agentPlatform(props.agent))
const system = computed(() => agentOperatingSystem(props.agent))
const icon = computed(() => {
  switch (system.value) {
    case 'linux': return 'i-ph-linux-logo'
    case 'macos': return 'i-ph-apple-logo'
    case 'windows': return 'i-ph-windows-logo'
    default: return 'i-ph-hard-drives'
  }
})
</script>

<style scoped>
.agent-platform {
  display: inline-grid;
  place-items: center;
  flex: none;
  width: 2rem;
  height: 2rem;
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: 1.25rem;
}
</style>
