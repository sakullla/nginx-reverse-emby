<template>
  <BaseField
    :label="t('serviceWizard.entryStep.portModeLabel')"
    :description="t('serviceWizard.entryStep.portModeDesc')"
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
        <span class="wiz-mode-card__title">{{ mode.title }}</span>
        <span class="wiz-mode-card__desc">{{ mode.desc }}</span>
      </button>
    </div>
  </BaseField>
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
.wiz-port-modes {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-2-5);
}

.wiz-mode-card {
  display: grid;
  gap: 2px;
  padding: var(--space-3);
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
  border-color: var(--color-primary-300);
  background: var(--color-bg-hover);
}

.wiz-mode-card--active {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
  box-shadow: 0 0 0 1px var(--color-primary);
}

.wiz-mode-card:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.wiz-mode-card__title {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.wiz-mode-card__desc {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.4;
}

@media (max-width: 640px) {
  .wiz-port-modes {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
