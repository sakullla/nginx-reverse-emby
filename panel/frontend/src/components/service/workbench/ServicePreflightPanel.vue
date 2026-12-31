<template>
  <section
    ref="panelRef"
    class="preflight"
    :class="{ 'preflight--port': draft.kind === 'port' }"
    :aria-label="t('serviceWizard.workbench.preflight.title')"
    data-testid="service-preflight-panel"
  >
    <h3 class="preflight__title">
      <span class="i-ph-pulse" aria-hidden="true"></span>
      {{ t('serviceWizard.workbench.preflight.title') }}
    </h3>
    <p v-if="!canTestBackend && draft.kind === 'port'" class="preflight__sub" data-testid="preflight-proxy-scope">
      {{ label('proxyScope') }}
      <span v-if="isLoopbackHost(draft.listen_host)">{{ label('localOnly') }}</span>
    </p>
    <p v-else-if="!hasDomainInput && !hasBackendInput && !hasSkipped && (!routeInfo || routeInfo.nodes.length === 1)" class="preflight__sub">
      {{ label('missingTarget') }}
    </p>
    <div v-if="hasDomainInput || eligibleTargets.length" class="preflight__scope" data-testid="preflight-scope">
      <p v-if="hasDomainInput" class="preflight__sub">
        {{ label('dnsScope', { domain: domain.host, node: routeInfo?.entry || entryAgent?.name || input.entry_agent_id }) }}
      </p>
      <template v-if="eligibleTargets.length">
        <label v-if="routeInfo?.nodes.length > 1" class="preflight__choose">
          {{ label('probeNode') }}
          <select v-model="chosenNode" data-testid="preflight-node">
            <option value="">{{ label('chooseNode') }}</option>
            <option v-for="node in routeInfo.nodes" :key="node.id" :value="node.id">{{ node.name }}</option>
          </select>
        </label>
        <p v-if="probeNode && hasBackendInput" class="preflight__sub">
          {{ label('backendScope', { node: probeNode.name }) }}
          <span v-if="routeInfo?.viaRelay">{{ label('relayScope') }}</span>
          <span v-if="input.egress_profile_id">{{ label('egressScope') }}</span>
        </p>
        <div v-else-if="routeInfo && !routeInfo.nodes.length" class="preflight__actions">
          <span class="preflight__sub">{{ t('serviceWizard.guide.unknownDial') }}</span>
          <BaseButton
            variant="ghost"
            size="sm"
            data-testid="preflight-locate-route"
            @click="$emit('locate', 'routing.relay_layers')"
          >{{ label('editRoute') }}</BaseButton>
        </div>
        <ol v-if="backendLoading && retryIndex === null" role="status" class="preflight__testing">
          <li v-for="{ index, target } in eligibleTargets" :key="index" :value="index + 1">{{ targetLabel(target) }}</li>
        </ol>
      </template>
    </div>
    <div v-if="hasQuickCheck" class="preflight__bar">
      <BaseButton
        type="button"
        variant="secondary"
        size="sm"
        :loading="quickCheckLoading"
        :disabled="backendLoading || dnsLoading || (!hasBackendInput && !hasDomainInput) || (hasBackendInput && !validExpected)"
        data-testid="preflight-run-all-btn"
        @click="runQuickCheck"
      >
        {{ quickCheckLoading ? label('quickChecking') : label(!hasBackendInput && hasDomainInput ? 'quickDnsOnly' : 'quickCheck') }}
      </BaseButton>
      <button
        type="button"
        class="preflight__options-toggle"
        :class="{ 'preflight__options-toggle--active': optionsOpen || Boolean(expected) }"
        :aria-expanded="optionsOpen"
        data-testid="preflight-options-toggle"
        @click="optionsOpen = !optionsOpen"
      >
        <span>{{ optionsOpen ? label('optionsHide') : label('optionsToggle') }}</span>
        <span v-if="expected && !optionsOpen" :class="{ 'preflight__invalid': !validExpected }">
          HTTP {{ expected }}
        </span>
      </button>
    </div>

    <!-- The separate checks; shown directly when there is only one. -->
    <div v-if="hasQuickCheck ? optionsOpen : canTestBackend || draft.kind === 'web'" class="preflight__options" data-testid="preflight-options-panel">
      <label v-if="hasQuickCheck" class="preflight__expected">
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
      <div class="preflight__actions">
        <BaseButton
          v-if="canTestBackend"
          type="button"
          variant="secondary"
          size="sm"
          :loading="backendLoading && !quickCheckActive"
          :disabled="backendLoading || !hasBackendInput || !validExpected"
          data-testid="preflight-test-backend-btn"
          @click="runPreflight({ checkBackend: true, checkDns: false })"
        >
          {{ backendLoading && !quickCheckActive ? label('testingBackend') : backendAction }}
        </BaseButton>
        <BaseButton
          v-if="draft.kind === 'web'"
          type="button"
          variant="secondary"
          size="sm"
          :loading="dnsLoading && !quickCheckActive"
          :disabled="dnsLoading || !hasDomainInput"
          data-testid="preflight-check-dns-btn"
          @click="runPreflight({ checkBackend: false, checkDns: true })"
        >
          {{ dnsLoading && !quickCheckActive ? t('serviceWizard.workbench.preflight.checkingDns') : t('serviceWizard.workbench.preflight.checkDns') }}
        </BaseButton>
      </div>
    </div>

    <div v-if="requestError" ref="errorRef" class="preflight__item preflight__item--warning" role="status" data-testid="preflight-error">
      <span class="i-ph-warning-circle preflight__icon" aria-hidden="true"></span>
      <span>{{ requestError }}</span>
    </div>

    <template v-if="canTestBackend && targets.length">
      <div v-if="results.length || hasSkipped || retryIndex !== null" ref="resultsRef" class="preflight__results" role="status">
        <p v-if="targets.length > 1 && (!backendLoading || retryIndex !== null)" class="preflight__sub" data-testid="preflight-coverage">
          <span>{{ label('coverage', coverage) }}</span>
          <span v-if="coverage.unverified">{{ label('unverifiedCount', coverage) }}</span>
          <span v-if="coverage.unsupported">{{ label('unsupportedCount', coverage) }}</span>
          <span v-if="expected && draft.kind === 'web'">{{ label('healthyCount', coverage) }}</span>
        </p>
        <div
          v-for="{ index, target, field, issue } in visibleTargets"
          :key="index"
          class="preflight__item"
          :class="`preflight__item--${backendTone(rows[index])}`"
          :data-testid="rows[index] ? 'preflight-backend-result' : 'preflight-unchecked'"
        >
          <span :class="backendIcon(rows[index])" class="preflight__icon" aria-hidden="true"></span>
          <div class="preflight__body">
            <span class="preflight__sub">
              #{{ index + 1 }} · {{ targetLabel(target, issue) }}
              <template v-if="rows[index]?.checked_at"> · {{ formatServiceTimestamp(rows[index].checked_at, locale) }}</template>
            </span>
            <span v-if="issue" class="preflight__text">{{ label(issue) }}</span>
            <span v-else class="preflight__text">{{ retryIndex === index ? label('testingBackend') : backendHeadline(rows[index]) }}</span>
            <span v-if="!issue && draft.protocol === 'tcp_udp' && draft.kind === 'port'" class="preflight__sub">{{ label('udpPending') }}</span>
            <details v-if="rows[index]?.tls_warning" class="preflight__tls-details" data-testid="preflight-tls-details">
              <summary class="preflight__sub">{{ label('tlsDetailToggle') }}</summary>
              <span class="preflight__sub">{{ rows[index].tls_warning }}</span>
            </details>
            <div v-if="targets.length > 1 || backendTone(rows[index]) !== 'success'" class="preflight__actions">
              <BaseButton
                v-if="!issue"
                type="button" variant="secondary" size="sm"
                :disabled="backendLoading || !hasBackendInput || !validExpected"
                :aria-label="label('testOne', { index: index + 1 })"
                :data-testid="`preflight-test-${index}`"
                @click="runPreflight({ checkBackend: true, index })"
              >
                {{ label(rows[index] ? 'retryOne' : 'checkOne') }}
              </BaseButton>
              <BaseButton
                type="button" size="sm" variant="ghost"
                :aria-label="`${label(issue ? 'fixTarget' : 'locate')} #${index + 1}`"
                :data-testid="`preflight-locate-${index}`"
                @click="$emit('locate', `backends[${index}].${field}`)"
              >
                {{ label(issue ? 'fixTarget' : 'locate') }}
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
      ref="dnsRef"
      class="preflight__item"
      :class="`preflight__item--${dnsTone}`"
      role="status"
      data-testid="preflight-dns-result"
    >
      <span :class="dnsIcon" class="preflight__icon" aria-hidden="true"></span>
      <div class="preflight__body">
        <span class="preflight__text">{{ dnsHeadline }}</span>
        <BaseButton
          v-if="dnsTone !== 'success'"
          variant="ghost"
          size="sm"
          data-testid="preflight-locate-domain"
          @click="$emit('locate', 'entry.frontend_url')"
        >
          {{ label('editDomain') }}
        </BaseButton>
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
    <details
      v-if="firewallCommand"
      class="preflight__firewall"
      data-testid="preflight-firewall-hint"
    >
      <summary class="preflight__firewall-head">
        <span class="i-ph-shield-check preflight__icon" aria-hidden="true"></span>
        {{ firewallTitle }}
        <span class="i-ph-caret-down" aria-hidden="true"></span>
      </summary>
      <p class="preflight__sub">{{ t('serviceWizard.workbench.preflight.firewallDesc') }}</p>
      <CopyField
        :value="firewallCommand"
        :label="firewallTitle"
        mono
        data-testid="preflight-firewall-command"
      />
    </details>
  </section>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { BaseButton, CopyField } from '../../base'
