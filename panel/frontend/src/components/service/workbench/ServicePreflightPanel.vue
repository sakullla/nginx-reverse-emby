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
          v-if="draft.kind === 'web' && canTestBackend"
          type="button"
          variant="secondary"
          size="sm"
          :loading="quickCheckLoading"
          :disabled="backendLoading || dnsLoading || (!hasBackendInput && !hasDomainInput) || (hasBackendInput && !validExpected)"
          data-testid="preflight-run-all-btn"
          @click="runQuickCheck"
        >
          <span class="i-ph-lightning" aria-hidden="true"></span>
          {{ quickCheckLoading ? label('quickChecking') : label('quickCheck') }}
        </BaseButton>

        <BaseButton
          v-if="canTestBackend"
          type="button"
          :variant="draft.kind === 'web' ? 'ghost' : 'secondary'"
          size="sm"
          :loading="backendLoading && !quickCheckActive"
          :disabled="backendLoading || !hasBackendInput || !validExpected"
          data-testid="preflight-test-backend-btn"
          @click="runPreflight({ checkBackend: true, checkDns: false })"
        >
          <span class="i-ph-plugs-connected" aria-hidden="true"></span>
          {{ backendLoading && !quickCheckActive ? t('serviceWizard.workbench.preflight.testingBackend') : label(targets.length > 1 ? 'testAll' : 'testBackend') }}
        </BaseButton>

        <BaseButton
          v-if="draft.kind === 'web'"
          type="button"
          :variant="canTestBackend ? 'ghost' : 'secondary'"
          size="sm"
          :loading="dnsLoading && !quickCheckActive"
          :disabled="dnsLoading || !hasDomainInput"
          data-testid="preflight-check-dns-btn"
          @click="runPreflight({ checkBackend: false, checkDns: true })"
        >
          <span class="i-ph-globe-hemisphere-west" aria-hidden="true"></span>
          {{ dnsLoading && !quickCheckActive ? t('serviceWizard.workbench.preflight.checkingDns') : t('serviceWizard.workbench.preflight.checkDns') }}
        </BaseButton>
      </div>
      <div class="preflight__meta">
        <button
          v-if="draft.kind === 'web' && canTestBackend && targets.length"
          type="button"
          class="preflight__options-toggle"
          :class="{ 'preflight__options-toggle--active': optionsOpen || Boolean(expected) }"
          :aria-expanded="optionsOpen ? 'true' : 'false'"
          data-testid="preflight-options-toggle"
          @click="optionsOpen = !optionsOpen"
        >
          <span class="i-ph-sliders-horizontal" aria-hidden="true"></span>
          <span>{{ optionsOpen ? label('optionsHide') : label('optionsToggle') }}</span>
          <span v-if="expected && !optionsOpen" class="preflight__expected-pill" :class="{ 'preflight__expected-pill--invalid': !validExpected }">
            HTTP {{ expected }}
          </span>
        </button>
        <span class="preflight__caption">{{ t('serviceWizard.workbench.preflight.title') }}</span>
      </div>
    </div>

    <div
      v-if="optionsOpen && draft.kind === 'web' && canTestBackend && targets.length"
      class="preflight__options"
      data-testid="preflight-options-panel"
    >
      <label class="preflight__expected">
        {{ label('expected') }}
        <input
          v-model.trim="expected"
          inputmode="numeric"
          maxlength="3"
          placeholder="200"
          :aria-invalid="!validExpected"
          data-testid="preflight-expected"
          @keydown.enter.prevent
        />
        <span :class="{ 'preflight__invalid': !validExpected }">
          {{ label(!validExpected ? 'invalidExpected' : expected ? 'expectedHint' : 'networkOnly') }}
        </span>
      </label>
    </div>

    <div v-if="requestError" class="preflight__item preflight__item--warning" role="status" data-testid="preflight-error">
      <span class="i-ph-warning-circle preflight__icon" aria-hidden="true"></span>
      <span>{{ requestError }}</span>
    </div>

    <p v-if="!canTestBackend" class="preflight__sub">
      {{ label(draft.kind === 'web' ? 'reasons.plugin_backend' : 'reasons.proxy_mode') }}
    </p>
    <template v-else-if="targets.length">
      <div v-if="results.length" class="preflight__results" role="status">
        <p v-if="targets.length > 1" class="preflight__sub" data-testid="preflight-coverage">
          <span>{{ label('coverage', coverage) }}</span>
          <span v-if="coverage.unverified">{{ label('unverifiedCount', coverage) }}</span>
          <span v-if="coverage.unsupported">{{ label('unsupportedCount', coverage) }}</span>
          <span v-if="expected && draft.kind === 'web'">{{ label('healthyCount', coverage) }}</span>
        </p>
        <div
          v-for="(target, index) in targets"
          :key="index"
          class="preflight__item"
          :class="`preflight__item--${backendTone(rows[index])}`"
          :data-testid="rows[index] ? 'preflight-backend-result' : 'preflight-unchecked'"
        >
          <span :class="backendIcon(rows[index])" class="preflight__icon" aria-hidden="true"></span>
          <div class="preflight__body">
            <span class="preflight__sub">
              #{{ index + 1 }} · {{ targetLabel(target) }}
              <template v-if="rows[index]?.checked_at"> · {{ formatServiceTimestamp(rows[index].checked_at, locale) }}</template>
            </span>
            <span class="preflight__text">{{ backendHeadline(rows[index]) }}</span>
            <span v-if="draft.protocol === 'tcp_udp' && draft.kind === 'port'" class="preflight__sub">{{ label('udpPending') }}</span>
            <details v-if="rows[index]?.tls_warning" class="preflight__tls-details" data-testid="preflight-tls-details">
              <summary class="preflight__sub">{{ label('tlsDetailToggle') }}</summary>
              <span class="preflight__sub">{{ rows[index].tls_warning }}</span>
            </details>
            <div v-if="targets.length > 1 || backendTone(rows[index]) !== 'success'" class="preflight__actions">
              <BaseButton
                type="button" variant="secondary" size="sm"
                :disabled="backendLoading || !validExpected"
                :aria-label="label('testOne', { index: index + 1 })"
                :data-testid="`preflight-test-${index}`"
                @click="runPreflight({ checkBackend: true, index })"
              >
                {{ label(rows[index] ? 'retryOne' : 'checkOne') }}
              </BaseButton>
              <BaseButton
                type="button" size="sm" variant="ghost"
                :data-testid="`preflight-locate-${index}`"
                @click="$emit('locate', `backends[${index}].${draft.kind === 'web' ? 'url' : 'host'}`)"
              >
                {{ label('locate') }}
              </BaseButton>
            </div>
          </div>
        </div>
        <p v-if="coverage.count" class="preflight__sub">{{ label('scope') }}</p>
      </div>
    </template>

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
import { formatServiceTimestamp } from '../list/servicePresenter.js'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  input: { type: Object, required: true },
  entryAgent: { type: Object, default: null }
})

