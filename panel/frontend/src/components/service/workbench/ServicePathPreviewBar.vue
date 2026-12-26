<template>
  <section
    class="path-preview"
    :aria-label="t('serviceWizard.workbench.previewBar.aria')"
    :class="{ 'path-preview--interactive': interactive, 'path-preview--example': example }"
    :data-testid="example ? 'service-path-example' : 'service-path-preview-bar'"
  >
    <template v-if="interactive">
      <component :is="example ? 'details' : 'div'" :open="example && showExampleInitially ? true : undefined">
        <component :is="example ? 'summary' : 'div'" class="path-preview__heading">
          <span class="i-ph-path" aria-hidden="true" />
          {{ t(example ? 'serviceWizard.guide.example' : 'serviceWizard.guide.confirmLabel') }}
          <span v-if="example" class="i-ph-caret-down path-preview__chevron" aria-hidden="true" />
        </component>
        <div class="path-preview__route">
          <button
            type="button"
            class="path-preview__stop"
            data-testid="preview-bar-entry"
            :title="t('serviceWizard.guide.editEntry')"
            @click="$emit('jump-field', draft.kind === 'web' ? 'entry.frontend_url' : 'entry.listen_port')"
          >
            <span class="path-preview__marker" aria-hidden="true"><span class="i-ph-globe" /></span>
            <span class="path-preview__role">{{ t('serviceWizard.guide.visitor') }}</span>
            <span class="path-preview__value">{{ example ? exampleEntry : entryDisplay }}</span>
            <span v-if="showHttpsRedirectBadge" class="path-preview__pill" data-testid="preview-bar-redirect-badge">
              {{ t('serviceWizard.workbench.previewBar.httpsRedirectBadge') }}
            </span>
            <span v-if="showAuthBadge" class="path-preview__pill path-preview__pill--warn" data-testid="preview-bar-auth-badge">
              {{ t('serviceWizard.workbench.previewBar.authBadge') }}
            </span>
          </button>
          <div class="path-preview__stop" data-testid="preview-bar-route">
            <span class="path-preview__marker" aria-hidden="true">
              <span :class="isRelayPath ? 'i-ph-git-branch' : 'i-ph-hard-drives'" />
            </span>
            <span class="path-preview__role">{{ t('serviceWizard.guide.via') }}</span>
            <span>{{ routeDisplay }}</span>
          </div>
          <component
            :is="isProxyEntry ? 'div' : 'button'"
            :type="isProxyEntry ? undefined : 'button'"
            class="path-preview__stop"
            data-testid="preview-bar-backend"
            :title="isProxyEntry ? undefined : t('serviceWizard.guide.editTarget')"
            @click="!isProxyEntry && $emit('jump-field', 'backends')"
          >
            <span class="path-preview__marker" aria-hidden="true"><span class="i-ph-cube" /></span>
            <span class="path-preview__role">{{ t('serviceWizard.guide.destination') }}</span>
            <span class="path-preview__value">{{ example ? exampleTarget : backendDisplay }}</span>
          </component>
        </div>
        <p v-if="example" class="path-preview__annotation">{{ t('serviceWizard.guide.exampleNote') }}</p>
      </component>
    </template>
    <div v-else class="path-preview__flow">
      <!-- Entry node -->
      <div
        class="path-preview__node path-preview__node--entry"
        :class="{ 'path-preview__node--empty': !hasEntry }"
        :title="entryDisplay"
        data-testid="preview-bar-entry"
      >
        <span class="path-preview__icon" :class="draft.kind === 'web' ? 'i-ph-globe' : 'i-ph-plugs-connected'" aria-hidden="true" />
        <span class="path-preview__text path-preview__text--mono">{{ entryDisplay }}</span>
        <span
          v-if="showHttpsRedirectBadge"
          class="path-preview__pill"
          data-testid="preview-bar-redirect-badge"
        >
          {{ t('serviceWizard.workbench.previewBar.httpsRedirectBadge') }}
        </span>
        <span
          v-if="showAuthBadge"
          class="path-preview__pill path-preview__pill--warn"
          data-testid="preview-bar-auth-badge"
        >
          {{ t('serviceWizard.workbench.previewBar.authBadge') }}
        </span>
      </div>

      <span class="path-preview__arrow i-ph-arrow-right" aria-hidden="true" />

      <!-- Path / Relay node -->
      <div class="path-preview__node path-preview__node--route" data-testid="preview-bar-route">
        <span
          class="path-preview__icon"
          :class="isRelayPath ? 'i-ph-git-branch' : 'i-ph-hard-drives'"
          aria-hidden="true"
        />
        <span class="path-preview__text">{{ routeDisplay }}</span>
      </div>

      <span class="path-preview__arrow i-ph-arrow-right" aria-hidden="true" />

      <!-- Backend target -->
      <div
        class="path-preview__node path-preview__node--backend"
        :class="{ 'path-preview__node--empty': !hasBackend }"
        :title="backendDisplay"
        data-testid="preview-bar-backend"
      >
        <span class="path-preview__icon i-ph-cube" aria-hidden="true" />
        <span class="path-preview__text" :class="{ 'path-preview__text--mono': !isProxyEntry }">
          {{ backendDisplay }}
        </span>
      </div>
    </div>

    <!-- Non-blocking smart hints from /services/preview -->
    <div
      v-if="hasHints"
      ref="hints"
      class="path-preview__hints"
      :style="checkingHeight ? { minHeight: checkingHeight + 'px' } : undefined"
      aria-live="polite"
      data-testid="preview-bar-hints"
    >
      <span v-if="previewLoading" class="path-preview__hint path-preview__hint--muted" data-testid="preview-bar-loading">
        <span class="path-preview__spinner" aria-hidden="true" />
        {{ t('serviceWizard.workbench.previewBar.checkingHint') }}
      </span>
      <span v-else-if="previewFailed" class="path-preview__hint path-preview__hint--warning" data-testid="preview-bar-unavailable">
        <span class="i-ph-cloud-slash" aria-hidden="true" />
        {{ t('serviceWizard.workbench.previewBar.unavailable') }}
      </span>

      <button
        v-for="(err, idx) in previewErrors"
        :key="`err-${idx}-${err.field || ''}`"
        type="button"
        class="path-preview__hint path-preview__hint--danger"
        data-testid="preview-bar-conflict"
        @click="$emit('jump-field', err.field)"
      >
        <span class="i-ph-warning-circle" aria-hidden="true" />
        <span>{{ t('serviceWizard.workbench.previewBar.conflictHint', { message: safeChangeText(err.message) }) }}</span>
      </button>

      <span
        v-if="certHint"
        class="path-preview__hint"
        :class="certHint.tone === 'success' ? 'path-preview__hint--success' : 'path-preview__hint--info'"
        data-testid="preview-bar-cert"
      >
        <span class="i-ph-lock-simple" aria-hidden="true" />
        <span>{{ certHint.text }}</span>
      </span>

      <span
        v-for="(warn, idx) in previewWarnings"
        :key="`warn-${idx}`"
        class="path-preview__hint path-preview__hint--warning"
        data-testid="preview-bar-warning"
      >
        <span class="i-ph-info" aria-hidden="true" />
        <span>{{ warn }}</span>
      </span>
    </div>
  </section>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { formatServiceProtocol } from '../../../api/serviceModel'
