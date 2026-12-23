<template>
  <BaseModal
    :model-value="modelValue"
    :title="t('agents.join.title')"
    :subtitle="t('agents.join.subtitle')"
    size="lg"
    :close-on-click-modal="true"
    data-test="agents-join-modal"
    @update:model-value="onModalChange"
  >
    <div class="join-modal" data-testid="agents-join-body">
      <ol class="join-rail" :aria-label="t('agents.join.railAria')" data-testid="agents-join-rail">
        <li
          v-for="(step, idx) in railSteps"
          :key="step.id"
          class="join-rail__step"
          :class="{
            'join-rail__step--active': activeRailIndex === idx,
            'join-rail__step--done': activeRailIndex > idx,
          }"
        >
          <span class="join-rail__num" aria-hidden="true">
            <span v-if="activeRailIndex > idx" class="i-ph-check-bold"></span>
            <template v-else>{{ idx + 1 }}</template>
          </span>
          <span class="join-rail__label">{{ step.label }}</span>
        </li>
      </ol>

      <BeginnerTip
        compact
        tone="info"
        icon="i-ph-shield-check"
        :title="t('agents.join.outboundTipTitle')"
        :description="t('agents.join.outboundTipDesc')"
        data-testid="agents-join-outbound-tip"
      />

      <div class="join-platforms" role="tablist" :aria-label="t('agents.join.platformLabel')">
        <button
          v-for="p in platforms"
          :key="p.id"
          type="button"
          class="join-platform"
          :class="{ 'join-platform--active': selectedPlatform === p.id }"
          role="tab"
          :aria-selected="selectedPlatform === p.id ? 'true' : 'false'"
          :data-testid="`agents-join-platform-${p.id}`"
          @click="selectPlatform(p.id)"
        >
          <span :class="p.icon" aria-hidden="true"></span>
          <span>{{ p.label }}</span>
        </button>
      </div>

      <!-- Online detection success handoff -->
      <BaseCallout
        v-if="joinedNode"
        tone="success"
        live
        :title="t('agents.join.onlineSuccessTitle', { name: joinedNode.name || joinedNode.id })"
        data-testid="agents-join-online-success"
      >
        <p class="join-callout-text">{{ t('agents.join.onlineSuccessDesc', { name: joinedNode.name || joinedNode.id }) }}</p>
        <template #actions>
          <BaseButton
            variant="primary"
            size="sm"
            data-testid="agents-join-publish-btn"
            @click="publishWithJoinedNode"
          >
            {{ t('agents.join.publishWithNode') }}
          </BaseButton>
          <BaseButton
            variant="secondary"
            size="sm"
            data-testid="agents-join-view-node-btn"
            @click="viewJoinedNode"
          >
            {{ t('agents.join.viewNodeDetail') }}
          </BaseButton>
        </template>
      </BaseCallout>

      <!-- Live waiting banner after command is copied -->
      <div
        v-else-if="waitingForNode"
        class="join-waiting"
        role="status"
        aria-live="polite"
        data-testid="agents-join-waiting"
      >
        <span class="join-waiting__spinner" aria-hidden="true"></span>
        <div class="join-waiting__copy">
          <strong>{{ t('agents.join.waitingTitle') }}</strong>
          <span>{{ t('agents.join.waitingDesc') }}</span>
        </div>
        <BaseButton variant="ghost" size="sm" data-testid="agents-join-stop-waiting" @click="stopWaiting">
          {{ t('agents.join.stopWaiting') }}
        </BaseButton>
      </div>

      <section class="join-section">
        <div class="join-section__head">
          <h3 class="join-section__label">{{ t('agents.join.commandLabel') }}</h3>
        </div>
        <div v-if="canCopy" class="join-command-wrap" data-testid="agents-join-command">
          <CommandSnippet
            :command="displayCommand"
            :label="commandSnippetLabel"
            :prompt="platformPrompt"
            wrap
            @copied="onSnippetCopied"
            @error="onSnippetError"
          />
        </div>
        <div
          v-else
          class="join-command-card"
          :class="{
            'join-command-card--loading': commandState === 'loading',
            'join-command-card--unavailable': commandState === 'unavailable',
          }"
          data-testid="agents-join-command"
        >
          <code class="join-command-line">{{ displayCommand }}</code>
        </div>
        <p v-if="localBootstrap" class="join-section__hint">{{ t('agents.join.localBootstrapHint') }}</p>

        <!-- Windows Firewall flag option -->
        <label
          v-if="selectedPlatform === 'windows'"
          class="join-firewall-toggle"
          data-testid="agents-join-windows-firewall"
        >
          <input
            v-model="windowsConfigureFirewall"
            type="checkbox"
            class="join-token-card__checkbox"
            data-testid="agents-join-windows-firewall-checkbox"
          >
          <span>
            {{ windowsConfigureFirewall ? t('agents.join.firewallOptionAuto') : t('agents.join.firewallOptionSkip') }}
          </span>
        </label>
      </section>

      <section class="join-section join-token" :class="{ 'join-token--active': useOneTimeToken }">
        <label class="join-token__toggle">
          <input
            class="join-token-card__checkbox"
            type="checkbox"
            :checked="useOneTimeToken"
            data-testid="agents-join-one-time"
            @change="onOneTimeToggle($event.target.checked)"
          >
          <span class="join-token__body">
            <span class="join-token__title">
              {{ t('agents.join.oneTimeTitle') }}
              <BaseBadge tone="primary" size="sm">{{ t('agents.join.oneTimeDefaultBadge') }}</BaseBadge>
              <InfoTip :content="t('agents.join.oneTimeDesc')" />
            </span>
          </span>
        </label>
        <div
          class="join-status"
          :class="`join-status--${statusTone}`"
          data-testid="agents-join-status"
          role="status"
          aria-live="polite"
        >
          <span class="join-status__dot" aria-hidden="true"></span>
          <span class="join-status__text">{{ statusText }}</span>
          <BaseButton
            v-if="useOneTimeToken && !tokenBusy"
            variant="ghost"
            size="sm"
            class="join-status__action"
            data-testid="agents-join-regenerate"
            @click="createEnrollmentToken"
          >{{ tokenError ? t('agents.join.retryGenerate') : t('agents.join.regenerate') }}</BaseButton>
        </div>
      </section>

      <section class="join-section">
        <h3 class="join-section__label">{{ t('agents.join.stepsLabel') }}</h3>
        <ol class="join-steps">
          <li v-for="(step, index) in currentSteps" :key="step">
            <span class="join-steps__index" aria-hidden="true">{{ index + 1 }}</span>
            <span class="join-steps__text">{{ step }}</span>
          </li>
        </ol>
      </section>

      <!-- Windows Service vs Scheduled Task guidance -->
      <BaseCallout
        v-if="selectedPlatform === 'windows'"
        tone="info"
        compact
        :title="t('agents.join.windowsModeCompareTitle')"
        data-testid="agents-join-windows-modes"
      >
        <ul class="join-mode-list">
          <li>{{ t('agents.join.windowsModeService') }}</li>
          <li>{{ t('agents.join.windowsModeTask') }}</li>
        </ul>
      </BaseCallout>

      <!-- Slow-network / air-gapped offline package guidance -->
      <details class="join-offline" data-testid="agents-join-offline-guide">
        <summary class="join-offline__summary">
          <span class="i-ph-cloud-arrow-down" aria-hidden="true"></span>
          <span>{{ t('agents.join.offlineGuideToggle') }}</span>
        </summary>
        <p class="join-offline__body">{{ t('agents.join.offlineGuideBody') }}</p>
      </details>
    </div>
  </BaseModal>