defineEmits(['locate'])

const { t, locale } = useI18n()
function label(key, params) {
  return t(`serviceWizard.workbench.preflight.${key}`, params)
}

const backendLoading = ref(false)
const dnsLoading = ref(false)
const quickCheckActive = ref(false)
const optionsOpen = ref(false)
const expected = ref('')
const quickCheckLoading = computed(() => quickCheckActive.value && (backendLoading.value || dnsLoading.value))
const validExpected = computed(() => props.draft.kind !== 'web' || !expected.value || /^[1-5][0-9]{2}$/.test(expected.value))
const rows = ref([])
const results = computed(() => rows.value.filter(Boolean))
// Preserve empty draft rows so the result and locate action match their inputs.
const targets = computed(() => {
  if (!canTestBackend.value) return []
  return props.draft.kind === 'web'
    ? (props.draft.web_backends || []).map(item => ({ url: String(item.url || '').trim() }))
    : (props.draft.port_backends || []).map(item => ({ host: String(item.host || '').trim(), port: Number(item.port) || 0 }))
})
const coverage = computed(() => {
  const total = targets.value.length
  const unsupported = results.value.filter(r => r.status === 'unsupported').length
  // Older control planes marked every returned row as checked, even when
  // validation failed or the node was offline.
  const checked = results.value.filter(r => r.checked && (
    r.status === 'reachable' || r.status === 'unreachable' || (r.status === 'untested' && r.reason_code === 'timeout')
  ))
  return {
    count: checked.length,
    total,
    unsupported,
    unverified: total - unsupported - checked.length,
    responses: checked.filter(r => r.reachable).length,
    timeouts: checked.filter(r => r.reason_code === 'timeout').length,
    healthy: checked.filter(r => r.healthy === true).length
  }
})
const dnsResult = ref(null)
const serverFirewallCommand = ref('')
const serverEntryPlatform = ref('')
const requestError = ref('')

let backendSeq = 0
let dnsSeq = 0
let quickCheckSeq = 0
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
  quickCheckSeq += 1
  quickCheckActive.value = false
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
  !canTestBackend.value || hasBackendInput.value || results.value.length > 0 || hasDomainInput.value || Boolean(dnsResult.value) || Boolean(firewallCommand.value)
))

// Invalidate backend preflight immediately when backend target or target node changes.
const backendKey = computed(() => JSON.stringify([
  props.input?.kind,
  props.input?.entry_agent_id,
  props.input?.service_agent_id,
  props.input?.routing,
  expected.value,
  targets.value,
  props.input?.entry?.protocol,
  props.input?.entry?.listen_mode,
  props.input?.backends
]))

