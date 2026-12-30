<template>
  <section
    class="svc-wb__path-summary"
    :aria-label="t('serviceWizard.workbench.pathSummary.label')"
    data-testid="workbench-path-summary"
  >
    <span class="svc-wb__path-label">
      <span class="svc-wb__path-icon i-ph-flow-arrow" aria-hidden="true" />
      <span>{{ t('serviceWizard.workbench.pathSummary.title') }}</span>
    </span>
    <ol class="svc-wb__path-steps" :class="{ 'svc-wb__path-steps--direct': steps.length <= 3 }">
      <li
        v-for="(step, idx) in steps"
        :key="step.key"
        class="svc-wb__path-step"
        :data-path-step="step.key"
      >
        <span v-if="idx > 0" class="svc-wb__path-arrow" aria-hidden="true">
          <span class="i-ph-arrow-right"></span>
        </span>
        <component
          :is="step.field ? 'button' : 'span'"
          :type="step.field ? 'button' : undefined"
          class="svc-wb__path-token"
          :class="{
            'svc-wb__path-token--mono': step.mono,
            'svc-wb__path-token--placeholder': step.placeholder
          }"
          :data-step-tone="step.tone || 'neutral'"
          :aria-label="step.field ? t('serviceWizard.workbench.pathSummary.locate', { name: step.text }) : undefined"
          :title="step.field ? t('serviceWizard.workbench.pathSummary.locate', { name: step.text }) : step.text"
          @click="step.field && $emit('locate', step.field)"
        >
          <span v-if="step.icon" class="svc-wb__path-step-icon" :class="step.icon" aria-hidden="true"></span>
          <span class="svc-wb__path-token-text">
            <template v-for="(part, i) in breakableUrl(step.text)" :key="i"><wbr v-if="i" />{{ part }}</template>
          </span>
          <span v-if="step.field" class="svc-wb__locate i-ph-pencil-simple" aria-hidden="true"></span>
        </component>
      </li>
    </ol>
  </section>
</template>

<script setup>
import { useI18n } from '../../../i18n'
import { breakableUrl } from '../../../utils/breakableUrl.js'

defineEmits(['locate'])
defineProps({ steps: { type: Array, required: true } })
const { t } = useI18n()
</script>

<style scoped>
.svc-wb__path-summary {
  container: forwarding / inline-size;
  display: grid;
  gap: var(--space-2);
  padding: var(--space-3) var(--space-3-5);
  border-radius: var(--radius-lg);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.45;
  min-width: 0;
}

.svc-wb__path-label {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
}

.svc-wb__path-icon {
  flex-shrink: 0;
  color: var(--color-primary);
  font-size: 0.9375rem;
}

.svc-wb__path-steps {
  display: flex;
  flex-direction: var(--track-direction, row);
  align-items: var(--track-align, center);
  gap: var(--space-1-5);
  margin: 0;
  padding: 0;
  list-style: none;
  min-width: 0;
}

.svc-wb__path-step {
  position: relative;
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
  max-width: 100%;
}

.svc-wb__path-arrow {
  display: var(--track-arrow, inline-flex);
  align-items: center;
  color: var(--color-text-tertiary);
  font-size: 0.8125rem;
  flex-shrink: 0;
  user-select: none;
}

.svc-wb__path-token {
  --step-bg: var(--color-bg-surface);
  --step-border: var(--color-border-default);
  --step-color: var(--color-text-primary);
  --step-icon: var(--color-text-tertiary);
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
  max-width: 100%;
  width: var(--track-width, auto);
  min-height: 2rem;
  padding: var(--space-1) var(--space-2-5);
  border-radius: var(--radius-md);
  border: 1px solid var(--step-border);
  background: var(--step-bg);
  color: var(--step-color);
  font: inherit;
  font-weight: var(--font-semibold);
  text-align: start;
  box-shadow: var(--shadow-xs);
  transition: border-color var(--duration-fast) var(--ease-default), background-color var(--duration-fast) var(--ease-default);
}

