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
                <BaseSwitch
                  :model-value="settings?.enabled === true"
                  :disabled="busy || !settings || !can('*')"
                  :aria-label="t('mcpCenter.hero.title')"
                  data-testid="mcp-switch"
                  @update:model-value="toggle"
                />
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
              <p v-if="settings && !can('*')" class="mcp-hint">{{ t('mcpCenter.hero.globalSwitchReadOnly') }}</p>
              <p v-else-if="settings && !settings.enabled && clients.length" class="mcp-hint">{{ t('mcpCenter.hero.subtitle') }}</p>
            </div>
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
            <BaseButton
              v-if="canFoldInactive"
              variant="ghost"
              size="sm"
              :aria-expanded="showInactive"
              data-testid="mcp-toggle-inactive"
              @click="showInactive = !showInactive"
            >
              {{ t('mcpCenter.clients.inactive', { count: inactiveCount }) }}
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
            @reset="resetAudit"
          />
        </div>
      </SectionCard>
      <McpGrantDialog
        v-if="editing"
        :client="selected"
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
import { BaseButton, BaseCallout, BaseInput, BaseSwitch, BaseTabs, ConfirmDialog, SectionCard, SkeletonList } from '../base'
import McpConnectWizard from '../mcp/McpConnectWizard.vue'
import McpToolCatalog from '../mcp/McpToolCatalog.vue'
import McpClientCard from '../mcp/McpClientCard.vue'
import McpIssuedModal from '../mcp/McpIssuedModal.vue'
import McpAuditPanel from '../mcp/McpAuditPanel.vue'
import McpGrantDialog from './McpGrantDialog.vue'
import { mcpAdmin } from '../../api'
import { useAccessControl } from '../../context/useAccessControl'
import { useI18n } from '../../i18n'
import { isInactiveClient, isSecureOrigin } from './mcpModel'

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
const error = ref('')
const auditError = ref('')
const secret = ref('')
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
const inactiveCount = computed(() => clients.value.length - activeClients.value.length)
const canFoldInactive = computed(() => inactiveCount.value > 0 && activeClients.value.length > 0 && !search.value.trim())
const filteredClients = computed(() => {
  const q = search.value.trim().toLowerCase()
  if (!q) return canFoldInactive.value && !showInactive.value ? activeClients.value : clients.value
  return clients.value.filter(client => [client.name, client.id, client.issuer_id].some(value =>
    String(value || '').toLowerCase().includes(q)
  ))
})

const endpoint = new URL('/mcp', location.origin).href
const secure = isSecureOrigin(location)

const grantActions = computed(() => (settings.value?.actions || []).filter(action =>
  !selected.value || (selected.value.actions?.includes(action) && selected.value.effective_actions?.includes(action))
))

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

.mcp-heading > .btn { margin-inline-start: auto; }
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
.mcp-clients + .btn { margin-top: var(--space-4); padding-inline: 0; color: var(--color-text-secondary); }
.mcp-panel :deep(:is(button, input, summary, [tabindex])) { scroll-margin-block: 3.5rem 1rem; }
.mcp-hero + :not(.mcp-clients) { margin-top: var(--space-3); }
.mcp-panel > :is(.mcp-error, .base-callout) { margin-bottom: var(--space-3); }

@container mcp (max-width: 420px) {
  .mcp-heading h2 { font-size: var(--text-base); }
  .mcp-heading > .btn { padding-inline: var(--space-2); }
}
</style>
