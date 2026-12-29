<template>
  <span class="agent-status-badge" :class="`agent-status-badge--${tone}`">
    {{ label }}
  </span>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../i18n/index.js'
import { getAgentStatus } from '../utils/agentHelpers.js'

const props = defineProps({
  agent: { type: Object, required: true },
})

const { t } = useI18n()

const status = computed(() => getAgentStatus(props.agent))
const label = computed(() => {
  const key = `agents.status.${status.value}`
  const translated = t(key)
  return translated !== key ? translated : '—'
})

const TONE_MAP = {
  online: 'success',
  offline: 'neutral',
  failed: 'danger',
  pending: 'warning',
}

const tone = computed(() => TONE_MAP[status.value] || 'neutral')
</script>

<style scoped>
.agent-status-badge {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  white-space: nowrap;
}

.agent-status-badge::before {
  content: '';
  width: 0.4375rem;
  height: 0.4375rem;
  border-radius: 50%;
  background: currentColor;
}

.agent-status-badge--success::before { background: var(--color-success-solid); }
.agent-status-badge--danger::before { background: var(--color-danger-solid); }
.agent-status-badge--warning::before { background: var(--color-warning-solid); }
.agent-status-badge--neutral::before { background: var(--color-text-muted); }
.agent-status-badge--danger { color: var(--color-danger-text); }
.agent-status-badge--warning { color: var(--color-warning-text); }
</style>