import { composeFrontendUrl, isHttpsUrl } from '../fields/serviceFormModel'
import { safeChangeText } from '../editor/serviceDiff'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  interactive: { type: Boolean, default: false },
  allowExample: { type: Boolean, default: true },
  exampleDomain: { type: String, default: '' },
  exampleBackend: { type: String, default: '' },
  agents: { type: Array, default: () => [] },
  singleNode: { type: Boolean, default: false },
  preview: { type: Object, default: null },
  previewLoading: { type: Boolean, default: false },
  previewFailed: { type: Boolean, default: false }
})

defineEmits(['jump-field'])

const { t } = useI18n()
const hints = ref(null)
const checkingHeight = ref(0)
// A short loading message must not move an advanced field under the pointer.
watch(() => props.previewLoading, loading => {
  checkingHeight.value = loading ? hints.value?.offsetHeight || 0 : 0
})
const showExampleInitially = globalThis.window?.matchMedia?.('(min-width: 860px) and (min-height: 760px)').matches

function agentLabel(id) {
  const clean = String(id || '').trim()
  if (!clean) return ''
  const found = (props.agents || []).find((item) => String(item?.id || '') === clean)
  return found?.name || clean
}

const composedWebUrl = computed(() => (
  props.draft.kind === 'web'
    ? composeFrontendUrl(props.draft.frontend_protocol, props.draft.frontend_host)
    : ''
))

