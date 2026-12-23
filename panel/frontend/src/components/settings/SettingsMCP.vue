<template>
  <div class="mcp-center" data-testid="settings-mcp">
    <BaseCallout v-if="denied" tone="warning">
      {{ t('mcpCenter.denied') }}
    </BaseCallout>

    <template v-else>
      <BeginnerTip
        :title="t('mcpCenter.beginnerTip.title')"
        :description="t('mcpCenter.beginnerTip.desc')"
        :badge="true"
        icon="i-ph-sparkle"
        tone="accent"
        compact
        dismissible
        storage-key="nre:tip:mcp"
      />

      <BaseCallout v-if="error && !editing && !pending" tone="danger" live>
        <div class="mcp-center__error-row">
          <span>{{ error }}</span>
          <BaseButton variant="ghost" size="sm" @click="load">{{ t('common.retry') }}</BaseButton>
        </div>
      </BaseCallout>

      <SectionCard
        :title="t('settings.tabs.mcp')"
        :description="t('mcpCenter.hero.subtitle')"
        data-testid="mcp-hero-card"
      >
        <template #actions>
          <div class="mcp-hero__header-actions">
            <BaseBadge
              v-if="settings"
              :tone="settings.enabled ? 'success' : 'neutral'"
              dot
              size="md"
              data-testid="mcp-status-badge"
            >
              {{ settings.enabled ? t('mcpCenter.hero.enabled') : t('mcpCenter.hero.disabled') }}
            </BaseBadge>
            <BaseSwitch
              :model-value="settings?.enabled === true"
              :disabled="busy || !settings || !can('*')"
              :label="settings?.enabled ? t('mcpCenter.hero.enabled') : t('mcpCenter.hero.disabled')"
              data-testid="mcp-switch"
              @update:model-value="toggle"
            />
          </div>
        </template>

        <div class="mcp-hero">
          <div class="mcp-hero__metrics">
            <div class="mcp-hero__metric">
              <span class="mcp-hero__metric-label">{{ t('mcpCenter.hero.metrics.activeClients') }}</span>
              <strong class="mcp-hero__metric-value">{{ activeClientsCount }}</strong>
            </div>
            <div class="mcp-hero__metric">
              <span class="mcp-hero__metric-label">{{ t('mcpCenter.hero.metrics.inactiveClients') }}</span>
              <strong class="mcp-hero__metric-value">{{ inactiveClientsCount }}</strong>
            </div>
            <div class="mcp-hero__metric">
              <span class="mcp-hero__metric-label">{{ t('mcpCenter.hero.metrics.toolsCount') }}</span>
              <strong class="mcp-hero__metric-value">{{ catalogTools.length }}</strong>
            </div>
            <div class="mcp-hero__metric">
              <span class="mcp-hero__metric-label">{{ t('mcpCenter.hero.metrics.recentCalls') }}</span>
              <strong class="mcp-hero__metric-value">{{ total }}</strong>
            </div>
          </div>

          <BaseCallout v-if="settings && !can('*')" tone="info" compact>
            {{ t('mcpCenter.hero.globalSwitchReadOnly') }}
          </BaseCallout>

          <div class="mcp-hero__endpoint-block">
            <div class="mcp-hero__endpoint-head">
              <span class="mcp-hero__endpoint-label">{{ t('mcpCenter.hero.endpointLabel') }}</span>
              <BaseBadge v-if="secure" tone="success" dot size="sm">
                {{ isHttpsOrigin ? t('mcpCenter.hero.secureHttps') : t('mcpCenter.hero.secureLoopback') }}
              </BaseBadge>
            </div>
            <div class="mcp-hero__endpoint-row">
              <CopyField :value="endpoint" :label="t('mcpCenter.hero.endpointLabel')" class="mcp-hero__copy" />
              <BaseButton
                size="sm"
                variant="secondary"
                :loading="checking && !secret"
                :disabled="!settings?.enabled"
                data-testid="mcp-check"
                @click="check(false)"
              >
                {{ checking && !secret ? t('mcpCenter.hero.checking') : t('mcpCenter.hero.checkEndpoint') }}
              </BaseButton>
            </div>
          </div>

          <div class="mcp-hero__quick-connect">
            <CommandSnippet
              :command="quickConnectCommand"
              :label="t('mcpCenter.hero.quickConnectLabel')"
              wrap
            />
            <p class="mcp-hero__quick-hint">{{ t('mcpCenter.hero.quickConnectHint') }}</p>
          </div>

          <BaseCallout
            v-if="endpointCheckState.message && !secret"
            :tone="endpointCheckState.ok ? 'success' : 'danger'"
            compact
            live
          >
            {{ endpointCheckState.message }}
          </BaseCallout>

          <BaseCallout
            v-if="!secure"
            tone="warning"
            :title="t('mcpCenter.hero.insecureTitle')"
          >
            {{ t('mcpCenter.hero.insecureBody') }}
          </BaseCallout>
        </div>
      </SectionCard>

      <SectionCard
        :title="t('mcpCenter.clients.title')"
        :description="t('mcpCenter.clients.description')"
        data-testid="mcp-clients-card"
      >
        <template #actions>
          <BaseButton
            variant="primary"
            :disabled="!settings?.enabled || !secure || busy"
            data-testid="mcp-add"
            @click="edit(null)"
          >
            {{ t('mcpCenter.clients.addBtn') }}
          </BaseButton>
        </template>

        <SkeletonList v-if="initialLoading" :rows="2" />
        <div v-else-if="clients.length" class="mcp-center__clients">
          <McpClientCard
            v-for="client in clients"
            :key="client.id"
            :client="client"
            :global-enabled="settings?.enabled === true"
            :secure="secure"
            :busy="busy"
            @audit="auditClient"
            @restrict="edit"
            @rotate="ask('rotate', $event)"
            @revoke="ask('revoke', $event)"
          />
        </div>
        <EmptyState
          v-else
          :title="settings?.enabled ? t('mcpCenter.clients.emptyEnabledTitle') : t('mcpCenter.clients.emptyDisabledTitle')"
          :description="settings?.enabled ? t('mcpCenter.clients.emptyEnabledDesc') : t('mcpCenter.clients.emptyDisabledDesc')"
          compact
        />
      </SectionCard>

      <McpConnectWizard :endpoint="endpoint" />

      <McpToolCatalog :tools="catalogTools" />

      <section ref="auditSection" class="mcp-center__audit-wrap">
        <McpAuditPanel
          :settings="settings"
          :clients="clients"
          :records="records"
          :total="total"
          :page="page"
          :page-size="AUDIT_PAGE_SIZE"
          :searching="searching"
          :error="auditError"
          :filters="params"
          :sync-revision="auditSyncRevision"
          @update:filters="params = $event"
          @search="searchAudit"
          @page="query"
          @reset="resetAudit"
        />
      </section>

      <McpGrantDialog
        v-if="editing"
        :client="selected"
        :actions="selected?.actions || settings?.actions || []"
        :error="error"
        :busy="busy"
        @cancel="cancel"
        @save="save"
      />

      <ConfirmDialog
        :model-value="Boolean(pending)"
        :title="pendingTitle"
        :message="pendingMessage"
        :loading="busy"
        :error="error"
        @cancel="cancel"
        @confirm="confirm"
      />

      <McpIssuedModal
        :secret="secret"
        :endpoint="endpoint"
        :checking="checking && Boolean(secret)"
        :verify-result="verifyResult"
        :verify-error="verifyError"
        @verify="check(true)"
        @forget="forget"
      />
    </template>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { BaseBadge, BaseButton, BaseCallout, BaseSwitch, BeginnerTip, CommandSnippet, ConfirmDialog, CopyField, EmptyState, SectionCard, SkeletonList } from '../base'
