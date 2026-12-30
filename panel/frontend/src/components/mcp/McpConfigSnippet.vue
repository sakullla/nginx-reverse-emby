<template>
  <div class="config-snippet">
    <div class="config-toolbar">
      <BaseSelect
        v-model="client"
        :options="clients"
        :aria-label="t('mcpCenter.wizard.title')"
        :data-testid="compact ? 'mcp-issued-client' : 'mcp-wizard-client'"
      />
      <BaseButton
        size="sm"
        variant="secondary"
        :data-testid="compact ? 'mcp-issued-copy' : 'mcp-template-copy'"
        @click="copy"
      >
        <span :class="state === 'copied' ? 'i-ph-check' : 'i-ph-copy'" aria-hidden="true"></span>
        {{ state === 'copied' ? t('common.copied') : t('mcpCenter.wizard.copyConfig') }}
      </BaseButton>
    </div>
    <p v-if="state === 'error'" role="alert">{{ t('mcpCenter.copyError') }}</p>
    <div class="config-code">
      <div class="config-path">
        <span class="i-ph-file-code" aria-hidden="true"></span>
        <span>{{ t('mcpCenter.wizard.clients.' + spec.i18nKey + '.fileHint') }}</span>
        <b>{{ format }}</b>
      </div>
      <pre
        ref="code"
        :class="{ compact }"
        :data-testid="compact ? 'mcp-issued-config' : 'mcp-template'"
        tabindex="0"
        :aria-label="t('mcpCenter.wizard.configLabel')"
        @keydown.ctrl.a.prevent="selectSnippet"
        @keydown.meta.a.prevent="selectSnippet"
      ><code><span v-for="(part, index) in parts" :key="index" :class="{ reference: index % 2 }">{{ part }}</span></code></pre>
    </div>
  </div>
</template>

<script setup>
import { computed, nextTick, ref } from 'vue'
import { BaseButton, BaseSelect } from '../base'
import { useCopyFeedback } from '../../composables/useCopyFeedback'
import { useI18n } from '../../i18n'
import { WIZARD_CLIENTS, buildClientConfig } from '../settings/mcpModel'

const props = defineProps({
  endpoint: { type: String, required: true },
  compact: Boolean
})
const client = defineModel({ type: String, required: true })
const { t } = useI18n()
const clients = computed(() => WIZARD_CLIENTS.map(item => ({
  value: item.id,
  label: t('mcpCenter.wizard.clients.' + item.i18nKey + '.label')
})))
const spec = computed(() => WIZARD_CLIENTS.find(item => item.id === client.value) || WIZARD_CLIENTS[0])
// Config templates use a token reference. This component never receives a credential.
const snippet = computed(() => buildClientConfig(spec.value.id, props.endpoint))
const code = ref(null)
const parts = computed(() => snippet.value.split(/(NRE_MCP_TOKEN|nre-mcp-token)/g))
const format = computed(() => {
  if (client.value === 'codex') return 'TOML'
  return ['claude-code', 'generic-http'].includes(client.value) ? 'Bash / Zsh' : 'JSON'
})
const { state, copy: copySnippet } = useCopyFeedback(snippet)

function selectSnippet() {
  if (code.value) window.getSelection()?.selectAllChildren(code.value)
}

async function copy() {
  const result = await copySnippet()
  if (!result || result.ok) return
  await nextTick()
  code.value?.focus()
  selectSnippet()
}
</script>

<style scoped>
.config-snippet {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-2);
  min-width: 0;
}

.config-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  flex-wrap: wrap;
}

.config-toolbar > :first-child { flex: 1 1 9rem; max-width: 16rem; }
.config-code {
  min-width: 0;
  border-radius: var(--radius-lg);
  color: #edf2ff;
  background: #111c34;
  border: 1px solid #23324e;
}
.config-path {
  display: flex;
  align-items: center;
  padding: var(--space-2) var(--space-3);
  border-bottom: 1px solid #2d3b57;
  gap: var(--space-2);
  font-size: var(--text-xs);
  color: #c5d0e5;
  overflow-wrap: anywhere;
}
.config-path > [aria-hidden] { font-size: 1.125rem; color: #9cc1ff; flex-shrink: 0; }
.config-path b { font-weight: var(--font-medium); color: #9cc1ff; margin-inline-start: auto; white-space: nowrap; }
.reference { color: #8ae5c6; }
pre:focus-visible { outline: 2px solid #98caff; outline-offset: -2px; }
pre {
  margin: 0;
  max-height: 25rem;
  padding: var(--space-3);
  border-radius: var(--radius-md);
  color: inherit;
  background: transparent;
  font: var(--text-xs)/1.65 var(--font-mono);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  user-select: all;
  overflow: auto;
  tab-size: 2;
}

pre.compact { max-height: 10rem; }
p { margin: 0; color: var(--color-danger-text); font-size: var(--text-sm); }
</style>
