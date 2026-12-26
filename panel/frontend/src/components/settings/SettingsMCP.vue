<template>
  <div class="mcp-center" data-testid="settings-mcp">
    <BaseCallout v-if="denied" tone="warning">{{ t('mcpCenter.denied') }}</BaseCallout>
    <template v-else>
      <SectionCard>
        <div class="mcp-hero" data-testid="mcp-hero-card">
          <div class="mcp-heading">
            <h2>{{ t('settings.tabs.mcp') }}</h2>
            <BaseSwitch
              :model-value="settings?.enabled === true"
              :disabled="busy || !settings || !can('*')"
              :aria-label="t('settings.tabs.mcp')"
              :label="settings ? t(settings.enabled ? 'mcpCenter.hero.enabled' : 'mcpCenter.hero.disabled') : ''"
              data-testid="mcp-switch"
              @update:model-value="toggle"
            />
          </div>
          <p v-if="settings && !can('*')" class="mcp-hint">{{ t('mcpCenter.hero.globalSwitchReadOnly') }}</p>
          <p v-else-if="settings && !settings.enabled" class="mcp-hint">{{ t('mcpCenter.hero.subtitle') }}</p>
          <div class="mcp-endpoint">
            <CopyField :value="endpoint" :label="t('mcpCenter.hero.endpointLabel')" inline />
            <BaseButton
              size="sm"
              variant="ghost"
              :loading="checking && !secret"
              :disabled="!settings?.enabled || busy"
              data-testid="mcp-check"
              @click="check(false)"
            >
              {{ checking && !secret ? t('mcpCenter.hero.checking') : t('mcpCenter.hero.checkEndpoint') }}
            </BaseButton>
          </div>
          <p v-if="endpointCheckState.message && !secret" class="mcp-hint" :class="{ 'mcp-error': !endpointCheckState.ok }" role="status">
            {{ endpointCheckState.message }}
          </p>
          <BaseCallout v-if="!secure" tone="warning" compact :title="t('mcpCenter.hero.insecureTitle')">
            {{ t('mcpCenter.hero.insecureBody') }}
          </BaseCallout>
          <div v-if="error && !editing && !pending" class="mcp-error" role="alert">
            {{ error }}
            <BaseButton variant="ghost" size="sm" :loading="busy" @click="load">{{ t('common.retry') }}</BaseButton>
          </div>
        </div>

        <BaseTabs ref="navigation" :model-value="view" :tabs="tabs" :aria-label="t('settings.tabs.mcp')" page-navigation @update:model-value="openView" />
        <div :id="'tab-panel-' + view" role="tabpanel" :aria-label="t('mcpCenter.nav.' + view)" class="mcp-panel">
          <div v-show="view === 'clients'" data-testid="mcp-clients-card">
            <div class="mcp-toolbar">
              <BaseInput
                v-if="clients.length > 6 || search"
                v-model="search"
                input-type="search"
                :aria-label="t('mcpCenter.clients.search')"
                :placeholder="t('mcpCenter.clients.search')"
                data-testid="mcp-client-search"
              />
              <span v-else-if="clients.length" class="mcp-hint">{{ t('mcpCenter.clients.count', { count: clients.length }) }}</span>
              <BaseButton
                variant="primary"
                :disabled="!settings?.enabled || !settings?.actions?.length || !secure || busy"
                data-testid="mcp-add"
                @click="edit(null)"
              >
                <span class="i-ph-plus-bold" aria-hidden="true"></span>
                {{ t('mcpCenter.clients.addBtn') }}
              </BaseButton>
            </div>
            <SkeletonList v-if="initialLoading" :count="2" />
            <p v-else-if="settings?.enabled && !settings.actions?.length" class="mcp-hint">
              {{ t('mcpCenter.errors.forbidden') }}
            </p>
            <div v-if="filteredClients.length" class="mcp-clients">
              <McpClientCard
                v-for="client in filteredClients"
                :key="client.id"
                :client="client"
                :global-enabled="settings?.enabled === true"
                :secure="secure"
                :busy="busy"
                :now="now"
                @audit="auditClient"
                @restrict="edit"
                @rotate="ask('rotate', $event)"
                @revoke="ask('revoke', $event)"
              />
            </div>
            <p v-else-if="search" class="mcp-empty" role="status">
              {{ t('mcpCenter.clients.noMatches') }}
              <BaseButton size="sm" variant="ghost" @click="search = ''">{{ t('mcpCenter.clients.clear') }}</BaseButton>
            </p>
            <p v-else-if="!initialLoading && settings" class="mcp-empty">
              {{ t(settings.enabled ? 'mcpCenter.clients.emptyEnabledDesc' : 'mcpCenter.clients.emptyDisabledDesc') }}
            </p>
          </div>
          <McpConnectWizard v-model="configClient" v-if="visited.has('connect')" v-show="view === 'connect'" :endpoint="endpoint" />
          <McpToolCatalog v-if="visited.has('catalog')" v-show="view === 'catalog'" :tools="catalogTools" />
          <McpAuditPanel
            v-if="visited.has('audit')"
            v-show="view === 'audit'"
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
        </div>
      </SectionCard>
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
        v-model="configClient"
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
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { useIntervalFn } from '@vueuse/core'
import { BaseButton, BaseCallout, BaseInput, BaseSwitch, BaseTabs, ConfirmDialog, CopyField, SectionCard, SkeletonList } from '../base'
import McpConnectWizard from '../mcp/McpConnectWizard.vue'
import McpToolCatalog from '../mcp/McpToolCatalog.vue'
import McpClientCard from '../mcp/McpClientCard.vue'
import McpIssuedModal from '../mcp/McpIssuedModal.vue'
import McpAuditPanel from '../mcp/McpAuditPanel.vue'
import McpGrantDialog from './McpGrantDialog.vue'
import { mcpAdmin } from '../../api'
import { useAccessControl } from '../../context/useAccessControl'
import { useI18n } from '../../i18n'
import { checkMcp, isSecureOrigin, toolCatalogList } from './mcpModel'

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
const view = ref('clients')
const configClient = ref('claude-code')
const navigation = ref(null)
const visited = reactive(new Set(['clients']))
const search = ref('')
const now = ref(Date.now())
useIntervalFn(() => { now.value = Date.now() }, 15000)
const appliedFilters = ref({})
let queryRevision = 0

