<template>
  <span
    class="agent-status-badge"
    :class="[`agent-status-badge--${tone}`, { 'agent-status-badge--no-dot': hideDot }]"
  >
    {{ label }}
  </span>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../i18n/index.js'
import { getAgentStatus } from '../utils/agentHelpers.js'

const props = defineProps({
  agent: { type: Object, required: true },
  hideDot: { type: Boolean, default: false },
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
  offline: 'danger',
  failed: 'danger',
  pending: 'warning',
}

const tone = computed(() => TONE_MAP[status.value] || 'neutral')
</script>

<style scoped>
.agent-status-badge {
  display: inline-flex;
  align-items: center;
  gap: 0.375rem;
  min-height: 1.375rem;
  padding: 0.125rem 0.5rem 0.125rem 0.4375rem;
  border: 1px solid var(--badge-border, transparent);
  border-radius: var(--radius-full);
  background: var(--badge-bg, transparent);
  color: var(--badge-color, var(--color-text-secondary));
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  line-height: 1.2;
  white-space: nowrap;
  flex-shrink: 0;
  box-sizing: border-box;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.agent-status-badge::before {
  content: '';
  width: 6px;
  height: 6px;
  flex-shrink: 0;
  border-radius: 50%;
  background: var(--badge-dot, currentColor);
}

.agent-status-badge--no-dot {
  padding-inline: 0.4375rem;
}

.agent-status-badge--no-dot::before {
  display: none;
}

/* Precision semantic hierarchy: healthy online state is restrained (dot + text,
   or plain green text when paired with a leading card liveness dot); high-contrast
   tinted capsules are reserved for offline, failed, and syncing attention states. */
.agent-status-badge--success {
  --badge-bg: transparent;
  --badge-border: transparent;
  --badge-color: var(--color-text-secondary);
  --badge-dot: var(--color-success-solid);
  padding-inline: 0.125rem;
}

.agent-status-badge--success.agent-status-badge--no-dot {
  --badge-color: var(--color-success-text);
  padding-inline: 0;
}

.agent-status-badge--danger {
  --badge-bg: var(--color-danger-soft);
  --badge-border: var(--color-danger-border);
  --badge-color: var(--color-danger-text);
  --badge-dot: var(--color-danger-solid);
}

.agent-status-badge--warning {
  --badge-bg: var(--color-warning-soft);
  --badge-border: var(--color-warning-border);
  --badge-color: var(--color-warning-text);
  --badge-dot: var(--color-warning-solid);
}

.agent-status-badge--neutral {
  --badge-bg: transparent;
  --badge-border: transparent;
  --badge-color: var(--color-text-muted);
  --badge-dot: var(--color-text-muted);
  padding-inline: 0.125rem;
}
</style>
