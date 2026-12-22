<template>
  <div class="mcp" data-testid="settings-mcp">
    <BaseCallout v-if="denied" tone="warning">{{ en ? 'Only system administrators can manage AI clients.' : '只有系统管理员可管理 AI 客户端。' }}</BaseCallout>
    <template v-else>
      <BaseCallout v-if="error && !editing && !pending" tone="danger" role="alert">{{ error }} <BaseButton variant="ghost" size="sm" @click="load">{{ en ? 'Retry' : '重试' }}</BaseButton></BaseCallout>
      <SectionCard :title="t('settings.tabs.mcp')" :description="en ? 'Streamable HTTP · Dedicated Bearer credentials' : 'Streamable HTTP · 独立 Bearer 凭据'">
        <template #actions>
          <BaseSwitch :model-value="settings?.enabled === true" :disabled="busy || !settings || !can('*')" :label="settings?.enabled ? (en ? 'Enabled' : '已启用') : (en ? 'Disabled' : '已关闭')" data-testid="mcp-switch" @update:model-value="toggle" />
        </template>
        <div class="stack">
          <span v-if="settings && !can('*')">{{ en ? 'Changing the global switch requires full permissions (*). You can manage your own clients.' : '全局开关需要全部权限（*）。你可以管理自己签发的客户端授权。' }}</span>
          <div class="line">
            <CopyField :value="endpoint" />
            <BaseButton size="sm" variant="secondary" :loading="checking" :disabled="!settings?.enabled" data-testid="mcp-check" @click="check(false)">{{ en ? 'Check endpoint' : '检查连接' }}</BaseButton>
          </div>
          <span v-if="checkMessage && !secret" role="status">{{ checkMessage }}</span>
          <BaseCallout v-if="!secure" tone="warning">{{ en ? 'Remote access requires HTTPS. Use HTTPS or connect from a loopback address to issue a credential.' : '远程访问需要 HTTPS。请使用 HTTPS 或在本机通过回环地址签发凭据。' }}</BaseCallout>
          <details>
            <summary>{{ en ? 'Connect Codex' : '连接 Codex' }}</summary>
            <div class="stack">
              <span>{{ en ? 'Provide NRE_MCP_TOKEN through the client environment. Add this section to ~/.codex/config.toml and restart Codex.' : '在客户端环境中设置 NRE_MCP_TOKEN，将以下片段加入 ~/.codex/config.toml 并重启 Codex。' }}</span>
              <CopyField :value="mcpTemplate(endpoint)" data-testid="mcp-template" />
              <span>{{ en ? 'Local HTTP requires loopback. Check the credential and expiry for 401, TLS or Origin for 403, and enablement or the proxy path for 404.' : '本机 HTTP 仅支持回环地址。401 请检查凭据与到期时间，403 请检查 HTTPS 和来源，404 请检查开关及反代路径。' }}</span>
            </div>
          </details>
        </div>
      </SectionCard>

      <SectionCard :title="en ? 'Client grants' : '客户端授权'" :description="en ? 'Effective access is also limited by the issuer’s current permissions and resource quotas.' : '实际权限还受签发人当前权限、资源范围和配额限制。'">
        <template #actions>
          <BaseButton variant="primary" :disabled="!settings?.enabled || !secure || busy" data-testid="mcp-add" @click="edit(null)">{{ en ? 'New client' : '添加客户端' }}</BaseButton>
        </template>
        <div class="stack">
          <span v-if="!clients.length">{{ settings?.enabled ? (en ? 'No grants yet. New clients start with read access only.' : '暂无授权。新客户端默认只读。') : (en ? 'Enable MCP to issue credentials. Audit records remain available while disabled.' : '启用后可签发凭据。关闭时仍可查询历史审计记录。') }}</span>
          <article v-for="client in clients" :key="client.id" class="stack">
            <div class="line">
              <strong>{{ client.name }}</strong>
              <BaseBadge :tone="inactive(client) ? 'neutral' : 'primary'">{{ state(client) }}</BaseBadge>
              <CopyField :value="client.id" inline />
            </div>
            <span>{{ en ? 'Effective actions' : '实际可用操作' }} · {{ (settings.enabled && !inactive(client) ? client.effective_actions || [] : []).map(actionLabel).join(' · ') || '—' }}</span>
            <span>{{ en ? 'Last used' : '最近使用' }} · {{ date(client.last_used_at) }}　{{ en ? 'Expires' : '到期' }} · {{ date(client.expires_at) }}</span>
            <details>
              <summary>{{ en ? 'Review scope' : '查看授权范围' }}</summary>
              <div class="stack">
                <span>{{ en ? 'Issuer' : '签发人' }} · {{ client.issuer_id }}</span>
                <span>{{ client.actions.map(actionLabel).join(' · ') }}</span>
                <span v-for="(label, key) in scopeLabels" :key="key">{{ label[en ? 1 : 0] }} · {{ client[key]?.join(', ') || '—' }}</span>
                <span>{{ en ? 'Requests/min' : '每分钟请求上限' }} · {{ client.requests_per_minute }}　{{ en ? 'Concurrent checks' : '并发诊断' }} · {{ client.max_diagnostics }}</span>
              </div>
            </details>
            <div class="line">
              <BaseButton size="sm" variant="secondary" :disabled="busy" @click="auditClient(client.id)">{{ en ? 'Audit' : '调用记录' }}</BaseButton>
              <template v-if="!inactive(client)">
                <BaseButton size="sm" variant="secondary" :disabled="busy" data-testid="mcp-restrict" @click="edit(client)">{{ en ? 'Restrict' : '缩权' }}</BaseButton>
                <BaseButton size="sm" variant="secondary" :disabled="busy || !secure" data-testid="mcp-rotate" @click="ask('rotate', client)">{{ en ? 'Rotate' : '轮换凭据' }}</BaseButton>
                <BaseButton size="sm" variant="danger-soft" :disabled="busy" data-testid="mcp-revoke" @click="ask('revoke', client)">{{ en ? 'Revoke' : '撤销' }}</BaseButton>
              </template>
            </div>
          </article>
        </div>
      </SectionCard>

      <section ref="auditSection">
        <SectionCard :title="en ? 'Audit log' : '审计记录'">
          <form class="filters" @submit.prevent="query(1)">
            <label v-for="(label, key) in filters" :key="key">
              {{ label[en ? 1 : 0] }}
              <BaseInput v-model="params[key]" :data-testid="'mcp-query-' + key" />
            </label>
            <label>{{ en ? 'From' : '开始时间' }}<input v-model="params.from" type="datetime-local" /></label>
            <label>{{ en ? 'To' : '结束时间' }}<input v-model="params.to" type="datetime-local" /></label>
            <BaseButton type="submit" variant="secondary" :loading="searching">{{ en ? 'Search' : '查询' }}</BaseButton>
          </form>
          <div class="stack">
            <span v-if="auditError" role="alert">{{ auditError }}</span>
            <div class="line">
              <span>{{ en ? 'Results' : '共计' }} · {{ total }}</span>
              <BaseButton size="sm" variant="ghost" :disabled="page <= 1 || searching" @click="query(page - 1)">{{ en ? 'Previous' : '上一页' }}</BaseButton>
              <BaseButton size="sm" variant="ghost" :disabled="page * 20 >= total || searching" @click="query(page + 1)">{{ en ? 'Next' : '下一页' }}</BaseButton>
            </div>
            <article v-for="item in records" :key="item.id || item.created_at" class="stack">
              <div class="line"><strong>{{ item.tool || item.action }}</strong><BaseBadge>{{ item.status }}</BaseBadge>{{ date(item.created_at) }}</div>
              <span>{{ [item.actor_id, item.client_id, item.decision, item.fields].filter(Boolean).join(' · ') }}</span>
              <span v-if="item.receipt_id || item.operation_id">{{ [item.receipt_id, item.operation_id, item.source_receipt_id].filter(Boolean).join(' · ') }}</span>
              <span v-if="item.before || item.after">{{ item.before || '—' }} → {{ item.after || '—' }}</span>
              <BaseButton v-if="item.service_id" size="sm" variant="ghost" :to="{ name: 'service-detail', params: { id: String(item.service_id) }, query: { tab: 'history' } }">
                #{{ item.service_id }} · {{ en ? 'Review and restore' : '查看历史与恢复' }}
              </BaseButton>
            </article>
          </div>
        </SectionCard>
      </section>
      <McpGrantDialog v-if="editing" :client="selected" :actions="selected?.actions || settings.actions" :error="error" :busy="busy" @cancel="cancel" @save="save" />
      <ConfirmDialog :model-value="!!pending" :title="pendingTitle" :message="en ? 'The old credential will immediately stop working.' : '原凭据将立即失效。'" :loading="busy" :error="error" @cancel="cancel" @confirm="confirm" />
      <BaseModal :model-value="!!secret" :title="en ? 'Save this credential now' : '请立即保存凭据'" :close-on-click-modal="false" show-footer @update:model-value="forget">
        <div class="stack" data-testid="mcp-issued">
          <BaseCallout tone="warning">{{ en ? 'Shown once. Store it in a secret manager. Never paste it into chat.' : '凭据仅显示一次。请保存到密码管理器，不要粘贴到聊天中。' }}</BaseCallout>
          <CopyField :value="secret" />
          <BaseButton variant="secondary" :loading="checking" @click="check(true)">{{ en ? 'Test tool discovery' : '验证工具发现' }}</BaseButton>
          <span role="status">{{ checkMessage }}</span>
        </div>
        <template #footer><BaseButton variant="primary" data-testid="mcp-forget" @click="forget">{{ en ? 'Saved' : '已保存' }}</BaseButton></template>
      </BaseModal>
    </template>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { BaseBadge, BaseButton, BaseCallout, BaseInput, BaseModal, BaseSwitch, ConfirmDialog, CopyField, SectionCard } from '../base'