import * as panelApi from '../../../api'
import { isLoopbackHost } from '../serviceHosts.js'
import {
  isValidPort, normalizeWebBackendUrl, parseWebAddress, parseWebClientAddress, portBackendHostIssue, portTarget
} from '../fields/serviceAddress'
import { formatPreflightBackendReason } from '../serviceBackendMessages.js'
import { formatServiceTimestamp } from '../list/servicePresenter.js'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  input: { type: Object, required: true },
  entryAgent: { type: Object, default: null },
  routeInfo: { type: Object, default: null }
})

const emit = defineEmits(['locate', 'checked'])
const panelRef = ref(null)
const errorRef = ref(null)
const resultsRef = ref(null)
const dnsRef = ref(null)

const { t, locale } = useI18n()
function label(key, params) {
  return t(`serviceWizard.workbench.preflight.${key}`, params)
}

const backendLoading = ref(false)
const retryIndex = ref(null)
const dnsLoading = ref(false)
const quickCheckActive = ref(false)
const optionsOpen = ref(false)
const expected = ref('')
const quickCheckLoading = computed(() => quickCheckActive.value && (backendLoading.value || dnsLoading.value))
const validExpected = computed(() => props.draft.kind !== 'web' || !expected.value || /^[1-5][0-9]{2}$/.test(expected.value))
const rows = ref([])
const results = computed(() => rows.value.filter(Boolean))
const chosenNode = ref('')
const probeNode = computed(() => {
  const nodes = props.routeInfo?.nodes
  if (!nodes) {
    const id = props.input.service_agent_id || props.input.entry_agent_id
    return { id, name: props.entryAgent?.id === id ? props.entryAgent.name || id : id }
  }
  return nodes.length === 1 ? nodes[0] : nodes.find(node => node.id === chosenNode.value)
})
// The server numbers only the submitted targets. Keep the original draft
// index alongside each one for loading, results, retries and field focus.
const targets = computed(() => {
  if (!canTestBackend.value) return []
  if (props.draft.kind === 'web') {
    return (props.draft.web_backends || []).map((item, index) => {
      const url = normalizeWebBackendUrl(item?.url)
      const parsed = parseWebAddress(url)
      const issue = !parsed ? 'skippedTarget' : parsed.unspecifiedHost ? 'skippedBinding' : ''
      return { index, target: { url }, field: 'url', issue }
    })
  }
  return (props.draft.port_backends || []).map((item, index) => {
    const parsed = portTarget(item)
    const hostIssue = portBackendHostIssue(parsed)
    const port = isValidPort(parsed.port) ? Number(parsed.port) : 0
    const field = !hostIssue && !port ? 'port' : 'host'
    const issue = hostIssue === 'unspecifiedPortBackend' ? 'skippedBinding' : (hostIssue || !port) ? 'skippedTarget' : ''
    return { index, target: { host: parsed.host, port }, field, issue }
  })
})
const eligibleTargets = computed(() => targets.value.filter(item => !item.issue))
const hasSkipped = computed(() => eligibleTargets.value.length < targets.value.length)
const visibleTargets = computed(() => backendLoading.value && retryIndex.value === null
  ? targets.value.filter(item => item.issue)
  : targets.value)