import McpConnectWizard from '../mcp/McpConnectWizard.vue'
import McpToolCatalog from '../mcp/McpToolCatalog.vue'
import McpClientCard from '../mcp/McpClientCard.vue'
import McpIssuedModal from '../mcp/McpIssuedModal.vue'
import McpAuditPanel from '../mcp/McpAuditPanel.vue'
import McpGrantDialog from './McpGrantDialog.vue'
import { mcpAdmin } from '../../api'
import { useAccessControl } from '../../context/useAccessControl'
import { useI18n } from '../../i18n'
import { buildClientConfig, checkMcp, isSecureOrigin, toolCatalogList } from './mcpModel'

const AUDIT_PAGE_SIZE = 20

const { t } = useI18n()
const { actor, can, refreshActor } = useAccessControl()

const denied = ref(false)
const initialLoading = ref(true)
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
const endpointCheckState = ref({ ok: false, message: '' })
const verifyResult = ref(null)
const verifyError = ref('')
const editing = ref(false)
const selected = ref(null)
const pending = ref('')
const params = ref({})
const auditSyncRevision = ref(0)
const auditSection = ref(null)

const endpoint = new URL('/mcp', location.origin).href
const quickConnectCommand = buildClientConfig('claude-code', endpoint)
const isHttpsOrigin = location.protocol === 'https:'
const secure = isSecureOrigin(location)

