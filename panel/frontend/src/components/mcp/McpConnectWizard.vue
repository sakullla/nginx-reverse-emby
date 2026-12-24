<template>
  <SectionCard
    :title="t('mcpCenter.wizard.title')"
    :description="t('mcpCenter.wizard.description')"
    data-testid="mcp-connect-wizard"
  >
    <template #actions>
      <BaseBadge tone="primary" mono>{{ t('mcpCenter.wizard.envBadge') }}</BaseBadge>
    </template>

    <div class="mcp-wizard">
      <BaseTabs
        v-model="activeClient"
        :tabs="clientTabs"
        :aria-label="t('mcpCenter.wizard.title')"
      />

      <div class="mcp-wizard__panel" role="tabpanel">
        <CommandSnippet
          command='export NRE_MCP_TOKEN="<your-token>"'
          :label="t('mcpCenter.wizard.envExportLabel')"
          compact
        />

        <div class="mcp-wizard__code-card">
          <div class="mcp-wizard__code-head">
            <div class="mcp-wizard__code-meta">
              <span class="mcp-wizard__code-label">{{ t('mcpCenter.wizard.configLabel') }}</span>
              <BaseBadge tone="neutral" mono size="sm">{{ currentClientMeta.fileHint }}</BaseBadge>
            </div>
            <BaseButton
              size="sm"
              variant="secondary"
              data-testid="mcp-template-copy"
              @click="copySnippet"
            >
              {{ copied ? t('common.copied') : t('common.copy') }}
            </BaseButton>
          </div>
          <p v-if="copyFailed" role="alert">{{ t('mcpCenter.copyError') }}</p>
          <pre class="mcp-wizard__pre" data-testid="mcp-template"><code>{{ snippet }}</code></pre>
        </div>

        <div class="mcp-wizard__steps">
          <h3 class="mcp-wizard__subheading">{{ t('mcpCenter.wizard.stepsTitle') }}</h3>
          <ol class="mcp-wizard__step-list">
            <li v-for="(step, idx) in currentClientMeta.steps" :key="idx" class="mcp-wizard__step">
              <span class="mcp-wizard__step-num" aria-hidden="true">{{ idx + 1 }}</span>
              <span>{{ step }}</span>
            </li>
          </ol>
        </div>
      </div>

      <div class="mcp-wizard__troubleshoot">
        <h3 class="mcp-wizard__subheading">{{ t('mcpCenter.wizard.troubleshootTitle') }}</h3>
        <div class="mcp-wizard__codes">
          <div class="mcp-wizard__code-item">
            <BaseBadge tone="warning" mono>401</BaseBadge>
            <span>{{ t('mcpCenter.wizard.codes.c401') }}</span>
          </div>
          <div class="mcp-wizard__code-item">
            <BaseBadge tone="danger" mono>403</BaseBadge>
            <span>{{ t('mcpCenter.wizard.codes.c403') }}</span>
          </div>
          <div class="mcp-wizard__code-item">
            <BaseBadge tone="neutral" mono>404</BaseBadge>
            <span>{{ t('mcpCenter.wizard.codes.c404') }}</span>
          </div>
        </div>
      </div>
    </div>
  </SectionCard>
</template>

<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import { BaseBadge, BaseButton, BaseTabs, CommandSnippet, SectionCard } from '../base'
import { useI18n } from '../../i18n'
import { copyText } from '../../utils/clipboard.js'
import { WIZARD_CLIENTS, buildClientConfig } from '../settings/mcpModel'

const props = defineProps({
  endpoint: { type: String, required: true }
})

const { t } = useI18n()
const activeClient = ref('claude-code')
const copyFailed = ref(false)
const copied = ref(false)
let resetTimer = null

const clientTabs = computed(() =>
  WIZARD_CLIENTS.map((client) => ({
    id: client.id,
    label: t(`mcpCenter.wizard.clients.${client.i18nKey}.label`),
    dataTest: `mcp-wizard-tab-${client.id}`
  }))
)

const currentClientSpec = computed(() =>
  WIZARD_CLIENTS.find((client) => client.id === activeClient.value) || WIZARD_CLIENTS[0]
)

const currentClientMeta = computed(() => {
  const base = `mcpCenter.wizard.clients.${currentClientSpec.value.i18nKey}`
  return {
    fileHint: t(`${base}.fileHint`),
    steps: [t(`${base}.step1`), t(`${base}.step2`), t(`${base}.step3`)]
  }
})

const snippet = computed(() => buildClientConfig(activeClient.value, props.endpoint))

async function copySnippet() {
  const result = await copyText(snippet.value).catch(() => null)
  copyFailed.value = !result?.ok
  copied.value = false
  if (result?.ok) {
    copied.value = true
    clearTimeout(resetTimer)
    resetTimer = setTimeout(() => { copied.value = false }, 1600)
  }
}

onBeforeUnmount(() => clearTimeout(resetTimer))
</script>

<style scoped>
.mcp-wizard {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.mcp-wizard :deep(.base-tabs) {
  flex-wrap: wrap;
  overflow-x: visible;
  row-gap: var(--space-1);
}

.mcp-wizard__panel {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.mcp-wizard__code-card {
  display: grid;
  min-width: 0;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  overflow: hidden;
}

.mcp-wizard__code-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: var(--space-2-5) var(--space-3-5);
  border-bottom: 1px solid var(--color-border-subtle);
  background: var(--color-bg-surface);
}

.mcp-wizard__code-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.mcp-wizard__code-label {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-secondary);
}

.mcp-wizard__pre {
  margin: 0;
  padding: var(--space-3-5);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  line-height: 1.6;
  color: var(--color-text-primary);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  overflow-x: auto;
  max-width: 100%;
}

.mcp-wizard__steps,
.mcp-wizard__troubleshoot {
  display: grid;
  gap: var(--space-2-5);
  min-width: 0;
}

.mcp-wizard__subheading {
  margin: 0;
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  text-transform: uppercase;
  letter-spacing: 0.03em;
  color: var(--color-text-tertiary);
}

.mcp-wizard__step-list {
  margin: 0;
  padding: 0;
  list-style: none;
  display: grid;
  gap: var(--space-2);
}

.mcp-wizard__step {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  align-items: baseline;
  gap: var(--space-2-5);
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  line-height: 1.5;
}

.mcp-wizard__step-num {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.375rem;
  height: 1.375rem;
  border-radius: var(--radius-full);
  background: var(--color-primary-subtle);
  color: var(--color-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
}

.mcp-wizard__troubleshoot {
  padding-top: var(--space-3);
  border-top: 1px solid var(--color-border-subtle);
}

.mcp-wizard__codes {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 220px), 1fr));
  gap: var(--space-2-5);
}

.mcp-wizard__code-item {
  display: grid;
  align-content: start;
  justify-items: start;
  gap: var(--space-1-5);
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  line-height: 1.5;
}

@media (max-width: 640px) {
  .mcp-wizard :deep(.base-tabs__tab) {
    padding: var(--space-2) var(--space-2-5);
    font-size: var(--text-xs);
  }
}
</style>