const tabs = computed(() => ['clients', 'audit', 'connect', 'catalog'].map(id => ({
  id,
  label: t('mcpCenter.nav.' + id),
  testId: 'mcp-' + id + '-toggle'
})))
const filteredClients = computed(() => {
  const q = search.value.trim().toLowerCase()
  if (!q) return clients.value
  return clients.value.filter(client => [client.name, client.id, client.issuer_id].some(value =>
    String(value || '').toLowerCase().includes(q)
  ))
})

const endpoint = new URL('/mcp', location.origin).href
const secure = isSecureOrigin(location)

const catalogTools = computed(() => toolCatalogList(settings.value))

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

function openView(next) {
  view.value = next
  visited.add(next)
  if (next === 'audit') query(page.value)
}

async function query(nextPage) {
  if (!active || denied.value) return
  const revision = ++queryRevision
  searching.value = true
  auditError.value = ''
  try {
    const source = appliedFilters.value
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
    if (!active || queryRevision !== revision) return
    records.value = result.items || []
    total.value = Number(result.total ?? records.value.length)
    page.value = nextPage
  } catch (err) {
    if (active && queryRevision === revision) auditError.value = fail(err)
  } finally {
    if (active && queryRevision === revision) searching.value = false
  }
}

function searchAudit(nextFilters) {
  params.value = { ...nextFilters }
  appliedFilters.value = { ...nextFilters }
  return query(1)
}

function resetAudit() {
  searchAudit({})
}

function auditClient(id) {
  view.value = 'audit'
  visited.add('audit')
  auditSyncRevision.value++
  searchAudit({ client_id: id })
  nextTick(() => {
    const tab = navigation.value?.$el?.querySelector('[data-value="audit"]')
    tab?.focus({ preventScroll: true })
    tab?.scrollIntoView?.({ block: 'nearest' })
  })
}

async function run(action) {
  if (busy.value || denied.value || !active) return
  busy.value = true
  error.value = ''
  try {
    if (action) await action()
    if (!active) return
    const [nextSettings, list] = await Promise.all([mcpAdmin('settings'), mcpAdmin('clients')])
    if (!active) return
    settings.value = nextSettings
    clients.value = list.items || []
    if (view.value === 'audit') query(1)
  } catch (err) {
    if (!active) return
    if (!settings.value && (err?.status || err?.response?.status) === 403) denied.value = true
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
  if (busy.value || !can('*') || !settings.value) return
  forget()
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

function issue(result, expectedToken = false) {
  if (!active) return
  cancel()
  forget()
  if (expectedToken) {
    secret.value = typeof result?.token === 'string' ? result.token.trim() : ''
    search.value = ''
    if (!secret.value) error.value = t('mcpCenter.errors.noToken')
  }
}

function save(data) {
  const path = selected.value ? 'clients/' + encodeURIComponent(selected.value.id) : 'clients'
  const method = selected.value ? 'PATCH' : 'POST'
  run(async () => issue(await mcpAdmin(path, { method, data }), method === 'POST'))
}

function confirm() {
  const path = 'clients/' + encodeURIComponent(selected.value.id) + '/' + pending.value
  const rotating = pending.value === 'rotate'
  run(async () => issue(await mcpAdmin(path, { method: 'POST' }), rotating))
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
  if (checking.value || !active || (authenticated && !secret.value)) return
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
  container: mcp / inline-size;
  min-width: 0;
}

.mcp-hero {
  display: grid;
  gap: var(--space-2);
  min-width: 0;
  font-size: var(--text-sm);
}

.mcp-heading,
.mcp-endpoint,
.mcp-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.mcp-heading h2 {
  margin: 0;
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
}

.mcp-endpoint { justify-content: flex-start; }
.mcp-endpoint > :first-child { min-width: 0; max-width: 100%; }
.mcp-hint, .mcp-empty {
  margin: 0;
  font-size: var(--text-sm);
  line-height: 1.65;
  color: var(--color-text-secondary);
  overflow-wrap: anywhere;
}
.mcp-empty { padding-block: var(--space-4); }
.mcp-error { color: var(--color-danger-text); }
.mcp-center :deep(.base-tabs--page) {
  background: var(--color-bg-surface);
  border-color: var(--color-border-subtle);
}

.mcp-panel { min-width: 0; }
.mcp-toolbar > .base-input { min-width: 0; flex: 1 1 12rem; max-width: 28rem; }
.mcp-toolbar > .btn { margin-inline-start: auto; }
.mcp-clients { margin-top: var(--space-1); }

@container mcp (max-width: 420px) {
  .mcp-heading h2 { font-size: var(--text-base); }
  .mcp-toolbar > .base-input { flex-basis: 100%; }
  .mcp-endpoint { gap: var(--space-1); }
  .mcp-endpoint > .btn { padding-inline: var(--space-1); }
  .mcp-toolbar > .btn { padding-inline: var(--space-2); }
}
</style>
