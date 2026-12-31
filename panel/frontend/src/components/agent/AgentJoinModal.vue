<template>
  <BaseModal
    :model-value="modelValue && canAdmin"
    :title="t('agents.join.title')"
    :subtitle="joinedNode ? '' : t('agents.join.subtitle')"
    size="lg"
    :close-on-click-modal="true"
    data-test="agents-join-modal"
    @update:model-value="onModalChange"
  >
    <div ref="content" class="join-modal" data-testid="agents-join-body">
      <ol class="join-progress" :data-phase="joinedNode ? 'connected' : waiting ? 'waiting' : 'start'">
        <li v-for="(step, index) in steps" :key="index" :aria-current="index === currentStep ? 'step' : undefined" :class="{ 'is-complete': index < currentStep }">
          <span aria-hidden="true">{{ index < currentStep ? '✓' : index + 1 }}</span>{{ step }}
        </li>
      </ol>
      <section
        v-if="joinedNode"
        ref="outcome"
        class="join-outcome"
        tabindex="-1"
        data-testid="agents-join-online-success"
      >
        <template v-if="!syncDenied">
          <span class="join-outcome__icon i-ph-check-circle-fill" aria-hidden="true"></span>
          <h4 role="status">{{ t('agents.join.onlineSuccessTitle', { name: joinedNode.name || joinedNode.id }) }}</h4>
          <code v-if="joinedNode.name && joinedNode.name !== joinedNode.id">{{ joinedNode.id }}</code>
        </template>
        <div class="join-sync" :data-state="syncState" role="status" data-testid="agents-join-sync">
          <p>{{ syncLabel }}</p>
          <BaseButton v-if="syncState !== 'synced' && syncState !== 'checking'" size="sm" variant="ghost" :loading="checking" data-testid="agents-join-sync-retry" @click="retry">
            {{ t('common.retry') }}
          </BaseButton>
        </div>
        <div v-if="!syncDenied" class="join-outcome__actions">
          <BaseButton v-if="canWrite" :disabled="['offline', 'blocked'].includes(syncState)" data-testid="agents-join-publish-btn" @click="publishWithJoinedNode">
            <span class="i-ph-plus" aria-hidden="true"></span>
            {{ t('agents.join.publishWithNode') }}
          </BaseButton>
          <BaseButton v-if="canRead" variant="secondary" data-testid="agents-join-view-node-btn" @click="viewJoinedNode">
            {{ t('agents.join.viewNodeDetail') }}
          </BaseButton>
        </div>
        <BaseButton variant="ghost" size="sm" data-testid="agents-join-another" @click="newEnrollment">
          {{ t('agents.join.joinAnother') }}
        </BaseButton>
      </section>

      <template v-else>
        <AgentPlatformTabs v-model="selectedPlatform" test-prefix="agents-join-platform">
          <div v-if="activeToken" class="join-command-wrap" data-testid="agents-join-command">
            <CommandSnippet
              :command="displayCommand"
              :prompt="platformPrompt"
              :label="terminal"
              :before-copy="checkTime"
              sensitive
              wrap
              @copied="onSnippetCopied"
            />
          </div>
          <div v-else class="join-command-card" :class="{ 'is-loading': busy }" data-testid="agents-join-command">
            <span v-if="busy" class="join-waiting__spinner" aria-hidden="true"></span>
            <span v-else class="i-ph-warning-circle" aria-hidden="true"></span>
            {{ busy ? t(useOneTimeToken ? 'agents.join.creatingToken' : 'agents.join.readingFixed') : t(expired ? 'agents.join.expired' : 'agents.join.tokenNotReady') }}
          </div>
          <div class="join-connection">
            <div class="join-status" :class="{ 'join-status--error': !busy && !activeToken }" data-testid="agents-join-status">
              <span :class="activeToken ? 'i-ph-shield-check' : 'i-ph-key'" aria-hidden="true"></span>
              <span class="join-status__text" role="status">{{ statusText }}</span>
              <span v-if="countdown" class="join-countdown" :class="{ 'is-urgent': secondsLeft <= 60 }" aria-hidden="true">{{ countdown }}</span>
              <BaseButton
                v-if="!busy && (useOneTimeToken || !activeToken)"
                :variant="activeToken ? 'ghost' : 'secondary'"
                size="sm"
                class="join-status__action"
                data-testid="agents-join-regenerate"
                @click="newEnrollment"
              >
                <span class="i-ph-arrow-clockwise" aria-hidden="true"></span>
                {{ t(useOneTimeToken && !errorKey ? 'agents.join.regenerate' : 'agents.join.retryGenerate') }}
              </BaseButton>
            </div>
            <div v-if="activeToken && targetHost" class="join-status join-target">
              <span class="i-ph-hard-drives" aria-hidden="true"></span>
              {{ t('agents.join.controlPlane') }} <code dir="ltr">{{ targetHost }}</code>
            </div>
          </div>
          <p v-if="activeToken && selectedPlatform === 'windows'" class="join-section__hint" data-testid="agents-join-admin-hint">{{ t('agents.join.windowsAdminHint') }}</p>
          <p v-if="activeToken && localBootstrap" class="join-section__hint" data-testid="agents-join-local-hint">{{ t('agents.join.localBootstrapHint') }}</p>
        </AgentPlatformTabs>

        <section v-if="candidates.length" ref="outcome" class="join-candidates" tabindex="-1" data-testid="agents-join-candidates">
          <h4 role="status">{{ t('agents.join.selectNewNode', { count: candidates.length }) }}</h4>
          <div class="join-candidates__list">
            <button v-for="item in candidates" :key="item.id" type="button" data-testid="agents-join-candidate" @click="accept(item)">
              <span class="i-ph-hard-drives" aria-hidden="true"></span>
              <span>{{ item.name || item.id }} <code v-if="item.name && item.name !== item.id">{{ item.id }}</code></span>
              <span class="i-ph-caret-right" aria-hidden="true"></span>
            </button>
          </div>
          <BaseButton variant="ghost" size="sm" data-testid="agents-join-skip-candidates" @click="skipCandidates">
            {{ t('agents.join.skipCandidates') }}
          </BaseButton>
        </section>
        <div
          v-else-if="activeToken || waiting || issue || expired"
          class="join-detection"
          :class="{ 'is-waiting': waiting }"
          :data-testid="waiting ? 'agents-join-waiting' : 'agents-join-detection'"
        >
          <span v-if="waiting" class="join-waiting__spinner" aria-hidden="true"></span>
          <span v-else :class="issue ? 'i-ph-warning' : 'i-ph-pulse'" aria-hidden="true"></span>
          <div class="join-status__text" role="status">
            {{ detectionText }}
            <p v-if="slow && !issue">{{ t('agents.join.slowHint') }}</p>
          </div>
          <BaseButton
            v-if="issue !== 'unavailable'"
            variant="ghost"
            size="sm"
            class="join-status__action"
            :data-testid="waiting ? 'agents-join-stop-waiting' : 'agents-join-start-waiting'"
            @click="waiting ? stop() : start()"
          >
            {{ t(waiting ? 'agents.join.stopWaiting' : 'agents.join.startWaiting') }}
          </BaseButton>
        </div>

        <details class="join-options" data-testid="agents-join-options">
          <summary class="join-options__summary" data-testid="agents-join-options-toggle">
            {{ t('agents.join.moreOptions') }}
            <span class="i-ph-caret-down" aria-hidden="true"></span>
          </summary>
          <div class="join-options__body">
            <label v-if="canAll" class="join-option">
              <input
                class="join-token-card__checkbox"
                type="checkbox"
                :checked="useOneTimeToken"
                data-testid="agents-join-one-time"
                @change="onOneTimeToggle($event.target.checked)"
              >
              <span>
                {{ t('agents.join.oneTimeTitle') }}
                <span class="join-option__note">{{ t('agents.join.oneTimeDesc') }}</span>
              </span>
            </label>
            <label v-if="selectedPlatform === 'windows'" class="join-option" data-testid="agents-join-windows-firewall">
              <input
                v-model="windowsConfigureFirewall"
                type="checkbox"
                class="join-token-card__checkbox"
                data-testid="agents-join-windows-firewall-checkbox"
              >
              <span>
                {{ t('agents.join.firewallOptionLabel') }}
                <span class="join-option__note">{{ windowsConfigureFirewall ? t('agents.join.firewallOptionAuto') : t('agents.join.firewallOptionSkip') }}</span>
              </span>
            </label>

            <section class="join-options__group">
              <h3>{{ t('agents.join.stepsLabel') }}</h3>
              <ol class="join-steps">
                <li v-for="step in currentSteps" :key="step">{{ step }}</li>
              </ol>
              <p data-testid="agents-join-outbound-tip">{{ t('agents.join.outboundTipDesc') }}</p>
              <ul v-if="selectedPlatform === 'windows'" data-testid="agents-join-windows-modes">
                <li>{{ t('agents.join.windowsModeService') }}</li>
                <li>{{ t('agents.join.windowsModeTask') }}</li>
              </ul>
            </section>
            <section class="join-options__group" data-testid="agents-join-offline-guide">
              <h3>{{ t('agents.join.offlineGuideToggle') }}</h3>
              <p>{{ t('agents.join.offlineGuideBody') }}</p>
            </section>
          </div>
        </details>
      </template>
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
import { computed, inject, nextTick, ref, watch } from 'vue'
import { useResourceAccess } from '../../context/resourceAccess.js'
import { useOptionalRouter } from '../../composables/useOptionalRouter'
import { useI18n } from '../../i18n/index.js'
import AgentPlatformTabs from './AgentPlatformTabs.vue'
import { useJoinCredentials } from './useJoinCredentials'
import { useJoinProgress } from './useJoinProgress.js'
import { useJoinDetection } from './useJoinDetection'
import BaseButton from '../base/BaseButton.vue'
import BaseModal from '../base/BaseModal.vue'
import CommandSnippet from '../base/CommandSnippet.vue'

