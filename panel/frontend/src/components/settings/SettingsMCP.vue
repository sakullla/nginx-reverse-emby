<template>
  <div class="mcp-center" data-testid="settings-mcp">
    <BaseCallout v-if="denied" tone="warning">{{ t('mcpCenter.denied') }}</BaseCallout>
    <template v-else>
      <SectionCard>
        <BaseTabs ref="navigation" :model-value="view" :tabs="tabs" :aria-label="t('settings.tabs.mcp')" page-navigation @update:model-value="openView" />
        <div :id="'tab-panel-' + view" role="tabpanel" :aria-label="t('mcpCenter.nav.' + view)" class="mcp-panel">
          <div v-if="error && !editing && !pending" class="mcp-error" role="alert">
            {{ error }}
            <BaseButton variant="ghost" size="sm" :loading="busy" @click="load">{{ t('common.retry') }}</BaseButton>
          </div>
          <BaseCallout v-if="!secure && (view === 'clients' || view === 'connect')" tone="warning" compact :title="t('mcpCenter.hero.insecureTitle')">
            {{ t('mcpCenter.hero.insecureBody') }}
          </BaseCallout>
          <div v-show="view === 'clients'" data-testid="mcp-clients-card">
            <div class="mcp-hero" data-testid="mcp-hero-card">
              <div class="mcp-heading">
                <h2>{{ t('mcpCenter.hero.title') }}</h2>
                <span v-if="settings" class="mcp-state" data-testid="mcp-state" :data-enabled="settings.enabled" role="status">
                  {{ t(settings.enabled ? 'mcpCenter.hero.enabled' : 'mcpCenter.hero.disabled') }}
                </span>
                <BaseButton
                  variant="ghost"
                  size="sm"
                  class="mcp-reload"
                  :aria-label="t('mcpCenter.hero.reload')"
                  :title="t('mcpCenter.hero.reload')"
                  :loading="busy"
                  data-testid="mcp-refresh"
                  @click="load"
                >
                  <span v-if="!busy" class="i-ph-arrow-clockwise" aria-hidden="true"></span>
                </BaseButton>
                <BaseButton
                  v-if="settings && !settings.enabled && can('*')"
                  variant="primary"
                  :disabled="busy"
                  data-testid="mcp-enable"
                  @click="toggle(true)"
                >{{ t('mcpCenter.hero.resume') }}</BaseButton>
                <BaseButton
                  v-else-if="settings?.enabled"
                  variant="primary"
                  :disabled="!settings.actions?.length || !secure || busy"
                  data-testid="mcp-add"
                  @click="edit(null)"
                >
                  <span class="i-ph-plus-bold" aria-hidden="true"></span>
                  {{ t('mcpCenter.clients.addBtn') }}
                </BaseButton>
                <BaseActionMenu
                  v-if="settings?.enabled && can('*')"
                  :label="t('common.moreActions') + ' · ' + t('mcpCenter.hero.title')"
                  :items="[{ id: 'pause', label: t('mcpCenter.hero.pause'), disabled: busy, tone: 'danger' }]"
                  data-testid="mcp-manage"
                  @select="toggle(false)"
                />
              </div>
              <p v-if="settings && !can('*')" class="mcp-hint">{{ t('mcpCenter.hero.globalSwitchReadOnly') }}</p>
              <p v-if="settings && !settings.enabled && activeClients.length" class="mcp-hint">
                {{ t('mcpCenter.hero.activeHint', { count: activeClients.length }) }}
              </p>
              <div v-if="settings?.enabled" class="mcp-endpoint">
                <span class="i-ph-plugs-connected" aria-hidden="true"></span>
                <span class="mcp-endpoint-label">{{ t('mcpCenter.hero.endpoint') }}</span>
                <CopyField :value="endpoint" :label="t('mcpCenter.hero.endpointLabel')" inline wrap data-testid="mcp-endpoint-copy" />
              </div>
            </div>
            <SettingsListFilters
              v-if="clients.length"
              v-model="clientFilter"
              :options="filterOptions"
              :label="t('mcpCenter.hero.filterLabel')"
              data-testid="mcp-client-filters"
            />
            <BaseInput
              v-if="clients.length > 6 || search"
              v-model="search"
              input-type="search"
              :aria-label="t('mcpCenter.clients.search')"
              :placeholder="t('mcpCenter.clients.search')"
              data-testid="mcp-client-search"
            />
            <SkeletonList v-if="initialLoading" :count="2" />
            <p v-else-if="settings?.enabled && !settings.actions?.length" class="mcp-hint">
              {{ t('mcpCenter.errors.forbidden') }}
            </p>
            <div v-if="filteredClients.length" class="mcp-clients">
              <McpClientCard
                v-for="client in filteredClients"
                :key="client.id"
                :client="client"
                :show-id="duplicateNames.has(client.name)"
                :has-catalog="Boolean(settings?.tools?.length)"
                @tools="showClientTools"
                :global-enabled="settings?.enabled === true"
                :secure="secure"
                :can-reissue="Boolean(settings?.actions?.length)"
                :busy="busy"
                :now="now"
                @audit="auditClient"
                @restrict="edit"
                @reissue="reissue"
                @rotate="ask('rotate', $event)"
                @revoke="ask('revoke', $event)"
              />
            </div>
            <p v-else-if="search || clientFilter !== 'all'" class="mcp-empty" role="status">
              {{ t('mcpCenter.clients.noMatches') }}
              <BaseButton size="sm" variant="ghost" @click="clearFilters">{{ t('mcpCenter.hero.clearFilters') }}</BaseButton>
            </p>
            <p v-else-if="!initialLoading && settings" class="mcp-empty">
              {{ t(settings.enabled ? 'mcpCenter.clients.emptyEnabledDesc' : 'mcpCenter.clients.emptyDisabledDesc') }}
            </p>
            <BaseButton
              v-if="canFoldInactive"
              variant="ghost"
              size="sm"
              :aria-expanded="showInactive"
              data-testid="mcp-toggle-inactive"
              @click="showInactive = !showInactive"
            >
              {{ t('mcpCenter.clients.revokedList', { count: revokedCount }) }}
              <span :class="showInactive ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true"></span>
            </BaseButton>
          </div>
          <McpConnectWizard
            v-if="view === 'connect'"
            :enabled="settings?.enabled === true"
            :busy="busy"
            v-model="configClient"
            :endpoint="endpoint"
            :versions="settings?.protocol_versions"
            :can-verify="settings?.enabled && secure && !secret && !editing"
          />
          <McpToolCatalog
            v-if="visited.has('catalog')"
            v-show="view === 'catalog'"
            v-model:client-id="catalogClient"
            :sync-revision="catalogSyncRevision"
            :settings="settings"
            :clients="clients"
            :now="now"
          />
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
            @retry="query(requestedPage)"
            @reset="resetAudit"
          />
        </div>
      </SectionCard>
      <McpGrantDialog
        v-if="editing"
        :client="selected"
        :expired-client="expiredClient"
        :actions="grantActions"
        :can-manage-ops="can('*')"
        :error="error"
        :busy="busy"
        @cancel="cancel"
        @save="save"
      />

      <ConfirmDialog
        :model-value="Boolean(pending)"
        :title="pendingTitle"
        :message="pendingMessage"
        :detail="selected?.id || ''"
        :confirm-text="pendingLabel"
        :tone="pending === 'rotate' || pending === 'resume' ? 'warning' : 'danger'"
        :loading="busy"
        :error="error"
        @cancel="cancel"
        @confirm="confirm"
      />

      <McpIssuedModal
        v-model="configClient"
        :secret="secret"
        :endpoint="endpoint"
        @forget="forget"
      />
    </template>
  </div>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { useIntervalFn } from '@vueuse/core'
