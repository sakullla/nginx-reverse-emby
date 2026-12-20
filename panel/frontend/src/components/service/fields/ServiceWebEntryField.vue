<template>
  <div class="svc-field-stack" data-testid="service-web-entry-field">
    <ServiceField
      v-if="showFrontendUrl"
      :label="simple ? t('serviceWizard.guide.domain') : t('serviceFields.webEntry.frontendUrl')"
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
            :placeholder="simple ? 'media.example.com' : t('serviceFields.webEntry.frontendUrlPlaceholder')"
            :invalid="invalid"
            :aria-describedby="describedBy"
            data-testid="frontend-host-input"
            @update:model-value="handleHostInput"
          />
        </div>
      </template>
    </ServiceField>

    <p v-if="simple && !isHttps" class="svc-http-warning" role="status" data-testid="web-http-warning">
      {{ t('serviceWizard.guide.httpWarning') }}
    </p>

    <template v-if="showHttpsOptions && isHttps">
      <div v-if="showRedirect" class="svc-https-inline">
        <ServiceField :error="errors['entry.redirect_http_to_https']">
          <ServiceSwitch
            v-model="draft.redirect_http_to_https"
            :label="t('serviceFields.webEntry.redirectLabel')"
            :description="t('serviceFields.webEntry.redirectDesc')"
            data-testid="redirect-http-switch"
          />
        </ServiceField>

        <p v-if="showHttpsNotice" class="svc-https-note" data-testid="web-https-auto-notice">
          <span class="i-ph-lock-simple" aria-hidden="true" />
          <span>{{ t('serviceWizard.workbench.httpsAutoNotice') }}</span>
        </p>
      </div>

      <div v-if="(showRedirect && showRedirectStatus && draft.redirect_http_to_https) || showHttp3" class="svc-grid-2">
        <ServiceField
          v-if="showRedirect && showRedirectStatus && draft.redirect_http_to_https"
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
        </ServiceField>

        <ServiceField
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
        </ServiceField>
      </div>
    </template>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { BaseInput, BaseSegmented, BaseSelect } from '../../base'
import ServiceField from './ServiceField.vue'
import ServiceSwitch from './ServiceSwitch.vue'
import { SERVICE_DOC_LINKS } from '../../../constants/docLinks'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  errors: { type: Object, default: () => ({}) },
  simple: { type: Boolean, default: false },
  showFrontendUrl: { type: Boolean, default: true },
  showHttpsOptions: { type: Boolean, default: true },
  showRedirect: { type: Boolean, default: true },
  showRedirectStatus: { type: Boolean, default: true },
  showHttpsNotice: { type: Boolean, default: false },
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
  const value = String(raw || '').trim()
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
  gap: var(--space-3-5);
  min-width: 0;
}

.svc-url-group {
  display: grid;
  grid-template-columns: 7.25rem minmax(0, 1fr);
  gap: var(--space-2);
  min-width: 0;
}

.svc-http-warning {
  color: var(--color-warning-text);
  margin: 0;
  font-size: var(--text-xs);
  line-height: 1.45;
}

.svc-https-inline {
  display: grid;
  gap: var(--space-2);
  padding: var(--space-2-5) var(--space-3);
  border-radius: var(--radius-control);
  background: var(--color-bg-subtle);
  min-width: 0;
}

.svc-https-note {
  display: flex;
  align-items: flex-start;
  gap: var(--space-1-5);
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  line-height: 1.45;
}

.svc-https-note > span:first-child {
  flex-shrink: 0;
  width: 0.9rem;
  height: 0.9rem;
  margin-top: 2px;
  color: var(--color-primary);
}

.svc-grid-2 {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
  min-width: 0;
}

@media (max-width: 640px) {
  .svc-url-group {
    grid-template-columns: 6.5rem minmax(0, 1fr);
  }

  .svc-grid-2 {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
