<template>
  <div class="mcp-wizard" data-testid="mcp-connect-wizard">
    <McpConfigSnippet v-model="client" :endpoint="endpoint" />
    <ol>
      <li v-for="step in [1, 2, 3]" :key="step">
        {{ t('mcpCenter.wizard.clients.' + spec.i18nKey + '.step' + step) }}
      </li>
    </ol>
    <details v-if="client !== 'vscode'">
      <summary>{{ t('mcpCenter.wizard.envExportLabel') }}</summary>
      <CopyField value='export NRE_MCP_TOKEN="&lt;your-token&gt;"' :label="t('mcpCenter.issued.envCmdLabel')" />
    </details>
    <details>
      <summary>{{ t('mcpCenter.wizard.troubleshootTitle') }}</summary>
      <p v-for="code in [401, 403, 404]" :key="code">{{ t('mcpCenter.wizard.codes.c' + code) }}</p>
    </details>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { CopyField } from '../base'
import { useI18n } from '../../i18n'
import { WIZARD_CLIENTS } from '../settings/mcpModel'
import McpConfigSnippet from './McpConfigSnippet.vue'

defineProps({ endpoint: { type: String, required: true } })
const client = defineModel({ type: String, required: true })
const { t } = useI18n()
const spec = computed(() => WIZARD_CLIENTS.find(item => item.id === client.value) || WIZARD_CLIENTS[0])
</script>

<style scoped>
.mcp-wizard {
  font-size: var(--text-sm);
  line-height: 1.65;
  overflow-wrap: anywhere;
}

ol {
  display: grid;
  gap: var(--space-2);
  margin: var(--space-4) 0;
  padding-inline-start: var(--space-5);
}

li::marker { color: var(--color-text-secondary); }
details { border-top: 1px solid var(--color-border-subtle); }
details[open] { padding-bottom: var(--space-3); }
summary { cursor: pointer; padding-block: var(--space-3); font-weight: var(--font-medium); }
summary:hover { color: var(--color-primary); }
p { margin: 0 0 var(--space-2); color: var(--color-text-secondary); }
</style>