</template>

<script>
const TLS12_PREFIX = '[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12; '

export function powershellArgument(value) {
  return "'" + String(value).replaceAll("'", "''") + "'"
}

export function powershellRemoteInvoke(url, args) {
  const prefix = /^https:\/\//i.test(String(url)) ? TLS12_PREFIX : ''
  return `${prefix}& ([scriptblock]::Create((irm ${powershellArgument(url)}))) ${args}`
}
</script>

<script setup>
import { computed, getCurrentInstance, inject, onScopeDispose, ref, watch } from 'vue'
import * as VueRouter from 'vue-router'
import { useI18n } from '../../i18n/index.js'
import * as panelApi from '../../api'
import { systemInfoQuery } from '../../hooks/useSystemInfo'
import { createPkiEnrollmentToken } from '../../api/pki'
import { messageStore } from '../../stores/messages'
import BaseBadge from '../base/BaseBadge.vue'
import BaseButton from '../base/BaseButton.vue'
import BaseCallout from '../base/BaseCallout.vue'
import BaseModal from '../base/BaseModal.vue'
import BeginnerTip from '../base/BeginnerTip.vue'
import CommandSnippet from '../base/CommandSnippet.vue'
import InfoTip from '../base/InfoTip.vue'

const POLL_NEW_NODE_MS = 3000

