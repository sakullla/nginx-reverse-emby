<template>
  <section
    v-if="showPanel"
    class="preflight"
    :aria-label="t('serviceWizard.workbench.preflight.title')"
    data-testid="service-preflight-panel"
  >
    <div class="preflight__bar">
      <div class="preflight__actions">
        <BaseButton
          v-if="canTestBackend"
          type="button"
          variant="secondary"
          size="sm"
          :loading="backendLoading"
          :disabled="backendLoading || !hasBackendInput"
          data-testid="preflight-test-backend-btn"
          @click="runPreflight({ checkBackend: true, checkDns: false })"
        >
          <span class="i-ph-plugs-connected" aria-hidden="true"></span>
          {{ backendLoading ? t('serviceWizard.workbench.preflight.testingBackend') : t('serviceWizard.workbench.preflight.testBackend') }}
        </BaseButton>

        <BaseButton
          v-if="draft.kind === 'web'"
          type="button"
          variant="secondary"
          size="sm"
          :loading="dnsLoading"
          :disabled="dnsLoading || !hasDomainInput"
          data-testid="preflight-check-dns-btn"
          @click="runPreflight({ checkBackend: false, checkDns: true })"
        >
          <span class="i-ph-globe-hemisphere-west" aria-hidden="true"></span>
          {{ dnsLoading ? t('serviceWizard.workbench.preflight.checkingDns') : t('serviceWizard.workbench.preflight.checkDns') }}
        </BaseButton>
      </div>
      <span class="preflight__caption">{{ t('serviceWizard.workbench.preflight.title') }}</span>
    </div>

    <div v-if="requestError" class="preflight__item preflight__item--warning" role="status" data-testid="preflight-error">
      <span class="i-ph-warning-circle preflight__icon" aria-hidden="true"></span>
      <span>{{ requestError }}</span>
    </div>

    <!-- Backend reachability result -->
    <div
      v-if="backendResult"
      class="preflight__item"
      :class="`preflight__item--${backendTone}`"
      role="status"
      data-testid="preflight-backend-result"
    >
      <span :class="backendIcon" class="preflight__icon" aria-hidden="true"></span>
      <div class="preflight__body">
        <span class="preflight__text">{{ backendHeadline }}</span>
        <details v-if="backendResult.tls_warning" class="preflight__tls-details" data-testid="preflight-tls-details">
          <summary class="preflight__sub">{{ t('serviceWizard.workbench.preflight.tlsDetailToggle') }}</summary>
          <span class="preflight__sub">{{ backendResult.tls_warning }}</span>
        </details>
      </div>
    </div>

    <!-- Domain DNS result -->
    <div
      v-if="dnsResult"
      class="preflight__item"
      :class="`preflight__item--${dnsTone}`"
      role="status"
      data-testid="preflight-dns-result"
    >
      <span :class="dnsIcon" class="preflight__icon" aria-hidden="true"></span>
      <div class="preflight__body">
        <span class="preflight__text">{{ dnsHeadline }}</span>
        <div v-if="dnsResult.suggested_value" class="preflight__copy-row" data-testid="preflight-dns-suggestion">
          <span class="preflight__sub">
            {{ t('serviceWizard.workbench.preflight.dnsSuggestedRecord', { type: dnsResult.suggested_type || 'A' }) }}:
          </span>
          <CopyField
            :value="dnsResult.suggested_value"
            :label="t('serviceWizard.workbench.preflight.dnsSuggestedRecord', { type: dnsResult.suggested_type || 'A' })"
            inline
            mono
          />
        </div>
        <span
          v-else-if="dnsResult.status === 'unresolved' || dnsResult.status === 'entry_ip_unknown'"
          class="preflight__sub"
        >
          {{ t('serviceWizard.workbench.preflight.dnsNoExpectedIp') }}
        </span>
      </div>
    </div>

    <!-- Non-blocking warning when preflight failed -->
    <p
      v-if="hasNonBlockingFailure"
      class="preflight__note"
      data-testid="preflight-nonblocking-note"
    >
      {{ t('serviceWizard.workbench.preflight.nonBlockingNote') }}
    </p>

    <!-- OS-aware firewall command for port forwarding (or returned by preflight) -->
    <div
      v-if="firewallCommand"
      class="preflight__firewall"
      data-testid="preflight-firewall-hint"
    >
      <div class="preflight__firewall-head">
        <span class="i-ph-shield-check preflight__icon" aria-hidden="true"></span>
        <span class="preflight__firewall-title">
          {{ entryIsWindows
            ? t('serviceWizard.workbench.preflight.firewallTitleWindows')
            : t('serviceWizard.workbench.preflight.firewallTitleLinux') }}
        </span>
      </div>
      <p class="preflight__sub">{{ t('serviceWizard.workbench.preflight.firewallDesc') }}</p>
      <CopyField
        :value="firewallCommand"
        :label="entryIsWindows
          ? t('serviceWizard.workbench.preflight.firewallTitleWindows')
          : t('serviceWizard.workbench.preflight.firewallTitleLinux')"
        mono
        data-testid="preflight-firewall-command"
      />
    </div>
  </section>