import { BaseActionMenu, BaseButton, BaseCallout, BaseInput, BaseTabs, ConfirmDialog, CopyField, SectionCard, SkeletonList } from '../base'
import McpConnectWizard from '../mcp/McpConnectWizard.vue'
import McpToolCatalog from '../mcp/McpToolCatalog.vue'
import McpClientCard from '../mcp/McpClientCard.vue'
import McpIssuedModal from '../mcp/McpIssuedModal.vue'
import McpAuditPanel from '../mcp/McpAuditPanel.vue'
import McpGrantDialog from './McpGrantDialog.vue'
import { mcpAdmin } from '../../api'
import { useAccessControl } from '../../context/useAccessControl'
import { useI18n } from '../../i18n'
import { NON_WRITE_ACTIONS, activeClientActions, isExpiringClient, isInactiveClient, isSecureOrigin } from './mcpModel'
import SettingsListFilters from './SettingsListFilters.vue'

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
const requestedPage = ref(1)
const busy = ref(false)
const searching = ref(false)
const error = ref('')
const auditError = ref('')
const secret = ref('')
const editing = ref(false)
const selected = ref(null)
const expiredClient = ref(null)
const pending = ref('')
const params = ref({})
const auditSyncRevision = ref(0)
const catalogSyncRevision = ref(0)
const catalogClient = ref('')
const view = ref('clients')
const configClient = ref('claude-code')
const navigation = ref(null)
const visited = reactive(new Set(['clients']))
const search = ref('')
const showInactive = ref(false)
const now = ref(Date.now())
useIntervalFn(() => { now.value = Date.now() }, 15000)
const appliedFilters = ref({})
let queryRevision = 0

