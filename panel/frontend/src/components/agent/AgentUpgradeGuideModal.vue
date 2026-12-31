<template>
  <BaseModal
    :model-value="modelValue"
    :title="t('agents.upgrade.modalTitle')"
    :subtitle="t('agents.upgrade.modalSubtitle')"
    size="lg"
    :show-footer="true"
    data-test="agent-upgrade-guide-modal"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <div class="upgrade-guide" data-testid="agent-upgrade-guide-body">
      <section v-if="targetAgents.length || nodesPending || nodesFailed" class="upgrade-guide__section">
        <div class="upgrade-guide__head">
          <h4>{{ t('agents.upgrade.affectedLabel') }} <span v-if="totalCount">{{ totalCount }}</span></h4>
          <BaseButton
            v-if="limited && !nodesPending"
            variant="ghost"
            size="sm"
            data-testid="upgrade-view-all"
            @click="emit('view-all')"
          >
            {{ t('agents.upgrade.viewAll', { count: targetAgents.length }) }}
            <span class="i-ph-arrow-right" aria-hidden="true"></span>
          </BaseButton>
        </div>
        <div v-if="nodesPending || nodesFailed" class="upgrade-guide__feedback" role="status">
          {{ t(nodesFailed ? 'agents.upgrade.nodesFailed' : 'agents.upgrade.loadingNodes') }}
          <BaseButton v-if="nodesFailed" size="sm" variant="ghost" @click="emit('retry')">{{ t('common.retry') }}</BaseButton>
        </div>
        <div v-if="targetAgents.length" class="upgrade-guide__nodes">
          <div
            v-for="item in targetAgents"
            :key="item.id"
            class="upgrade-guide__node"
            :class="{ 'has-command': agentOperatingSystem(item) === selectedPlatform }"
            data-testid="agent-upgrade-guide-node"
          >
            <AgentPlatformMark :agent="item" aria-hidden="true" />
            <div class="upgrade-guide__node-main">
              <span class="upgrade-guide__node-name">{{ item.name || item.id }}</span>
              <span class="upgrade-guide__node-meta">
                <code v-if="item.id !== item.name">{{ item.id }} · </code>
                {{ serviceImpactCount(item) === null ? t('agents.impact.unknownCount') : t('agents.impact.nodeCount', { count: serviceImpactCount(item) }) }}
              </span>
              <span class="upgrade-guide__node-meta">
                {{ agentVersionLabel(item, t) || '—' }}
                <template v-if="agentPlatform(item)"> · {{ agentPlatform(item) }}</template>
                <span v-if="item.desired_version" class="upgrade-guide__locked">
                  <span class="i-ph-lock-simple" aria-hidden="true"></span>
                  {{ t('agents.upgrade.locked') }}
                </span>
              </span>
            </div>
            <button
              v-if="showNodeLinks"
              type="button"
              class="upgrade-guide__node-link"
              :aria-label="t('agents.upgrade.viewNode') + ' · ' + (item.name || item.id)"
              @click="onViewNode(item)"
            >
              {{ t('agents.upgrade.viewNode') }}
              <span class="i-ph-caret-right" aria-hidden="true"></span>
            </button>
          </div>
        </div>
      </section>

      <section class="upgrade-guide__auto">
        <span class="i-ph-arrows-clockwise-bold" aria-hidden="true"></span>
        <div>
          <h4>{{ t('agents.upgrade.methodAutoTitle') }}</h4>
          <p>{{ t('agents.upgrade.methodAutoBody') }}</p>
          <p v-if="hasLocks" class="upgrade-guide__locked" data-testid="upgrade-check-lock">{{ t('agents.upgrade.checkLock') }}</p>
        </div>
      </section>

      <section class="upgrade-guide__section">
        <div>
          <h4>{{ t('agents.upgrade.methodManualTitle') }}</h4>
          <p>{{ t('agents.upgrade.methodManualBody') }}</p>
        </div>
        <AgentPlatformTabs
          :model-value="selectedPlatform"
          test-prefix="agent-upgrade-guide-platform"
          @update:model-value="selectPlatform"
        >
          <div v-if="platformNote" class="upgrade-guide__scope" :class="{ 'is-warning': !matching.length }" role="status" data-testid="upgrade-command-scope">
            <span :class="matching.length ? 'i-ph-terminal-window' : 'i-ph-warning-circle'" aria-hidden="true"></span>
            <span>{{ platformNote }}</span>
          </div>
          <CopyField
            :key="selectedPlatform"
            :value="manualCommand"
            :label="t('agents.upgrade.commandLabel')"
            :action-label="t('ui.copy.copyCommand')"
            class="upgrade-guide__command"
            mono
            wrap
            scrollable
            data-testid="agent-upgrade-guide-command"
          />
          <p class="upgrade-guide__hint" data-testid="agent-upgrade-guide-hint">{{ manualHint }}</p>
        </AgentPlatformTabs>
      </section>
    </div>

    <template #footer>
      <a
        :href="DOC_LINKS.agents"
        target="_blank"
        rel="noopener"
        class="upgrade-guide__docs-link"
        data-testid="agent-upgrade-guide-docs"
      >
        <span class="i-ph-book-open" aria-hidden="true"></span>
        {{ t('agents.upgrade.openDocs') }}
      </a>
      <BaseButton variant="primary" @click="emit('update:modelValue', false)">
        {{ t('common.close') }}
      </BaseButton>
    </template>
  </BaseModal>
