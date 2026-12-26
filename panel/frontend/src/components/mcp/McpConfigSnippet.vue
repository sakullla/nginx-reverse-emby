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
    <span class="config-path">{{ t('mcpCenter.wizard.clients.' + spec.i18nKey + '.fileHint') }}</span>
    <p v-if="state === 'error'" role="alert">{{ t('mcpCenter.copyError') }}</p>
    <pre
      :class="{ compact }"
      :data-testid="compact ? 'mcp-issued-config' : 'mcp-template'"
      tabindex="0"
      :aria-label="t('mcpCenter.wizard.configLabel')"
    ><code>{{ snippet }}</code></pre>
  </div>
</template>

<script setup>
import { computed } from 'vue'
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
const { state, copy } = useCopyFeedback(snippet)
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
.config-path {
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  overflow-wrap: anywhere;
}

pre {
  margin: 0;
  max-height: 25rem;
  padding: var(--space-3);
  border-radius: var(--radius-md);
  color: var(--color-text-primary);
  background: var(--color-bg-subtle);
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