const tabs = computed(() => ['clients', 'audit', 'connect', 'catalog'].map(id => ({
  id,
  label: t('mcpCenter.nav.' + id),
  testId: 'mcp-' + id + '-toggle'
})))
const activeClients = computed(() => clients.value.filter(client => !isInactiveClient(client, now.value)))
// Expired clients still have a next action. Only fold deliberately revoked credentials.
const nonRevokedClients = computed(() => clients.value.filter(client => !client.revoked_at))
const revokedCount = computed(() => clients.value.length - nonRevokedClients.value.length)
const clientFilter = ref('all')
const filters = [
  { key: 'all', icon: 'i-ph-key', match: () => true },
  { key: 'writing', icon: 'i-ph-pencil-simple',
    match: client => activeClientActions(client, now.value, settings.value?.enabled).some(key => !NON_WRITE_ACTIONS.has(key)) },
  { key: 'expiring', icon: 'i-ph-timer', tone: 'warning', match: client => isExpiringClient(client, now.value) },
  { key: 'unlimited', icon: 'i-ph-infinity', match: client => !client.expires_at && !client.revoked_at }
]
const canFoldInactive = computed(() => clientFilter.value === 'all' && revokedCount.value > 0 && nonRevokedClients.value.length > 0 && !search.value.trim())
const matchingClients = computed(() => {
  const q = search.value.trim().toLowerCase()
  if (!q) return clients.value
  return clients.value.filter(client => [client.name, client.id, client.issuer_id].some(value =>
    String(value || '').toLowerCase().includes(q)
  ))
})
const filterOptions = computed(() => filters.map(({ key, icon, tone, match }) => ({
  key, icon, tone, label: t('mcpCenter.hero.' + key), count: matchingClients.value.filter(match).length
})))
const filteredClients = computed(() => {
  if (canFoldInactive.value && !showInactive.value) return nonRevokedClients.value
  const selected = filters.find(filter => filter.key === clientFilter.value)
  return matchingClients.value.filter(selected.match)
})
const duplicateNames = computed(() => {
  const seen = new Set()
  const duplicates = new Set()
  for (const client of clients.value) {
    if (seen.has(client.name)) duplicates.add(client.name)
    seen.add(client.name)
  }
  return duplicates
})