watch(backendKey, () => {
  backendSeq += 1
  abortControllerRef(backendController)
  backendController = null
  backendLoading.value = false
  if (!dnsLoading.value) quickCheckActive.value = false
  rows.value = []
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
  if (!backendLoading.value) quickCheckActive.value = false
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

async function runQuickCheck() {
  const checkBackend = canTestBackend.value && hasBackendInput.value
  const checkDns = props.draft.kind === 'web' && hasDomainInput.value
  if (!checkBackend && !checkDns) return
  const seq = ++quickCheckSeq
  quickCheckActive.value = true
  try {
    await runPreflight({ checkBackend, checkDns })
  } finally {
    if (seq === quickCheckSeq) quickCheckActive.value = false
  }
}

async function runPreflight({ checkBackend = false, checkDns = false, index = null } = {}) {
  requestError.value = ''
  const controller = typeof AbortController !== 'undefined' ? new AbortController() : null
  let myBackendSeq = backendSeq
  let myDnsSeq = dnsSeq

  if (checkBackend) {
    abortControllerRef(backendController)
    backendController = controller
    myBackendSeq = ++backendSeq
    backendLoading.value = true
    if (index === null) rows.value = []
    else rows.value[index] = null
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
        backends: checkBackend ? targets.value : [],
        ...(index === null ? {} : { backend_index: index }),
        ...(checkBackend && props.draft.kind === 'web' && expected.value ? { expected_http_status: Number(expected.value) } : {}),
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
    if (checkBackend) {
      const received = res.backends?.length ? res.backends : (res.backend ? [res.backend] : [])
      for (const row of received) {
        const slot = row.index ?? 0
        if ((index === null || slot === index) && slot >= 0 && slot < targets.value.length) rows.value[slot] = row
      }
      if (!received.length || (index !== null && !rows.value[index])) requestError.value = label('requestFailed')
    }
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

function targetLabel(target) {
  if (target.url) {
    try {
      const url = new URL(target.url)
      return url.origin + url.pathname
    } catch { return label('reasons.invalid_target') }
  }
  const host = target.host || ''
  return host ? `${host.includes(':') && !host.startsWith('[') ? '[' + host + ']' : host}:${target.port || '—'}` : '—'
}

function backendTone(row) {
  if (!row || row.status === 'unsupported') return 'info'
  if (row.status === 'unreachable' || row.healthy === false) return 'danger'
  if (row.status !== 'reachable' || (row.http_status_code >= 400 && row.healthy !== true)) return 'warning'
  return 'success'
}

function backendIcon(row) {
  return {
    success: 'i-ph-check-circle',
    danger: 'i-ph-x-circle',
    info: 'i-ph-info',
    warning: 'i-ph-warning-circle'
  }[backendTone(row)]
}

function backendHeadline(r) {
  if (!r) return label('unchecked')
  const node = r.agent_name || r.agent_id || props.draft.entry_agent_id
  if (r.status === 'reachable') {
    const latency = r.latency_ms || r.elapsed_ms || 0
    if (r.mode === 'tcp') return label('tcpConnected', { node, latency })
    const http = r.http_status_code > 0 ? ` · HTTP ${r.http_status_code}` : ''
    const facts = [label('backendReachable', { node, latency, http })]
    if (r.http_status_code === 401) facts.push(label('authentication'))
    if (typeof r.healthy === 'boolean') facts.push(label(r.healthy ? 'expectedMatch' : 'expectedMismatch'))
    return facts.join(' · ')
  }
  const reason = formatPreflightBackendReason(r, t)
  const elapsed = r.latency_ms || r.elapsed_ms
  const latency = elapsed ? ` · ${elapsed}ms` : ''
  const key = r.status === 'unreachable' ? 'backendUnreachable' : r.status === 'unsupported' ? 'backendUnsupported' : 'backendUntested'
  return label(key, { node, reason }) + latency
}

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
  results.value.some(row => ['warning', 'danger'].includes(backendTone(row)))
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

.preflight__results {
  display: grid;
  gap: var(--space-2);
  min-width: 0;
}

.preflight__expected {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  align-items: center;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.preflight__expected input {
  width: 5ch;
  box-sizing: content-box;
  padding: var(--space-1) var(--space-2);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  color: var(--color-text-primary);
}

.preflight__invalid {
  color: var(--color-danger-text);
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
  gap: var(--space-1-5);
}

.preflight__meta {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
}

.preflight__options-toggle {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  padding: 2px var(--space-2);
  border: 1px solid transparent;
  border-radius: var(--radius-full);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default), background-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.preflight__options-toggle:hover {
  border-color: var(--color-border-default);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
}

.preflight__options-toggle--active {
  border-color: color-mix(in srgb, var(--color-primary) 35%, var(--color-border-default));
  background: var(--color-bg-surface);
  color: var(--color-primary);
}

.preflight__options-toggle:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.preflight__expected-pill {
  padding: 0 var(--space-1-5);
  border-radius: var(--radius-full);
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-family: var(--font-mono);
  font-size: 0.6875rem;
}

.preflight__expected-pill--invalid {
  background: var(--color-danger-50);
  color: var(--color-danger-text);
}

.preflight__options {
  padding-top: var(--space-2);
  border-top: 1px dashed var(--color-border-subtle);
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