import { mcpAdmin } from '../../api'
import { useAccessControl } from '../../context/useAccessControl'
import { useI18n } from '../../i18n'
import { actionNames, scopeLabels, checkMcp, mcpTemplate } from './mcpModel'
import McpGrantDialog from './McpGrantDialog.vue'

const { t, isEnglish: en } = useI18n()
const { actor, can, refreshActor } = useAccessControl()
const denied = ref(false)
const settings = ref(null)
const clients = ref([])
const records = ref([])
const total = ref(0)
const page = ref(1)
const busy = ref(false)
const searching = ref(false)
const checking = ref(false)
const error = ref('')
const auditError = ref('')
const secret = ref('')
const checkMessage = ref('')
const editing = ref(false)
const selected = ref(null)
const pending = ref('')
const params = ref({})
const auditSection = ref(null)
const filters = {
  client_id: ['客户端 ID', 'Client ID'], service_id: ['服务 ID', 'Service ID'], operation_id: ['操作或回执 ID', 'Operation or receipt ID'],
  action: ['操作', 'Action'], status: ['状态', 'Status']
}
const endpoint = new URL('/mcp', location.origin).href
const secure = location.protocol === 'https:' || ['127.0.0.1', 'localhost', '[::1]'].includes(location.hostname)
const date = iso => iso ? new Date(iso).toLocaleString(en.value ? 'en-US' : 'zh-CN') : '—'
const actionLabel = key => actionNames[key]?.[en.value ? 1 : 0] || key
const inactive = client => client.revoked_at || (client.expires_at && new Date(client.expires_at) <= new Date())
const pendingTitle = computed(() => (pending.value === 'rotate' ? (en.value ? 'Rotate credential' : '轮换凭据') : (en.value ? 'Revoke access' : '撤销授权')) + ' · ' + (selected.value?.name || ''))
let active = true
let controller

