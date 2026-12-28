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
      <section v-if="targetAgents.length" class="upgrade-guide__section">
        <div class="upgrade-guide__label">{{ t('agents.upgrade.affectedLabel') }}</div>
        <div class="upgrade-guide__nodes">
          <div
            v-for="item in targetAgents"
            :key="item.id"
            class="upgrade-guide__node"
            data-testid="agent-upgrade-guide-node"
          >
            <div class="upgrade-guide__node-main">
              <span class="upgrade-guide__node-name">{{ item.name || item.id }}</span>
              <span class="upgrade-guide__node-meta">
                {{ t('agents.upgrade.currentVersion', { version: runningPackageLabel(item, t) }) }}
                <template v-if="item.runtime_package_platform || item.platform">
                  · {{ item.runtime_package_platform || item.platform }}<template v-if="item.runtime_package_arch">/{{ item.runtime_package_arch }}</template>
                </template>
              </span>
            </div>
            <div class="upgrade-guide__node-right">
              <StatusPill status="blocked" size="sm" />
              <button
                v-if="showNodeLinks"
                type="button"
                class="upgrade-guide__node-link"
                @click="onViewNode(item)"
              >
                {{ t('agents.upgrade.viewNode') }}
              </button>
            </div>
          </div>
        </div>
      </section>

      <section class="upgrade-guide__card">
        <h4 class="upgrade-guide__card-title">{{ t('agents.upgrade.methodAutoTitle') }}</h4>
        <p class="upgrade-guide__card-desc">{{ t('agents.upgrade.methodAutoBody') }}</p>
      </section>

      <section class="upgrade-guide__card">
        <div class="upgrade-guide__card-head">
          <div>
            <h4 class="upgrade-guide__card-title">{{ t('agents.upgrade.methodManualTitle') }}</h4>
            <p class="upgrade-guide__card-desc">{{ t('agents.upgrade.methodManualBody') }}</p>
          </div>
        </div>
        <div class="upgrade-guide__platforms" role="tablist" :aria-label="t('agents.join.platformLabel')">
          <button
            v-for="item in platforms"
            :key="item.id"
            type="button"
            role="tab"
            class="upgrade-guide__platform"
            :class="{ 'upgrade-guide__platform--active': selectedPlatform === item.id }"
            :aria-selected="selectedPlatform === item.id ? 'true' : 'false'"
            :data-testid="`agent-upgrade-guide-platform-${item.id}`"
            @click="selectPlatform(item.id)"
          >
            {{ item.label }}
          </button>
        </div>
        <CopyField
          :value="manualCommand"
          :label="t('agents.upgrade.commandLabel')"
          mono
          data-testid="agent-upgrade-guide-command"
        />
        <p class="upgrade-guide__hint" data-testid="agent-upgrade-guide-hint">{{ manualHint }}</p>
      </section>

      <BaseCallout tone="info" compact>
        {{ t('agents.upgrade.afterUpgradeNote') }}
      </BaseCallout>
    </div>

    <template #footer>
      <a
        :href="DOC_LINKS.agents"
        target="_blank"
        rel="noopener"
        class="upgrade-guide__docs-link"
        data-testid="agent-upgrade-guide-docs"
      >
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
import BaseCallout from '../base/BaseCallout.vue'
import BaseModal from '../base/BaseModal.vue'
import CopyField from '../base/CopyField.vue'
import StatusPill from '../base/StatusPill.vue'
import { DOC_LINKS } from '../../constants/docLinks'
import { runningPackageLabel } from './agentUpgrade.js'

const props = defineProps({
  modelValue: { type: Boolean, default: false },
  agents: { type: Array, default: () => [] },
  agent: { type: Object, default: null },
  showNodeLinks: { type: Boolean, default: false }
})

const emit = defineEmits(['update:modelValue', 'view-node'])

const { t } = useI18n()

function onViewNode(item) {
  emit('update:modelValue', false)
  emit('view-node', item)
}

function normalizePlatformTab(raw) {
  const value = String(raw || '').trim().toLowerCase()
  if (!value) return ''
  if (value.startsWith('windows') || value === 'win' || value === 'win32') return 'windows'
  if (value.startsWith('darwin') || value.startsWith('macos') || value === 'mac' || value === 'osx') return 'macos'
  if (value.startsWith('linux')) return 'linux'
  return ''
}

function defaultPlatformForAgents(list) {
  for (const item of list) {
    const detected = normalizePlatformTab(item?.runtime_package_platform || item?.platform)
    if (detected) return detected
  }
  return 'linux'
}

const platforms = [
  { id: 'linux', label: 'Linux' },
  { id: 'macos', label: 'macOS' },
  { id: 'windows', label: 'Windows' }
]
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
.upgrade-guide {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.upgrade-guide__section {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.upgrade-guide__label {
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-tertiary);
}

.upgrade-guide__nodes {
  display: flex;
  flex-direction: column;
  gap: 0;
  max-height: 15rem;
  overflow-y: auto;
  border-top: 1px solid var(--color-border-subtle);
}

.upgrade-guide__node {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-2-5) 0;
  border: 0;
  border-bottom: 1px solid var(--color-border-subtle);
  background: transparent;
}

.upgrade-guide__node-main {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.upgrade-guide__node-name {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.upgrade-guide__node-meta {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  font-family: var(--font-mono);
}

.upgrade-guide__node-right {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  flex-shrink: 0;
}

.upgrade-guide__node-link {
  border: 0;
  padding: 0;
  background: transparent;
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-primary);
  cursor: pointer;
  white-space: nowrap;
}

.upgrade-guide__node-link:hover {
  text-decoration: underline;
}

.upgrade-guide__card {
  display: flex;
  flex-direction: column;
  gap: var(--space-2-5);
  padding: var(--space-3-5) 0 0;
  border: 0;
  border-top: 1px solid var(--color-border-subtle);
  background: transparent;
}

.upgrade-guide__card:first-child {
  padding-top: 0;
  border-top: 0;
}

.upgrade-guide__card-title {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.upgrade-guide__card-desc {
  margin: var(--space-1) 0 0;
  font-size: var(--text-xs);
  line-height: 1.55;
  color: var(--color-text-secondary);
}

.upgrade-guide__hint {
  margin: 0;
  font-size: var(--text-xs);
  line-height: 1.5;
  color: var(--color-text-tertiary);
  overflow-wrap: anywhere;
}

.upgrade-guide__platforms {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 2px;
  padding: 2px;
  border: 0;
  border-radius: var(--radius-control);
  background: var(--color-bg-subtle);
}

.upgrade-guide__platform {
  min-height: 2rem;
  padding: 0 var(--space-2-5);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
  transition: color var(--duration-fast) var(--ease-default),
    background var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.upgrade-guide__platform:hover {
  color: var(--color-text-primary);
}

.upgrade-guide__platform:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.upgrade-guide__platform--active {
  background: var(--color-segment-active-bg, var(--color-bg-surface));
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
  box-shadow: 0 0 0 1px var(--color-segment-active-border, var(--color-border-subtle));
}

.upgrade-guide__docs-link {
  margin-right: auto;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-primary);
  text-decoration: none;
}

.upgrade-guide__docs-link:hover {
  text-decoration: underline;
}

@media (max-width: 640px) {
  .upgrade-guide__node {
    flex-direction: column;
    align-items: flex-start;
  }

  .upgrade-guide__platforms {
    grid-template-columns: 1fr;
  }
}
</style>