const catalogTools = computed(() => toolCatalogList(settings.value))

function isClientInactive(client) {
  return Boolean(client.revoked_at || (client.expires_at && new Date(client.expires_at) <= new Date()))
}

const activeClientsCount = computed(() => clients.value.filter((client) => !isClientInactive(client)).length)
const inactiveClientsCount = computed(() => clients.value.length - activeClientsCount.value)

const pendingTitle = computed(() => {
  const name = selected.value?.name || ''
  return pending.value === 'rotate'
    ? t('mcpCenter.clients.confirmRotateTitle', { name })
    : t('mcpCenter.clients.confirmRevokeTitle', { name })
})

const pendingMessage = computed(() => (
  pending.value === 'rotate'
    ? t('mcpCenter.clients.confirmRotateMessage')
    : t('mcpCenter.clients.confirmRevokeMessage')
))

let active = true
let controller = null

function fail(err) {
  const status = err?.response?.status || err?.status
  if (status === 403) return t('mcpCenter.errors.forbidden')
  if (status === 400 || status === 409) return t('mcpCenter.errors.invalidScope')
  return t('mcpCenter.errors.requestFailed')
}

async function query(nextPage, overrideFilters = null) {
  if (searching.value) return
  searching.value = true
  auditError.value = ''
  try {
    const source = overrideFilters || params.value
    const q = { page: nextPage, page_size: AUDIT_PAGE_SIZE }
    for (const [key, val] of Object.entries(source)) {
      if (val === '' || val === null || val === undefined) continue
      if (key === 'from' || key === 'to') {
        const parsed = new Date(val)
        if (!Number.isNaN(parsed.getTime())) q[key] = parsed.toISOString()
      } else {
        q[key] = String(val).trim()
      }
    }
    const result = await mcpAdmin('audit', { params: q })
    if (!active) return
    records.value = result.items || []
    total.value = Number(result.total ?? records.value.length)
    page.value = nextPage
  } catch (err) {
    if (active) auditError.value = fail(err)
  } finally {
    if (active) searching.value = false
  }
}

function searchAudit(nextFilters) {
  params.value = { ...nextFilters }
  query(1, params.value)
}

function resetAudit() {
  params.value = {}
  query(1, {})
}

function auditClient(id) {
  params.value = { client_id: id }
  auditSyncRevision.value += 1
  query(1, params.value)
  auditSection.value?.scrollIntoView?.({ behavior: 'smooth' })
}