const backendAction = computed(() => hasSkipped.value && eligibleTargets.value.length
  ? label('testEligible', { count: eligibleTargets.value.length })
  : label(targets.value.length > 1 && !hasSkipped.value ? 'testAll' : 'testBackend'))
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

// A website has two checks, which "quick check" runs together.
const hasQuickCheck = computed(() => props.draft.kind === 'web' && canTestBackend.value)

const hasBackendInput = computed(() => Boolean(props.draft.entry_agent_id && probeNode.value && eligibleTargets.value.length))

const domain = computed(() => props.draft.kind === 'web' && parseWebClientAddress(props.draft.frontend_protocol + props.draft.frontend_host))
const hasDomainInput = computed(() => (
  Boolean(props.draft.entry_agent_id && domain.value)
))

const entryPlatform = computed(() => (
  serverEntryPlatform.value
  || props.entryAgent?.platform
  || (props.entryAgent?.runtime_package_platform ? `${props.entryAgent.runtime_package_platform}/${props.entryAgent.runtime_package_arch || 'amd64'}` : '')
))

const entryIsWindows = computed(() => String(entryPlatform.value || '').toLowerCase().startsWith('windows'))
const firewallTitle = computed(() => label(entryIsWindows.value ? 'firewallTitleWindows' : 'firewallTitleLinux'))