</template>

<script>
const TLS12_PREFIX = '[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12; '

export function powershellArgument(value) {
  return "'" + String(value).replaceAll("'", "''") + "'"
}

export function buildWindowsUpgradeCommand(origin) {
  const normalizedOrigin = String(origin || '').replace(/\/+$/, '')
  const apiBase = `${normalizedOrigin}/panel-api/public`
  const psUrl = `${apiBase}/join-agent.ps1`
  const assetBaseUrl = `${apiBase}/agent-assets`
  const prefix = /^https:\/\//i.test(psUrl) ? TLS12_PREFIX : ''
  return `${prefix}& ([scriptblock]::Create((irm ${powershellArgument(psUrl)}))) -Upgrade -MasterUrl ${powershellArgument(normalizedOrigin)} -AssetBaseUrl ${powershellArgument(assetBaseUrl)}`
}
</script>

<script setup>
import { computed, ref, watch } from 'vue'
import { useI18n } from '../../i18n'
import BaseButton from '../base/BaseButton.vue'
import BaseModal from '../base/BaseModal.vue'
import CopyField from '../base/CopyField.vue'
import { DOC_LINKS } from '../../constants/docLinks'
import AgentPlatformMark from './AgentPlatformMark.vue'
import AgentPlatformTabs from './AgentPlatformTabs.vue'
import { serviceImpactCount } from '../../utils/agentHelpers.js'
import { agentPlatform, agentVersionLabel, agentOperatingSystem } from './agentPresentation'

const props = defineProps({
  modelValue: { type: Boolean, default: false },
  agents: { type: Array, default: () => [] },
  agent: { type: Object, default: null },
  total: { type: Number, default: 0 },
  pending: Boolean,
  failed: Boolean,
  showNodeLinks: { type: Boolean, default: false }
})

const emit = defineEmits(['update:modelValue', 'view-node', 'view-all', 'retry'])

const { t } = useI18n()

function onViewNode(item) {
  emit('update:modelValue', false)
  emit('view-node', item)
}

function defaultPlatformForAgents(list) {
  for (const item of list) {
    const detected = agentOperatingSystem(item)
    if (detected) return detected
  }
  return 'linux'
}

const selectedPlatform = ref('linux')
let userPickedPlatform = false

function selectPlatform(id) {
  userPickedPlatform = true
  selectedPlatform.value = id
}

const targetAgents = computed(() => {
  if (props.agent) return [props.agent]
  return Array.isArray(props.agents) ? props.agents : []
})

