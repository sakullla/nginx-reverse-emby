<template>
  <section
    class="path-preview"
    :aria-label="t('serviceWizard.workbench.previewBar.aria')"
    data-testid="service-path-preview-bar"
  >
    <div class="path-preview__flow">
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
          class="path-preview__pill path-preview__pill--info"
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
    <div v-if="hasHints" class="path-preview__hints" data-testid="preview-bar-hints">
      <span v-if="previewLoading" class="path-preview__hint path-preview__hint--muted" data-testid="preview-bar-loading">
        <span class="path-preview__spinner" aria-hidden="true" />
        {{ t('serviceWizard.workbench.previewBar.checkingHint') }}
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
        <span>{{ t('serviceWizard.workbench.previewBar.conflictHint', { message: err.message }) }}</span>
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
import { computed } from 'vue'
import { formatServiceProtocol } from '../../../api/serviceModel'
import { composeFrontendUrl, isHttpsUrl } from '../fields/serviceFormModel'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  agents: { type: Array, default: () => [] },
  singleNode: { type: Boolean, default: false },
  preview: { type: Object, default: null },
  previewLoading: { type: Boolean, default: false }
})

defineEmits(['jump-field'])

const { t } = useI18n()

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
    return composedWebUrl.value || t('serviceWizard.workbench.previewBar.entryPlaceholderWeb')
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
  if (props.singleNode && props.draft.path_mode === 'auto') {
    return t('serviceWizard.workbench.previewBar.singleNode')
  }
  if (props.draft.path_mode === 'relay') {
    return entryName ? `${entryName} · Relay` : 'Relay'
  }
  if (entryName) return entryName
  return t('serviceWizard.workbench.previewBar.singleNode')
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
    const urls = (props.draft.web_backends || []).map((b) => String(b?.url || '').trim()).filter(Boolean)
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
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  min-width: 0;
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
  padding: 0.25rem var(--space-2-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  min-width: 0;
}

.path-preview__node--entry:not(.path-preview__node--empty) {
  border-color: color-mix(in srgb, var(--color-primary) 35%, var(--color-border-default));
}

.path-preview__node--route {
  border-color: transparent;
  background: transparent;
  padding-inline: var(--space-1-5);
  color: var(--color-text-secondary);
}

.path-preview__node--empty {
  border-style: dashed;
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
  flex-shrink: 0;
  padding: 1px 0.375rem;
  border-radius: var(--radius-full);
  font-size: 0.6875rem;
  font-weight: var(--font-semibold);
  line-height: 1.35;
}

.path-preview__pill--info {
  background: var(--color-primary-50);
  color: var(--color-primary);
}

.path-preview__pill--warn {
  background: var(--color-warning-50);
  color: var(--color-warning-text);
}

.path-preview__hints {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5) var(--space-2-5);
  padding-top: var(--space-1-5);
  border-top: 1px dashed var(--color-border-subtle);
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

.path-preview__hint--muted {
  color: var(--color-text-tertiary);
}

.path-preview__hint--info {
  color: var(--color-info-text);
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
  .path-preview {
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