const props = defineProps({
  modelValue: { type: Boolean, default: false },
})

const emit = defineEmits(['update:modelValue', 'node-joined'])

const { t, locale } = useI18n()

function resolveOptionalRouter() {
  try {
    if (VueRouter && Object.prototype.hasOwnProperty.call(VueRouter, 'routerKey') && VueRouter.routerKey) {
      const injected = inject(VueRouter.routerKey, null)
      if (injected) return injected
      return getCurrentInstance()?.appContext?.config?.globalProperties?.$router || null
    }
    if (typeof VueRouter?.useRouter === 'function') {
      const resolved = VueRouter.useRouter()
      if (resolved) return resolved
    }
  } catch {
    // Ignore outside Vue Router
  }
  return getCurrentInstance()?.appContext?.config?.globalProperties?.$router || null
}

const router = resolveOptionalRouter()

const selectedPlatform = ref('linux')
const windowsConfigureFirewall = ref(true)
const copied = ref(false)
const useOneTimeToken = ref(true)
const enrollmentToken = ref(null)
const tokenBusy = ref(false)
const tokenError = ref('')
const systemInfo = ref(null)

// Live new-node online detection state
const baselineAgentIds = ref(null)
const waitingForNode = ref(false)
const joinedNode = ref(null)
let pollTimer = null
let pollInFlight = false

let tokenRequest = 0
let copyTimeout = null
let disposed = false

onScopeDispose(() => {
  disposed = true
  clearCopyTimeout()
  stopWaiting()
})

function clearCopyTimeout() {
  if (copyTimeout) {
    clearTimeout(copyTimeout)
    copyTimeout = null
  }
}

function stopWaiting() {
  waitingForNode.value = false
  if (pollTimer) {
    clearInterval(pollTimer)
    pollTimer = null
  }
}

// System info (the shared register token) comes from the cached
// ['system-info'] query the shell already loaded, and only once the modal
// opens.
const queryClient = inject('VUE_QUERY_CLIENT', null)
let systemInfoRequested = false
function loadSystemInfo() {
  if (systemInfoRequested) return
  systemInfoRequested = true
  const fetchFn = typeof panelApi.fetchSystemInfo === 'function' ? panelApi.fetchSystemInfo : null
  if (!fetchFn) return
  const request = queryClient ? queryClient.fetchQuery(systemInfoQuery) : fetchFn()
  Promise.resolve(request).then((info) => {
    if (!disposed) systemInfo.value = info
  }).catch(() => {
    systemInfoRequested = false
  })
}

async function listCurrentNodes() {
  try {
    if (typeof panelApi.fetchAgentOptions === 'function') {
      const page = await panelApi.fetchAgentOptions({ page: 1, pageSize: 200, sort: '-last_seen_at' })
      return Array.isArray(page?.items) ? page.items : []
    }
    if (typeof panelApi.fetchAgentsPage === 'function') {
      const page = await panelApi.fetchAgentsPage({ page: 1, pageSize: 100, sort: '-last_seen_at' })
      return Array.isArray(page?.items) ? page.items : []
    }
  } catch {
    // Non-fatal: polling simply skips failed ticks.
  }
  return null
}

async function captureBaselineNodes() {
  const items = await listCurrentNodes()
  if (!disposed && Array.isArray(items)) {
    baselineAgentIds.value = new Set(items.map((item) => String(item?.id || '')).filter(Boolean))
  }
}

