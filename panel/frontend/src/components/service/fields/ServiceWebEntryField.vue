<template>
  <div class="svc-field-stack" data-testid="service-web-entry-field">
    <ServiceField
      v-if="showFrontendUrl"
      :label="simple ? t('serviceWizard.guide.domain') : t('serviceFields.webEntry.frontendUrl')"
      :description="entryHint"
      :error="errors['entry.frontend_url']"
      :learn-more-href="SERVICE_DOC_LINKS.web"
      required
    >
      <template #default="{ id, describedBy, invalid }">
        <div class="svc-url-group">
          <BaseSelect
            :model-value="draft.frontend_protocol"
            class="svc-url-group__proto"
            :options="protocolOptions"
            :aria-label="t('serviceFields.webEntry.protocolAria')"
            name="frontend-protocol"
            data-testid="frontend-protocol-select"
            @update:model-value="chooseProtocol"
          />
          <BaseInput
            :id="id"
            ref="hostInputRef"
            :model-value="draft.frontend_host"
            inputmode="url"
            autocomplete="off"
            class="svc-url-group__host"
            mono
            :placeholder="resolvedPlaceholder"
            :invalid="invalid"
            :aria-describedby="[describedBy, dnsTarget && `${id}-dns`, parsed && `${id}-address`].filter(Boolean).join(' ')"
            data-testid="frontend-host-input"
            @update:model-value="handleHostInput"
          />
        </div>
        <ServiceAddressPreview v-if="parsed" :id="`${id}-address`" :address="parsed" data-testid="frontend-parsed-address" />
        <p v-if="cloneHint" class="svc-clone-hint" data-testid="clone-port-incremented-hint">
          {{ cloneHint }}
        </p>
        <FieldHint v-if="dnsTarget" :id="`${id}-dns`" class="svc-domain-extra" :show="invalid" data-testid="frontend-dns-target">
          {{ t('serviceFields.webEntry.dnsTarget') }}
          <CopyField :value="dnsTarget" :label="t('serviceFields.webEntry.dnsTarget')" inline />
        </FieldHint>
        <!-- Shortcuts rather than an explanation, so not part of aria-describedby. -->
        <FieldHint
          v-if="domainSuggestions.length > 0"
          :id="`${id}-domains`"
          class="svc-domain-extra"
          data-testid="frontend-domain-suggestions"
        >
          <span class="svc-domain-suggestions">
            {{ t('serviceFields.webEntry.quickDomainLabel') }}
            <button
              v-for="item in domainSuggestions"
              :key="item.raw"
              type="button"
              class="svc-domain-chip"
              :title="t('serviceFields.webEntry.quickDomainHint', { domain: item.label })"
              data-testid="frontend-domain-suggestion"
              @click="applyDomainSuggestion(item)"
            >
              {{ item.label }}
            </button>
          </span>
        </FieldHint>
      </template>
    </ServiceField>

    <p v-if="simple && !isHttps" class="svc-http-warning" role="status" data-testid="web-http-warning">
      {{ t('serviceWizard.guide.httpWarning') }}
    </p>

    <template v-if="showHttpsOptions && isHttps">
      <ServiceField v-if="showRedirect" :error="errors['entry.redirect_http_to_https']">
        <ServiceSwitch
          v-model="draft.redirect_http_to_https"
          :label="t('serviceFields.webEntry.redirectLabel')"
          :description="t('serviceFields.webEntry.redirectDesc')"
          data-testid="redirect-http-switch"
        />
      </ServiceField>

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
          v-slot="{ describedBy }"
          :label="t('serviceFields.webEntry.http3Label')"
          :description="t('serviceFields.webEntry.http3Desc')"
          :error="errors['entry.http3_enabled']"
          :learn-more-href="SERVICE_DOC_LINKS.certificates"
        >
          <BaseSegmented
            v-model="draft.http3_mode"
            :aria-describedby="describedBy"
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
import { BaseInput, BaseSegmented, BaseSelect, CopyField, FieldHint } from '../../base'
import ServiceField from './ServiceField.vue'
import ServiceAddressPreview from './ServiceAddressPreview.vue'
import ServiceSwitch from './ServiceSwitch.vue'
import { SERVICE_DOC_LINKS } from '../../../constants/docLinks'
import { useI18n } from '../../../i18n'
import { parseWebClientAddress } from './serviceAddress'

const props = defineProps({
  draft: { type: Object, required: true },
  errors: { type: Object, default: () => ({}) },
  simple: { type: Boolean, default: false },
  placeholder: { type: String, default: '' },
  domainSuggestions: { type: Array, default: () => [] },
  // Entry node hostname the domain can point to; shown while the field has focus.
  dnsTarget: { type: String, default: '' },
  defaultSubdomain: { type: String, default: 'app' },
  cloneHint: { type: String, default: '' },
  showFrontendUrl: { type: Boolean, default: true },
  showHttpsOptions: { type: Boolean, default: true },
  showRedirect: { type: Boolean, default: true },
  showRedirectStatus: { type: Boolean, default: true },
  showHttp3: { type: Boolean, default: true }
})

const { t } = useI18n()
const hostInputRef = ref(null)

const isHttps = computed(() => props.draft.frontend_protocol === 'https://')
const parsed = computed(() => parseWebClientAddress(props.draft.frontend_protocol + props.draft.frontend_host))
const entryHint = computed(() => {
  const port = parsed.value?.port
  if (port && port !== (isHttps.value ? 443 : 80)) {
    return t('serviceFields.webEntry.customPort', { port })
  }
  return t(isHttps.value ? 'serviceFields.webEntry.frontendUrlDesc' : 'serviceFields.webEntry.frontendUrlHttpDesc')
})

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

function handleHostInput(raw) {
  const value = String(raw ?? '').trim()
  const protocol = /^https?:\/\//i.exec(value)?.[0].toLowerCase()
  const draft = props.draft
  // A full URL can set the default protocol. An explicit, different choice
  // must be reconciled by the user. Keep the entire value visible meanwhile.
  if (protocol && (!draft._protocol_selected || protocol === draft.frontend_protocol)) {
    draft.frontend_protocol = protocol
    draft.frontend_host = value.slice(protocol.length)
  } else draft.frontend_host = value
}

function chooseProtocol(protocol) {
  props.draft.frontend_protocol = protocol
  props.draft._protocol_selected = true
  handleHostInput(props.draft.frontend_host)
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
  grid-template-columns: 6.25rem minmax(0, 1fr);
  min-width: 0;
}

.svc-url-group__proto :deep(.base-select__trigger) {
  border-start-end-radius: 0;
  border-end-end-radius: 0;
  background: var(--color-bg-subtle);
}

.svc-url-group__host :deep(input) {
  border-start-start-radius: 0;
  border-end-start-radius: 0;
}

.svc-url-group__host { margin-inline-start: -1px; }
.svc-url-group > :focus-within { position: relative; z-index: 1; }

.svc-address,
.svc-domain-extra {
  margin-top: var(--space-1-5);
}

.svc-clone-hint {
  margin: var(--space-1-5) 0 0;
  font-size: var(--text-xs);
  color: var(--color-primary);
  line-height: 1.45;
}

.svc-domain-extra :deep(.copy-field) {
  vertical-align: middle;
}

.svc-domain-suggestions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5) var(--space-2);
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

.svc-http-warning {
  color: var(--color-warning-text);
  margin: 0;
  font-size: var(--text-xs);
  line-height: 1.45;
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