</template>

<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { BaseButton, CopyField } from '../../base'
import * as panelApi from '../../../api'
import { formatPreflightBackendReason } from '../serviceBackendMessages.js'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  input: { type: Object, required: true },
  entryAgent: { type: Object, default: null }
})

const { t } = useI18n()

const backendLoading = ref(false)
const dnsLoading = ref(false)
const backendResult = ref(null)
const dnsResult = ref(null)
const serverFirewallCommand = ref('')
const serverEntryPlatform = ref('')
const requestError = ref('')

let backendSeq = 0
let dnsSeq = 0
let backendController = null
let dnsController = null

function abortControllerRef(ctrl) {
  if (ctrl) {
    try { ctrl.abort() } catch { /* ignore */ }
  }
}

onBeforeUnmount(() => {
  backendSeq += 1
  dnsSeq += 1
  abortControllerRef(backendController)
  abortControllerRef(dnsController)
})

const canTestBackend = computed(() => {
  if (props.draft.kind === 'web') return props.draft.web_backend_mode !== 'plugin_provider'
  return props.draft.listen_mode !== 'proxy'
})

const hasBackendInput = computed(() => {
  if (!props.draft.entry_agent_id) return false
  if (props.draft.kind === 'web') {
    return (props.draft.web_backends || []).some((item) => /^https?:\/\/[^\s/]+/i.test(String(item?.url || '').trim()))
  }
  return (props.draft.port_backends || []).some((item) => {
    const h = String(item?.host || '').trim()
    const p = Number(item?.port)
    return Boolean(h) && Number.isInteger(p) && p >= 1 && p <= 65535
  })
})

const hasDomainInput = computed(() => (
  Boolean(props.draft.entry_agent_id) && Boolean(String(props.draft.frontend_host || '').trim())
))

const entryPlatform = computed(() => (
  serverEntryPlatform.value
  || props.entryAgent?.platform
  || (props.entryAgent?.runtime_package_platform ? `${props.entryAgent.runtime_package_platform}/${props.entryAgent.runtime_package_arch || 'amd64'}` : '')
))

const entryIsWindows = computed(() => String(entryPlatform.value || '').toLowerCase().startsWith('windows'))

const localPortFirewallCommand = computed(() => {
  if (props.draft.kind !== 'port') return ''
  const start = Number(props.draft.listen_port)
  if (!Number.isInteger(start) || start < 1 || start > 65535) return ''
  const end = props.draft.listen_mode === 'tcp' && props.draft.port_range_enabled ? Number(props.draft.listen_port_end) : 0
  const ports = end > start && end <= 65535 ? `${start}-${end}` : String(start)
  const proto = String(props.draft.protocol || 'tcp').toLowerCase()
  const specs = proto === 'udp'
    ? [{ proto: 'UDP', ports }]
    : proto === 'tcp_udp'
      ? [{ proto: 'TCP', ports }, { proto: 'UDP', ports }]
      : [{ proto: 'TCP', ports }]
  if (entryIsWindows.value) {
    return specs
      .map((s) => `New-NetFirewallRule -DisplayName "NRE-Service-${s.proto}-${s.ports}" -Direction Inbound -Protocol ${s.proto} -LocalPort ${s.ports} -Action Allow`)
      .join('; ')
  }
  return specs
    .map((s) => `sudo ufw allow ${s.ports.replace('-', ':')}/${s.proto.toLowerCase()}`)
    .join(' && ')
})

const firewallCommand = computed(() => serverFirewallCommand.value || localPortFirewallCommand.value)

const showPanel = computed(() => (
  hasBackendInput.value || hasDomainInput.value || Boolean(backendResult.value) || Boolean(dnsResult.value) || Boolean(firewallCommand.value)
))