const props = defineProps({
  modelValue: { type: Boolean, default: false },
})

const emit = defineEmits(['update:modelValue', 'node-joined'])

const { t, locale } = useI18n()

const router = useOptionalRouter()
const { canAdmin, canWrite, canRead, canAll } = useResourceAccess()

const selectedPlatform = ref('linux')
const windowsConfigureFirewall = ref(true)
const outcome = ref(null)
const content = ref(null)
const queryClient = inject('VUE_QUERY_CLIENT', null)

const {
  useOneTimeToken, enrollmentToken, activeToken, busy, errorKey,
  expired, expiresAt, secondsLeft, checkTime, load, clear
} = useJoinCredentials(queryClient)
const {
  waiting, joined: joinedNode, candidates, issue, slow,
  prepare, start, stop, reset, accept, skipCandidates
} = useJoinDetection((node) => {
  clear()
  queryClient?.invalidateQueries?.({ queryKey: ['agents'] })
  queryClient?.invalidateQueries?.({ queryKey: ['agent-options'] })
  emit('node-joined', node)
})

const { state: syncState, label: syncLabel, checking, denied: syncDenied, retry } = useJoinProgress(joinedNode, t)
const steps = computed(() => [1, 2, 3].map(number => t(`agents.impact.joinStep${number}`)))
const currentStep = computed(() => joinedNode.value ? (syncState.value === 'synced' ? 3 : 2) : waiting.value || candidates.value.length ? 1 : 0)