async function run(action) {
  if (busy.value || denied.value) return
  busy.value = true
  error.value = ''
  try {
    if (action) await action()
    const [nextSettings, list] = await Promise.all([mcpAdmin('settings'), mcpAdmin('clients')])
    if (!active) return
    settings.value = nextSettings
    clients.value = list.items || []
    await query(1)
  } catch (err) {
    if (!settings.value && err?.response?.status === 403) denied.value = true
    error.value = fail(err)
  } finally {
    busy.value = false
    initialLoading.value = false
  }
}

async function load() {
  try {
    if (!actor.value && typeof refreshActor === 'function') await refreshActor()
    denied.value = !can('system.admin')
    if (!denied.value) await run()
    else initialLoading.value = false
  } catch (err) {
    error.value = fail(err)
    initialLoading.value = false
  }
}

function toggle(enabled) {
  if (!can('*')) return
  endpointCheckState.value = { ok: false, message: '' }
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
  verifyResult.value = null
  verifyError.value = ''
  endpointCheckState.value = { ok: false, message: '' }
}

function diagnoseCheckError(err, timedOut) {
  if (timedOut || err?.name === 'AbortError') return t('mcpCenter.errors.checkTimeout')
  const status = err?.status || err?.response?.status
  if (status === 401) return t('mcpCenter.errors.check401')
  if (status === 403) return t('mcpCenter.errors.check403')
  if (status === 404) return t('mcpCenter.errors.check404')
  if (!status && !err?.protocol) return t('mcpCenter.errors.checkNetwork')
  return t('mcpCenter.errors.checkFailed')
}

async function check(authenticated) {
  if (checking.value) return
  checking.value = true
  if (authenticated) {
    verifyResult.value = null
    verifyError.value = ''
  } else {
    endpointCheckState.value = { ok: false, message: '' }
  }
  controller = new AbortController()
  const request = controller
  const signal = request.signal
  let timedOut = false
  const timeout = setTimeout(() => {
    timedOut = true
    request.abort()
  }, 10000)
  try {
    const result = await checkMcp(authenticated ? secret.value : '', signal)
    if (controller !== request || signal.aborted || !active) return
    if (authenticated) {
      verifyResult.value = { version: result.version, tools: result.tools || [] }
    } else if (result.reachable) {
      endpointCheckState.value = { ok: true, message: t('mcpCenter.hero.endpointReachable') }
    }
  } catch (err) {
    if (active && controller === request && (!authenticated || secret.value)) {
      const message = diagnoseCheckError(err, timedOut || signal.aborted)
      if (authenticated) verifyError.value = message
      else endpointCheckState.value = { ok: false, message }
    }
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
.mcp-center {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-5);
  min-width: 0;
}

.mcp-center__error-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.mcp-hero {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.mcp-hero__header-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-2-5);
}

.mcp-hero__metrics {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 145px), 1fr));
  gap: var(--space-2-5);
  min-width: 0;
}

.mcp-hero__metric {
  display: grid;
  gap: var(--space-1);
  padding: var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  min-width: 0;
}

.mcp-hero__quick-connect {
  display: grid;
  gap: var(--space-1-5);
  min-width: 0;
}

.mcp-hero__quick-hint {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.5;
}

.mcp-hero__metric-label {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.mcp-hero__metric-value {
  font-size: var(--text-xl);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  font-variant-numeric: tabular-nums;
  line-height: 1.2;
}

.mcp-hero__endpoint-block {
  display: grid;
  gap: var(--space-1-5);
  min-width: 0;
}

.mcp-hero__endpoint-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.mcp-hero__endpoint-label {
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
}

.mcp-hero__endpoint-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.mcp-hero__copy {
  flex: 1 1 260px;
  min-width: 0;
}

.mcp-center__clients {
  display: grid;
  gap: var(--space-3);
  min-width: 0;
}

.mcp-center__audit-wrap {
  min-width: 0;
}
</style>