function state(client) {
  if (client.revoked_at) return en.value ? 'Revoked' : '已撤销'
  if (inactive(client)) return en.value ? 'Expired' : '已到期'
  return settings.value?.enabled ? (en.value ? 'Enabled' : '已启用') : (en.value ? 'Paused' : '已暂停')
}

function fail(err) {
  const status = err?.response?.status || err?.status
  if (status === 403) return en.value ? 'Permission denied. Review the grant and its scope.' : '没有权限，请核对授权与范围。'
  if (status === 400 || status === 409) return en.value ? 'Invalid scope. Existing permissions cannot be expanded.' : '请检查授权格式。已有权限不能扩大。'
  return en.value ? 'Request failed. Check the connection and storage.' : '请求失败，请检查连接和存储。'
}

async function query(nextPage) {
  if (searching.value) return
  searching.value = true
  auditError.value = ''
  try {
    const q = { ...params.value, page: nextPage, page_size: 20 }
    for (const key of ['from', 'to']) if (q[key]) q[key] = new Date(q[key]).toISOString()
    const result = await mcpAdmin('audit', { params: q })
    records.value = result.items || []
    total.value = result.total
    page.value = nextPage
  } catch (err) {
    auditError.value = fail(err)
  } finally {
    searching.value = false
  }
}

