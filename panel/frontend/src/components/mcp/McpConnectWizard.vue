<template>
  <div class="mcp-wizard" data-testid="mcp-connect-wizard">
    <div class="endpoint">
      <CopyField :value="endpoint" :label="t('mcpCenter.hero.endpointLabel')" inline />
      <div class="endpoint-actions">
        <BaseButton
          size="sm"
          variant="ghost"
          :loading="checking"
          :disabled="!enabled || busy"
          data-testid="mcp-check"
          @click="checkEndpoint"
        >
          {{ t(checking ? 'mcpCenter.hero.checking' : 'mcpCenter.hero.checkEndpoint') }}
        </BaseButton>
        <BaseButton
          v-if="canVerify"
          size="sm"
          variant="ghost"
          :aria-expanded="verifying"
          data-testid="mcp-open-verify"
          @click="toggleVerification"
        >
          {{ t('mcpCenter.wizard.verifyExisting') }}
        </BaseButton>
      </div>
    </div>
    <p v-if="!enabled && !busy">{{ t('mcpCenter.clients.emptyDisabledTitle') }}</p>
    <p v-else-if="result?.reachable || error" role="status" :class="{ error }">
      {{ error || t('mcpCenter.hero.endpointReachable') }}
    </p>
    <div v-if="verifying && canVerify" ref="verification" class="verification">
      <McpVerification />
    </div>
    <McpConfigSnippet v-model="client" :endpoint="endpoint" />
    <ol>
      <li v-for="step in [1, 2, 3]" :key="step">
        {{ t('mcpCenter.wizard.clients.' + spec.i18nKey + '.step' + step) }}
      </li>
    </ol>
    <details v-if="client !== 'vscode'">
      <summary>{{ t('mcpCenter.wizard.envExportLabel') }}</summary>
      <CopyField value='export NRE_MCP_TOKEN="&lt;your-token&gt;"' :label="t('mcpCenter.issued.envCmdLabel')" inline />
    </details>
    <details>
      <summary>{{ t('mcpCenter.wizard.troubleshootTitle') }}</summary>
      <p v-if="versions?.length">{{ t('mcpCenter.wizard.versions', { versions: versions.join(' · ') }) }}</p>
      <p v-for="code in [401, 403, 404]" :key="code">{{ t('mcpCenter.wizard.codes.c' + code) }}</p>
    </details>
  </div>
</template>

<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { BaseButton, CopyField } from '../base'
import { useI18n } from '../../i18n'
import { WIZARD_CLIENTS } from '../settings/mcpModel'
import McpConfigSnippet from './McpConfigSnippet.vue'
import McpVerification from './McpVerification.vue'
import { useMcpCheck } from './useMcpCheck'

const props = defineProps({ endpoint: { type: String, required: true }, enabled: Boolean, busy: Boolean, canVerify: Boolean, versions: Array })
const { checking, check, result, error, reset } = useMcpCheck()
const verifying = ref(false)
const verification = ref(null)
function checkEndpoint() {
  verifying.value = false
  check()
}

async function toggleVerification() {
  verifying.value = !verifying.value
  reset()
  if (!verifying.value) return
  await nextTick()
  verification.value?.querySelector('input')?.focus()
}
watch(() => props.canVerify, enabled => {
  if (!enabled) verifying.value = false
})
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

.endpoint, .endpoint-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1);
}
.endpoint { justify-content: space-between; margin-bottom: var(--space-3); }
.endpoint > :first-child { min-width: 0; max-width: 100%; }
.endpoint :deep(.copy-field__value) { white-space: normal; overflow-wrap: anywhere; }
.endpoint-actions > .btn { padding-inline: var(--space-1); }
.verification { margin-bottom: var(--space-4); }
.error { color: var(--color-danger-text); }

ol {
  display: grid;
  gap: var(--space-2);
  margin: var(--space-4) 0;
  padding-inline-start: var(--space-5);
}

li::marker { color: var(--color-text-secondary); }
details[open] { padding-bottom: var(--space-3); }
summary { cursor: pointer; padding-block: var(--space-2); font-weight: var(--font-medium); }
summary:hover { color: var(--color-primary); }
p { margin: 0 0 var(--space-2); color: var(--color-text-secondary); }
</style>
