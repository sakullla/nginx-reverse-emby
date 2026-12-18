<template>
  <div class="composer-more" data-testid="composer-more">
    <button
      type="button"
      class="composer-more__toggle"
      :aria-expanded="isOpen ? 'true' : 'false'"
      :aria-controls="panelId"
      data-testid="composer-more-toggle"
      @click="setOpen(!isOpen)"
    >
      <span class="composer-more__heading">
        <span class="composer-more__title">{{ t('serviceWizard.composer.moreTitle') }}</span>
        <span class="composer-more__desc">{{ t('serviceWizard.composer.moreDesc') }}</span>
      </span>
      <span v-if="hasError" class="composer-more__error-dot" :title="t('serviceWizard.composer.moreHasError')" aria-hidden="true"></span>
      <span class="composer-more__chevron i-ph-caret-down" :class="{ 'composer-more__chevron--open': isOpen }" aria-hidden="true"></span>
    </button>

    <div v-if="isOpen" :id="panelId" class="composer-more__panel" data-testid="wizard-advanced-panel">
      <div class="composer-more__grid">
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

        <ServicePolicyLoggingField
          :draft="draft"
          :errors="errors"
          :show-policy="false"
          :show-access-log="false"
          :show-tags="true"
          :show-legacy-unmapped="false"
        />
      </div>

      <div v-if="draft.kind === 'web'" class="composer-more__https" data-testid="wizard-https-panel">
        <div class="composer-more__subhead">
          <h3 class="composer-more__subtitle">{{ t('serviceWizard.composer.httpsTitle') }}</h3>
          <InfoTip
            v-if="draft.frontend_protocol === 'https://'"
            :label="t('serviceWizard.composer.httpsTipLabel')"
            :content="t('serviceWizard.composer.httpsAutoPrepare')"
          />
        </div>
        <ServiceWebEntryField
          v-if="draft.frontend_protocol === 'https://'"
          :draft="draft"
          :errors="errors"
          :show-frontend-url="false"
          :show-https-options="true"
          :show-redirect="true"
          :show-http3="false"
        />
        <p v-else class="composer-more__hint">{{ t('serviceWizard.composer.httpOnlyHint') }}</p>
      </div>

      <div class="composer-more__advanced">
        <h3 class="composer-more__subtitle">{{ t('serviceWizard.composer.advancedTitle') }}</h3>
        <ServiceSettingsEditor
          mode="embedded"
          :draft="draft"
          :relay-listeners="relayListeners"
          :egress-profiles="egressProfiles"
          :errors="errors"
        />
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref, useId, watch } from 'vue'
import { BaseField, BaseInput, InfoTip } from '../../base'
import { ServicePolicyLoggingField, ServiceWebEntryField } from '../fields'
import { ServiceSettingsEditor } from '../editor'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  errors: { type: Object, default: () => ({}) },
  relayListeners: { type: Array, default: () => [] },
  egressProfiles: { type: Array, default: () => [] },
  open: { type: Boolean, default: false },
  hasError: { type: Boolean, default: false }
})

const emit = defineEmits(['update:open'])

const { t } = useI18n()
const panelId = `composer-more-panel-${useId()}`
const isOpen = ref(props.open)

watch(() => props.open, (value) => { isOpen.value = value })

function setOpen(value) {
  isOpen.value = value
  emit('update:open', value)
}
</script>

<style scoped>
.composer-more {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.composer-more__toggle {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  width: 100%;
  min-width: 0;
  padding: 0;
  border: 0;
  border-radius: var(--radius-control);
  background: transparent;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
}

.composer-more__toggle:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.composer-more__heading {
  display: grid;
  flex: 1 1 auto;
  gap: 2px;
  min-width: 0;
}

.composer-more__title {
  color: var(--color-text-primary);
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
  letter-spacing: -0.01em;
}

.composer-more__desc,
.composer-more__hint {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
  line-height: 1.5;
}

.composer-more__error-dot {
  flex-shrink: 0;
  width: 0.5rem;
  height: 0.5rem;
  border-radius: var(--radius-full);
  background: var(--color-danger);
}

.composer-more__chevron {
  flex-shrink: 0;
  width: 1.25rem;
  height: 1.25rem;
  color: var(--color-text-muted);
  transition: transform var(--duration-fast) var(--ease-default);
}

.composer-more__chevron--open {
  transform: rotate(180deg);
}

.composer-more__panel {
  display: grid;
  gap: var(--space-5);
  min-width: 0;
  padding-top: var(--space-4);
  border-top: 1px solid var(--color-border-subtle);
}

.composer-more__grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
  align-items: start;
  min-width: 0;
}

.composer-more__https,
.composer-more__advanced {
  display: grid;
  gap: var(--space-3);
  min-width: 0;
}

.composer-more__subhead {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
}

.composer-more__subtitle {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
}

@media (max-width: 640px) {
  .composer-more__grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
