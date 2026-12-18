<template>
  <div class="composer-target" data-testid="composer-target">
    <template v-if="draft.kind === 'web'">
      <ServiceBackendsField
        :draft="draft"
        :errors="errors"
        :allow-multiple="true"
        :show-mode-switch="false"
        :show-load-balancing="false"
      />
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

      <ServicePortEntryField
        :draft="draft"
        :errors="errors"
        :show-listen-mode="false"
        :show-range-toggle="false"
      />

      <BaseCallout
        v-if="draft.listen_mode === 'proxy'"
        tone="info"
        compact
        :title="t('serviceWizard.backendStep.proxyNoBackendTitle')"
        data-testid="wizard-proxy-no-backend"
      >
        {{ t('serviceWizard.backendStep.proxyNoBackendBody') }}
      </BaseCallout>

      <ServiceBackendsField
        v-else
        :draft="draft"
        :errors="errors"
        :allow-multiple="true"
        :show-mode-switch="false"
        :show-load-balancing="false"
      />
    </template>
  </div>
</template>

<script setup>
import { BaseCallout } from '../../base'
import { ServiceBackendsField, ServicePortEntryField, ServiceWebEntryField } from '../fields'
import PortAccessModeCards from './PortAccessModeCards.vue'
import { useI18n } from '../../../i18n'

defineProps({
  draft: { type: Object, required: true },
  errors: { type: Object, default: () => ({}) }
})

const { t } = useI18n()
</script>

<style scoped>
.composer-target {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}
</style>
