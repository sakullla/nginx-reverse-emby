<template>
  <div v-if="current != null || desired != null" class="node-revision" :data-tone="tone" data-testid="detail-revisions">
    <span>
      {{ t('agents.detail.sync.current') }}
      <strong dir="ltr">{{ current ?? '—' }}</strong>
    </span>
    <span class="node-revision__line" aria-hidden="true">
      <span :class="icon"></span>
    </span>
    <span>
      {{ t('agents.detail.sync.desired') }}
      <strong dir="ltr">{{ desired ?? '—' }}</strong>
    </span>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../../i18n'

const props = defineProps({
  agent: { type: Object, required: true },
  tone: { type: String, default: 'neutral' }
})
const { t } = useI18n()

function revision(value) {
  if (value == null || value === '') return null
  const num = Number(value)
  return Number.isSafeInteger(num) && num >= 0 ? num : null
}

const current = computed(() => revision(props.agent.current_revision))
const desired = computed(() => revision(props.agent.desired_revision))
const icon = computed(() => ({
  warning: 'i-ph-warning-fill',
  info: 'i-ph-clock-countdown',
  success: 'i-ph-check-circle-fill'
})[props.tone] || 'i-ph-arrow-right')
</script>

<style scoped>
.node-revision {
  --revision-color: var(--color-text-secondary);
  display: flex;
  align-items: center;
  gap: var(--space-2);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
  line-height: 1.5;
}
.node-revision > span { min-width: 0; overflow-wrap: break-word; word-break: normal; }
.node-revision > span:last-child { text-align: end; }
.node-revision[data-tone="success"] { --revision-color: var(--color-success-mark); }
.node-revision[data-tone="warning"] { --revision-color: var(--color-warning-mark); }
.node-revision[data-tone="info"] { --revision-color: var(--color-info-mark); }
.node-revision strong {
  margin-inline-start: 2px;
  font: var(--font-semibold) var(--text-sm) var(--font-mono);
  color: var(--color-text-primary);
}
.node-revision .node-revision__line {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: var(--space-1);
  color: var(--revision-color);
  font-size: 1.125rem;
  flex: 1 0 2rem;
}
.node-revision__line::before, .node-revision__line::after {
  content: '';
  height: 1px;
  flex: 1;
  background: color-mix(in srgb, var(--revision-color) 35%, transparent);
}
</style>
