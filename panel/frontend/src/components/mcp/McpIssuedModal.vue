<template>
  <BaseModal
    :model-value="Boolean(secret)"
    :title="t('mcpCenter.issued.title')"
    :subtitle="t('mcpCenter.issued.subtitle')"
    size="lg"
    :close-on-click-modal="false"
    show-footer
    @update:model-value="$emit('forget')"
  >
    <div class="mcp-issued" data-testid="mcp-issued">
      <BaseCallout tone="warning">
        {{ t('mcpCenter.issued.warning') }}
      </BaseCallout>

      <div class="mcp-issued__block">
        <span class="mcp-issued__label">{{ t('mcpCenter.issued.tokenLabel') }}</span>
        <CopyField :value="secret" :label="t('mcpCenter.issued.tokenLabel')" data-testid="mcp-issued-token" />
      </div>

      <div class="mcp-issued__block">
        <span class="mcp-issued__label">{{ t('mcpCenter.issued.envCmdLabel') }}</span>
        <CopyField :value="envCommand" :label="t('mcpCenter.issued.envCmdLabel')" data-testid="mcp-issued-env" />
        <p class="mcp-issued__hint">{{ t('mcpCenter.issued.envCmdHint') }}</p>
      </div>

      <div class="mcp-issued__block mcp-issued__preview">
        <div class="mcp-issued__preview-head">
          <div class="mcp-issued__preview-title-wrap">
            <span class="mcp-issued__label">{{ t('mcpCenter.issued.clientPreviewTitle') }}</span>
            <p class="mcp-issued__hint">{{ t('mcpCenter.issued.clientPreviewDesc') }}</p>
          </div>
          <BaseButton size="sm" variant="secondary" @click="copyConfig">
            {{ copiedConfig ? t('common.copied') : t('common.copy') }}
          </BaseButton>
        </div>

        <BaseTabs
          v-model="previewClient"
          :tabs="clientTabs"
          :aria-label="t('mcpCenter.issued.clientPreviewTitle')"
        />
        <p v-if="copyFailed" role="alert">{{ t('mcpCenter.copyError') }}</p>
        <pre class="mcp-issued__pre" data-testid="mcp-issued-config"><code>{{ previewSnippet }}</code></pre>
      </div>

      <div class="mcp-issued__block mcp-issued__verify">
        <div class="mcp-issued__verify-head">
          <div>
            <span class="mcp-issued__label">{{ t('mcpCenter.issued.verifyTitle') }}</span>
            <p class="mcp-issued__hint">{{ t('mcpCenter.issued.verifyDesc') }}</p>
          </div>
          <BaseButton
            variant="secondary"
            size="sm"
            :loading="checking"
            data-testid="mcp-verify-tools"
            @click="$emit('verify')"
          >
            {{ checking ? t('mcpCenter.issued.verifying') : t('mcpCenter.issued.verifyBtn') }}
          </BaseButton>
        </div>

        <div v-if="verifyResult" class="mcp-issued__verify-result" role="status" data-testid="mcp-verify-result">
          <div class="mcp-issued__verify-meta">
            <span class="mcp-issued__hint">{{ t('mcpCenter.issued.protocolLabel') }}</span>
            <BaseBadge tone="success" mono>{{ verifyResult.version }}</BaseBadge>
          </div>
          <div class="mcp-issued__verify-tools">
            <span class="mcp-issued__hint">{{ t('mcpCenter.issued.visibleToolsLabel', { count: verifyResult.tools.length }) }}</span>
            <div v-if="verifyResult.tools.length" class="mcp-issued__tool-pills">
              <BaseBadge v-for="tool in verifyResult.tools" :key="tool" tone="primary" mono size="sm">
                {{ tool }}
              </BaseBadge>
            </div>
            <span v-else class="mcp-issued__hint">{{ t('mcpCenter.issued.verifyNoTools') }}</span>
          </div>
        </div>

        <BaseCallout v-else-if="verifyError" tone="danger" compact live>
          {{ verifyError }}
        </BaseCallout>
      </div>
    </div>

    <template #footer>
      <BaseButton variant="primary" data-testid="mcp-forget" @click="$emit('forget')">
        {{ t('mcpCenter.issued.savedBtn') }}
      </BaseButton>
    </template>
  </BaseModal>
</template>

<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import { BaseBadge, BaseButton, BaseCallout, BaseModal, BaseTabs, CopyField } from '../base'
import { useI18n } from '../../i18n'
import { copyText } from '../../utils/clipboard.js'
import { WIZARD_CLIENTS, buildClientConfig, buildEnvExportCommand } from '../settings/mcpModel'

const props = defineProps({
  secret: { type: String, default: '' },
  endpoint: { type: String, required: true },
  checking: { type: Boolean, default: false },
  verifyResult: { type: Object, default: null },
  verifyError: { type: String, default: '' }
})

defineEmits(['forget', 'verify'])

const { t } = useI18n()
const previewClient = ref('claude-code')
const copyFailed = ref(false)
const copiedConfig = ref(false)
let copyTimer = null

const clientTabs = computed(() =>
  WIZARD_CLIENTS.map((client) => ({
    id: client.id,
    label: t(`mcpCenter.wizard.clients.${client.i18nKey}.label`)
  }))
)

const envCommand = computed(() => (props.secret ? buildEnvExportCommand(props.secret) : ''))
// Never inject the plaintext secret into client config templates.
const previewSnippet = computed(() => buildClientConfig(previewClient.value, props.endpoint))

async function copyConfig() {
  const result = await copyText(previewSnippet.value).catch(() => null)
  copyFailed.value = !result?.ok
  copiedConfig.value = false
  if (result?.ok) {
    copiedConfig.value = true
    clearTimeout(copyTimer)
    copyTimer = setTimeout(() => { copiedConfig.value = false }, 1600)
  }
}

onBeforeUnmount(() => clearTimeout(copyTimer))
</script>

<style scoped>
.mcp-issued {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.mcp-issued__block {
  display: grid;
  gap: var(--space-1-5);
  min-width: 0;
}

.mcp-issued__label {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.mcp-issued__hint {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.45;
}

.mcp-issued__preview,
.mcp-issued__verify {
  padding: var(--space-3-5);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  gap: var(--space-3);
}

.mcp-issued__preview :deep(.base-tabs) {
  flex-wrap: wrap;
  overflow-x: visible;
  row-gap: var(--space-1);
}

.mcp-issued__preview-head,
.mcp-issued__verify-head {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-2);
}

.mcp-issued__preview-title-wrap {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.mcp-issued__pre {
  margin: 0;
  padding: var(--space-3);
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  line-height: 1.55;
  color: var(--color-text-primary);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  overflow-x: auto;
  max-width: 100%;
}

.mcp-issued__verify-result {
  display: grid;
  gap: var(--space-2-5);
  padding: var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-success-border);
}

.mcp-issued__verify-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
}

.mcp-issued__verify-tools {
  display: grid;
  gap: var(--space-1-5);
}

.mcp-issued__tool-pills {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}

@media (max-width: 640px) {
  .mcp-issued__preview :deep(.base-tabs__tab) {
    padding: var(--space-2) var(--space-2-5);
    font-size: var(--text-xs);
  }
}
</style>