async function pollForNewOnlineNode() {
  if (disposed || !waitingForNode.value || pollInFlight || joinedNode.value) return
  pollInFlight = true
  try {
    const items = await listCurrentNodes()
    if (disposed || !waitingForNode.value || !Array.isArray(items)) return
    if (!baselineAgentIds.value) {
      baselineAgentIds.value = new Set(items.map((item) => String(item?.id || '')).filter(Boolean))
      return
    }
    const newcomer = items.find((item) => {
      const id = String(item?.id || '')
      if (!id || baselineAgentIds.value.has(id)) return false
      return item?.online === true || String(item?.status || '').toLowerCase() === 'online'
    })
    if (newcomer) {
      joinedNode.value = newcomer
      stopWaiting()
      queryClient?.invalidateQueries?.({ queryKey: ['agents'] })
      queryClient?.invalidateQueries?.({ queryKey: ['agent-options'] })
      emit('node-joined', newcomer)
    }
  } finally {
    pollInFlight = false
  }
}

function startWaitingForNode() {
  if (joinedNode.value || waitingForNode.value) return
  const hasFetcher = typeof panelApi.fetchAgentOptions === 'function' || typeof panelApi.fetchAgentsPage === 'function'
  if (!hasFetcher) return
  waitingForNode.value = true
  if (!baselineAgentIds.value) {
    void captureBaselineNodes()
  }
  pollTimer = setInterval(() => {
    void pollForNewOnlineNode()
  }, POLL_NEW_NODE_MS)
}

watch(() => props.modelValue, (open) => {
  if (open) loadSystemInfo()
}, { immediate: true })

const activeToken = computed(() => (useOneTimeToken.value
  ? String(enrollmentToken.value?.token || '').trim()
  : String(systemInfo.value?.master_register_token || '').trim()))

const origin = () => (typeof window !== 'undefined' ? window.location.origin : '')

const scriptUrl = computed(() => `${origin()}/panel-api/public/join-agent.sh`)

const powerShellScriptUrl = computed(() => {
  const base = typeof window !== 'undefined' && window.__NRE_PANEL_BASE__
    ? String(window.__NRE_PANEL_BASE__).replace(/\/+$/, '')
    : ''
  return `${origin()}${base}/join-agent.ps1`
})

const caFingerprint = computed(() => {
  const pin = enrollmentToken.value?.control_ca_sha256 || ''
  return useOneTimeToken.value && /^[a-f0-9]{64}$/i.test(pin) ? pin : ''
})

const masterUrl = computed(() => enrollmentToken.value?.control_master_url || origin())
const localBootstrap = computed(() => Boolean(caFingerprint.value) && !masterUrl.value.startsWith('https://'))

function shellArgument(value) {
  return "'" + value.replaceAll("'", "'\\''") + "'"
}

const installFlag = computed(() => {
  if (selectedPlatform.value === 'macos') return '--install-launchd'
  if (selectedPlatform.value === 'linux') return '--install-systemd'
  return ''
})

const commandState = computed(() => {
  if (useOneTimeToken.value && tokenBusy.value) return 'loading'
  if (activeToken.value) return 'ready'
  return 'unavailable'
})

