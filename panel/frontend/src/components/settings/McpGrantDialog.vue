<template>
  <BaseModal :model-value="true" :title="client ? (en ? 'Restrict access' : '缩小授权范围') : (en ? 'New client' : '添加客户端')" size="lg" :prevent-close="busy" show-footer @update:model-value="$emit('cancel')">
    <div class="grant">
      <label>{{ en ? 'Client name' : '客户端名称' }}<BaseInput v-model="draft.name" maxlength="128" placeholder="Codex" data-testid="mcp-name" /></label>
      <fieldset>
        <legend>{{ en ? 'Allowed actions' : '允许的操作' }}</legend>
        <div class="grant__actions">
          <label v-for="action in actions" :key="action">
            <input v-model="draft.actions" type="checkbox" :value="action" />
            {{ actionNames[action]?.[en ? 1 : 0] || action }}
          </label>
        </div>
      </fieldset>
      <BaseCallout v-if="writes" tone="warning">
        {{ en ? 'These actions apply directly, without an approval prompt. Grant only the permissions you need.' : '授权内的变更会直接执行，无需人工确认。请仅授予必要权限。' }}
      </BaseCallout>
      <span>{{ en ? 'Separate values with commas. Specify services or groups. If both are set, both must match.' : '多项用逗号分隔。至少指定服务或资源组之一，两者同时设置时取交集。' }}</span>
      <div class="grant__fields">
        <label v-for="(field, key) in scopeLabels" :key="key">
          {{ field[en ? 1 : 0] }}
          <BaseInput v-model="draft[key]" :placeholder="field[2]" :data-testid="'mcp-' + key" />
        </label>
      </div>
      <span>{{ en ? 'For diagnostics, previews and changes, specify nodes, entry domains or ports, and host:port or CIDR:port destinations. Creation also requires a group.' : '诊断、预览和写入需填写节点、入口域名或端口，以及主机或网段加端口的后端目的范围。创建还需要资源组。' }}</span>
      <div class="grant__fields">
        <label>{{ en ? 'Requests/min · 1–6000' : '每分钟请求 · 1–6000' }}<BaseInput v-model="draft.requests_per_minute" type="number" min="1" max="6000" /></label>
        <label>{{ en ? 'Concurrent checks · 1–16' : '并发诊断 · 1–16' }}<BaseInput v-model="draft.max_diagnostics" type="number" min="1" max="16" /></label>
        <label>{{ en ? 'Expiry in local time (optional)' : '到期时间（本地时间，可选）' }}<input v-model="draft.expires_at" type="datetime-local" /></label>
      </div>
      <span v-if="client">{{ en ? 'Only remove existing values, narrow access or reduce limits. To broaden access, issue a new client.' : '仅可移除原有授权、缩小范围或降低上限。扩权请重新签发。' }}</span>
      <BaseCallout v-if="validation || error" tone="warning" role="alert">{{ validation || error }}</BaseCallout>
    </div>
    <template #footer>
      <BaseButton variant="secondary" :disabled="busy" @click="$emit('cancel')">{{ t('common.cancel') }}</BaseButton>
      <BaseButton variant="primary" data-testid="mcp-grant-save" :loading="busy" @click="save">{{ client ? (en ? 'Save restrictions' : '保存限制') : (en ? 'Issue credential' : '签发凭据') }}</BaseButton>
    </template>
  </BaseModal>
</template>

<script setup>
import { computed, ref } from 'vue'
import { BaseModal, BaseInput, BaseButton, BaseCallout } from '../base'
import { useI18n } from '../../i18n'
import { grantDraft, grantInput, validateGrant, scopeLabels, actionNames } from './mcpModel'

const props = defineProps({ client: Object, actions: Array, busy: Boolean, error: String })
const emit = defineEmits(['cancel', 'save'])
const { t, isEnglish: en } = useI18n()
const draft = ref(grantDraft(props.client))
const validation = ref('')
const writes = computed(() => draft.value.actions.some(a => !['read', 'preview', 'diagnose', 'logs'].includes(a)))

function save() {
  const grant = grantInput(draft.value)
  validation.value = validateGrant(grant, en.value)
  if (!validation.value) emit('save', grant)
}
</script>

<style scoped>
.grant, .grant label { display: grid; min-width: 0; gap: var(--space-2); }
.grant { gap: var(--space-4); font-size: var(--text-sm); }
.grant span { color: var(--color-text-secondary); }
.grant fieldset { padding: var(--space-3); border: 1px solid var(--color-border); border-radius: var(--radius-md); min-width: 0; }
.grant__fields, .grant__actions { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 235px), 1fr)); gap: var(--space-3); }
.grant__actions { grid-template-columns: repeat(auto-fit, minmax(min(100%, 135px), 1fr)); }
.grant__actions label { display: flex; align-items: center; cursor: pointer; }
.grant input { min-width: 0; accent-color: var(--color-primary); }
.grant input[type=datetime-local] { font: inherit; padding: var(--space-2); color: inherit; background: transparent; border: 1px solid var(--color-border); border-radius: var(--radius-md); }
</style>