watch([joinedNode, candidates], () => {
  if (joinedNode.value || candidates.value.length) outcome.value?.focus()
}, { flush: 'post' })

watch([selectedPlatform, windowsConfigureFirewall], stop)

watch(() => props.modelValue && canAdmin.value, (open) => {
  if (open) {
    prepare()
    load(true)
  } else {
    reset()
    clear()
  }
}, { immediate: true })

watch(canAll, allowed => {
  if (!allowed && !useOneTimeToken.value && canAdmin.value && props.modelValue) onOneTimeToggle(true)
})

function onModalChange(open) {
  emit('update:modelValue', Boolean(open))
}

async function newEnrollment() {
  if (!canAdmin.value) return
  const another = Boolean(joinedNode.value)
  prepare()
  const request = load(another || useOneTimeToken.value)
  await nextTick()
  // Preserve keyboard position as the action is replaced, even on failure.
  const panel = content.value
  const tab = panel?.querySelector('[aria-selected="true"]')
  tab?.focus()
  await request
  await nextTick()
  if (tab && document.activeElement === tab) {
    panel.querySelector('.cmd-snippet__copy, .join-status__action')?.focus()
  }
}

function onOneTimeToggle(checked) {
  if (!canAdmin.value || (!checked && !canAll.value)) return
  prepare()
  load(checked)
}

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

