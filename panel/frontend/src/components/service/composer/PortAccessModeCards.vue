<template>
  <details class="wiz-modes" :open="Boolean(error) || activePortMode !== 'single'">
    <summary data-testid="wizard-port-modes-toggle">
      {{ activePortMode === 'single' ? t('serviceWizard.guide.otherModes') : t('serviceWizard.entryStep.portModes.' + activePortMode) }}
    </summary>
    <BaseField
      :label="t('serviceWizard.entryStep.portModeLabel')"
      :error="error"
    >
      <div class="wiz-port-modes" role="radiogroup" :aria-label="t('serviceWizard.entryStep.portModeLabel')">
        <button
          v-for="mode in portModeCards"
          :key="mode.id"
          type="button"
          role="radio"
          class="wiz-mode-card"
          :class="{ 'wiz-mode-card--active': activePortMode === mode.id }"
          :aria-checked="activePortMode === mode.id ? 'true' : 'false'"
          :data-testid="`wizard-port-mode-${mode.id}`"
          @click="selectPortMode(mode.id)"
        >
          <span class="wiz-mode-card__head">
            <span class="wiz-mode-card__dot" aria-hidden="true"></span>
            <span class="wiz-mode-card__title">{{ mode.title }}</span>
          </span>
          <span class="wiz-mode-card__desc">{{ mode.desc }}</span>
        </button>
      </div>
    </BaseField>
  </details>
</template>

<script setup>
import { computed } from 'vue'
import { BaseField } from '../../base'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  error: { type: String, default: '' }
})

const { t } = useI18n()

const activePortMode = computed(() => {
  if (props.draft.listen_mode === 'tls_sni') return 'tlsSni'
  if (props.draft.listen_mode === 'proxy') return 'proxy'
  if (props.draft.port_range_enabled) return 'range'
  return 'single'
})

const portModeCards = computed(() => [
  {
    id: 'single',
    title: t('serviceWizard.entryStep.portModes.single'),
    desc: t('serviceWizard.entryStep.portModes.singleDesc')
  },
  {
    id: 'range',
    title: t('serviceWizard.entryStep.portModes.range'),
    desc: t('serviceWizard.entryStep.portModes.rangeDesc')
  },
  {
    id: 'tlsSni',
    title: t('serviceWizard.entryStep.portModes.tlsSni'),
    desc: t('serviceWizard.entryStep.portModes.tlsSniDesc')
  },
  {
    id: 'proxy',
    title: t('serviceWizard.entryStep.portModes.proxy'),
    desc: t('serviceWizard.entryStep.portModes.proxyDesc')
  }
])

function selectPortMode(id) {
  if (id === 'single') {
    props.draft.listen_mode = 'tcp'
    props.draft.port_range_enabled = false
  } else if (id === 'range') {
    props.draft.listen_mode = 'tcp'
    props.draft.port_range_enabled = true
  } else if (id === 'tlsSni') {
    props.draft.protocol = 'tcp'
    props.draft.listen_mode = 'tls_sni'
    props.draft.port_range_enabled = false
    if (!props.draft.listen_port) props.draft.listen_port = '443'
  } else if (id === 'proxy') {
    props.draft.listen_mode = 'proxy'
    props.draft.port_range_enabled = false
    if (!props.draft.listen_port) props.draft.listen_port = '1080'
  }
}
</script>

<style scoped>
.wiz-modes summary {
  cursor: pointer;
  width: fit-content;
  color: var(--color-primary);
  font-size: var(--text-sm);
}

.wiz-modes[open] summary {
  margin-bottom: var(--space-3);
}

.wiz-modes summary:focus-visible {
  outline: 2px solid var(--color-primary);
  outline-offset: 2px;
}

.wiz-port-modes {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-2);
}

.wiz-mode-card {
  display: grid;
  align-content: start;
  gap: 3px;
  min-width: 0;
  padding: var(--space-2-5) var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default), background var(--duration-fast) var(--ease-default);
}

.wiz-mode-card:hover {
  border-color: var(--color-border-strong);
  background: var(--color-bg-hover);
}

.wiz-mode-card--active,
.wiz-mode-card--active:hover {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
}

.wiz-mode-card:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.wiz-mode-card__head {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
}

.wiz-mode-card__dot {
  flex-shrink: 0;
  width: 0.75rem;
  height: 0.75rem;
  border: 1.5px solid var(--color-border-strong);
  border-radius: var(--radius-full);
  background: var(--color-bg-surface);
  box-sizing: border-box;
}

.wiz-mode-card--active .wiz-mode-card__dot {
  border-color: var(--color-primary);
  border-width: 4px;
}

.wiz-mode-card__title {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.wiz-mode-card--active .wiz-mode-card__title {
  color: var(--color-primary);
}

.wiz-mode-card__desc {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.4;
}

@media (max-width: 1279px) {
  .wiz-port-modes {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

</style>
