<template>
  <BaseModal
    :model-value="Boolean(secret)"
    :title="t('mcpCenter.issued.title')"
    :close-on-click-modal="false"
    show-footer
    @update:model-value="$emit('forget')"
  >
    <div v-if="secret" class="mcp-issued" data-testid="mcp-issued">
      <p class="issued-warning">{{ t('mcpCenter.issued.warning') }}</p>
      <div class="issued-secret">
        <div class="secret-row">
          <strong>{{ t('mcpCenter.issued.tokenLabel') }}</strong>
          <BaseButton
            size="sm"
            variant="ghost"
            :aria-pressed="visible"
            data-testid="mcp-toggle-token"
            @click="visible = !visible"
          >
            {{ t(visible ? 'mcpCenter.issued.hide' : 'mcpCenter.issued.show') }}
          </BaseButton>
          <CopyButton :value="secret" :label="t('mcpCenter.issued.copyToken')" show-label data-testid="mcp-copy-token" />
        </div>
        <code v-if="visible" class="secret-value" data-testid="mcp-issued-token" dir="ltr">{{ secret }}</code>
        <div class="secret-row" data-testid="mcp-issued-env">
          <code>NRE_MCP_TOKEN</code>
          <CopyButton :value="envCommand" :label="t('mcpCenter.issued.envCmdLabel')" show-label />
        </div>
        <p class="issued-hint">{{ t('mcpCenter.issued.envCmdHint') }}</p>
      </div>
      <McpConfigSnippet v-model="client" :endpoint="endpoint" compact />
      <div class="issued-verification">
        <BaseButton
          variant="secondary"
          size="sm"
          :loading="checking"
          data-testid="mcp-verify-tools"
          @click="$emit('verify')"
        >
          {{ checking ? t('mcpCenter.issued.verifying') : t('mcpCenter.issued.verifyBtn') }}
        </BaseButton>
        <div v-if="verifyResult" role="status" data-testid="mcp-verify-result">
          <span>{{ t('mcpCenter.issued.protocolLabel') }} {{ verifyResult.version }}</span>
          <details v-if="verifyResult.tools.length">
            <summary>{{ t('mcpCenter.issued.visibleToolsLabel', { count: verifyResult.tools.length }) }}</summary>
            <code>{{ verifyResult.tools.join(', ') }}</code>
          </details>
          <span v-else>{{ t('mcpCenter.issued.verifyNoTools') }}</span>
        </div>
        <p v-else-if="verifyError" role="alert">{{ verifyError }}</p>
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
import { computed, ref, watch } from 'vue'
import { BaseButton, BaseModal } from '../base'
import CopyButton from '../common/CopyButton.vue'
import McpConfigSnippet from './McpConfigSnippet.vue'
import { useI18n } from '../../i18n'
import { buildEnvExportCommand } from '../settings/mcpModel'

const props = defineProps({
  secret: { type: String, default: '' },
  endpoint: { type: String, required: true },
  checking: Boolean,
  verifyResult: { type: Object, default: null },
  verifyError: { type: String, default: '' }
})
defineEmits(['forget', 'verify'])
const client = defineModel({ type: String, required: true })

const { t } = useI18n()
const visible = ref(false)
watch(() => props.secret, () => { visible.value = false }, { flush: 'sync' })
const envCommand = computed(() => props.secret ? buildEnvExportCommand(props.secret) : '')
</script>

<style scoped>
.mcp-issued,
.issued-secret,
.issued-verification {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-2);
  overflow-wrap: anywhere;
  font-size: var(--text-sm);
  line-height: 1.6;
}

.mcp-issued { gap: var(--space-4); }
p { margin: 0; }
.issued-warning { color: var(--color-warning-text); }
.issued-hint, .issued-verification > div { color: var(--color-text-secondary); font-size: var(--text-xs); }
.issued-secret {
  padding-bottom: var(--space-4);
  border-bottom: 1px solid var(--color-border-subtle);
}

.secret-row {
  display: flex;
  align-items: center;
  gap: var(--space-1);
  flex-wrap: wrap;
}
.secret-row > :first-child { margin-inline-end: auto; }
.secret-value { user-select: all; }
code { font: var(--text-xs)/1.6 var(--font-mono); }
.issued-verification > .btn { justify-self: start; }
summary { cursor: pointer; color: var(--color-primary); padding-block: var(--space-2); }
[role="alert"] { color: var(--color-danger-text); }
</style>
