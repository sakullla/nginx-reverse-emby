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
      <PortAccessModeCards
        :draft="draft"
        :error="errors['entry.listen_mode']"
      />

      <BaseCallout
        v-if="draft.listen_mode !== 'proxy' && errors.backends"
        tone="danger"
        live
        data-testid="wizard-entry-missing-backend-error"
      >
        <div class="wiz-entry-error-row">
          <span>{{ errors.backends }}</span>
          <BaseButton
            variant="ghost"
            size="sm"
            data-testid="wizard-entry-goto-backend"
            @click="$emit('jump-step', 'backend')"
          >
            {{ t('serviceWizard.entryStep.missingBackendAction') }}
          </BaseButton>
        </div>
      </BaseCallout>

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
import { BaseButton, BaseCallout, BaseField, BaseInput } from '../../base'
import { ServicePortEntryField, ServiceWebEntryField } from '../fields'
import PortAccessModeCards from './PortAccessModeCards.vue'
import { useI18n } from '../../../i18n'

defineProps({
  draft: { type: Object, required: true },
  errors: { type: Object, default: () => ({}) }
})

defineEmits(['jump-step'])

const { t } = useI18n()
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

.wiz-entry-error-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}
</style>