const hasEntry = computed(() => {
  if (props.draft.kind === 'web') return Boolean(composedWebUrl.value)
  return Boolean(String(props.draft.listen_port ?? '').trim())
})

const entryDisplay = computed(() => {
  if (props.draft.kind === 'web') {
    return safeChangeText(composedWebUrl.value) || t('serviceWizard.workbench.previewBar.entryPlaceholderWeb')
  }
  const port = String(props.draft.listen_port ?? '').trim()
  if (!port) return t('serviceWizard.workbench.previewBar.entryPlaceholderPort')
  const proto = formatServiceProtocol(props.draft.protocol)
  const end = String(props.draft.listen_port_end ?? '').trim()
  if (props.draft.listen_mode === 'tls_sni') return `TLS SNI :${port}`
  if (props.draft.listen_mode === 'proxy') return `${t('serviceCenter.portModes.proxy')} :${port}`
  if (props.draft.port_range_enabled && end) return `${proto} :${port}-${end}`
  return `${proto} :${port}`
})

const showHttpsRedirectBadge = computed(() => (
  props.draft.kind === 'web' && isHttpsUrl(composedWebUrl.value) && props.draft.redirect_http_to_https === true
))

const showAuthBadge = computed(() => {
  if (props.draft.kind === 'web') return props.draft.basic_auth?.enabled === true
  return props.draft.listen_mode === 'proxy' && props.draft.proxy_entry_auth?.enabled === true
})

const customHopCount = computed(() => (
  (props.draft.relay_layers || []).filter((layer) => Array.isArray(layer) && layer.some((id) => Number(id) > 0)).length
))

const hasCrossNode = computed(() => (
  Boolean(props.draft.service_agent_id && props.draft.service_agent_id !== props.draft.entry_agent_id)
))

const isRelayPath = computed(() => (
  props.draft.path_mode === 'custom' ||
  props.draft.path_mode === 'relay' ||
  hasCrossNode.value ||
  props.preview?.plan?.path?.mode === 'relay'
))

const routeDisplay = computed(() => {
  if (props.draft.path_mode === 'custom' && customHopCount.value > 0) {
    return t('serviceWizard.workbench.previewBar.customRelay', { hops: customHopCount.value })
  }
  const entryName = agentLabel(props.draft.entry_agent_id)
  const serviceName = agentLabel(props.draft.service_agent_id)
  if (hasCrossNode.value && entryName && serviceName) {
    return t('serviceWizard.workbench.previewBar.autoRelay', { entry: entryName, service: serviceName })
  }
  if (!entryName) return t('serviceWizard.composer.nodesNone')
  if (props.singleNode && props.draft.path_mode === 'auto') {
    return t('serviceWizard.workbench.previewBar.singleNode')
  }
  if (props.draft.path_mode === 'relay') {
    return entryName ? `${entryName} · Relay` : 'Relay'
  }
  return entryName
})

const isProxyEntry = computed(() => (
  props.draft.kind === 'port' && props.draft.listen_mode === 'proxy'
))

const hasBackend = computed(() => {
  if (isProxyEntry.value) return true
  if (props.draft.kind === 'web') {
    if (props.draft.web_backend_mode === 'plugin_provider') {
      return Boolean(props.draft.plugin_provider?.instance_id || props.draft.plugin_provider?.provider_id)
    }
    return (props.draft.web_backends || []).some((b) => String(b?.url || '').trim())
  }
  return (props.draft.port_backends || []).some((b) => String(b?.host || '').trim())
})

// Illustrate an empty form without ever writing example addresses to the draft.
const example = computed(() => props.interactive && props.allowExample && !hasEntry.value && !hasBackend.value && (
  props.draft.kind === 'web'
    ? props.draft.web_backend_mode !== 'plugin_provider'
    : props.draft.listen_mode === 'tcp' && !props.draft.port_range_enabled && !props.draft.port_backends?.[0]?.port
))
const exampleEntry = computed(() => props.draft.kind === 'web'
  ? props.draft.frontend_protocol + props.exampleDomain
  : formatServiceProtocol(props.draft.protocol) + ' :25566')
const exampleTarget = computed(() => props.draft.kind === 'web' ? props.exampleBackend : '127.0.0.1:25565')

