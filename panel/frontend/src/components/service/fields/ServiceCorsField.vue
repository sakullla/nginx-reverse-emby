<template>
  <div class="svc-field-stack" data-testid="service-cors-field">
    <ServiceSwitch
      v-model="draft.cors.enabled"
      :label="t('serviceFields.cors.enableLabel')"
      :description="t('serviceFields.cors.enableDesc')"
      data-testid="cors-enable-switch"
    />

    <template v-if="draft.cors.enabled">
      <div class="svc-grid-2">
        <ServiceField
          v-slot="{ id, describedBy }"
          :label="t('serviceFields.cors.allowOriginsLabel')"
          :description="t('serviceFields.common.linesHint')"
          :error="errors['options.cors']"
        >
          <textarea
            :id="id"
            :aria-describedby="describedBy"
            v-model="draft.cors.allow_origins_text"
            class="svc-textarea"
            rows="2"
            :placeholder="t('serviceFields.cors.allowOriginsPlaceholder')"
            data-testid="cors-allow-origins"
          />
        </ServiceField>

        <ServiceField
          v-slot="{ id, describedBy }"
          :label="t('serviceFields.cors.allowMethodsLabel')"
          :description="t('serviceFields.common.linesHint')"
        >
          <textarea
            :id="id"
            :aria-describedby="describedBy"
            v-model="draft.cors.allow_methods_text"
            class="svc-textarea"
            rows="2"
            :placeholder="t('serviceFields.cors.allowMethodsPlaceholder')"
            data-testid="cors-allow-methods"
          />
        </ServiceField>
      </div>

      <div class="svc-grid-2">
        <ServiceField :label="t('serviceFields.cors.allowHeadersLabel')">
          <BaseInput
            v-model="draft.cors.allow_headers_text"
            mono
            :placeholder="t('serviceFields.cors.allowHeadersPlaceholder')"
            data-testid="cors-allow-headers"
          />
        </ServiceField>

        <ServiceField :label="t('serviceFields.cors.exposeHeadersLabel')">
          <BaseInput
            v-model="draft.cors.expose_headers_text"
            mono
            :placeholder="t('serviceFields.cors.exposeHeadersPlaceholder')"
            data-testid="cors-expose-headers"
          />
        </ServiceField>
      </div>

      <div class="svc-grid-2">
        <ServiceSwitch
          v-model="draft.cors.allow_credentials"
          :label="t('serviceFields.cors.allowCredentialsLabel')"
          :description="t('serviceFields.cors.allowCredentialsDesc')"
          data-testid="cors-allow-credentials"
        />

        <ServiceField :label="t('serviceFields.cors.maxAgeLabel')">
          <BaseInput
            v-model="draft.cors.max_age"
            input-type="number"
            inputmode="numeric"
            mono
            data-testid="cors-max-age"
          />
        </ServiceField>
      </div>
    </template>
  </div>
</template>

<script setup>
import { BaseInput } from '../../base'
import ServiceField from './ServiceField.vue'
import ServiceSwitch from './ServiceSwitch.vue'
import { useI18n } from '../../../i18n'

defineProps({
  draft: { type: Object, required: true },
  errors: { type: Object, default: () => ({}) }
})

const { t } = useI18n()
</script>

<style scoped>
.svc-field-stack {
  display: grid;
  gap: var(--space-3-5);
  min-width: 0;
}

.svc-grid-2 {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
  min-width: 0;
}

.svc-textarea {
  width: 100%;
  padding: var(--space-2) var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  line-height: 1.5;
  resize: vertical;
  box-sizing: border-box;
}

.svc-textarea:focus {
  outline: none;
  border-color: var(--color-border-focus);
  box-shadow: var(--shadow-focus);
}

@media (max-width: 640px) {
  .svc-grid-2 {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
