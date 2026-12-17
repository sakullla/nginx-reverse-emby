<template>
  <div class="wiz-step" data-testid="wizard-step-entry">
    <div class="wiz-step__intro">
      <h2 class="wiz-step__title">
        {{ draft.kind === 'web' ? t('serviceWizard.entryStep.headingWeb') : t('serviceWizard.entryStep.headingPort') }}
      </h2>
      <p class="wiz-step__subtitle">
        {{ draft.kind === 'web' ? t('serviceWizard.entryStep.subtitleWeb') : t('serviceWizard.entryStep.subtitlePort') }}
      </p>
    </div>

    <template v-if="draft.kind === 'web'">
      <ServiceWebEntryField
        :draft="draft"
        :errors="errors"
        :show-frontend-url="true"
        :show-https-options="false"
      />
    </template>

    <template v-else>
      <BaseField
        :label="t('serviceWizard.entryStep.portModeLabel')"
        :description="t('serviceWizard.entryStep.portModeDesc')"
        :error="errors['entry.listen_mode']"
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

      <ServicePortEntryField
        :draft="draft"
        :errors="errors"
        :show-listen-mode="false"
        :show-range-toggle="false"
      />
    </template>

    <BaseField
      :label="t('serviceWizard.entryStep.nameLabel')"
      :description="t('serviceWizard.entryStep.nameDesc')"
      :error="errors.name"
      optional
    >
      <BaseInput
        v-model="draft.name"
        :placeholder="draft.kind === 'web'
          ? t('serviceWizard.entryStep.namePlaceholderWeb')
          : t('serviceWizard.entryStep.namePlaceholderPort')"
        data-testid="wizard-service-name-input"
      />
    </BaseField>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { BaseField, BaseInput } from '../../base'
import { ServicePortEntryField, ServiceWebEntryField } from '../fields'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  errors: { type: Object, default: () => ({}) }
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
.wiz-step {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.wiz-step__intro {
  display: grid;
  gap: var(--space-1);
}

.wiz-step__title {
  margin: 0;
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.wiz-step__subtitle {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
}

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
