<template>
  <div class="mcp-verify">
    <p v-if="!secret" class="hint">{{ t('mcpCenter.wizard.tokenHint') }}</p>
    <div class="verify-controls">
      <input
        v-if="!secret"
        ref="input"
        type="password"
        autocomplete="off"
        spellcheck="false"
        autocapitalize="off"
        :aria-label="t('mcpCenter.issued.tokenLabel')"
        placeholder="nre_mcp_…"
        :disabled="checking"
        data-testid="mcp-verify-input"
        @keydown.enter.prevent="verify"
      >
      <BaseButton
        variant="secondary"
        size="sm"
        :loading="checking"
        data-testid="mcp-verify-tools"
        @click="verify"
      >
        {{ checking ? t('mcpCenter.issued.verifying') : t('mcpCenter.issued.verifyBtn') }}
      </BaseButton>
    </div>
    <div v-if="result" role="status" data-testid="mcp-verify-result">
      <span>{{ t('mcpCenter.issued.protocolLabel') }} {{ result.version }}</span>
      <details v-if="result.tools.length">
        <summary>{{ t('mcpCenter.issued.visibleToolsLabel', { count: result.tools.length }) }}</summary>
        <div v-for="tool in result.tools" :key="tool.name" class="verified-tool">
          <code>{{ tool.name }}</code>
          <span v-if="tool.operations.length">operation = {{ tool.operations.join(', ') }}</span>
        </div>
      </details>
      <span v-else>{{ t('mcpCenter.issued.verifyNoTools') }}</span>
    </div>
    <p v-else-if="error" role="alert">{{ error }}</p>
  </div>
</template>

<script setup>
import { ref, watch } from 'vue'
import { BaseButton } from '../base'
import { useI18n } from '../../i18n'
import { useMcpCheck } from './useMcpCheck'

const props = defineProps({ secret: { type: String, default: '' } })
const { t } = useI18n()
const input = ref(null)
const { checking, result, error, check, reset } = useMcpCheck()
watch(() => props.secret, reset, { flush: 'sync' })

function verify() {
  if (checking.value) return
  if (props.secret) return check(props.secret)
  // Keep pasted credentials out of reactive state, history and config snippets.
  const token = input.value.value.trim().replace(/^Bearer\s+/i, '')
  input.value.value = ''
  if (!/^nre_mcp_[A-Za-z0-9_-]+$/.test(token)) {
    reset()
    error.value = t('mcpCenter.errors.tokenFormat')
    input.value.focus()
    return
  }
  check(token)
}
</script>

<style scoped>
.mcp-verify {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-2);
  font-size: var(--text-sm);
  overflow-wrap: anywhere;
}
.verify-controls { display: flex; align-items: center; flex-wrap: wrap; gap: var(--space-2); }
input {
  box-sizing: border-box;
  min-width: 0;
  max-width: 100%;
  flex: 1 1 10rem;
  min-height: var(--control-height-md);
  padding-inline: var(--space-3);
  font: inherit;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  color: var(--color-text-primary);
}
p { margin: 0; }
.hint, [role="status"] { color: var(--color-text-secondary); font-size: var(--text-xs); }
summary { cursor: pointer; color: var(--color-primary); padding-block: var(--space-2); }
.verified-tool { display: grid; margin-bottom: var(--space-2); }
.verified-tool code { color: var(--color-text-primary); }
[role="alert"] { color: var(--color-danger-text); }
</style>