const backendDisplay = computed(() => {
  if (isProxyEntry.value) {
    return t('serviceWizard.workbench.previewBar.proxyEntryTarget')
  }
  if (props.draft.kind === 'web') {
    if (props.draft.web_backend_mode === 'plugin_provider') {
      const pid = String(props.draft.plugin_provider?.provider_id || '').trim()
      const iid = String(props.draft.plugin_provider?.instance_id || '').trim()
      if (iid || pid) return `${t('serviceCenter.common.pluginBackend')}: ${iid || pid}`
      return t('serviceWizard.workbench.previewBar.backendPlaceholder')
    }
    const urls = (props.draft.web_backends || []).map((b) => safeChangeText(b?.url)).filter(Boolean)
    if (!urls.length) return t('serviceWizard.workbench.previewBar.backendPlaceholder')
    return urls.length > 1 ? `${urls[0]} (+${urls.length - 1})` : urls[0]
  }
  const items = (props.draft.port_backends || [])
    .map((b) => {
      const h = String(b?.host || '').trim()
      const p = String(b?.port ?? '').trim()
      return h ? (p ? `${h}:${p}` : h) : ''
    })
    .filter(Boolean)
  if (!items.length) return t('serviceWizard.workbench.previewBar.backendPlaceholder')
  return items.length > 1 ? `${items[0]} (+${items.length - 1})` : items[0]
})

const previewErrors = computed(() => {
  if (!props.preview || props.preview.valid !== false) return []
  return Array.isArray(props.preview.errors) ? props.preview.errors.slice(0, 2) : []
})

const certHint = computed(() => {
  const cert = props.preview?.plan?.certificate
  if (!cert || !cert.domain) return null
  if (cert.action === 'reuse') {
    return {
      tone: 'success',
      text: t('serviceWizard.workbench.previewBar.certReuseHint', { domain: cert.domain })
    }
  }
  if (cert.action === 'issue') {
    return {
      tone: 'info',
      text: t('serviceWizard.workbench.previewBar.certIssueHint', { domain: cert.domain })
    }
  }
  return null
})

const previewWarnings = computed(() => {
  const list = props.preview?.plan?.warnings
  if (!Array.isArray(list)) return []
  return list.map((w) => (typeof w === 'string' ? w : w?.message)).filter(Boolean).slice(0, 2)
})

const hasHints = computed(() => (
  props.previewLoading ||
  props.previewFailed ||
  previewErrors.value.length > 0 ||
  Boolean(certHint.value) ||
  previewWarnings.value.length > 0
))
</script>

<style scoped>
.path-preview {
  display: grid;
  gap: var(--space-2);
  padding: var(--space-3) var(--space-3-5);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  min-width: 0;
}

.path-preview--interactive {
  grid-template-columns: minmax(0, 1fr);
  overflow-wrap: anywhere;
}

.path-preview--example:not(:has(details[open])) {
  background: transparent;
  padding: 0;
}

.path-preview__heading:focus-visible {
  outline: 2px solid var(--color-primary);
  outline-offset: 2px;
  border-radius: var(--radius-sm);
}

.path-preview__heading {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

summary.path-preview__heading {
  list-style: none;
  cursor: pointer;
  padding: var(--space-1) 0;
}

summary.path-preview__heading::-webkit-details-marker {
  display: none;
}

summary.path-preview__heading:hover {
  color: var(--color-primary);
}

.path-preview__chevron {
  margin-inline-start: auto;
}

details[open] .path-preview__chevron {
  transform: rotate(180deg);
}

.path-preview__route {
  display: grid;
  margin-top: var(--space-2);
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-1);
}

.path-preview__stop {
  position: relative;
  display: grid;
  grid-template-columns: 1.75rem minmax(0, 1fr);
  gap: 2px var(--space-1-5);
  justify-items: start;
  align-items: start;
  min-width: 0;
  padding: var(--space-2) 0;
  border: 0;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--color-text-primary);
  text-align: start;
  font: inherit;
  font-size: var(--text-sm);
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.path-preview__stop::before {
  position: absolute;
  content: '';
  top: calc(var(--space-2) + 1.75rem);
  bottom: calc(-1 * var(--space-2));
  left: 0.875rem;
  border-left: 1px solid var(--color-border-default);
}

.path-preview__stop:last-child::before {
  display: none;
}

button.path-preview__stop {
  cursor: pointer;
}

button.path-preview__stop .path-preview__value {
  color: var(--color-primary);
}

button.path-preview__stop:hover .path-preview__value,
button.path-preview__stop:focus-visible .path-preview__value {
  color: var(--color-primary);
  text-decoration: underline;
  text-underline-offset: 3px;
}

