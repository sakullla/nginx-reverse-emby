<template>
  <div class="svc-field-stack" data-testid="service-security-headers-field">
    <ServiceField
      :label="t('serviceFields.securityHeaders.presetsLabel')"
      :error="errors['options.security_headers']"
    >
      <div class="svc-preset-row">
        <BaseButton variant="secondary" size="sm" data-testid="sec-preset-off" @click="applyPreset('off')">
          {{ t('serviceFields.securityHeaders.presetOff') }}
        </BaseButton>
        <BaseButton variant="secondary" size="sm" data-testid="sec-preset-standard" @click="applyPreset('standard')">
          {{ t('serviceFields.securityHeaders.presetStandard') }}
        </BaseButton>
        <BaseButton variant="secondary" size="sm" data-testid="sec-preset-strict" @click="applyPreset('strict')">
          {{ t('serviceFields.securityHeaders.presetStrict') }}
        </BaseButton>
      </div>
    </ServiceField>

    <ServiceSwitch
      v-model="draft.security_headers.hsts"
      :label="t('serviceFields.securityHeaders.hstsLabel')"
      :description="t('serviceFields.securityHeaders.hstsDesc')"
      data-testid="security-hsts-switch"
    />

    <div v-if="draft.security_headers.hsts" class="svc-subcard">
      <ServiceField :label="t('serviceFields.securityHeaders.hstsMaxAgeLabel')">
        <BaseInput
          v-model="draft.security_headers.hsts_max_age"
          input-type="number"
          inputmode="numeric"
          mono
          data-testid="security-hsts-max-age"
        />
      </ServiceField>
      <div class="svc-toggle-pair">
        <ServiceSwitch
          v-model="draft.security_headers.hsts_include_subdomains"
          :label="t('serviceFields.securityHeaders.hstsSubdomainsLabel')"
          size="sm"
          data-testid="security-hsts-subdomains"
        />
        <ServiceSwitch
          v-model="draft.security_headers.hsts_preload"
          :label="t('serviceFields.securityHeaders.hstsPreloadLabel')"
          size="sm"
          data-testid="security-hsts-preload"
        />
      </div>
    </div>

    <div class="svc-grid-2">
      <ServiceField :label="t('serviceFields.securityHeaders.xFrameLabel')">
        <BaseSelect
          v-model="draft.security_headers.x_frame_options"
          :options="xFrameOptions"
          :aria-label="t('serviceFields.securityHeaders.xFrameLabel')"
          data-testid="security-xframe-select"
        />
      </ServiceField>

      <ServiceField :label="t('serviceFields.securityHeaders.referrerLabel')">
        <BaseSelect
          v-model="draft.security_headers.referrer_policy"
          :options="referrerOptions"
          :aria-label="t('serviceFields.securityHeaders.referrerLabel')"
          data-testid="security-referrer-select"
        />
      </ServiceField>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { BaseButton, BaseInput, BaseSelect } from '../../base'
import ServiceField from './ServiceField.vue'
import ServiceSwitch from './ServiceSwitch.vue'
import { REFERRER_POLICY_OPTIONS, SECURITY_HEADER_PRESETS } from './serviceFormModel'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  errors: { type: Object, default: () => ({}) }
})

const { t } = useI18n()

const xFrameOptions = computed(() => [
  { value: '', label: t('serviceFields.securityHeaders.xFrameNone') },
  { value: 'SAMEORIGIN', label: t('serviceFields.securityHeaders.xFrameSameOrigin') },
  { value: 'DENY', label: t('serviceFields.securityHeaders.xFrameDeny') }
])

const referrerOptions = computed(() =>
  REFERRER_POLICY_OPTIONS.map((value) => ({
    value,
    label: value || t('serviceFields.securityHeaders.referrerNone')
  }))
)

function applyPreset(name) {
  const preset = SECURITY_HEADER_PRESETS[name]
  if (!preset) return
  Object.assign(props.draft.security_headers, preset)
}
</script>

<style scoped>
.svc-field-stack {
  display: grid;
  gap: var(--space-3-5);
  min-width: 0;
}

.svc-preset-row {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
}

/* Grouped options inside a page card: tinted, without a border, so no
   bordered card sits inside another card. */
.svc-subcard {
  display: grid;
  gap: var(--space-3);
  padding: var(--space-3);
  border-radius: var(--radius-control);
  background: var(--color-bg-subtle);
}

.svc-toggle-pair {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-4);
}

.svc-grid-2 {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
  min-width: 0;
}

@media (max-width: 640px) {
  .svc-grid-2 {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
