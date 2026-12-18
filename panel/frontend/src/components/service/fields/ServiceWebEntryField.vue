<template>
  <div class="svc-field-stack" data-testid="service-web-entry-field">
    <BaseField
      v-if="showFrontendUrl"
      :label="t('serviceFields.webEntry.frontendUrl')"
      :description="t('serviceFields.webEntry.frontendUrlDesc')"
      :error="errors['entry.frontend_url']"
      :learn-more-href="SERVICE_DOC_LINKS.web"
      required
    >
      <template #default="{ id, describedBy, invalid }">
        <div class="svc-url-group">
          <BaseSelect
            v-model="draft.frontend_protocol"
            class="svc-url-group__proto"
            :options="protocolOptions"
            :aria-label="t('serviceFields.webEntry.protocolAria')"
            name="frontend-protocol"
            data-testid="frontend-protocol-select"
          />
          <BaseInput
            :id="id"
            v-model="draft.frontend_host"
            class="svc-url-group__host"
            mono
            :placeholder="t('serviceFields.webEntry.frontendUrlPlaceholder')"
            :invalid="invalid"
            :aria-describedby="describedBy"
            data-testid="frontend-host-input"
            @update:model-value="handleHostInput"
          />
        </div>
      </template>
    </BaseField>

    <template v-if="showHttpsOptions && isHttps">
      <BaseField v-if="showRedirect" :error="errors['entry.redirect_http_to_https']">
        <BaseSwitch
          v-model="draft.redirect_http_to_https"
          :label="t('serviceFields.webEntry.redirectLabel')"
          :description="t('serviceFields.webEntry.redirectDesc')"
          data-testid="redirect-http-switch"
        />
      </BaseField>

      <div class="svc-grid-2">
        <BaseField
          v-if="showRedirect && draft.redirect_http_to_https"
          :label="t('serviceFields.webEntry.redirectStatusLabel')"
          :error="errors['entry.redirect_http_status']"
        >
          <BaseSelect
            v-model="draft.redirect_http_status"
            :options="redirectStatusOptions"
            :aria-label="t('serviceFields.webEntry.redirectStatusLabel')"
            name="redirect-http-status"
            data-testid="redirect-status-select"
          />
        </BaseField>

        <BaseField
          v-if="showHttp3"
          :label="t('serviceFields.webEntry.http3Label')"
          :description="t('serviceFields.webEntry.http3Desc')"
          :error="errors['entry.http3_enabled']"
          :learn-more-href="SERVICE_DOC_LINKS.certificates"
        >
          <BaseSegmented
            v-model="draft.http3_mode"
            :options="http3Options"
            :aria-label="t('serviceFields.webEntry.http3Label')"
            data-testid="http3-mode-segmented"
          />
        </BaseField>
      </div>
    </template>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { BaseField, BaseInput, BaseSegmented, BaseSelect, BaseSwitch } from '../../base'
import { SERVICE_DOC_LINKS } from '../../../constants/docLinks'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  errors: { type: Object, default: () => ({}) },
  showFrontendUrl: { type: Boolean, default: true },
  showHttpsOptions: { type: Boolean, default: true },
  // Fine-grained HTTPS options (both gated by showHttpsOptions).
  showRedirect: { type: Boolean, default: true },
  showHttp3: { type: Boolean, default: true }
})

const { t } = useI18n()

const isHttps = computed(() => props.draft.frontend_protocol === 'https://')

const protocolOptions = [
  { value: 'https://', label: 'https://' },
  { value: 'http://', label: 'http://' }
]

const redirectStatusOptions = computed(() => [
  { value: 301, label: t('serviceFields.webEntry.redirectStatus301') },
  { value: 308, label: t('serviceFields.webEntry.redirectStatus308') }
])

const http3Options = computed(() => [
  { value: 'inherit', label: t('serviceFields.common.inherit') },
  { value: 'on', label: t('serviceFields.common.enabled') },
  { value: 'off', label: t('serviceFields.common.disabled') }
])

function handleHostInput(raw) {
  const value = String(raw || '')
  if (/^https:\/\//i.test(value)) {
    props.draft.frontend_protocol = 'https://'
    props.draft.frontend_host = value.slice(8)
  } else if (/^http:\/\//i.test(value)) {
    props.draft.frontend_protocol = 'http://'
    props.draft.frontend_host = value.slice(7)
  }
}
</script>

<style scoped>
.svc-field-stack {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.svc-url-group {
  display: grid;
  grid-template-columns: 7.25rem minmax(0, 1fr);
  gap: var(--space-2);
  min-width: 0;
}

.svc-grid-2 {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
  min-width: 0;
}

@media (max-width: 640px) {
  .svc-url-group,
  .svc-grid-2 {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
