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

      <section class="join-section">
        <div class="join-section__head">
          <h3 class="join-section__label">{{ t('agents.join.commandLabel') }}</h3>
          <BaseButton
            variant="primary"
            size="sm"
            :disabled="!canCopy"
            data-testid="agents-join-copy"
            @click="copyCommand"
          >
            <span :class="copied ? 'i-ph-check' : 'i-ph-copy'" aria-hidden="true"></span>
            {{ copied ? t('agents.join.copied') : t('agents.join.copyCommand') }}
          </BaseButton>
        </div>
        <div
          class="join-command-card"
          :class="{
            'join-command-card--loading': commandState === 'loading',
            'join-command-card--unavailable': commandState === 'unavailable',
          }"
        >
          <code class="join-command-line" data-testid="agents-join-command">{{ displayCommand }}</code>
        </div>
        <p v-if="localBootstrap" class="join-section__hint">{{ t('agents.join.localBootstrapHint') }}</p>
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
import { computed, inject, onScopeDispose, ref, watch } from 'vue'
import { useI18n } from '../../i18n/index.js'
import { fetchSystemInfo } from '../../api'
import { systemInfoQuery } from '../../hooks/useSystemInfo'
import { createPkiEnrollmentToken } from '../../api/pki'
import { messageStore } from '../../stores/messages'
import BaseBadge from '../base/BaseBadge.vue'
import BaseButton from '../base/BaseButton.vue'
import BaseModal from '../base/BaseModal.vue'
import InfoTip from '../base/InfoTip.vue'

// Join-node modal: platform tabs (Linux / macOS / Windows), the ready-to-copy
// install command, the one-time enrollment token toggle (regenerate on demand)
// and the per-platform steps. Opening the modal issues a fresh one-time token.
const props = defineProps({
  modelValue: { type: Boolean, default: false },
})

const emit = defineEmits(['update:modelValue'])

const { t, locale } = useI18n()

const selectedPlatform = ref('linux')
const copied = ref(false)
const useOneTimeToken = ref(true)
const enrollmentToken = ref(null)
const tokenBusy = ref(false)
const tokenError = ref('')
const systemInfo = ref(null)
let tokenRequest = 0
let copyTimeout = null
let disposed = false

onScopeDispose(() => {
  disposed = true
  clearCopyTimeout()
})

function clearCopyTimeout() {
  if (copyTimeout) {
    clearTimeout(copyTimeout)
    copyTimeout = null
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
  const request = queryClient ? queryClient.fetchQuery(systemInfoQuery) : fetchSystemInfo()
  Promise.resolve(request).then((info) => {
    if (!disposed) systemInfo.value = info
  }).catch(() => {
    systemInfoRequested = false
  })
}
watch(() => props.modelValue, (open) => {
  if (open) loadSystemInfo()
}, { immediate: true })

const activeToken = computed(() => (useOneTimeToken.value
  ? enrollmentToken.value?.token || ''
  : systemInfo.value?.master_register_token || ''))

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
    const flags = `-RegisterToken ${powershellArgument(activeToken.value)}${modeFlag} -InstallService`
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

const statusTone = computed(() => {
  if (useOneTimeToken.value) {
    if (tokenBusy.value) return 'loading'
    if (tokenError.value || !enrollmentToken.value) return 'error'
    return 'ok'
  }
  return activeToken.value ? 'ok' : 'error'
})

const statusText = computed(() => {
  if (useOneTimeToken.value) {
    if (tokenBusy.value) return t('agents.join.statusCreating')
    if (tokenError.value) return tokenError.value
    if (enrollmentToken.value) {
      const expires = new Date(enrollmentToken.value.expires_at).toLocaleString(locale.value)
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
      enrollmentToken.value = token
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
    createEnrollmentToken()
  } else {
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
  if (!enrollmentToken.value) createEnrollmentToken()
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

async function copyCommand() {
  if (!activeToken.value) {
    messageStore.error(t('agents.join.commandNotReadyToast'))
    return
  }
  const text = displayCommand.value
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text)
    } else {
      const textarea = document.createElement('textarea')
      textarea.value = text
      textarea.style.position = 'fixed'
      textarea.style.left = '-999999px'
      document.body.appendChild(textarea)
      textarea.select()
      const success = document.execCommand('copy')
      document.body.removeChild(textarea)
      if (!success) throw new Error('execCommand failed')
    }
    messageStore.success(t('agents.join.copiedToast'))
    copied.value = true
    clearCopyTimeout()
    copyTimeout = setTimeout(() => {
      copyTimeout = null
      if (!disposed) copied.value = false
    }, 1500)
  } catch (err) {
    console.error('Copy failed:', err)
    messageStore.error(t('agents.join.copyFailedToast'))
  }
}
</script>

<style scoped>
.join-modal {
  display: grid;
  gap: var(--space-5);
}

.join-platforms {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 2px;
  padding: 3px;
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

@media (max-width: 640px) {
  .join-section__head {
    flex-direction: column;
    align-items: stretch;
  }
}
</style>
