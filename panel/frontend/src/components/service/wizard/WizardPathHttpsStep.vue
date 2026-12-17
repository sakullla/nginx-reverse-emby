<template>
  <div class="wiz-step" data-testid="wizard-step-path-https">
    <div class="wiz-step__intro">
      <h2 class="wiz-step__title">{{ t('serviceWizard.pathHttpsStep.heading') }}</h2>
      <p class="wiz-step__subtitle">{{ t('serviceWizard.pathHttpsStep.subtitle') }}</p>
    </div>

    <ServiceRoutingField
      :draft="draft"
      :errors="errors"
      :relay-listeners="relayListeners"
      :egress-profiles="egressProfiles"
      :show-advanced-options="false"
    />

    <template v-if="draft.kind === 'web'">
      <div class="wiz-subpanel" data-testid="wizard-https-panel">
        <h3 class="wiz-subpanel__title">{{ t('serviceWizard.pathHttpsStep.httpsSectionTitle') }}</h3>

        <template v-if="draft.frontend_protocol === 'https://'">
          <BaseCallout
            tone="info"
            compact
            :title="t('serviceWizard.pathHttpsStep.httpsAutoPrepareTitle')"
          >
            {{ t('serviceWizard.pathHttpsStep.httpsAutoPrepareBody') }}
          </BaseCallout>

          <ServiceWebEntryField
            :draft="draft"
            :errors="errors"
            :show-frontend-url="false"
            :show-https-options="true"
          />
        </template>

        <BaseCallout
          v-else
          tone="neutral"
          compact
          :title="t('serviceWizard.pathHttpsStep.httpOnlyNoticeTitle')"
        >
          {{ t('serviceWizard.pathHttpsStep.httpOnlyNoticeBody') }}
        </BaseCallout>
      </div>
    </template>

    <div class="wiz-advanced" data-testid="wizard-advanced-panel">
      <div class="wiz-advanced__head">
        <div class="wiz-advanced__info">
          <h3 class="wiz-subpanel__title">{{ t('serviceWizard.pathHttpsStep.advancedTitle') }}</h3>
          <p class="wiz-advanced__desc">{{ t('serviceWizard.pathHttpsStep.advancedDesc') }}</p>
        </div>
        <BaseButton
          variant="secondary"
          size="sm"
          data-testid="wizard-toggle-advanced"
          @click="advancedOpen = !advancedOpen"
        >
          {{ advancedOpen ? t('serviceWizard.actions.collapseAdvanced') : t('serviceWizard.actions.expandAdvanced') }}
        </BaseButton>
      </div>

      <ServiceSettingsEditor
        v-if="advancedOpen"
        mode="embedded"
        :draft="draft"
        :relay-listeners="relayListeners"
        :egress-profiles="egressProfiles"
        :errors="errors"
      />
    </div>
  </div>
</template>

<script setup>
import { ref, watch } from 'vue'
import { BaseButton, BaseCallout } from '../../base'
import { ServiceRoutingField, ServiceWebEntryField } from '../fields'
import { ServiceSettingsEditor } from '../editor'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  errors: { type: Object, default: () => ({}) },
  relayListeners: { type: Array, default: () => [] },
  egressProfiles: { type: Array, default: () => [] }
})

const { t } = useI18n()

function hasAdvancedSectionError(errors) {
  if (!errors) return false
  return Object.keys(errors).some((key) => (
    Boolean(errors[key]) && (
      key.startsWith('options.') ||
      key === 'policy_ref' ||
      key.startsWith('policy_ref.') ||
      key === 'egress_profile_id' ||
      key === 'routing.relay_obfs'
    )
  ))
}

const advancedOpen = ref(hasAdvancedSectionError(props.errors))

watch(
  () => props.errors,
  (next) => {
    if (hasAdvancedSectionError(next)) {
      advancedOpen.value = true
    }
  },
  { immediate: true, deep: true }
)
</script>

<style scoped>
.wiz-step {
  display: grid;
  gap: var(--space-5);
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

.wiz-subpanel {
  display: grid;
  gap: var(--space-3-5);
  padding: var(--space-4);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  min-width: 0;
}

.wiz-subpanel__title {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.wiz-advanced {
  display: grid;
  gap: var(--space-3-5);
  padding: var(--space-4);
  border: 1px dashed var(--color-border-strong);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  min-width: 0;
}

.wiz-advanced__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
}

.wiz-advanced__info {
  display: grid;
  gap: 2px;
  min-width: 0;
  flex: 1 1 14rem;
}

.wiz-advanced__desc {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.5;
}
</style>