function clearFilters() {
  search.value = ''
  clientFilter.value = 'all'
}

const endpoint = new URL('/mcp', location.origin).href
const secure = isSecureOrigin(location)

const grantActions = computed(() => (settings.value?.actions || []).filter(action =>
  !selected.value || (selected.value.actions?.includes(action) && selected.value.effective_actions?.includes(action))
))

const pendingLabel = computed(() => {
  if (pending.value === 'resume') return t('mcpCenter.hero.resume')
  if (pending.value === 'pause') return t('mcpCenter.hero.pause')
  return t(pending.value === 'rotate' ? 'mcpCenter.clients.rotateBtn' : 'mcpCenter.clients.revokeBtn')
})
const pendingTitle = computed(() => {
  if (pending.value === 'resume') return t('mcpCenter.hero.resumeTitle')
  if (pending.value === 'pause') return t('mcpCenter.hero.pauseTitle')
  const name = selected.value?.name || ''
  return pending.value === 'rotate'
    ? t('mcpCenter.clients.confirmRotateTitle', { name })
    : t('mcpCenter.clients.confirmRevokeTitle', { name })
})

const pendingMessage = computed(() => {
  if (pending.value === 'resume') return t('mcpCenter.hero.resumeMessage', { count: activeClients.value.length })
  if (pending.value === 'pause') return t('mcpCenter.hero.pauseMessage', { count: activeClients.value.length })
  return t(pending.value === 'rotate' ? 'mcpCenter.clients.confirmRotateMessage' : 'mcpCenter.clients.confirmRevokeMessage')
})

let active = true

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
  requestedPage.value = nextPage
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
    if (active && queryRevision === revision) {
      if ((err?.response?.status || err?.status) === 403) clearAccess()
      else auditError.value = fail(err)
    }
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

function focusView(viewId) {
  nextTick(() => {
    const tab = navigation.value?.$el?.querySelector('[data-value="' + viewId + '"]')
    tab?.focus({ preventScroll: true })
    tab?.scrollIntoView?.({ block: 'nearest' })
  })
}

function auditClient(id) {
  view.value = 'audit'
  visited.add('audit')
  auditSyncRevision.value++
  searchAudit({ client_id: id })
  focusView('audit')
}

function showClientTools(id) {
  catalogClient.value = id
  catalogSyncRevision.value++
  openView('catalog')
  focusView('catalog')
}

function clearAccess() {
  denied.value = true
  queryRevision++
  searching.value = false
  cancel()
  forget()
  settings.value = null
  clients.value = []
  records.value = []
  total.value = 0
}

async function run(action) {
  if (busy.value || denied.value || !active) return
  busy.value = true
  error.value = ''
  try {
    if (action) await action()
    if (!active || denied.value) return
    const [nextSettings, list] = await Promise.all([mcpAdmin('settings'), mcpAdmin('clients')])
    if (!active || denied.value) return
    settings.value = nextSettings
    clients.value = list.items || []
    if (view.value === 'audit') query(1)
  } catch (err) {
    if (!active) return
    if ((err?.response?.status || err?.status) === 403) clearAccess()
    error.value = fail(err)
  } finally {
    busy.value = false
    initialLoading.value = false
  }
}

async function load() {
  try {
    if (!actor.value && typeof refreshActor === 'function') await refreshActor()
    if (!can('system.admin')) {
      clearAccess()
      initialLoading.value = false
      return
    }
    await run()
  } catch (err) {
    error.value = fail(err)
    initialLoading.value = false
  }
}

function toggle(enabled) {
  if (busy.value || !can('*') || !settings.value) return
  forget()
  if (!enabled || activeClients.value.length) {
    ask(enabled ? 'resume' : 'pause', null)
    return
  }
  setEnabled(enabled)
}

function setEnabled(enabled) {
  if (!can('*')) return
  run(async () => {
    await mcpAdmin('settings', { method: 'PUT', data: { enabled } })
    cancel()
    clearFilters()
  })
}