const displayCommand = computed(() => {
  if (commandState.value === 'loading') return t('agents.join.creatingToken')
  if (!activeToken.value) return t('agents.join.tokenNotReady')
  if (selectedPlatform.value === 'windows') {
    const modeFlag = useOneTimeToken.value ? '' : ` -FixedRegisterToken -MasterUrl ${powershellArgument(origin())}`
    const fwFlag = windowsConfigureFirewall.value ? ' -ConfigureFirewall' : ' -SkipFirewall'
    const flags = `-RegisterToken ${powershellArgument(activeToken.value)}${modeFlag} -InstallService${fwFlag}`
    if (!caFingerprint.value) {
      return powershellRemoteInvoke(powerShellScriptUrl.value, flags)
    }
    const master = masterUrl.value.replace(/\/+$/, '')
    const trustedFlags = `-MasterUrl ${powershellArgument(master)} -ControlCaSha256 ${powershellArgument(caFingerprint.value)} ${flags}`
    if (localBootstrap.value) return `.\\join-agent.ps1 ${trustedFlags}`
    const hasPanelBase = typeof window !== 'undefined' && Boolean(window.__NRE_PANEL_BASE__)
    const psUrl = hasPanelBase ? `${master}/panel-api/public/join-agent.ps1` : `${master}/join-agent.ps1`
    const assetBaseUrl = `${master}/panel-api/public/agent-assets`
    return powershellRemoteInvoke(psUrl, `${trustedFlags} -AssetBaseUrl ${powershellArgument(assetBaseUrl)}`)
  }
  const modeFlag = useOneTimeToken.value ? '' : ` --fixed-register-token --master-url ${shellArgument(origin())}`
  const flags = `--register-token ${shellArgument(activeToken.value)}${modeFlag} ${installFlag.value}`
  if (!caFingerprint.value) return `curl -fsSL ${scriptUrl.value} | sh -s -- ${flags}`

  const master = masterUrl.value
  const trustedFlags = `--master-url ${shellArgument(master)} --control-ca-sha256 ${shellArgument(caFingerprint.value)} ${flags}`
  if (localBootstrap.value) return `sh ./join-agent.sh ${trustedFlags}`
  const assets = `${master}/panel-api/public`
  return `curl -fsSL --proto '=https' --proto-redir '=https' ${shellArgument(`${assets}/join-agent.sh`)} | sh -s -- ${trustedFlags} --asset-base-url ${shellArgument(`${assets}/agent-assets`)}`
})

const canCopy = computed(() => Boolean(activeToken.value))

const platformPrompt = computed(() => (selectedPlatform.value === 'windows' ? 'PS>' : '$'))
const commandSnippetLabel = computed(() => {
  if (selectedPlatform.value === 'windows') return t('agents.join.snippetLabelWindows')
  if (selectedPlatform.value === 'macos') return t('agents.join.snippetLabelMacos')
  return t('agents.join.snippetLabelLinux')
})
const railSteps = computed(() => [
  { id: 'platform', label: t('agents.join.railStep1') },
  { id: 'command', label: t('agents.join.railStep2') },
  { id: 'online', label: t('agents.join.railStep3') },
])
const activeRailIndex = computed(() => {
  if (joinedNode.value) return 3
  if (waitingForNode.value || copied.value) return 2
  if (canCopy.value) return 1
  return 0
})

const statusTone = computed(() => {
  if (useOneTimeToken.value) {
    if (tokenBusy.value) return 'loading'
    if (tokenError.value || !activeToken.value) return 'error'
    return 'ok'
  }
  return activeToken.value ? 'ok' : 'error'
})

const statusText = computed(() => {
  if (useOneTimeToken.value) {
    if (tokenBusy.value) return t('agents.join.statusCreating')
    if (tokenError.value) return tokenError.value
    if (activeToken.value) {
      const rawExp = enrollmentToken.value?.expires_at
      const date = rawExp ? new Date(rawExp) : null
      const expires = date && !Number.isNaN(date.getTime()) ? date.toLocaleString(locale.value) : '—'
      return t('agents.join.statusReady', { expires })
    }
    return t('agents.join.statusMissing')
  }
  return activeToken.value ? t('agents.join.statusFixedReady') : t('agents.join.statusFixedMissing')
})

function readableTokenError(error) {
  const message = String(error?.message || '').trim()
  if (locale.value !== 'en-US' && message && /[\u4e00-\u9fff]/.test(message)) return message
  if (locale.value === 'en-US' && message && !/[\u4e00-\u9fff]/.test(message)) return message
  return t('agents.join.tokenErrorFallback')
}

async function createEnrollmentToken() {
  if (tokenBusy.value) return
  const request = ++tokenRequest
  tokenBusy.value = true
  tokenError.value = ''
  enrollmentToken.value = null
  try {
    const token = await createPkiEnrollmentToken({ scope: 'new_agent' })
    if (request === tokenRequest && props.modelValue && useOneTimeToken.value) {
      if (!token || !String(token.token || '').trim()) {
        enrollmentToken.value = null
        tokenError.value = t('agents.join.tokenEmptyError')
      } else {
        enrollmentToken.value = token
      }
    }
  } catch (error) {
    if (request === tokenRequest) tokenError.value = readableTokenError(error)
  } finally {
    if (!disposed && request === tokenRequest) tokenBusy.value = false
  }
}