const localPortFirewallCommand = computed(() => {
  if (props.draft.kind !== 'port') return ''
  const start = Number(props.draft.listen_port)
  if (!Number.isInteger(start) || start < 1 || start > 65535) return ''
  const range = props.draft.listen_mode === 'tcp' && props.draft.port_range_enabled
  const end = range ? Number(props.draft.listen_port_end) : 0
  if (range && (!Number.isInteger(end) || end <= start || end > 65535)) return ''
  const ports = end ? `${start}-${end}` : String(start)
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

const firewallCommand = computed(() => {
  if (props.draft.kind === 'port' && (isLoopbackHost(props.draft.listen_host) || !localPortFirewallCommand.value)) return ''
  return serverFirewallCommand.value || localPortFirewallCommand.value
})

// Invalidate backend preflight immediately when backend target or target node changes.
const backendKey = computed(() => JSON.stringify([
  props.input?.kind,
  props.input?.entry_agent_id,
  props.input?.service_agent_id,
  probeNode.value?.id,
  props.input?.egress_profile_id,
  props.input?.routing,
  props.draft.relay_layers,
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
  retryIndex.value = null
  if (!dnsLoading.value) quickCheckActive.value = false
  rows.value = []
  requestError.value = ''
})

// Invalidate DNS preflight immediately when domain or entry node changes.
const dnsKey = computed(() => JSON.stringify([
  props.input?.kind,
  props.input?.entry_agent_id,
  props.draft.frontend_host,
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
  props.draft.port_range_enabled,
  props.draft.listen_host,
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
  if (backendLoading.value || dnsLoading.value || (hasBackendInput.value && !validExpected.value)) return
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
  if ((checkBackend && (!hasBackendInput.value || !validExpected.value)) || (checkDns && !hasDomainInput.value)) return
  const submitted = checkBackend ? eligibleTargets.value : []
  const slot = index === null ? null : submitted.findIndex(item => item.index === index)
  if (slot === -1) return
  const scroller = panelRef.value?.closest('.drawer__body, .content')
  const origin = scroller?.scrollTop ?? 0
  requestError.value = ''
  const entryAtRequest = firewallKey.value
  const controller = typeof AbortController !== 'undefined' ? new AbortController() : null
  let myBackendSeq = backendSeq
  let myDnsSeq = dnsSeq

  if (checkBackend) {
    abortControllerRef(backendController)
    backendController = controller
    myBackendSeq = ++backendSeq
    backendLoading.value = true
    retryIndex.value = index
    if (index === null) rows.value = []
    else rows.value[index] = null
  }
  if (checkDns) {
    abortControllerRef(dnsController)
    dnsController = controller
    myDnsSeq = ++dnsSeq
    dnsLoading.value = true
    dnsResult.value = null
  }

  try {
    const preflightFn = typeof panelApi.preflightService === 'function' ? panelApi.preflightService : null
    if (!preflightFn) throw new Error('preflight unavailable')
    const res = await preflightFn(
      {
        kind: props.input.kind,
        entry_agent_id: props.input.entry_agent_id,
        // A saved auto route can dial directly from the entry. Probe from
        // the displayed node without changing the draft or its routing mode.
        service_agent_id: checkBackend ? probeNode.value.id : props.input.service_agent_id || '',
        entry: checkEntry(),
        backends: submitted.map(item => item.target),
        ...(slot === null ? {} : { backend_index: slot }),
        ...(checkBackend && props.draft.kind === 'web' && expected.value ? { expected_http_status: Number(expected.value) } : {}),
        routing: props.input.routing || {},
        check_backend: checkBackend,
        check_dns: checkDns
      },
      { signal: controller?.signal }
    )
    if (checkBackend && myBackendSeq !== backendSeq) return
    if (checkDns && myDnsSeq !== dnsSeq) return
    // The public port can change while the independent backend probe is running.
    if (entryAtRequest === firewallKey.value) {
      serverEntryPlatform.value = res.entry_agent_platform || ''
      serverFirewallCommand.value = res.firewall_command || ''
    }
    if (checkBackend) {
      const received = res.backends?.length ? res.backends : (res.backend ? [res.backend] : [])
      for (const row of received) {
        const position = row.index ?? 0
        const item = Number.isInteger(position) && submitted[position]
        if (item && (slot === null || position === slot)) rows.value[item.index] = row
      }
      if (index === null ? !results.value.length : !rows.value[index]) requestError.value = label('requestFailed')
    }
    if (checkDns) {
      if (res.dns) dnsResult.value = res.dns
      else requestError.value = label('dnsUnavailable')
    }
  } catch (err) {
    if (err?.name === 'AbortError' || err?.name === 'CanceledError' || err?.code === 'ERR_CANCELED') return
    if (checkBackend && myBackendSeq !== backendSeq) return
    if (checkDns && myDnsSeq !== dnsSeq) return
    requestError.value = t('serviceWizard.workbench.preflight.requestFailed')
  } finally {
    if (checkBackend && myBackendSeq === backendSeq) {
      backendLoading.value = false
      retryIndex.value = null
      if (backendController === controller) backendController = null
    }
    if (checkDns && myDnsSeq === dnsSeq) {
      dnsLoading.value = false
      if (dnsController === controller) dnsController = null
    }
  }

  // A retry for an individual target already has its result in view.
  if (index !== null) return
  await nextTick()
  const panel = panelRef.value
  const result = errorRef.value || (checkBackend && resultsRef.value) || (checkDns && dnsRef.value)
  // Focus hints can collapse above the panel during a check. Distinguish
  // that layout shift from a user scrolling away from the results.
  if (!panel || !result || Math.abs((scroller?.scrollTop ?? 0) - origin) > 4) return
  if (document.activeElement !== document.body && !panel.parentElement?.contains(document.activeElement)) return
  emit('checked', result)
}

function checkEntry() {
  const entry = { ...props.input.entry }
  delete entry.proxy_entry_auth
  if (props.draft.kind === 'web' && !hasDomainInput.value) delete entry.frontend_url
  return entry
}

defineExpose({ runQuickCheck })

function targetLabel(target, issue) {
  if (issue === 'skippedTarget') return '—'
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
  if (row.reason_code === 'timeout') return 'warning'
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
  const node = r.agent_name || r.agent_id || probeNode.value?.name || props.draft.entry_agent_id
  if (r.status === 'reachable') {
    const latency = r.latency_ms || r.elapsed_ms || 0
    if (r.mode === 'tcp') return label('tcpConnected', { node, latency })
    const http = r.http_status_code > 0 ? ` · HTTP ${r.http_status_code}` : ''
    const responseOnly = r.http_status_code >= 400 || r.healthy === false
    const facts = [label(responseOnly ? 'backendResponse' : 'backendReachable', { node, latency, http })]
    if (r.http_status_code === 401) facts.push(label('authentication'))
    if (typeof r.healthy === 'boolean') facts.push(label(r.healthy ? 'expectedMatch' : 'expectedMismatch'))
    return facts.join(' · ')
  }
  const reason = formatPreflightBackendReason(r, t)
  const elapsed = r.latency_ms || r.elapsed_ms
  const latency = elapsed ? ` · ${elapsed}ms` : ''
  const key = r.status === 'unreachable' && r.reason_code !== 'timeout'
    ? 'backendUnreachable' : r.status === 'unsupported' ? 'backendUnsupported' : 'backendUntested'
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
  grid-template-columns: minmax(0, 1fr);
  min-width: 0;
}

.preflight__title {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  margin: 0;
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
  font-size: var(--text-sm);
}

.preflight__scope {
  display: grid;
  gap: var(--space-1);
  min-width: 0;
}

.preflight__choose {
  display: grid;
  gap: var(--space-1);
  font-size: var(--text-sm);
  color: var(--color-text-primary);
}

.preflight__choose select {
  width: 100%;
  min-height: 2.75rem;
  padding-inline: var(--space-2);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-control);
  border-radius: var(--radius-control);
  color: inherit;
}

.preflight__testing {
  padding-inline-start: var(--space-5);
  margin: 0;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  overflow-wrap: anywhere;
}

.preflight__title span {
  color: var(--color-primary);
  font-size: 1rem;
}

@container workbench-page (width >= 59rem) {
  .preflight {
    padding: var(--space-3-5);
    border: 1px solid var(--color-border-default);
    border-radius: var(--radius-lg);
  }

  .preflight__title {
    display: flex;
    width: 100%;
  }
}

.preflight--port:has(> .preflight__firewall:nth-child(3):not([open])) {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  align-items: center;
}

.preflight__options {
  display: grid;
  gap: var(--space-2);
  min-width: 0;
}

/* Proxy mode has no backend to check. */
.preflight__options:has(> .preflight__actions:only-child:empty) {
  display: none;
}

.preflight__results {
  display: grid;
  min-width: 0;
}

.preflight__results > .preflight__item + .preflight__item {
  border-top: 1px solid var(--color-border-subtle);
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
  border: 1px solid var(--color-border-control);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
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

.preflight__options-toggle,
.preflight__firewall-head {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  background: transparent;
  border: 0;
  padding: 0;
  min-height: var(--control-height-sm);
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
}

.preflight__options-toggle:hover,
.preflight__options-toggle--active,
.preflight__firewall-head:hover,
.preflight__firewall[open] .preflight__firewall-head {
  color: var(--color-primary);
}

.preflight__options-toggle:focus-visible,
.preflight__firewall-head:focus-visible {
  outline: 2px solid var(--color-focus-ring);
  outline-offset: 2px;
  border-radius: var(--radius-sm);
}

.preflight__item {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2);
  padding-block: var(--space-2);
  font-size: var(--text-xs);
  line-height: 1.5;
  min-width: 0;
}

.preflight__item--success {
  color: var(--color-success-text);
}

.preflight__item--danger {
  color: var(--color-danger-text);
}

.preflight__item--warning {
  color: var(--color-warning-text);
}

.preflight__item--info {
  color: var(--color-text-secondary);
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
  min-width: 0;
}

.preflight__firewall-head::-webkit-details-marker { display: none; }
.preflight__firewall[open] .i-ph-caret-down { transform: rotate(180deg); }
.preflight__firewall p { margin: var(--space-1) 0 var(--space-2); }
.preflight__firewall :deep(.copy-field) {
  padding-block: var(--space-1-5);
  border: 0;
}
.preflight__firewall :deep(.copy-field__value) {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

@media (max-width: 640px) {
  .preflight :deep(.btn),
  .preflight__options-toggle,
  .preflight__firewall-head,
  .preflight__expected input {
    min-height: 2.75rem;
  }
  .preflight__expected input {
    box-sizing: border-box;
    width: 7ch;
    font-size: 1rem;
  }
}
</style>