const nodesPending = computed(() => !props.agent && props.pending && !targetAgents.value.length)
const nodesFailed = computed(() => !props.agent && props.failed)
const totalCount = computed(() => props.agent ? 1 : Math.max(props.total, targetAgents.value.length))
const limited = computed(() => totalCount.value > targetAgents.value.length)
const hasLocks = computed(() => targetAgents.value.some(item => Boolean(item.desired_version)))
const matching = computed(() => targetAgents.value.filter(item => agentOperatingSystem(item) === selectedPlatform.value))
const platformNote = computed(() => {
  if (!targetAgents.value.some(agentOperatingSystem)) return ''
  if (!matching.value.length) return t('agents.upgrade.platformMismatch')
  if (targetAgents.value.length === 1) return ''
  const names = matching.value.slice(0, 3).map(item => item.name || item.id).join(', ')
  return t('agents.upgrade.applicable', { names: matching.value.length > 3 ? names + '…' : names, count: matching.value.length })
})

watch(() => props.modelValue, (open) => {
  if (open) {
    userPickedPlatform = false
    selectedPlatform.value = defaultPlatformForAgents(targetAgents.value)
  }
}, { immediate: true })

watch(targetAgents, (list) => {
  if (props.modelValue && !userPickedPlatform) {
    selectedPlatform.value = defaultPlatformForAgents(list)
  }
})

const panelOrigin = computed(() => {
  if (typeof window !== 'undefined' && window.location?.origin) {
    return String(window.location.origin).replace(/\/+$/, '')
  }
  return 'https://panel.example.com'
})

// /panel-api/public/* endpoints are served independently of PanelPublicPath
// (window.__NRE_PANEL_BASE__), so they remain reachable behind custom panel bases.
const publicApiBase = computed(() => `${panelOrigin.value}/panel-api/public`)

const manualCommand = computed(() => {
  const apiBase = publicApiBase.value
  if (selectedPlatform.value === 'windows') {
    return buildWindowsUpgradeCommand(panelOrigin.value)
  }
  if (selectedPlatform.value === 'macos') {
    return `ARCH=$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/') && curl -fsSL "${apiBase}/agent-assets/nre-agent-darwin-$ARCH" -o "$HOME/.nre-agent/bin/nre-agent.new" && chmod 755 "$HOME/.nre-agent/bin/nre-agent.new" && mv "$HOME/.nre-agent/bin/nre-agent.new" "$HOME/.nre-agent/bin/nre-agent" && (launchctl unload "$HOME/Library/LaunchAgents/com.nginx-reverse-emby.agent.plist" 2>/dev/null || true) && launchctl load -w "$HOME/Library/LaunchAgents/com.nginx-reverse-emby.agent.plist"`
  }
  return `curl -fsSL '${apiBase}/join-agent.sh' | sh -s -- repair-systemd`
})

const manualHint = computed(() => {
  const apiBase = publicApiBase.value
  if (selectedPlatform.value === 'windows') {
    return t('agents.upgrade.manualHintWindows', { scriptUrl: `${apiBase}/join-agent.ps1` })
  }
  if (selectedPlatform.value === 'macos') {
    return t('agents.upgrade.manualHintMacos')
  }
  return t('agents.upgrade.manualHintLinux')
})
</script>

<style scoped>
.upgrade-guide, .upgrade-guide__section {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-3);
  min-width: 0;
  overflow-wrap: break-word;
  word-break: normal;
}
.upgrade-guide { container: guide / inline-size; gap: var(--space-4); }
.upgrade-guide :is(h4, p) { margin: 0; }
.upgrade-guide h4 {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  line-height: 1.5;
}
.upgrade-guide p,
.upgrade-guide__scope,
.upgrade-guide__feedback {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.6;
}
.upgrade-guide :is(h4, p) + p { margin-block-start: var(--space-1); }
.upgrade-guide__head, .upgrade-guide__feedback {
  display: flex;
  justify-content: space-between;
  gap: var(--space-1) var(--space-2);
  flex-wrap: wrap;
  align-items: center;
}
.upgrade-guide__head h4 span {
  margin-inline-start: var(--space-1);
  padding: 2px var(--space-1-5);
  border-radius: var(--radius-sm);
  color: var(--color-warning-text);
  background: var(--color-warning-soft);
  font-size: var(--text-xs);
}
.upgrade-guide__nodes {
  max-height: min(12.5rem, 25dvh);
  overflow-y: auto;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  scrollbar-width: thin;
}
.upgrade-guide__node {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  gap: var(--space-2-5);
  padding: var(--space-2) var(--space-3);
}
.upgrade-guide__node + .upgrade-guide__node { border-top: 1px solid var(--color-border-subtle); }
.upgrade-guide__node.has-command { background: var(--color-primary-50); }
.upgrade-guide__node-main {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  min-width: 0;
  gap: 2px var(--space-3);
}
.upgrade-guide__node-name {
  flex: 1 1 8rem;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}
