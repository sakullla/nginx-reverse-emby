<template>
  <div class="mcp-wizard" data-testid="mcp-connect-wizard">
    <div class="endpoint">
      <div class="address">
        <span class="i-ph-plugs-connected" aria-hidden="true"></span>
        <CopyField :value="endpoint" :label="t('mcpCenter.hero.endpointLabel')" inline wrap />
      </div>
      <div class="endpoint-actions">
        <BaseButton
          size="sm"
          variant="ghost"
          :loading="checking"
          :disabled="!enabled || busy"
          data-testid="mcp-check"
          @click="checkEndpoint"
        >
          <span v-if="!checking" class="i-ph-pulse" aria-hidden="true"></span>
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
          <span class="i-ph-key" aria-hidden="true"></span>
          {{ t('mcpCenter.wizard.verifyExisting') }}
        </BaseButton>
      </div>
    </div>
    <p v-if="!enabled && !busy">{{ t('mcpCenter.clients.emptyDisabledTitle') }}</p>
    <BaseCallout v-else-if="result?.reachable || error" compact live :tone="error ? 'danger' : 'success'">
      {{ error || t('mcpCenter.hero.endpointReachable') }}
    </BaseCallout>
    <div v-if="verifying && canVerify" ref="verification" class="verification">
      <McpVerification />
    </div>
    <McpConfigSnippet v-model="client" :endpoint="endpoint" />
    <section class="setup-steps">
      <h3>{{ t('mcpCenter.wizard.stepsTitle') }}</h3>
      <ol role="list">
        <li v-for="step in [1, 2, 3]" :key="step">
          <span aria-hidden="true">{{ step }}</span>
          {{ t('mcpCenter.wizard.clients.' + spec.i18nKey + '.step' + step) }}
        </li>
      </ol>
    </section>
    <details v-if="client !== 'vscode'">
      <summary>{{ t('mcpCenter.wizard.envExportLabel') }}</summary>
      <p>{{ t('mcpCenter.wizard.placeholderOnly') }} {{ t('mcpCenter.wizard.sessionOnly') }}</p>
      <div class="shell-commands">
        <div v-for="entry in commands" :key="entry.shell">
          <strong>{{ entry.shell }}</strong>
          <CopyField :value="entry.command" :label="entry.shell" wrap />
        </div>
      </div>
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
import { BaseButton, BaseCallout, CopyField } from '../base'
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
const commands = [
  { shell: 'Bash / Zsh', command: 'export NRE_MCP_TOKEN="<your-token>"' },
  { shell: 'PowerShell', command: '$env:NRE_MCP_TOKEN = "<your-token>"' }
]
const spec = computed(() => WIZARD_CLIENTS.find(item => item.id === client.value) || WIZARD_CLIENTS[0])
</script>

<style scoped>
.mcp-wizard {
  font-size: var(--text-sm);
  line-height: 1.65;
  overflow-wrap: anywhere;
}

.endpoint, .endpoint-actions, .address {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}
.endpoint { justify-content: space-between; margin-bottom: var(--space-3); }
.address { flex-wrap: nowrap; max-width: 100%; color: var(--color-primary); font-size: 1.125rem; }
.address > [aria-hidden] { flex-shrink: 0; }
.endpoint-actions > .btn { padding-inline: var(--space-1); }
.endpoint-actions [aria-expanded="true"] { color: var(--color-primary); background: var(--color-primary-subtle); }
.verification {
  padding: var(--space-3);
  margin-bottom: var(--space-4);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
}
.mcp-wizard > .base-callout { margin-bottom: var(--space-3); }
.setup-steps { margin-block: var(--space-4); }
h3 { font-size: var(--text-sm); margin: 0 0 var(--space-2); font-weight: var(--font-semibold); }
ol, .shell-commands {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-2);
  list-style: none;
  margin: 0;
  padding: 0;
}
li {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  align-items: baseline;
  gap: var(--space-2);
  color: var(--color-text-secondary);
}
li span {
  display: grid;
  place-items: center;
  width: 1.375rem;
  height: 1.375rem;
  border-radius: var(--radius-full);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-primary);
  background: var(--color-primary-subtle);
}
.shell-commands strong { font-size: var(--text-xs); font-weight: var(--font-medium); }
details { border-top: 1px solid var(--color-border-subtle); }
details[open] { padding-bottom: var(--space-3); }
summary { cursor: pointer; padding-block: var(--space-2-5); font-weight: var(--font-medium); }
summary:hover { color: var(--color-primary); }
p { margin: 0 0 var(--space-2); color: var(--color-text-secondary); }
@container mcp (min-width: 850px) {
  .shell-commands { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
</style>
