<template>
  <section
    class="rule-flow"
    :class="{ 'rule-flow--disabled': !enabled }"
    :aria-label="t('ruleWorkbench.flow.ariaLabel')"
    data-test="rule-flow-preview"
  >
    <div class="rule-flow__track">
      <!-- Entry Node -->
      <div class="rule-flow__node rule-flow__node--entry" data-test="rule-flow-entry">
        <div class="rule-flow__node-head">
          <span class="rule-flow__node-label">{{ t('ruleWorkbench.flow.entry') }}</span>
          <div class="rule-flow__chips">
            <span
              class="rule-flow__proto"
              :class="isHttps ? 'rule-flow__proto--https' : 'rule-flow__proto--http'"
            >
              {{ isHttps ? 'HTTPS' : 'HTTP' }}
            </span>
            <span v-if="!enabled" class="rule-flow__chip rule-flow__chip--muted">
              {{ t('ruleWorkbench.flow.disabledTag') }}
            </span>
          </div>
        </div>
        <div
          class="rule-flow__value"
          :class="{ 'rule-flow__value--placeholder': !frontendHost }"
          :title="frontendHost || undefined"
        >
          {{ frontendHost || t('ruleWorkbench.flow.emptyEntry') }}
        </div>
        <div v-if="isHttps && (redirectHttpToHttps || http3Mode === 'enabled')" class="rule-flow__subchips">
          <span v-if="redirectHttpToHttps" class="rule-flow__chip rule-flow__chip--accent">
            {{ t('ruleWorkbench.flow.httpToHttps') }} {{ redirectHttpStatus }}
          </span>
          <span v-if="http3Mode === 'enabled'" class="rule-flow__chip rule-flow__chip--accent">
            {{ t('ruleWorkbench.flow.http3') }}
          </span>
        </div>
      </div>

      <!-- Arrow 1 -->
      <div class="rule-flow__arrow" aria-hidden="true">
        <svg class="rule-flow__arrow-h" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <path d="M5 12h14" />
          <path d="m13 6 6 6-6 6" />
        </svg>
        <svg class="rule-flow__arrow-v" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <path d="M12 5v14" />
          <path d="m6 13 6 6 6-6" />
        </svg>
      </div>

      <!-- Policy & Relay Node -->
      <div class="rule-flow__node rule-flow__node--policy" data-test="rule-flow-policy">
        <div class="rule-flow__node-head">
          <span class="rule-flow__node-label">{{ t('ruleWorkbench.flow.policy') }}</span>
        </div>
        <div v-if="capabilities.length > 0" class="rule-flow__badges">
          <button
            v-for="cap in capabilities"
            :key="cap.id"
            type="button"
            class="rule-flow__cap-btn"
            :class="`rule-flow__cap-btn--${cap.tone || 'primary'}`"
            :data-test="`rule-flow-cap-${cap.id}`"
            :data-jump-section="cap.section"
            :title="t('ruleWorkbench.flow.jumpHint', { section: cap.sectionTitle || cap.label })"
            :aria-label="t('ruleWorkbench.flow.jumpHint', { section: cap.sectionTitle || cap.label })"
            @click="emit('jump', cap.section)"
          >
            <span class="rule-flow__cap-dot" aria-hidden="true" />
            <span>{{ cap.label }}</span>
          </button>
        </div>
        <div v-else class="rule-flow__direct" data-test="rule-flow-direct">
          <span class="rule-flow__direct-dot" aria-hidden="true" />
          <span>{{ t('ruleWorkbench.flow.directForward') }}</span>
        </div>
      </div>

      <!-- Arrow 2 -->
      <div class="rule-flow__arrow" aria-hidden="true">
        <svg class="rule-flow__arrow-h" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <path d="M5 12h14" />
          <path d="m13 6 6 6-6 6" />
        </svg>
        <svg class="rule-flow__arrow-v" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <path d="M12 5v14" />
          <path d="m6 13 6 6 6-6" />
        </svg>
      </div>

      <!-- Backend Node -->
      <div class="rule-flow__node rule-flow__node--backend" data-test="rule-flow-backend">
        <div class="rule-flow__node-head">
          <span class="rule-flow__node-label">{{ t('ruleWorkbench.flow.backend') }}</span>
          <span v-if="backendMode === 'provider'" class="rule-flow__chip rule-flow__chip--accent">
            {{ t('ruleWorkbench.flow.pluginBackend') }}
          </span>
          <span v-else-if="backendCount > 1" class="rule-flow__chip rule-flow__chip--accent">
            {{ t('ruleWorkbench.flow.backendsCount', { count: backendCount }) }}
          </span>
        </div>
        <div
          class="rule-flow__value"
          :class="{ 'rule-flow__value--placeholder': !backendDisplay }"
          :title="backendDisplay || undefined"
        >
          {{ backendDisplay || t('ruleWorkbench.flow.emptyBackend') }}
        </div>
        <div v-if="backendMode === 'url' && backendCount > 1 && lbStrategyLabel" class="rule-flow__subchips">
          <span class="rule-flow__chip rule-flow__chip--muted">{{ lbStrategyLabel }}</span>
        </div>
      </div>
    </div>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../i18n'

const { t } = useI18n()