// Invalidate backend preflight immediately when backend target or target node changes.
const backendKey = computed(() => JSON.stringify([
  props.input?.kind,
  props.input?.entry_agent_id,
  props.input?.service_agent_id,
  props.input?.routing?.path_mode,
  props.input?.entry?.protocol,
  props.input?.entry?.listen_mode,
  props.input?.backends
]))

watch(backendKey, () => {
  backendSeq += 1
  abortControllerRef(backendController)
  backendController = null
  backendLoading.value = false
  backendResult.value = null
  requestError.value = ''
})

// Invalidate DNS preflight immediately when domain or entry node changes.
const dnsKey = computed(() => JSON.stringify([
  props.input?.kind,
  props.input?.entry_agent_id,
  props.input?.entry?.frontend_url
]))

watch(dnsKey, () => {
  dnsSeq += 1
  abortControllerRef(dnsController)
  dnsController = null
  dnsLoading.value = false
  dnsResult.value = null
  requestError.value = ''
})

// Reset server-provided firewall command when entry settings or entry node change.
const firewallKey = computed(() => JSON.stringify([
  props.input?.kind,
  props.input?.entry_agent_id,
  props.input?.entry?.frontend_url,
  props.input?.entry?.protocol,
  props.input?.entry?.listen_port,
  props.input?.entry?.listen_port_end,
  props.input?.entry?.redirect_http_to_https,
  props.input?.entry?.http3_enabled
]))

watch(firewallKey, () => {
  serverFirewallCommand.value = ''
  serverEntryPlatform.value = ''
})

async function runPreflight({ checkBackend = false, checkDns = false } = {}) {
  requestError.value = ''
  const controller = typeof AbortController !== 'undefined' ? new AbortController() : null
  let myBackendSeq = backendSeq
  let myDnsSeq = dnsSeq

  if (checkBackend) {
    abortControllerRef(backendController)
    backendController = controller
    myBackendSeq = ++backendSeq
    backendLoading.value = true
  }
  if (checkDns) {
    abortControllerRef(dnsController)
    dnsController = controller
    myDnsSeq = ++dnsSeq
    dnsLoading.value = true
  }

  try {
    const preflightFn = typeof panelApi.preflightService === 'function' ? panelApi.preflightService : null
    if (!preflightFn) throw new Error('preflight unavailable')
    const res = await preflightFn(
      {
        kind: props.input.kind,
        entry_agent_id: props.input.entry_agent_id,
        service_agent_id: props.input.service_agent_id || '',
        entry: props.input.entry || {},
        backends: props.input.backends || [],
        routing: props.input.routing || {},
        check_backend: checkBackend,
        check_dns: checkDns
      },
      { signal: controller?.signal }
    )
    if (checkBackend && myBackendSeq !== backendSeq) return
    if (checkDns && myDnsSeq !== dnsSeq) return
    if (res.entry_agent_platform) serverEntryPlatform.value = res.entry_agent_platform
    if (res.firewall_command) serverFirewallCommand.value = res.firewall_command
    if (checkBackend && res.backend) backendResult.value = res.backend
    if (checkDns && res.dns) dnsResult.value = res.dns
  } catch (err) {
    if (err?.name === 'AbortError' || err?.name === 'CanceledError' || err?.code === 'ERR_CANCELED') return
    if (checkBackend && myBackendSeq !== backendSeq) return
    if (checkDns && myDnsSeq !== dnsSeq) return
    requestError.value = t('serviceWizard.workbench.preflight.requestFailed')
  } finally {
    if (checkBackend && myBackendSeq === backendSeq) {
      backendLoading.value = false
      if (backendController === controller) backendController = null
    }
    if (checkDns && myDnsSeq === dnsSeq) {
      dnsLoading.value = false
      if (dnsController === controller) dnsController = null
    }
  }
}

const backendTone = computed(() => {
  const st = backendResult.value?.status
  if (st === 'reachable') return 'success'
  if (st === 'unreachable') return 'danger'
  if (st === 'unsupported') return 'info'
  return 'warning'
})

const backendIcon = computed(() => {
  if (backendTone.value === 'success') return 'i-ph-check-circle'
  if (backendTone.value === 'danger') return 'i-ph-x-circle'
  if (backendTone.value === 'info') return 'i-ph-info'
  return 'i-ph-warning-circle'
})