function reissue(client) {
  if (!secure || busy.value || !settings.value?.enabled || !settings.value?.actions?.length ||
      client.revoked_at || !isInactiveClient(client, now.value)) return
  edit(null)
  expiredClient.value = client
}

function edit(client) {
  expiredClient.value = null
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
  expiredClient.value = null
  pending.value = ''
  selected.value = null
  error.value = ''
}

function issue(result, expectedToken = false) {
  if (!active || denied.value) return
  cancel()
  forget()
  if (expectedToken) {
    secret.value = typeof result?.token === 'string' ? result.token.trim() : ''
    clearFilters()
    if (!secret.value) error.value = t('mcpCenter.errors.noToken')
  }
}

function save(data) {
  const path = selected.value ? 'clients/' + encodeURIComponent(selected.value.id) : 'clients'
  const method = selected.value ? 'PATCH' : 'POST'
  run(async () => issue(await mcpAdmin(path, { method, data }), method === 'POST'))
}

function confirm() {
  if (pending.value === 'resume' || pending.value === 'pause') return setEnabled(pending.value === 'resume')
  if (!selected.value || !pending.value) return
  const path = 'clients/' + encodeURIComponent(selected.value.id) + '/' + pending.value
  const rotating = pending.value === 'rotate'
  run(async () => issue(await mcpAdmin(path, { method: 'POST' }), rotating))
}

function forget() {
  secret.value = ''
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
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-2);
  min-width: 0;
  font-size: var(--text-sm);
}

.mcp-heading {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-3);
}

.mcp-heading h2 {
  margin: 0;
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
}

.mcp-state { font-size: var(--text-sm); color: var(--color-text-secondary); }
.mcp-state[data-enabled="true"] { color: var(--color-success-text); }
.mcp-heading .mcp-reload { margin-inline-start: auto; font-size: 1.1rem; }
.mcp-endpoint {
  display: flex;
  align-items: center;
  gap: var(--space-1) var(--space-2);
  flex-wrap: wrap;
  min-width: 0;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}
.mcp-endpoint > [aria-hidden] { font-size: 1rem; }
.mcp-endpoint > .copy-field { min-width: 0; max-width: 100%; }
.mcp-hero + .settings-filters { margin-bottom: var(--space-1); }
.settings-filters + .base-input { margin-top: var(--space-3); }
.mcp-hint, .mcp-empty {
  margin: 0;
  font-size: var(--text-sm);
  line-height: 1.65;
  color: var(--color-text-secondary);
  overflow-wrap: break-word;
  word-break: normal;
}
.mcp-empty { padding-block: var(--space-4); }
.mcp-error { color: var(--color-danger-text); }
.mcp-panel { min-width: 0; }
.mcp-clients > * + * { border-top: 1px solid var(--color-border-subtle); }
.mcp-clients + .btn { margin-top: var(--space-4); padding-inline: 0; color: var(--color-text-secondary); }
.mcp-panel :deep(:is(button, input, summary, [tabindex])) { scroll-margin-block: 3.5rem 1rem; }
.mcp-hero + :not(.mcp-clients) { margin-top: var(--space-3); }
.mcp-panel > :is(.mcp-error, .base-callout) { margin-bottom: var(--space-3); }

@container mcp (max-width: 420px) {
  .mcp-heading { gap: var(--space-1-5); }
  .mcp-heading h2 { font-size: var(--text-base); }
  .mcp-heading > .btn { padding-inline: var(--space-2); }
}
@container mcp (max-width: 350px) {
  .mcp-heading { gap: var(--space-1); }
  .mcp-heading [data-testid="mcp-add"] span,
  .mcp-endpoint-label { display: none; }
  .mcp-heading .mcp-reload { padding-inline: var(--space-1); min-width: 2rem; }
  .mcp-heading [data-testid="mcp-add"] { font-size: var(--text-sm); }
}
</style>