button.path-preview__stop:focus-visible {
  outline: 2px solid var(--color-primary);
  outline-offset: 1px;
}

.path-preview__stop > span {
  grid-column: 2;
}

.path-preview__stop > .path-preview__marker {
  grid-column: 1;
  grid-row: 1 / 3;
  display: grid;
  place-items: center;
  width: 1.75rem;
  height: 1.75rem;
  color: var(--color-text-secondary);
  font-size: 1rem;
}

.path-preview__value {
  font: var(--font-medium) var(--text-xs) / 1.6 var(--font-mono);
  unicode-bidi: plaintext;
}

.path-preview__role,
.path-preview__annotation {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.6;
  margin: 0;
}

@container publisher (width < 49rem) {
  .path-preview--interactive:not(.path-preview--example) .path-preview__heading {
    display: none;
  }

  .path-preview__route {
    margin-block: 0;
  }

  .path-preview--example .path-preview__route {
    margin-block: var(--space-2);
  }

  .path-preview__route .path-preview__stop {
    padding-block: var(--space-1);
  }
}

@container publisher (32rem <= width < 49rem) {
  .path-preview__route {
    grid-template-columns: minmax(0, 1fr) minmax(0, 0.65fr) minmax(0, 1fr);
    align-items: center;
    column-gap: var(--space-4);
  }

  .path-preview__stop {
    grid-template-columns: minmax(0, 1fr);
  }

  .path-preview__stop > .path-preview__marker,
  .path-preview__stop::before {
    display: none;
  }

  .path-preview__stop > span {
    grid-column: 1;
  }

  .path-preview__stop:not(:last-child)::after {
    content: '→';
    position: absolute;
    right: calc(-1 * var(--space-2));
    top: 50%;
    transform: translate(50%, -50%);
    color: var(--color-text-tertiary);
  }
}

.path-preview__flow {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5) var(--space-2);
  min-width: 0;
}

.path-preview__node {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  max-width: 100%;
  color: var(--color-text-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  min-width: 0;
}

.path-preview__node--route {
  color: var(--color-text-secondary);
}

.path-preview__node--empty {
  color: var(--color-text-muted);
}

.path-preview__icon {
  flex-shrink: 0;
  width: 0.95rem;
  height: 0.95rem;
  color: var(--color-text-tertiary);
}

.path-preview__node--entry .path-preview__icon {
  color: var(--color-primary);
}

.path-preview__text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  min-width: 0;
}

.path-preview__text--mono {
  font-family: var(--font-mono);
}

.path-preview__arrow {
  flex-shrink: 0;
  width: 0.9rem;
  height: 0.9rem;
  color: var(--color-text-muted);
}

.path-preview__pill {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.5;
}

.path-preview__pill--warn { color: var(--color-warning-text); }

.path-preview__hints {
  box-sizing: border-box;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5) var(--space-2-5);
  padding-top: var(--space-1-5);
  min-width: 0;
}

.path-preview__hint {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  max-width: 100%;
  font-size: var(--text-xs);
  line-height: 1.4;
}

.path-preview__hint > span:first-child { flex-shrink: 0; }

.path-preview__hint--muted {
  color: var(--color-text-tertiary);
}

.path-preview__hint--info {
  color: var(--color-text-secondary);
}

.path-preview__hint--success {
  color: var(--color-success-text);
}

.path-preview__hint--warning {
  color: var(--color-warning-text);
}

.path-preview__hint--danger {
  padding: 2px var(--space-2);
  border: 0;
  border-radius: var(--radius-sm);
  background: var(--color-danger-50);
  color: var(--color-danger-text);
  font: inherit;
  font-size: var(--text-xs);
  text-align: left;
  cursor: pointer;
}

.path-preview__hint--danger:hover {
  text-decoration: underline;
}

.path-preview__spinner {
  width: 0.75rem;
  height: 0.75rem;
  border: 1.5px solid var(--color-border-strong);
  border-top-color: var(--color-primary);
  border-radius: var(--radius-full);
  animation: path-preview-spin 0.8s linear infinite;
}

@keyframes path-preview-spin {
  to { transform: rotate(360deg); }
}

@media (max-width: 640px) {
  .path-preview:not(.path-preview--example) {
    padding: var(--space-2-5) var(--space-3);
  }

  .path-preview__flow {
    gap: var(--space-1-5);
  }
}

@media (prefers-reduced-motion: reduce) {
  .path-preview__spinner {
    animation: none;
  }
}
</style>