const backendHeadline = computed(() => {
  const r = backendResult.value
  if (!r) return ''
  const node = r.agent_name || r.agent_id || props.draft.entry_agent_id
  if (r.status === 'reachable') {
    if (props.draft.kind === 'port' && String(props.draft.protocol || '').toLowerCase() === 'tcp_udp') {
      return t('serviceWizard.workbench.preflight.backendReachableTcpUdp', { node, latency: r.latency_ms || 0 })
    }
    const http = r.http_status_code > 0 ? ` · HTTP ${r.http_status_code}` : ''
    return t('serviceWizard.workbench.preflight.backendReachable', { node, latency: r.latency_ms || 0, http })
  }
  const reason = formatPreflightBackendReason(r, t)
  if (r.status === 'unreachable') return t('serviceWizard.workbench.preflight.backendUnreachable', { node, reason })
  if (r.status === 'unsupported') return t('serviceWizard.workbench.preflight.backendUnsupported', { node, reason })
  return t('serviceWizard.workbench.preflight.backendUntested', { node, reason })
})

const dnsTone = computed(() => {
  const st = dnsResult.value?.status
  if (st === 'matched' || st === 'ip_literal') return 'success'
  if (st === 'mismatch' || st === 'unresolved') return 'warning'
  return 'info'
})

const dnsIcon = computed(() => {
  if (dnsTone.value === 'success') return 'i-ph-check-circle'
  if (dnsTone.value === 'warning') return 'i-ph-warning-circle'
  return 'i-ph-info'
})

const dnsHeadline = computed(() => {
  const r = dnsResult.value
  if (!r) return ''
  const resolved = (r.resolved_ips || []).join(', ')
  const expected = r.suggested_value || (r.expected_ips || []).join(', ')
  switch (r.status) {
    case 'matched':
      return t('serviceWizard.workbench.preflight.dnsMatched', { domain: r.domain })
    case 'mismatch':
      return t('serviceWizard.workbench.preflight.dnsMismatch', { domain: r.domain, resolved, expected })
    case 'unresolved':
      return t('serviceWizard.workbench.preflight.dnsUnresolved', { domain: r.domain })
    case 'entry_ip_unknown':
      return t('serviceWizard.workbench.preflight.dnsEntryIpUnknown', { domain: r.domain, resolved })
    case 'ip_literal':
      return t('serviceWizard.workbench.preflight.dnsIpLiteral')
    case 'timeout':
      return t('serviceWizard.workbench.preflight.dnsTimeout')
    case 'invalid_domain':
      return t('serviceWizard.workbench.preflight.dnsInvalidDomain')
    default:
      return r.message || r.error || ''
  }
})

const hasNonBlockingFailure = computed(() => (
  backendResult.value?.status === 'unreachable'
  || backendResult.value?.status === 'untested'
  || dnsResult.value?.status === 'mismatch'
  || dnsResult.value?.status === 'unresolved'
  || dnsResult.value?.status === 'timeout'
))
</script>

<style scoped>
.preflight {
  display: grid;
  gap: var(--space-2-5);
  padding: var(--space-3) var(--space-3-5);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  min-width: 0;
}

.preflight__bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.preflight__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
}

.preflight__caption {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.preflight__item {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2);
  padding: var(--space-2) var(--space-2-5);
  border-radius: var(--radius-md);
  font-size: var(--text-xs);
  line-height: 1.5;
  min-width: 0;
}

.preflight__item--success {
  background: var(--color-success-50);
  color: var(--color-success-text);
}

.preflight__item--danger {
  background: var(--color-danger-50);
  color: var(--color-danger-text);
}

.preflight__item--warning {
  background: var(--color-warning-50);
  color: var(--color-warning-text);
}

.preflight__item--info {
  background: var(--color-info-50);
  color: var(--color-info-text);
}

.preflight__icon {
  flex-shrink: 0;
  width: 0.95rem;
  height: 0.95rem;
  margin-top: 2px;
}

.preflight__body {
  display: grid;
  gap: var(--space-1);
  min-width: 0;
  flex: 1 1 auto;
}

.preflight__text {
  font-weight: var(--font-medium);
  overflow-wrap: anywhere;
}

.preflight__sub {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  overflow-wrap: anywhere;
}

.preflight__copy-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
}

.preflight__note {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.preflight__firewall {
  display: grid;
  gap: var(--space-1-5);
  padding-top: var(--space-2);
  border-top: 1px dashed var(--color-border-subtle);
  min-width: 0;
}

.preflight__firewall-head {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  color: var(--color-text-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
}
</style>