function resetToken() {
  tokenRequest += 1
  tokenBusy.value = false
  enrollmentToken.value = null
  tokenError.value = ''
}

watch(() => props.modelValue, (open) => {
  if (open) {
    useOneTimeToken.value = true
    copied.value = false
    joinedNode.value = null
    baselineAgentIds.value = null
    stopWaiting()
    createEnrollmentToken()
    void captureBaselineNodes()
  } else {
    stopWaiting()
    joinedNode.value = null
    baselineAgentIds.value = null
    resetToken()
  }
}, { immediate: true })

function onModalChange(open) {
  emit('update:modelValue', Boolean(open))
}

function onOneTimeToggle(checked) {
  copied.value = false
  if (!checked) {
    resetToken()
    useOneTimeToken.value = false
    return
  }
  useOneTimeToken.value = true
  if (!activeToken.value) createEnrollmentToken()
}

function selectPlatform(id) {
  selectedPlatform.value = id
  copied.value = false
}

const platforms = computed(() => [
  { id: 'linux', label: 'Linux', icon: 'i-ph-linux-logo', steps: [0, 1, 2, 3].map((i) => t(`agents.join.steps.linux.${i}`)) },
  { id: 'macos', label: 'macOS', icon: 'i-ph-apple-logo', steps: [0, 1, 2].map((i) => t(`agents.join.steps.macos.${i}`)) },
  { id: 'windows', label: 'Windows', icon: 'i-ph-windows-logo', steps: [0, 1, 2, 3].map((i) => t(`agents.join.steps.windows.${i}`)) },
])

const currentSteps = computed(() => platforms.value.find((p) => p.id === selectedPlatform.value)?.steps || [])

function publishWithJoinedNode() {
  const id = joinedNode.value?.id
  emit('update:modelValue', false)
  if (id && router?.push) {
    router.push({ path: '/services/new', query: { entry_agent_id: id } }).catch(() => {})
  }
}

function viewJoinedNode() {
  const id = joinedNode.value?.id
  emit('update:modelValue', false)
  if (id && router?.push) {
    router.push(`/agents/${encodeURIComponent(id)}`).catch(() => {})
  }
}

function onSnippetCopied() {
  messageStore.success(t('agents.join.copiedToast'))
  copied.value = true
  startWaitingForNode()
  clearCopyTimeout()
  copyTimeout = setTimeout(() => {
    copyTimeout = null
    if (!disposed) copied.value = false
  }, 1500)
}

function onSnippetError(err) {
  console.error('Copy failed:', err)
  messageStore.error(t('agents.join.copyFailedToast'))
}
</script>

<style scoped>
.join-modal {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.join-rail {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-2);
  margin: 0;
  padding: var(--space-2-5) var(--space-3);
  list-style: none;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-card);
  background: var(--color-bg-subtle);
}