function auditClient(id) {
  params.value = { client_id: id }
  query(1)
  auditSection.value?.scrollIntoView({ behavior: 'smooth' })
}

async function run(action) {
  if (busy.value || denied.value) return
  busy.value = true
  error.value = ''
  try {
    if (action) await action()
    const [state, list] = await Promise.all([mcpAdmin('settings'), mcpAdmin('clients')])
    settings.value = state
    clients.value = list.items || []
    await query(1)
  } catch (err) {
    if (!settings.value && err?.response?.status === 403) denied.value = true
    error.value = fail(err)
  } finally {
    busy.value = false
  }
}

async function load() {
  try {
    if (!actor.value) await refreshActor()
    denied.value = !can('system.admin')
    if (!denied.value) await run()
  } catch (err) {
    error.value = fail(err)
  }
}

function toggle(enabled) {
  if (!can('*')) return
  run(() => mcpAdmin('settings', { method: 'PUT', data: { enabled } }))
}

function edit(client) {
  error.value = ''
  selected.value = client
  editing.value = true
}

function ask(action, client) {
  error.value = ''
  selected.value = client
  pending.value = action
}

function cancel() {
  editing.value = false
  pending.value = ''
  selected.value = null
  error.value = ''
}

function issue(result) {
  if (!active) return
  cancel()
  forget()
  secret.value = result.token || ''
}

function save(data) {
  const path = selected.value ? 'clients/' + encodeURIComponent(selected.value.id) : 'clients'
  const method = selected.value ? 'PATCH' : 'POST'
  run(async () => issue(await mcpAdmin(path, { method, data })))
}

function confirm() {
  const path = 'clients/' + encodeURIComponent(selected.value.id) + '/' + pending.value
  run(async () => issue(await mcpAdmin(path, { method: 'POST' })))
}

function forget() {
  controller?.abort()
  controller = null
  checking.value = false
  secret.value = ''
  checkMessage.value = ''
}

async function check(authenticated) {
  if (checking.value) return
  checking.value = true
  checkMessage.value = ''
  controller = new AbortController()
  const request = controller
  const signal = request.signal
  const timeout = setTimeout(() => request.abort(), 10000)
  try {
    const result = await checkMcp(authenticated ? secret.value : '', signal)
    if (controller !== request || signal.aborted) return
    checkMessage.value = result.reachable
      ? (en.value ? 'Endpoint reachable. A dedicated credential is required.' : '连接正常，服务要求专用凭据。')
      : [result.version, ...result.tools].join(' · ')
  } catch {
    if (active && controller === request && (!authenticated || secret.value)) checkMessage.value = en.value ? 'Check HTTPS, Origin, credential and proxy path.' : '请检查 HTTPS、来源、凭据与反代路径。'
  } finally {
    clearTimeout(timeout)
    if (controller === request) checking.value = false
  }
}

onMounted(load)
onBeforeUnmount(() => {
  active = false
  forget()
})
</script>

<style scoped>
.mcp, .stack, .filters, .filters label { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-3); min-width: 0; }
.mcp { gap: var(--space-5); }
.stack, .filters { font-size: var(--text-sm); overflow-wrap: anywhere; line-height: 1.55; }
.line { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); min-width: 0; }
.stack article { border-top: 1px solid var(--color-border); padding-top: var(--space-3); gap: var(--space-2); justify-items: start; }
.stack span, .filters label { color: var(--color-text-secondary); }
.stack summary { color: var(--color-primary); cursor: pointer; }
.stack details[open] > div { margin-top: var(--space-2); }
.stack :deep(.copy-field) { max-width: 100%; min-width: 0; }
.stack :deep(.copy-field__value) { white-space: pre-wrap; overflow-wrap: anywhere; }
.filters { grid-template-columns: repeat(auto-fit, minmax(min(100%, 175px), 1fr)); align-items: end; margin-bottom: var(--space-3); }
.filters label { gap: var(--space-1); }
.filters input { min-width: 0; background: transparent; color: inherit; border: 1px solid var(--color-border); font: inherit; padding: var(--space-2); border-radius: var(--radius-md); }
</style>
