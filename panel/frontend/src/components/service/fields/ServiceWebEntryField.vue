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
            ref="hostInputRef"
            v-model="draft.frontend_host"
            class="svc-url-group__host"
            mono
            :placeholder="resolvedPlaceholder"
            :invalid="invalid"
            :aria-describedby="describedBy"
            data-testid="frontend-host-input"
            @update:model-value="handleHostInput"
            @blur="handleHostBlur"
          />
        </div>
        <div
          v-if="domainSuggestions.length > 0"
          class="svc-domain-suggestions"
          data-testid="frontend-domain-suggestions"
        >
          <span class="svc-domain-suggestions__label">{{ t('serviceFields.webEntry.quickDomainLabel') }}</span>
          <div class="svc-domain-suggestions__chips">
            <button
              v-for="item in domainSuggestions"
              :key="item.raw"
              type="button"
              class="svc-domain-chip"
              :title="t('serviceFields.webEntry.quickDomainHint', { domain: item.label })"
              data-testid="frontend-domain-suggestion"
              @click="applyDomainSuggestion(item)"
            >
              <span class="svc-domain-chip__icon" :class="item.isWildcard ? 'i-ph-sparkle' : 'i-ph-globe-simple'" aria-hidden="true" />
              <span>{{ item.label }}</span>
            </button>
          </div>
        </div>
      </template>
    </ServiceField>

    <p v-if="simple && !isHttps" class="svc-http-warning" role="status" data-testid="web-http-warning">
      {{ t('serviceWizard.guide.httpWarning') }}
    </p>

    <p
      v-else-if="simple && isHttps && showHttpsNotice && !showHttpsOptions"
      class="svc-https-note"
      data-testid="web-https-auto-notice"
    >
      <span class="i-ph-lock-simple" aria-hidden="true" />
      <span>{{ t('serviceWizard.workbench.httpsAutoNotice') }}</span>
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
import { computed, nextTick, ref } from 'vue'
import { BaseInput, BaseSegmented, BaseSelect } from '../../base'
import ServiceField from './ServiceField.vue'
import ServiceSwitch from './ServiceSwitch.vue'
import { SERVICE_DOC_LINKS } from '../../../constants/docLinks'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  errors: { type: Object, default: () => ({}) },
  simple: { type: Boolean, default: false },
  placeholder: { type: String, default: '' },
  domainSuggestions: { type: Array, default: () => [] },
  defaultSubdomain: { type: String, default: 'app' },
  showFrontendUrl: { type: Boolean, default: true },
  showHttpsOptions: { type: Boolean, default: true },
  showRedirect: { type: Boolean, default: true },
  showRedirectStatus: { type: Boolean, default: true },
  showHttpsNotice: { type: Boolean, default: false },
  showHttp3: { type: Boolean, default: true }
})

const { t } = useI18n()
const hostInputRef = ref(null)

const isHttps = computed(() => props.draft.frontend_protocol === 'https://')

const resolvedPlaceholder = computed(() => {
  if (props.placeholder) return props.placeholder
  return props.simple ? 'media.example.com' : t('serviceFields.webEntry.frontendUrlPlaceholder')
})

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

function stripTrailingRootSlash(hostPath) {
  return String(hostPath ?? '').replace(/[?#].*$/, '').replace(/\/+$/, '')
}

function handleHostInput(raw) {
  const str = String(raw ?? '')
  const trimmed = str.trim()
  if (/^https:\/\//i.test(trimmed)) {
    props.draft.frontend_protocol = 'https://'
    props.draft.frontend_host = stripTrailingRootSlash(trimmed.slice(8))
  } else if (/^http:\/\//i.test(trimmed)) {
    props.draft.frontend_protocol = 'http://'
    props.draft.frontend_host = stripTrailingRootSlash(trimmed.slice(7))
  } else if (/[?#]/.test(trimmed)) {
    props.draft.frontend_host = stripTrailingRootSlash(trimmed)
  } else if (trimmed !== str) {
    props.draft.frontend_host = trimmed
  }
}

function handleHostBlur() {
  const str = String(props.draft.frontend_host ?? '')
  const trimmed = str.trim()
  let next = trimmed
  if (/^https:\/\//i.test(next)) {
    props.draft.frontend_protocol = 'https://'
    next = next.slice(8)
  } else if (/^http:\/\//i.test(next)) {
    props.draft.frontend_protocol = 'http://'
    next = next.slice(7)
  }
  next = stripTrailingRootSlash(next)
  if (next !== str) {
    props.draft.frontend_host = next
  }
}

function applyDomainSuggestion(item) {
  if (!item?.raw) return
  let selectPrefixLen = 0
  if (item.isWildcard && item.suffix) {
    const current = String(props.draft.frontend_host || '').trim().replace(/^https?:\/\//i, '')
    const suffixWithDot = `.${item.suffix}`
    if (!current) {
      const sub = props.defaultSubdomain || 'app'
      props.draft.frontend_host = `${sub}${suffixWithDot}`
      selectPrefixLen = sub.length
    } else if (!current.includes('.') && !current.includes('/')) {
      props.draft.frontend_host = `${current}${suffixWithDot}`
    } else if (!current.toLowerCase().endsWith(suffixWithDot.toLowerCase())) {
      const firstLabel = current.split(/[./]/)[0] || props.defaultSubdomain || 'app'
      props.draft.frontend_host = `${firstLabel}${suffixWithDot}`
    }
  } else {
    props.draft.frontend_host = item.raw
  }
  nextTick(() => {
    const el = hostInputRef.value?.$el?.querySelector?.('input')
    if (el) {
      el.focus()
      if (selectPrefixLen > 0 && typeof el.setSelectionRange === 'function') {
        el.setSelectionRange(0, selectPrefixLen)
      }
    }
  })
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

.svc-domain-suggestions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5) var(--space-2);
  margin-top: var(--space-1-5);
  min-width: 0;
}

.svc-domain-suggestions__label {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  flex-shrink: 0;
}

.svc-domain-suggestions__chips {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
  min-width: 0;
}

.svc-domain-chip {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  max-width: 100%;
  padding: 2px var(--space-2);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-full);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-family: var(--font-mono);
  font-size: 0.72rem;
  line-height: 1.45;
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default), background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.svc-domain-chip:hover {
  border-color: var(--color-primary-300, var(--color-primary));
  background: var(--color-primary-50);
  color: var(--color-primary);
}

.svc-domain-chip:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.svc-domain-chip__icon {
  flex-shrink: 0;
  width: 0.75rem;
  height: 0.75rem;
  opacity: 0.75;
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
  border: 1px solid var(--color-border-subtle);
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
    grid-template-columns: 5.5rem minmax(0, 1fr);
    gap: var(--space-1-5);
    align-items: stretch;
  }

  .svc-url-group__proto :deep(.base-select__trigger) {
    gap: var(--space-1);
    padding-inline: var(--space-2);
  }

  .svc-url-group__host :deep(input) {
    padding-inline: var(--space-2);
  }

  .svc-grid-2 {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