const displayCommand = computed(() => {
  if (!activeToken.value) return ''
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

const platformPrompt = computed(() => (selectedPlatform.value === 'windows' ? 'PS>' : '$'))
const terminal = computed(() => ({
  linux: 'Linux · systemd', macos: 'macOS · launchd', windows: 'PowerShell'
})[selectedPlatform.value])
const targetHost = computed(() => {
  try {
    return new URL(caFingerprint.value ? masterUrl.value : origin()).origin
  } catch {
    return ''
  }
})

const countdown = computed(() => {
  const seconds = secondsLeft.value
  if (!Number.isFinite(seconds) || seconds <= 0 || seconds > 3600) return ''
  return [Math.floor(seconds / 60), seconds % 60].map(part => String(part).padStart(2, '0')).join(':')
})

const statusText = computed(() => {
  if (busy.value) return t(useOneTimeToken.value ? 'agents.join.statusCreating' : 'agents.join.readingFixed')
  if (errorKey.value) return t('agents.join.' + errorKey.value)
  if (!useOneTimeToken.value) return t(activeToken.value ? 'agents.join.statusFixedReady' : 'agents.join.statusFixedMissing')
  if (expired.value) return t('agents.join.expiredHint')
  if (!activeToken.value) return t('agents.join.statusMissing')
  if (!Number.isFinite(expiresAt.value)) return t('agents.join.oneTimeTitle')
  const date = new Date(expiresAt.value)
  const expires = countdown.value
    ? date.toLocaleTimeString(locale.value, { hour: '2-digit', minute: '2-digit', second: '2-digit' })
    : date.toLocaleString(locale.value)
  return t('agents.join.statusReady', { expires })
})

const detectionText = computed(() => {
  if (issue.value) return t('agents.join.' + issue.value)
  if (waiting.value) return t('agents.join.waitingTitle')
  return t(expired.value ? 'agents.join.checkAfterExpiry' : 'agents.join.autoDetection')
})

const currentSteps = computed(() => Array.from(
  { length: selectedPlatform.value === 'macos' ? 3 : 4 },
  (_, index) => t('agents.join.steps.' + selectedPlatform.value + '.' + index)
))

function publishWithJoinedNode() {
  if (!canWrite.value || syncDenied.value) return
  const id = joinedNode.value?.id
  emit('update:modelValue', false)
  if (id && router?.push) {
    router.push({ path: '/services/new', query: { entry_agent_id: id } }).catch(() => {})
  }
}

function viewJoinedNode() {
  if (!canRead.value || syncDenied.value) return
  const id = joinedNode.value?.id
  emit('update:modelValue', false)
  if (id && router?.push) {
    router.push(`/agents/${encodeURIComponent(id)}`).catch(() => {})
  }
}

function onSnippetCopied() {
  if (!props.modelValue || !checkTime()) return
  start()
}
</script>

<style scoped>
.join-progress, .join-progress li, .join-sync {
  display: flex;
  align-items: center;
  gap: var(--space-2);
}
.join-progress {
  list-style: none;
  padding: 0;
  margin: 0 0 var(--space-2);
  justify-content: space-between;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}
.join-progress li { min-width: 0; overflow-wrap: anywhere; }
.join-progress li > span {
  display: grid;
  place-items: center;
  flex: none;
  width: 1.5rem;
  aspect-ratio: 1;
  border-radius: 50%;
  background: var(--color-bg-sunken);
  font-variant-numeric: tabular-nums;
}
.join-progress li[aria-current] { color: var(--color-text-primary); font-weight: var(--font-semibold); }
.join-progress li[aria-current] > span { background: var(--color-primary-50); color: var(--color-primary); }
.join-progress .is-complete > span { color: var(--color-success-text); background: var(--color-success-soft); }
.join-sync {
  flex-wrap: wrap;
  justify-content: center;
  padding: var(--space-2) var(--space-3);
  background: var(--color-bg-subtle);
  border-radius: var(--radius-control);
  overflow-wrap: anywhere;
}
.join-sync p { margin: 0; }
.join-sync[data-state="synced"] { color: var(--color-success-text); }
.join-sync:is([data-state="blocked"],[data-state="error"],[data-state="failed"],[data-state="offline"]) {
  color: var(--color-warning-text);
}
@container enrollment (width < 24rem) {
  .join-progress li { flex: 1; flex-direction: column; text-align: center; gap: var(--space-1); font-size: var(--text-xs); }
}
.join-modal,
.join-connection,
.join-candidates,
.join-outcome {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  min-width: 0;
  gap: var(--space-3);
  overflow-wrap: break-word;
  word-break: normal;
  font-size: var(--text-sm);
  line-height: 1.5;
}
.join-modal { container: enrollment / inline-size; }
.join-modal :is(h4, p) { margin: 0; }
.join-modal :is(.join-candidates, .join-outcome):focus { outline: 0; }

.join-connection { gap: var(--space-1); }
.join-command-wrap { min-width: 0; }

.join-status,
.join-detection,
.join-command-card {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1) var(--space-2);
  min-width: 0;
  color: var(--color-text-secondary);
}
.join-status > [aria-hidden]:first-child,
.join-detection > [aria-hidden],
.join-command-card > [aria-hidden] {
  font-size: 1.125rem;
  flex: none;
  color: var(--color-primary);
}
.join-status > .i-ph-shield-check:first-child { color: var(--color-success-text); }
.join-status__text { flex: 1 1 13rem; min-width: 0; }
.join-status__action { margin-left: auto; }
.join-countdown {
  color: var(--color-success-text);
  background: var(--color-success-soft);
  border-radius: var(--radius-sm);
  font: var(--font-semibold) var(--text-xs) var(--font-mono);
  padding: 2px var(--space-1-5);
}
.join-countdown.is-urgent {
  background: var(--color-warning-soft);
  color: var(--color-warning-text);
}
.join-target, .join-section__hint { color: var(--color-text-secondary); font-size: var(--text-xs); }
.join-target code {
  font: inherit;
  font-family: var(--font-mono);
  color: var(--color-text-primary);
  user-select: all;
}
.join-target > [aria-hidden]:first-child { color: var(--color-text-tertiary); }
.join-status--error, .join-status--error > [aria-hidden]:first-child { color: var(--color-danger-text); }
.join-command-card {
  justify-content: center;
  min-height: 6.5rem;
  padding: var(--space-3);
  background: var(--color-bg-subtle);
  border-radius: var(--radius-lg);
}
.join-command-card:not(.is-loading) > [aria-hidden] { color: var(--color-warning-text); }
.join-detection {
  padding: var(--space-2) var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}
.join-detection.is-waiting {
  color: var(--color-primary-text, var(--color-primary));
  background: var(--color-primary-50);
  border-color: var(--color-primary-200);
}
.join-detection p {
  margin-top: var(--space-1);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.join-outcome {
  justify-items: center;
  text-align: center;
  padding-block: var(--space-3);
}
.join-outcome__icon { font-size: 3.25rem; color: var(--color-success); }
.join-outcome h4 { font-size: var(--text-lg); font-weight: var(--font-semibold); }
.join-outcome code, .join-candidates code {
  display: block;
  font: var(--text-xs) var(--font-mono);
  color: var(--color-text-secondary);
}
.join-outcome__actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: var(--space-2);
  margin-top: var(--space-3);
}
.join-candidates__list {
  display: grid;
  gap: var(--space-1-5);
  max-height: min(16rem, 32dvh);
  padding: var(--space-1);
  margin: calc(-1 * var(--space-1));
  overflow: auto;
}
.join-candidates__list button {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  gap: var(--space-2-5);
  align-items: center;
  text-align: start;
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  padding: var(--space-2-5) var(--space-3);
  font: inherit;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-control);
  cursor: pointer;
}
.join-candidates__list button:hover {
  background: var(--color-primary-50);
  border-color: var(--color-primary-200);
}
.join-candidates__list button > [aria-hidden] { color: var(--color-primary); font-size: 1.125rem; }