.upgrade-guide__node-meta {
  font-size: var(--text-xs);
  font-family: var(--font-mono);
  color: var(--color-text-secondary);
}
.upgrade-guide .upgrade-guide__locked, .upgrade-guide__scope.is-warning { color: var(--color-warning-text); }
.upgrade-guide__node-meta .upgrade-guide__locked { font: var(--text-xs) var(--font-sans); }
.upgrade-guide__node-link,
.upgrade-guide__docs-link {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: var(--space-1);
  min-height: 2.25rem;
  padding: 0 var(--space-1);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  font: var(--font-medium) var(--text-xs) var(--font-sans);
  color: var(--color-primary);
  text-decoration: none;
  cursor: pointer;
}
.upgrade-guide__node-link:hover, .upgrade-guide__docs-link:hover { text-decoration: underline; text-underline-offset: 3px; }
.upgrade-guide__docs-link { margin-right: auto; font-size: var(--text-sm); }
.upgrade-guide__auto, .upgrade-guide__scope {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2);
}
.upgrade-guide__auto {
  padding: var(--space-3);
  background: var(--color-bg-subtle);
  border-radius: var(--radius-lg);
}
.upgrade-guide__scope { margin-bottom: calc(-1 * var(--space-1)); }
.upgrade-guide__auto > [aria-hidden], .upgrade-guide__scope > [aria-hidden] {
  flex-shrink: 0;
  margin-top: 1px;
  font-size: 1.125rem;
}
.upgrade-guide__auto > [aria-hidden] { color: var(--color-primary); }
.upgrade-guide__command {
  padding: var(--space-3);
  align-items: flex-start;
  gap: var(--space-3);
  background: #1d1d1c;
  border: 1px solid #3a3a37;
  border-radius: var(--radius-lg);
}
.upgrade-guide__command :deep(.copy-field__value) {
  color: #f0f0ed;
  white-space: pre-wrap;
  line-height: 1.6;
  scrollbar-color: #6b6b66 transparent;
}
.upgrade-guide__command :deep(.copy-field__button) { color: #1c1c1a; background: #ededea; }
.upgrade-guide__command :deep(.copy-field__button:hover:not(:disabled)) { color: #1c1c1a; background: #ffffff; }
.upgrade-guide__command :deep(.copy-field__button[data-state="copied"]) { background: #c9ecd6; color: #0f4a2d; }
.upgrade-guide__command :deep(.copy-field__hint) { color: #eeb45c; }
.upgrade-guide__command :deep(:focus-visible) { outline: 2px solid #f0f0ed; outline-offset: 2px; }

@container guide (width < 28rem) {
  .upgrade-guide__node { padding: var(--space-2); gap: var(--space-2); }
  .upgrade-guide__node-main { flex-direction: column; }
  .upgrade-guide__node-name { flex: unset; }
  .upgrade-guide__command {
    flex-direction: column-reverse;
    align-items: stretch;
    grid-template-columns: minmax(0, 1fr);
  }
  .upgrade-guide__command :deep(.copy-field__value) { flex: none; }
  .upgrade-guide__command :deep(.copy-field__button) { width: 100%; min-height: 2.5rem; }
}
@media (max-width: 400px) {
  .upgrade-guide__docs-link { max-width: 54%; font-size: var(--text-xs); }
}
</style>