const props = defineProps({
  protocol: { type: String, default: 'https://' },
  frontendHost: { type: String, default: '' },
  redirectHttpToHttps: { type: Boolean, default: false },
  redirectHttpStatus: { type: String, default: '301' },
  http3Mode: { type: String, default: 'inherit' },
  enabled: { type: Boolean, default: true },
  capabilities: { type: Array, default: () => [] },
  backendMode: { type: String, default: 'url' },
  primaryBackend: { type: String, default: '' },
  backendCount: { type: Number, default: 0 },
  lbStrategyLabel: { type: String, default: '' },
  providerLabel: { type: String, default: '' }
})

const emit = defineEmits(['jump'])

const isHttps = computed(() => props.protocol === 'https://')

const backendDisplay = computed(() => {
  if (props.backendMode === 'provider') {
    return props.providerLabel || ''
  }
  return props.primaryBackend || ''
})
</script>

<style scoped>
.rule-flow {
  padding: var(--space-3-5, 0.875rem);
  border-radius: var(--radius-xl);
  border: 1px solid color-mix(in srgb, var(--color-primary) 18%, var(--color-border-default));
  background: linear-gradient(
    135deg,
    color-mix(in srgb, var(--color-primary-50) 55%, var(--color-bg-surface)) 0%,
    var(--color-bg-subtle) 100%
  );
  box-sizing: border-box;
}

.rule-flow--disabled {
  opacity: 0.78;
}

.rule-flow__track {
  display: grid;
  grid-template-columns: minmax(0, 1.1fr) auto minmax(0, 1.25fr) auto minmax(0, 1.1fr);
  align-items: stretch;
  gap: var(--space-2);
}

.rule-flow__node {
  display: flex;
  flex-direction: column;
  gap: var(--space-1-5, 0.375rem);
  padding: var(--space-2-5, 0.625rem) var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
  min-width: 0;
  box-sizing: border-box;
}

.rule-flow__node-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-1-5, 0.375rem);
  flex-wrap: wrap;
}

.rule-flow__node-label {
  font-size: 0.7rem;
  font-weight: var(--font-semibold);
  color: var(--color-text-tertiary);
  letter-spacing: 0.02em;
  text-transform: uppercase;
}

.rule-flow__chips,
.rule-flow__subchips {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 0.3rem;
}

.rule-flow__proto {
  display: inline-flex;
  align-items: center;
  padding: 0.1rem 0.42rem;
  border-radius: var(--radius-full);
  font-size: 0.68rem;
  font-weight: var(--font-bold);
  letter-spacing: 0.03em;
}

.rule-flow__proto--https {
  background: var(--color-success-50);
  color: var(--color-success);
}

.rule-flow__proto--http {
  background: var(--color-warning-50);
  color: var(--color-warning);
}

.rule-flow__value {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  line-height: 1.4;
}

.rule-flow__value--placeholder {
  font-family: var(--font-sans);
  font-weight: var(--font-normal);
  color: var(--color-text-muted);
}

.rule-flow__chip {
  display: inline-flex;
  align-items: center;
  padding: 0.1rem 0.42rem;
  border-radius: var(--radius-full);
  font-size: 0.68rem;
  font-weight: var(--font-medium);
  line-height: 1.35;
  white-space: nowrap;
}

.rule-flow__chip--accent {
  background: var(--color-primary-50);
  color: var(--color-primary);
}

.rule-flow__chip--muted {
  background: var(--color-bg-subtle);
  color: var(--color-text-tertiary);
  border: 1px solid var(--color-border-subtle);
}

.rule-flow__badges {
  display: flex;
  flex-wrap: wrap;
  gap: 0.35rem;
  align-items: center;
}

.rule-flow__cap-btn {
  display: inline-flex;
  align-items: center;
  gap: 0.3rem;
  padding: 0.18rem 0.5rem;
  border-radius: var(--radius-full);
  border: 1px solid color-mix(in srgb, var(--color-primary) 26%, var(--color-border-default));
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-size: 0.72rem;
  font-weight: var(--font-semibold);
  line-height: 1.3;
  cursor: pointer;
  transition:
    transform var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default);
}

.rule-flow__cap-btn:hover {
  border-color: var(--color-primary);
  background: color-mix(in srgb, var(--color-primary) 16%, var(--color-bg-surface));
}

.rule-flow__cap-btn:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.rule-flow__cap-btn--info {
  border-color: color-mix(in srgb, var(--color-info, var(--color-primary)) 28%, var(--color-border-default));
  background: var(--color-info-50, var(--color-primary-50));
  color: var(--color-info, var(--color-primary));
}

.rule-flow__cap-btn--success {
  border-color: color-mix(in srgb, var(--color-success) 28%, var(--color-border-default));
  background: var(--color-success-50);
  color: var(--color-success);
}

.rule-flow__cap-dot {
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: currentColor;
  flex-shrink: 0;
}

.rule-flow__direct {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  padding: 0.15rem 0;
}

.rule-flow__direct-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--color-success);
  opacity: 0.75;
  flex-shrink: 0;
}

.rule-flow__arrow {
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--color-text-muted);
  flex-shrink: 0;
}

.rule-flow__arrow-v {
  display: none;
}

@media (max-width: 640px) {
  .rule-flow {
    padding: var(--space-3);
  }

  .rule-flow__track {
    grid-template-columns: minmax(0, 1fr);
    gap: var(--space-1-5, 0.375rem);
  }

  .rule-flow__arrow {
    height: 1rem;
  }

  .rule-flow__arrow-h {
    display: none;
  }

  .rule-flow__arrow-v {
    display: block;
  }
}

@media (prefers-reduced-motion: reduce) {
  .rule-flow__cap-btn {
    transition: none;
  }
}
</style>
