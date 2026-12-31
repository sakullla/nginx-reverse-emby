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
          <CopyButton
            :value="secret"
            :label="t('mcpCenter.issued.copyToken')"
            :allow-manual-copy="visible"
            :error-message="!visible ? t('mcpCenter.issued.maskedCopyFailed') : ''"
            show-label
            data-testid="mcp-copy-token"
          />
        </div>
        <code v-if="visible" class="secret-value" data-testid="mcp-issued-token" dir="ltr">{{ secret }}</code>
        <div class="secret-row" data-testid="mcp-issued-env">
          <code>NRE_MCP_TOKEN</code>
          <CopyButton
            :value="envCommand"
            :label="t('mcpCenter.issued.envCmdLabel')"
            :allow-manual-copy="visible"
            :error-message="!visible ? t('mcpCenter.issued.maskedCopyFailed') : ''"
            show-label
            data-testid="mcp-copy-env"
          />
        </div>
        <p class="issued-hint">{{ t('mcpCenter.issued.envCmdHint') }}</p>
      </div>
      <McpConfigSnippet v-model="client" :endpoint="endpoint" compact />
      <McpVerification :secret="secret" />
    </div>
    <template #footer>
      <BaseButton variant="primary" data-testid="mcp-forget" @click="$emit('forget')">
        {{ t('mcpCenter.issued.savedBtn') }}
      </BaseButton>
    </template>
  </BaseModal>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { BaseButton, BaseModal } from '../base'
import CopyButton from '../common/CopyButton.vue'
import McpConfigSnippet from './McpConfigSnippet.vue'
import McpVerification from './McpVerification.vue'
import { useI18n } from '../../i18n'
import { buildEnvExportCommand } from '../settings/mcpModel'

const props = defineProps({
  secret: { type: String, default: '' },
  endpoint: { type: String, required: true }
})
defineEmits(['forget'])
const client = defineModel({ type: String, required: true })

const { t } = useI18n()
const visible = ref(false)
function concealWhenHidden() {
  if (document.hidden) visible.value = false
}
onMounted(() => document.addEventListener('visibilitychange', concealWhenHidden))
onBeforeUnmount(() => document.removeEventListener('visibilitychange', concealWhenHidden))
watch(() => props.secret, () => { visible.value = false }, { flush: 'sync' })
const envCommand = computed(() => props.secret ? buildEnvExportCommand(props.secret) : '')
</script>

<style scoped>
.mcp-issued,
.issued-secret {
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
.issued-hint { color: var(--color-text-secondary); font-size: var(--text-xs); }

.secret-row {
  display: flex;
  align-items: center;
  gap: var(--space-1);
  flex-wrap: wrap;
}
.secret-row > :first-child { margin-inline-end: auto; }
.secret-value { user-select: all; }
code { font: var(--text-xs)/1.6 var(--font-mono); }
</style>