.svc-wb__path-token[data-step-tone="https"] {
  --step-bg: var(--color-proto-https-bg);
  --step-border: var(--color-proto-https-border);
  --step-color: var(--color-proto-https-text);
  --step-icon: var(--color-proto-https-text);
}
.svc-wb__path-token[data-step-tone="http"] {
  --step-bg: var(--color-proto-http-bg);
  --step-border: var(--color-proto-http-border);
  --step-color: var(--color-proto-http-text);
  --step-icon: var(--color-proto-http-text);
}
.svc-wb__path-token[data-step-tone="tcp"] {
  --step-bg: var(--color-proto-tcp-bg);
  --step-border: var(--color-proto-tcp-border);
  --step-color: var(--color-proto-tcp-text);
  --step-icon: var(--color-proto-tcp-text);
}
.svc-wb__path-token[data-step-tone="udp"] {
  --step-bg: var(--color-proto-udp-bg);
  --step-border: var(--color-proto-udp-border);
  --step-color: var(--color-proto-udp-text);
  --step-icon: var(--color-proto-udp-text);
}
.svc-wb__path-token[data-step-tone="sni"] {
  --step-bg: var(--color-proto-sni-bg);
  --step-border: var(--color-proto-sni-border);
  --step-color: var(--color-proto-sni-text);
  --step-icon: var(--color-proto-sni-text);
}
.svc-wb__path-token[data-step-tone="proxy"] {
  --step-bg: var(--color-proto-proxy-bg);
  --step-border: var(--color-proto-proxy-border);
  --step-color: var(--color-proto-proxy-text);
  --step-icon: var(--color-proto-proxy-text);
}
.svc-wb__path-token[data-step-tone="primary"] {
  --step-bg: var(--color-bg-surface);
  --step-border: var(--color-primary-200);
  --step-color: var(--color-text-primary);
  --step-icon: var(--color-primary);
}
.svc-wb__path-token[data-step-tone="relay"] {
  --step-bg: var(--color-proto-relay-bg);
  --step-border: var(--color-proto-relay-border);
  --step-color: var(--color-proto-relay-text);
  --step-icon: var(--color-proto-relay-text);
}
.svc-wb__path-token[data-step-tone="info"] {
  --step-bg: var(--color-bg-surface);
  --step-border: var(--color-border-default);
  --step-color: var(--color-text-primary);
  --step-icon: var(--color-info-text);
}
.svc-wb__path-token[data-step-tone="success"] {
  --step-bg: var(--color-bg-surface);
  --step-border: var(--color-border-default);
  --step-color: var(--color-text-primary);
  --step-icon: var(--color-success-solid);
}

button.svc-wb__path-token {
  cursor: pointer;
}

button.svc-wb__path-token:is(:hover, :focus-visible) {
  border-color: var(--color-primary);
  color: var(--color-primary);
}

.svc-wb__locate {
  display: var(--track-connector, none);
  flex-shrink: 0;
  font-size: 0.8125rem;
  margin-left: auto;
  color: var(--color-text-tertiary);
}

.svc-wb__path-step-icon {
  font-size: 0.8125rem;
  color: var(--step-icon);
  flex-shrink: 0;
}

.svc-wb__path-token-text {
  min-width: 0;
  overflow-wrap: anywhere;
}

.svc-wb__path-token--mono {
  font-family: var(--font-mono);
  font-size: 0.75rem;
  font-weight: var(--font-medium);
  font-variant-numeric: tabular-nums;
}

.svc-wb__path-token--placeholder {
  border-style: dashed;
  background: var(--color-bg-surface);
  border-color: var(--color-border-strong);
  color: var(--color-text-muted);
  font-weight: var(--font-normal);
  box-shadow: none;
}

/* Keep every hop connected. Long routes and narrow previews use one track. */
.svc-wb__path-steps:not(.svc-wb__path-steps--direct) {
  --track-direction: column;
  --track-width: 100%;
  --track-align: stretch;
  --track-connector: block;
  --track-arrow: none;
}

@container forwarding (width < 34rem) {
  .svc-wb__path-steps {
    --track-direction: column;
    --track-width: 100%;
    --track-align: stretch;
    --track-connector: block;
    --track-arrow: none;
  }
}

.svc-wb__path-step + .svc-wb__path-step::before {
  content: '';
  display: var(--track-connector, none);
  position: absolute;
  top: calc(-1 * var(--space-1-5));
  left: calc(var(--space-2-5) + 0.40625rem);
  height: var(--space-1-5);
  border-inline-start: 2px solid var(--color-border-strong);
}
</style>