@container enrollment (width < 28rem) {
  .join-status__action { min-height: 2.375rem; }
  .join-status__text { flex-basis: 70%; }
  .join-detection .join-status__action { margin-inline: auto 0; }
  .join-countdown { margin-left: var(--space-6); }
  .join-outcome__actions { display: grid; width: 100%; }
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

.join-token-card__checkbox {
  width: 1rem;
  height: 1rem;
  margin: 0;
  flex-shrink: 0;
  accent-color: var(--color-primary);
}

.join-options {
  border-top: 1px solid var(--color-border-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}

.join-options__summary {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  justify-content: space-between;
  min-height: 2.75rem;
  padding-top: var(--space-2);
  border-radius: var(--radius-sm);
  font-weight: var(--font-medium);
  list-style: none;
  cursor: pointer;
}

.join-options__summary::-webkit-details-marker { display: none; }
.join-options__summary:hover { color: var(--color-text-primary); }
.join-options[open] .join-options__summary > span { transform: rotate(180deg); }

.join-options__body {
  display: grid;
  gap: var(--space-4);
  padding-top: var(--space-2);
}

.join-option {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2-5);
  color: var(--color-text-primary);
  cursor: pointer;
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.join-option > input { margin-top: 0.125rem; }
.join-option__note { display: block; }

.join-option__note,
.join-options__group {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.6;
}

.join-options__group h3 {
  margin: 0 0 var(--space-1);
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

.join-options__group p { margin: 0; }
.join-options__group :is(ol, ul) { margin: 0; padding-left: var(--space-4-5); }
.join-options__group :is(p, ul):not(h3 + *) { margin-top: var(--space-2); }

@keyframes join-spin {
  to { transform: rotate(360deg); }
}

@media (prefers-reduced-motion: reduce) {
  .join-waiting__spinner {
    animation: none;
  }
}
</style>
