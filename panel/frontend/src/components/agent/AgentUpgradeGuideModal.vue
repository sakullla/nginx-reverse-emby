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
                {{ t('agents.upgrade.currentVersion', { version: item.runtime_package_version || item.version || '—' }) }}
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
            :aria-selected="selectedPlatform === item.id"
            @click="selectedPlatform = item.id"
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

<script setup>
import { computed, ref } from 'vue'
import { useI18n } from '../../i18n'
import BaseButton from '../base/BaseButton.vue'
import BaseCallout from '../base/BaseCallout.vue'
import BaseModal from '../base/BaseModal.vue'
import CopyField from '../base/CopyField.vue'
import StatusPill from '../base/StatusPill.vue'
import { DOC_LINKS } from '../../constants/docLinks'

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

const platforms = [
  { id: 'linux', label: 'Linux' },
  { id: 'macos', label: 'macOS' },
  { id: 'windows', label: 'Windows' }
]
const selectedPlatform = ref('linux')

const targetAgents = computed(() => {
  if (props.agent) return [props.agent]
  return Array.isArray(props.agents) ? props.agents : []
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
    return `$arch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'amd64' }; $dir = if (Test-Path "$env:ProgramData\\nre-agent\\bin") { "$env:ProgramData\\nre-agent" } else { "$env:LOCALAPPDATA\\nre-agent" }; $bin = "$dir\\bin\\nre-agent.exe"; Invoke-WebRequest -Uri "${apiBase}/agent-assets/nre-agent-windows-$arch.exe" -OutFile "$bin.new" -UseBasicParsing; Stop-ScheduledTask -TaskName 'NRE-Agent' -ErrorAction SilentlyContinue; Stop-Service -Name 'nre-agent' -Force -ErrorAction SilentlyContinue; Stop-Process -Name 'nre-agent' -Force -ErrorAction SilentlyContinue; Start-Sleep -Milliseconds 500; Move-Item -LiteralPath "$bin.new" -Destination $bin -Force; if (Get-Service -Name 'nre-agent' -ErrorAction SilentlyContinue) { Start-Service -Name 'nre-agent' } else { Start-ScheduledTask -TaskName 'NRE-Agent' }`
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
  font-weight: var(--font-semibold);
  color: var(--color-text-tertiary);
  text-transform: uppercase;
  letter-spacing: 0.04em;
}

.upgrade-guide__nodes {
  display: flex;
  flex-direction: column;
  gap: var(--space-1-5);
  max-height: 15rem;
  overflow-y: auto;
}

.upgrade-guide__node {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-2-5) var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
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
  padding: var(--space-3-5) var(--space-4);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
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
  gap: var(--space-2);
}

.upgrade-guide__platform {
  padding: var(--space-1-5) var(--space-2-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default),
    background var(--duration-fast) var(--ease-default);
}

.upgrade-guide__platform--active {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
  color: var(--color-primary);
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
