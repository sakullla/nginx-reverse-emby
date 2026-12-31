<template>
  <div class="removal-scope">
    <p>{{ t('agents.impact.deleteRisk') }}</p>
    <p v-if="agents.some(item => serviceImpactCount(item) === null)">{{ t('agents.impact.unknownDetail') }}</p>
    <button v-for="item in agents" :key="item.id" type="button" @click="$emit('open', item)">
      <code>{{ item.id }}</code>
      <span>{{ serviceImpactCount(item) === null ? t('agents.impact.unknownCount') : t('agents.impact.nodeCount', { count: serviceImpactCount(item) }) }}</span>
      <span class="i-ph-arrow-up-right" aria-hidden="true"></span>
    </button>
  </div>
</template>

<script setup>
import { serviceImpactCount } from '../../utils/agentHelpers.js'
import { useI18n } from '../../i18n'

defineProps({ agents: { type: Array, required: true } })
defineEmits(['open'])
const { t } = useI18n()
</script>

<style scoped>
.removal-scope {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-1);
}
.removal-scope p {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}
.removal-scope button {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) auto;
  align-items: center;
  gap: var(--space-2);
  min-height: 2.75rem;
  border: none;
  border-bottom: 1px solid var(--color-border-subtle);
  background: transparent;
  color: var(--color-primary);
  cursor: pointer;
  text-align: left;
  font: inherit;
  font-size: var(--text-sm);
  overflow-wrap: anywhere;
}
.removal-scope code { color: var(--color-text-primary); }
</style>