.join-rail__step {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.join-rail__num {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.5rem;
  height: 1.5rem;
  flex-shrink: 0;
  border-radius: var(--radius-full);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
}

.join-rail__step--active {
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
}

.join-rail__step--active .join-rail__num {
  border-color: var(--color-primary);
  background: var(--color-primary);
  color: var(--color-on-primary);
}

.join-rail__step--done {
  color: var(--color-success-text, var(--color-success));
}

.join-rail__step--done .join-rail__num {
  border-color: var(--color-success-border);
  background: var(--color-success-soft);
  color: var(--color-success-text, var(--color-success));
}

.join-rail__label {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.join-command-wrap {
  min-width: 0;
  max-width: 100%;
}

.join-platforms {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 2px;
  padding: 3px;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-control);
  background: var(--color-bg-subtle);
}

.join-platform {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: var(--space-1-5);
  min-height: 2.25rem;
  padding: 0 var(--space-3);
  border: 0;
  border-radius: calc(var(--radius-control) - 3px);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.join-platform:hover {
  color: var(--color-text-primary);
}

.join-platform:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.join-platform--active {
  background: var(--color-bg-surface);
  color: var(--color-primary);
  box-shadow: var(--shadow-xs);
}

.join-callout-text {
  margin: 0;
  font-size: var(--text-sm);
}

.join-waiting {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  padding: var(--space-3) var(--space-3-5);
  border: 1px solid color-mix(in srgb, var(--color-primary) 28%, var(--color-border-subtle));
  border-radius: var(--radius-lg);
  background: var(--color-primary-50);
}

.join-waiting__spinner {
  flex-shrink: 0;
  width: 1rem;
  height: 1rem;
  border: 2px solid color-mix(in srgb, var(--color-primary) 28%, transparent);
  border-top-color: var(--color-primary);
  border-radius: var(--radius-full);
  animation: join-spin 0.8s linear infinite;
}

.join-waiting__copy {
  display: grid;
  gap: 2px;
  flex: 1 1 auto;
  min-width: 0;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.join-waiting__copy strong {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
}

.join-section {
  display: grid;
  gap: var(--space-2);
}

.join-section__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
}

.join-section__label {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
}

.join-section__hint {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.join-command-card {
  padding: var(--space-3) var(--space-4);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  box-shadow: inset 0 0 0 1px var(--color-border-subtle);
  overflow-x: auto;
}

.join-command-card--loading {
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--color-primary) 30%, transparent);
}

.join-command-card--unavailable {
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--color-danger) 30%, transparent);
}

.join-command-line {
  display: block;
  color: var(--color-text-primary);
  font-family: var(--font-mono);
  font-size: var(--text-sm);
  line-height: 1.6;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.join-firewall-toggle {
  display: inline-flex;
  align-items: flex-start;
  gap: var(--space-2);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.45;
  cursor: pointer;
}

.join-token {
  padding: var(--space-3) var(--space-4);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.join-token--active {
  background: var(--color-primary-50);
}

.join-token__toggle {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  cursor: pointer;
}

.join-token-card__checkbox {
  width: 1rem;
  height: 1rem;
  margin: 0;
  flex-shrink: 0;
  accent-color: var(--color-primary);
}

.join-token__body {
  display: grid;
  min-width: 0;
}

.join-token__title {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
}

.join-status {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-2);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.45;
}

.join-status__dot {
  width: 0.5rem;
  height: 0.5rem;
  flex-shrink: 0;
  border-radius: var(--radius-full);
  background: var(--color-text-tertiary);
}

.join-status__text {
  flex: 1 1 14rem;
  min-width: 0;
}

.join-status__action {
  margin-left: auto;
}

.join-status--ok .join-status__dot { background: var(--color-success); }
.join-status--loading .join-status__dot {
  background: var(--color-primary);
  box-shadow: 0 0 0 4px color-mix(in srgb, var(--color-primary) 16%, transparent);
}
.join-status--error { color: var(--color-danger-text, var(--color-danger)); }
.join-status--error .join-status__dot { background: var(--color-danger); }

.join-steps {
  display: grid;
  gap: var(--space-2);
  margin: 0;
  padding: 0;
  list-style: none;
}

.join-steps li {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2-5);
}

.join-steps__index {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.375rem;
  height: 1.375rem;
  flex-shrink: 0;
  border-radius: var(--radius-full);
  background: var(--color-primary-100);
  color: var(--color-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
}

.join-steps__text {
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.45;
}

.join-mode-list {
  margin: 0;
  padding-left: var(--space-4);
  display: grid;
  gap: var(--space-1);
  font-size: var(--text-xs);
  line-height: 1.5;
}

.join-offline {
  padding: var(--space-2-5) var(--space-3-5);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.join-offline__summary {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  color: var(--color-text-primary);
  font-weight: var(--font-medium);
  cursor: pointer;
}

.join-offline__body {
  margin: var(--space-2) 0 0;
  line-height: 1.55;
}

@keyframes join-spin {
  to { transform: rotate(360deg); }
}

@media (prefers-reduced-motion: reduce) {
  .join-waiting__spinner {
    animation: none;
  }
}

@media (max-width: 640px) {
  .join-rail {
    grid-template-columns: minmax(0, 1fr);
    gap: var(--space-1-5);
  }

  .join-section__head {
    flex-direction: column;
    align-items: stretch;
  }
}
</style>
