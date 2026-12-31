<template>
  <BaseDrawer
    :model-value="true"
    :title="client ? t('mcpCenter.grant.restrictTitle') : expiredClient ? t('mcpCenter.clients.reissue') : t('mcpCenter.grant.createTitle')"
    :subtitle="client ? t('mcpCenter.grant.restrictSubtitle') : ''"
    size="md"
    mobile-full
    :before-close="guard.guardBeforeClose"
    :prevent-close="busy"
    show-footer
    data-testid="mcp-grant-drawer"
    @update:model-value="emit('cancel')"
  >
    <div ref="form" class="mcp-grant">
      <p v-if="expiredClient" class="mcp-reissue-note" data-testid="mcp-reissue-note">
        {{ t('mcpCenter.grant.reissueHint', { name: expiredClient.name || expiredClient.id }) }}
      </p>
      <BaseField v-slot="field" :label="t('mcpCenter.grant.nameLabel')" required :error="message('name')" data-field="name">
        <BaseInput
          v-model="draft.name"
          :id="field.id"
          :invalid="field.invalid"
          :aria-describedby="field.describedBy"
          :disabled="busy"
          :placeholder="t('mcpCenter.grant.namePlaceholder')"
          data-testid="mcp-name"
        />
      </BaseField>

      <section class="mcp-grant__section" data-field="actions">
        <h4>{{ t('mcpCenter.grant.actionsTitle') }}</h4>
        <BaseSegmented
          v-if="!client"
          class="mcp-grant__presets"
          :lang="locale"
          :model-value="preset"
          :options="presets"
          :aria-label="t('mcpCenter.grant.actionsTitle')"
          block
          @update:model-value="choosePreset"
        />
        <div v-if="preset !== 'custom'" class="mcp-grant__included" data-testid="mcp-service-preview">
          <span v-for="action in selectedServiceActions" :key="action">
            <span class="i-ph-check" aria-hidden="true"></span>{{ t('mcpCenter.actions.' + action) }}
          </span>
        </div>
        <McpResourceSelector
          v-if="preset === 'custom'"
          :model-value="selectedServiceActions"
          data-testid="mcp-actions"
          actions
          :label="t('mcpCenter.grant.actionsTitle')"
          :options="actionOptions"
          :disabled="busy"
          @update:model-value="setServiceActions"
        />
        <div v-if="preset === 'custom' && canGrantDelete" class="mcp-grant__operations">
          <label>
            <input
              type="checkbox"
              :checked="draft.actions.includes('delete')"
              :disabled="busy"
              data-testid="mcp-delete"
              @change="setGuardedAction('delete', $event.target.checked)"
            >
            {{ t('mcpCenter.actions.delete') }}
          </label>
          <p>{{ t('mcpCenter.grant.deleteHint') }}</p>
        </div>
        <fieldset v-if="!isSelected && opsAvailable.length && (preset === 'custom' || preset === 'managed')" class="mcp-grant__operations">
          <legend>{{ t(preset === 'managed' ? 'mcpCenter.grant.managedIncludes' : 'mcpCenter.grant.opsTitle') }}</legend>
          <label v-for="id in opsAvailable" :key="id">
            <input
              type="checkbox"
              :checked="draft.actions.includes(id)"
              :disabled="busy"
              :data-testid="'mcp-ops-' + id"
              @change="setGuardedAction(id, $event.target.checked)"
            >
            {{ t('mcpCenter.actions.' + id) }}
          </label>
          <p v-if="preset === 'custom'">{{ t('mcpCenter.grant.opsHint') }}</p>
        </fieldset>
        <p v-if="message('actions')" class="mcp-grant__error" role="alert">{{ message('actions') }}</p>
        <p v-if="riskMessage" class="mcp-grant__warning">
          <span class="i-ph-warning" aria-hidden="true"></span>
          {{ riskMessage }}
        </p>
        <p v-else-if="preset === 'readonly'">{{ t('mcpCenter.grant.readonlyHint') }}</p>
      </section>

      <section class="mcp-grant__section" data-field="scope">
        <h4>{{ t('mcpCenter.grant.scopeTitle') }}</h4>
        <BaseSegmented
          v-model="draft.resource_scope"
          :options="scopes"
          :aria-label="t('mcpCenter.grant.scopeTitle')"
          block
        />
        <p v-if="message('scope')" class="mcp-grant__error" role="alert">{{ message('scope') }}</p>
        <p v-else>
          {{ t(isSelected ? 'mcpCenter.grant.selectedHint' : 'mcpCenter.grant.allHint') }}
        </p>
        <template v-if="isSelected">
          <BaseCallout v-if="optionsLoadError || staleCount" tone="danger" live compact>
            {{ optionsLoadError ? loadMessage : t('mcpCenter.grant.stale', { count: staleCount }) }}
            <template #actions>
              <BaseButton v-if="staleCount" variant="secondary" size="sm" data-testid="mcp-remove-stale" :disabled="busy" @click="removeStale">
                {{ t('mcpCenter.grant.removeStale') }}
              </BaseButton>
              <BaseButton variant="ghost" size="sm" data-testid="mcp-reload" :disabled="busy" @click="loadOptions(failedKeys)">
                {{ t('common.retry') }}
              </BaseButton>
            </template>
          </BaseCallout>
          <BaseTabs v-model="resourceTab" :tabs="resourceTabs" :aria-label="t('mcpCenter.grant.scopeTitle')" />
          <BaseCallout v-if="missingNodes.length" compact live tone="warning">
            {{ t('mcpCenter.grant.missingNodes', { count: missingNodes.length, nodes: missingNames }) }}
            <details v-if="missingNodes.length > 4" class="mcp-grant__missing">
              <summary>{{ t('mcpCenter.grant.requiredNodes') }}</summary>
              <span v-for="id in missingNodes" :key="id">{{ nodeLabel(id) }}</span>
            </details>
            <template v-if="canIncludeNodes" #actions>
              <BaseButton size="sm" variant="secondary" data-testid="mcp-include-nodes" :disabled="busy" @click="includeNodes">
                {{ t('mcpCenter.grant.includeNodes') }}
              </BaseButton>
            </template>
            <span v-if="!canIncludeNodes">{{ t('mcpCenter.grant.unavailableNodes') }}</span>
          </BaseCallout>
          <div
            v-for="key in SCOPE_KEYS"
            v-show="resourceTab === key"
            :id="'tab-panel-' + key"
            :key="key"
            :data-field="key"
            :aria-label="t('mcpCenter.scope.' + key + '.label')"
            role="tabpanel"
          >
            <p v-if="message(key)" class="mcp-grant__error" role="alert">{{ message(key) }}</p>
            <McpResourceSelector
              v-if="!failedKeys.includes(key)"
              v-model="draft[key]"
              :data-testid="'mcp-' + key"
              :numeric="key === 'service_ids'"
              :label="t('mcpCenter.scope.' + key + '.label')"
              :options="options[key]"
              :loading="loadingOptions"
              :disabled="busy"
              :restrict-to="client?.[key]?.length ? client[key] : null"
              :search-placeholder="t('mcpCenter.scope.' + key + '.placeholder')"
            />
          </div>
        </template>
      </section>

      <section class="mcp-grant__section" data-field="expiry">
        <h4>{{ t('mcpCenter.grant.expiryTitle') }}</h4>
        <BaseSegmented
          :model-value="expiryPreset"
          :options="expiryPresetOptions"
          size="sm"
          block
          :aria-label="t('mcpCenter.grant.expiryTitle')"
          data-testid="mcp-expiry-presets"
          @update:model-value="selectExpiryPreset"
        />
        <label v-if="expiryPreset === 'custom'" class="mcp-grant__expiry">
          {{ t('mcpCenter.grant.expiryCustomLabel') }}
          <input
            v-model="draft.expires_at"
            :disabled="busy"
            :aria-invalid="message('expiry') ? 'true' : undefined"
            :max="client?.expires_at ? localTime(client.expires_at) : undefined"
            class="mcp-grant__datetime"
            type="datetime-local"
            data-testid="mcp-expires-at"
          />
        </label>
        <p v-if="message('expiry')" class="mcp-grant__error" role="alert">{{ message('expiry') }}</p>
        <p v-else-if="expiryTime" data-testid="mcp-expiry-time">{{ expiryTime }}</p>
      </section>

      <details ref="limits">
        <summary>{{ t('mcpCenter.grant.quotasTitle') }}</summary>
        <div class="mcp-grant__quota-grid">
          <BaseField
            v-slot="field"
            data-field="rpm"
            :label="t('mcpCenter.grant.rpmLabel')"
            :hint="t('mcpCenter.grant.range', { max: maxRpm })"
            :error="message('rpm')"
          >
            <BaseInput
              v-model="draft.requests_per_minute"
              :id="field.id"
              :invalid="field.invalid"
              :aria-describedby="field.describedBy"
              input-type="number"
              inputmode="numeric"
              :min="1"
              :max="maxRpm"
              :disabled="busy"
              data-testid="mcp-rpm"
            />
          </BaseField>
          <BaseField
            v-slot="field"
            data-field="diagnostics"
            :label="t('mcpCenter.grant.maxDiagLabel')"
            :hint="t('mcpCenter.grant.range', { max: maxDiagnostics })"
            :error="message('diagnostics')"
          >
            <BaseInput
              v-model="draft.max_diagnostics"
              :id="field.id"
              :invalid="field.invalid"
              :aria-describedby="field.describedBy"
              input-type="number"
              inputmode="numeric"
              :min="1"
              :max="maxDiagnostics"
              :disabled="busy"
              data-testid="mcp-max-diagnostics"
            />
          </BaseField>
        </div>
      </details>

      <BaseCallout v-if="error" ref="submitError" tone="danger" compact live>{{ error }}</BaseCallout>
    </div>

    <template #footer>
      <div class="mcp-grant-footer">
        <div class="mcp-review" role="group" :aria-label="t('mcpCenter.grant.review')" data-testid="mcp-grant-review">
          <button type="button" :disabled="busy" @click="jumpTo('actions')">
            <span class="i-ph-shield-check" aria-hidden="true"></span>
            {{ t('mcpCenter.grant.actionsCount', { count: draft.actions.length }) }}
          </button>
          <button type="button" :disabled="busy" @click="jumpTo('scope')">
            <span class="i-ph-squares-four" aria-hidden="true"></span>
            {{ scopeSummary }}
          </button>
          <button type="button" :disabled="busy" :title="expiryTime" @click="jumpTo('expiry')">
            <span class="i-ph-clock" aria-hidden="true"></span>
            {{ expirySummary }}
          </button>
        </div>
        <div class="mcp-grant-footer__actions">
          <span v-if="isDirty && !busy" class="mcp-unsaved" role="status" data-testid="mcp-unsaved">{{ t('settings.unsaved') }}</span>
          <BaseButton variant="ghost" data-testid="mcp-grant-cancel" :disabled="busy" @click="guard.requestLeave(() => emit('cancel'))">{{ t('common.cancel') }}</BaseButton>
          <BaseButton variant="primary" data-testid="mcp-grant-save" :loading="busy" :disabled="blocked" @click="save">
            {{ client ? t('mcpCenter.grant.saveRestrict') : t('mcpCenter.grant.saveCreate') }}
          </BaseButton>
        </div>
      </div>
    </template>
  </BaseDrawer>
  <ConfirmDialog
    v-model="guard.confirmOpen.value"
    :title="t('infra.common.unsavedTitle')"
    :message="t('infra.common.unsavedMessage')"
    :confirm-text="t('infra.common.unsavedConfirm')"
    :cancel-text="t('infra.common.unsavedCancel')"
    data-test="mcp-unsaved-confirm"
    @confirm="guard.confirmLeave"
    @cancel="guard.cancelLeave"
  />
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { BaseButton, BaseCallout, BaseDrawer, BaseField, BaseInput, BaseSegmented, BaseTabs, ConfirmDialog } from '../base'
import { useDirtySnapshot, useUnsavedGuard } from '../../composables/useUnsavedGuard'
import McpResourceSelector from '../mcp/McpResourceSelector.vue'
import { indexNodeNames } from '../mcp/nodeNames'
import { fetchServicesPage, fetchAgentOptions } from '../../api'
import { formatServiceProtocol, serviceAgentIds } from '../../api/serviceModel'
import { useI18n } from '../../i18n'
import { NON_WRITE_ACTIONS, OPS_ACTIONS, SERVICE_ACTIONS, SCOPE_KEYS, grantDraft, grantInput, grantProblem, localTime } from './mcpModel'

const props = defineProps({
  client: { type: Object, default: null },
  expiredClient: { type: Object, default: null },
  actions: { type: Array, default: () => [] },
  canManageOps: Boolean,
  busy: { type: Boolean, default: false },
  error: { type: String, default: '' }
})

const emit = defineEmits(['cancel', 'save'])
const { t, locale } = useI18n()
const draft = ref(grantDraft(props.client || props.expiredClient, props.actions))
if (props.client) draft.value.actions = draft.value.actions.filter(id => props.actions.includes(id))
if (props.expiredClient) {
  // A replacement is a separate credential. Start with no write actions and
  // never broaden a selected resource scope if its targets no longer exist.
  draft.value.actions = draft.value.actions.filter(id => id === 'read' && props.actions.includes(id))
  if (draft.value.resource_scope !== 'all') draft.value.resource_scope = 'selected'
} else if (!props.client) {
  draft.value.name = t('mcpCenter.grant.defaultName')
}
const preset = ref(props.client || props.expiredClient ? 'custom' : 'full')
const form = ref(null)
const limits = ref(null)
const submitError = ref(null)
const issue = ref(null)
const maxRpm = props.client ? props.client.requests_per_minute || 60 : 6000
const maxDiagnostics = props.client ? props.client.max_diagnostics || 2 : 16
const loadingOptions = ref(false)
const failedKeys = ref([])
const optionsLoadError = computed(() => Boolean(failedKeys.value.length))
const loadMessage = computed(() => failedKeys.value.length === 1
  ? t('mcpCenter.grant.loadProblem', { label: t('mcpCenter.scope.' + failedKeys.value[0] + '.label') })
  : t('mcpCenter.errors.loadOptionsFallback'))
const rawServices = shallowRef([])
const rawAgents = shallowRef([])
const expiryPreset = ref(props.client?.expires_at ? 'custom' : 'never')
if (props.expiredClient) selectExpiryPreset('d7')
const isSelected = computed(() => draft.value.resource_scope === 'selected')
const resourceTab = ref(draft.value.agent_ids.length && !draft.value.service_ids.length ? 'agent_ids' : 'service_ids')
const resourceTabs = computed(() => SCOPE_KEYS.map(id => ({
  id,
  testId: 'mcp-tab-' + id,
  label: t('mcpCenter.scope.' + id + '.label') + (draft.value[id].length ? ' (' + draft.value[id].length + ')' : ''),
  disabled: failedKeys.value.includes(id)
})))
const pinned = computed(() => isSelected.value && draft.value.service_ids.length > 0)
const opsAvailable = computed(() => {
  if (!props.canManageOps || !props.actions.includes('read') || !props.actions.includes('preview')) return []
  return OPS_ACTIONS.filter(id => props.actions.includes(id))
})
const selectedServiceActions = computed(() => draft.value.actions.filter(id => SERVICE_ACTIONS.includes(id)))
const canGrantDelete = computed(() => ['read', 'preview', 'delete'].every(id => props.actions.includes(id)))
const selectedOperations = computed(() => draft.value.actions.filter(id => OPS_ACTIONS.includes(id)))
const riskMessage = computed(() => {
  const warnings = []
  if (props.client?.actions?.some(id => !props.actions.includes(id) || (OPS_ACTIONS.includes(id) && !opsAvailable.value.includes(id)))) {
    warnings.push(t('mcpCenter.grant.removeUnavailable'))
  }
  if (selectedServiceActions.value.some(id => !NON_WRITE_ACTIONS.has(id))) warnings.push(t('mcpCenter.grant.writeHint'))
  if (selectedOperations.value.includes('alert_send')) warnings.push(t('mcpCenter.grant.sendHint'))
  if (selectedOperations.value.includes('alert_mute')) warnings.push(t('mcpCenter.grant.muteHint'))
  if (selectedOperations.value.length) warnings.push(t('mcpCenter.grant.opsRisk'))
  return warnings.join(' ')
})
const actionOptions = computed(() => props.actions
  .filter(id => SERVICE_ACTIONS.includes(id) && (!pinned.value || id !== 'create'))
  .map(id => ({ id, label: t('mcpCenter.actions.' + id) })))
const managedOperations = computed(() => opsAvailable.value.filter(id =>
  !['alert_mute', 'certificate_create', 'certificate_update'].includes(id)
))
const presets = computed(() => ['readonly', 'full', 'managed', 'custom']
  .filter(value => value !== 'managed' || managedOperations.value.length > 0)
  .map(value => ({
    value,
    testId: 'mcp-preset-' + value,
    label: t('mcpCenter.grant.' + value),
    disabled: props.busy || (value === 'readonly' && !props.actions.includes('read')) || (value === 'managed' && isSelected.value)
  })))
const scopes = computed(() => ['all', 'selected'].map(value => ({
  value,
  testId: 'mcp-scope-' + value,
  label: t('mcpCenter.grant.' + value),
  disabled: props.busy || (value === 'all' && props.client && props.client.resource_scope !== 'all')
})))

watch(pinned, active => {
  if (active) draft.value.actions = draft.value.actions.filter(id => id !== 'create')
  else if (preset.value === 'full') draft.value.actions = actionOptions.value.map(item => item.id)
}, { immediate: true })

watch(opsAvailable, available => {
  if (selectedOperations.value.some(id => !available.includes(id))) {
    draft.value.actions = draft.value.actions.filter(id => !OPS_ACTIONS.includes(id) || available.includes(id))
  }
}, { immediate: true })

function choosePreset(value) {
  if (value === 'full') draft.value.actions = actionOptions.value.map(item => item.id)
  if (value === 'readonly') draft.value.actions = ['read']
  if (value === 'managed') {
    if (isSelected.value || !opsAvailable.value.length) return
    draft.value.actions = [
      ...actionOptions.value.map(item => item.id),
      ...managedOperations.value
    ]
  }
  preset.value = value
}

function setServiceActions(ids) {
  const guarded = draft.value.actions.filter(id => id === 'delete' || OPS_ACTIONS.includes(id))
  draft.value.actions = ids.includes('read') && ids.includes('preview') ? [...ids, ...guarded] : ids
}

function setGuardedAction(id, checked) {
  if (id === 'delete' ? !canGrantDelete.value : !opsAvailable.value.includes(id) || isSelected.value) return
  const next = new Set(draft.value.actions)
  if (checked) {
    next.add('read')
    next.add('preview')
    next.add(id)
  } else {
    next.delete(id)
  }
  draft.value.actions = [...next]
}

const agentNames = computed(() => indexNodeNames(rawAgents.value, t, rawServices.value))
function nodeLabel(id) {
  return agentNames.value.get(id) || t('mcpCenter.scope.nodeUnavailable')
}

const agentOptions = computed(() => rawAgents.value.map(agent => {
  const online = typeof agent.online === 'boolean' ? agent.online : String(agent.status || '').toLowerCase() === 'online'
  const id = String(agent.id)
  const label = nodeLabel(id)
  const address = String(agent.host || agent.address || '').trim()
  return {
    id,
    label,
    meta: address === id || address === label || label.endsWith('(' + address + ')') ? '' : address,
    statusLabel: online ? t('common.online') : t('common.offline')
  }
}))

function serviceEntry(svc) {
  const entry = svc.entry || {}
  const url = String(entry.frontend_url || '').trim()
  const name = String(svc.name || '').trim()
  if (url) {
    const scheme = url.match(/^https?(?=:\/\/)/i)?.[0].toUpperCase() || ''
    const address = url.replace(/^https?:\/\//i, '').replace(/\/$/, '')
    const title = name.replace(/^https?:\/\//i, '').replace(/\/$/, '')
    const lower = address.toLowerCase()
    const same = !title || lower === title.toLowerCase() ||
      lower.replace(/:\d+$/, '') === title.toLowerCase() ||
      title.toLowerCase() === lower + (scheme === 'HTTPS' ? ':443' : ':80')
    return same ? { label: address, entry: scheme } : { label: name, entry: [scheme, address].filter(Boolean).join(' ') }
  }
  const { listen_port: first, listen_port_end: last } = entry
  if (!first) return { label: name || '#' + svc.id, entry: '' }
  const ports = String(first) + (Number(last) > Number(first) ? '-' + last : '')
  const protocol = formatServiceProtocol(entry.protocol)
  return { label: name || ports, entry: !name || name.endsWith(':' + ports) || name === ports ? protocol : protocol + ' :' + ports }
}

const serviceOptions = computed(() => rawServices.value.map(svc => {
  const { label, entry } = serviceEntry(svc)
  const ids = serviceAgentIds(svc)
  const nodes = ids.map(nodeLabel).join(locale.value === 'zh-CN' ? '、' : ', ')
  const warning = ['degraded', 'failed', 'blocked'].includes(svc.status)
  return {
    id: String(svc.id),
    label,
    meta: [entry, nodes].filter(Boolean).join(' · '),
    search: [svc.name, svc.entry?.frontend_url, ...ids].join(' '),
    statusLabel: warning ? t('serviceCenter.status.' + svc.status) : '',
    warning
  }
}))

function expiryPresetTarget(presetId) {
  const hoursMap = { h24: 24, d7: 24 * 7, d30: 24 * 30, d90: 24 * 90 }
  if (!hoursMap[presetId]) return null
  return new Date(Date.now() + hoursMap[presetId] * 3600 * 1000)
}

function isExpiryPresetDisabled(presetId) {
  if (!props.client?.expires_at) return false
  const existingLimit = new Date(props.client.expires_at)
  if (presetId === 'never') return true
  const target = expiryPresetTarget(presetId)
  if (!target) return false
  return target > existingLimit
}

const expiryPresetOptions = computed(() =>
  ['h24', 'd7', 'd30', 'd90', 'never', 'custom'].map((id) => ({
    value: id,
    label: t(`mcpCenter.grant.expiryPresets.${id}`),
    disabled: props.busy || isExpiryPresetDisabled(id)
  }))
)

function selectExpiryPreset(presetId) {
  expiryPreset.value = presetId
  if (presetId === 'never') {
    draft.value.expires_at = ''
    return
  }
  if (presetId === 'custom') return
  const target = expiryPresetTarget(presetId)
  if (target) draft.value.expires_at = localTime(target.toISOString())
}

const options = computed(() => ({ service_ids: serviceOptions.value, agent_ids: agentOptions.value }))
const validIds = computed(() => ({
  service_ids: new Set(serviceOptions.value.map(item => item.id)),
  agent_ids: new Set(agentOptions.value.map(item => item.id))
}))
const staleCount = computed(() => {
  if (!isSelected.value || loadingOptions.value || optionsLoadError.value) return 0
  return SCOPE_KEYS.reduce((count, key) => count + draft.value[key].filter(id => !validIds.value[key].has(id)).length, 0)
})
function removeStale() {
  if (!staleCount.value) return
  for (const key of SCOPE_KEYS) draft.value[key] = draft.value[key].filter(id => validIds.value[key].has(id))
}

// When both filters are present, every hop of a pinned service must be in the node selection.
const missingNodes = computed(() => {
  if (!pinned.value || !draft.value.agent_ids.length || loadingOptions.value || optionsLoadError.value || staleCount.value) return []
  const serviceIds = new Set(draft.value.service_ids)
  const agents = new Set(draft.value.agent_ids)
  const required = rawServices.value.filter(item => serviceIds.has(String(item.id))).flatMap(serviceAgentIds)
  return [...new Set(required)].filter(id => !agents.has(id))
})
const canIncludeNodes = computed(() => missingNodes.value.every(id =>
  validIds.value.agent_ids.has(id) && (!props.client?.agent_ids?.length || props.client.agent_ids.includes(id))
))
const missingNames = computed(() => {
  const names = missingNodes.value.slice(0, 4).map(nodeLabel)
  if (missingNodes.value.length > 4) names.push(t('mcpCenter.grant.groupMissing', { count: missingNodes.value.length - 4 }))
  return names.join(locale.value === 'zh-CN' ? '、' : ', ')
})
function includeNodes() {
  if (canIncludeNodes.value) draft.value.agent_ids = [...draft.value.agent_ids, ...missingNodes.value]
}

let revision = 0
onBeforeUnmount(() => { revision++ })

async function loadPages(fetchPage, request) {
  const rows = new Map()
  for (let page = 1; request === revision; page++) {
    const result = await fetchPage({ page, pageSize: 100 })
    if (request !== revision) return []
    const size = rows.size
    for (const item of result.items) rows.set(String(item.id), item)
    if (result.total == null || rows.size >= result.total) return [...rows.values()]
    if (rows.size === size) throw new Error('Incomplete resource list')
  }
}

async function loadOptions(retryKeys = []) {
  if (loadingOptions.value) return
  const request = ++revision
  loadingOptions.value = true
  const keys = retryKeys.length ? retryKeys : SCOPE_KEYS
  failedKeys.value = []
  const results = await Promise.allSettled(keys.map(key =>
    loadPages(key === 'service_ids' ? fetchServicesPage : fetchAgentOptions, request)
  ))
  if (request !== revision) return
  for (const [index, result] of results.entries()) {
    const key = keys[index]
    const rows = key === 'service_ids' ? rawServices : rawAgents
    rows.value = result.value || []
    if (result.status === 'rejected') failedKeys.value.push(key)
  }
  if (failedKeys.value.includes(resourceTab.value)) resourceTab.value = SCOPE_KEYS.find(key => !failedKeys.value.includes(key)) || 'service_ids'
  loadingOptions.value = false
}

watch(isSelected, selected => {
  if (selected) {
    if (preset.value === 'managed') preset.value = 'full'
    draft.value.actions = draft.value.actions.filter(id => !OPS_ACTIONS.includes(id))
    loadOptions()
  } else {
    revision++
    loadingOptions.value = false
  }
}, { immediate: true })

const { isDirty } = useDirtySnapshot(() => ({ draft: draft.value, expiry: expiryPreset.value }))
const guard = useUnsavedGuard({ isDirty })
const scopeSummary = computed(() => {
  if (!isSelected.value) return t('mcpCenter.grant.all')
  const services = draft.value.service_ids.length
  const nodes = draft.value.agent_ids.length
  if (services && nodes) return t('mcpCenter.grant.scopeSummary', { services, nodes })
  if (services) return t('mcpCenter.grant.serviceScope', { count: services })
  if (nodes) return t('mcpCenter.grant.nodeScope', { count: nodes })
  return t('mcpCenter.grant.noTargets')
})

const expiryTime = computed(() => {
  const value = draft.value.expires_at
  if (!value || localTime(value) !== value) return ''
  const formatter = new Intl.DateTimeFormat(locale.value, {
    year: 'numeric', month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit',
    hourCycle: 'h23', timeZoneName: 'shortOffset'
  })
  const original = props.client?.expires_at
  const date = original && value === localTime(original) ? new Date(original) : new Date(value)
  return t('mcpCenter.grant.previewTimezone', {
    time: formatter.format(date), timezone: formatter.resolvedOptions().timeZone
  })
})
const expirySummary = computed(() => {
  if (expiryPreset.value !== 'custom') return t('mcpCenter.grant.expiryPresets.' + expiryPreset.value)
  return expiryTime.value ? draft.value.expires_at.replace('T', ' ') : t('mcpCenter.grant.noDeadline')
})

function jumpTo(field) {
  const group = form.value?.querySelector('[data-field="' + field + '"]')
  const target = group?.querySelector('[aria-checked="true"]:not(:disabled)') || group?.querySelector('input:not(:disabled), button:not(:disabled)')
  target?.focus({ preventScroll: true })
  group?.scrollIntoView?.({ block: 'start' })
}

watch(() => props.error, async error => {
  if (error) {
    await nextTick()
    submitError.value?.$el.scrollIntoView?.({ block: 'nearest' })
  }
})

function message(field) {
  return issue.value?.field === field ? t('mcpCenter.grant.validation.' + issue.value.key) : ''
}

watch([draft, expiryPreset], () => { issue.value = null }, { deep: true, flush: 'sync' })

const blocked = computed(() => props.busy || (isSelected.value && Boolean(loadingOptions.value || optionsLoadError.value || staleCount.value)))
async function save() {
  if (blocked.value) return
  const grant = grantInput(draft.value)
  // Keep sub-minute precision when an existing expiry was not edited.
  if (props.client?.expires_at && draft.value.expires_at === localTime(props.client.expires_at)) {
    grant.expires_at = props.client.expires_at
  }
  issue.value = grantProblem(grant, props.client, expiryPreset.value === 'custom')
  const field = issue.value?.field || (missingNodes.value.length ? 'agent_ids' : '')
  if (!field) {
    emit('save', grant)
    return
  }
  if (field === 'rpm' || field === 'diagnostics') limits.value.open = true
  if (SCOPE_KEYS.includes(field)) resourceTab.value = field
  await nextTick()
  const group = form.value?.querySelector('[data-field="' + field + '"]')
  const target = group?.querySelector('input:not(:disabled)') || group?.querySelector('button:not(:disabled)')
  target?.focus({ preventScroll: true })
  group?.scrollIntoView?.({ block: 'start' })
}
</script>

<style scoped>
.mcp-grant,
.mcp-grant__section,
.mcp-grant__expiry {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-2);
  min-width: 0;
}

.mcp-grant {
  gap: var(--space-5);
}

.mcp-grant__included, .mcp-review, .mcp-grant-footer__actions, .mcp-grant__included > span, .mcp-review > button {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-3);
}
.mcp-grant__included {
  padding: var(--space-2-5) var(--space-3);
  background: var(--color-bg-subtle);
  border-radius: var(--radius-md);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}
.mcp-grant__included > span { flex-wrap: nowrap; gap: var(--space-1); line-height: 1.6; }
.mcp-grant__included [aria-hidden] { color: var(--color-primary); flex-shrink: 0; }
.mcp-grant__missing { max-height: 8rem; overflow: auto; overflow-wrap: anywhere; }
.mcp-grant__missing span { display: inline-block; margin-inline-end: var(--space-2); }
.mcp-reissue-note { margin: 0; font-size: var(--text-sm); color: var(--color-text-secondary); line-height: 1.6; overflow-wrap: anywhere; }
.mcp-unsaved { margin-inline-end: auto; font-size: var(--text-xs); color: var(--color-warning-text); }
.mcp-grant-footer { display: grid; gap: var(--space-1-5); width: 100%; min-width: 0; }
.mcp-grant-footer__actions { justify-content: flex-end; gap: var(--space-2); }
.mcp-review { gap: 0 var(--space-3); line-height: 1.35; }
.mcp-review button {
  flex-wrap: nowrap;
  gap: var(--space-1);
  min-height: 1.75rem;
  padding: 0;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  font: inherit;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  cursor: pointer;
}
.mcp-review [aria-hidden] { flex-shrink: 0; font-size: 0.95rem; }
.mcp-review button:hover { color: var(--color-primary); text-decoration: underline; text-underline-offset: 0.2em; }
@media (max-width: 480px) {
  .mcp-grant-footer__actions .btn { flex: 1 1 auto; }
  .mcp-review { justify-content: space-between; gap: 0 var(--space-1); }
  .mcp-review button { min-height: 2rem; }
  .mcp-review [aria-hidden] { display: none; }
}
@media (max-height: 480px) {
  .mcp-review { display: none; }
}

.mcp-grant [data-field] {
  scroll-margin-block: var(--space-3);
}

.mcp-grant h4,
.mcp-grant summary {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.mcp-grant p,
.mcp-grant__expiry {
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  line-height: 1.6;
  margin: 0;
}

.mcp-grant p.mcp-grant__error {
  color: var(--color-danger-text);
}

.mcp-grant__operations {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  column-gap: var(--space-3);
  min-width: 0;
  margin: var(--space-2) 0 0;
  padding: 0;
  border: 0;
  font-size: var(--text-sm);
}

.mcp-grant__operations legend {
  padding: 0;
  font-weight: var(--font-medium);
}

.mcp-grant__operations label {
  display: flex;
  gap: var(--space-2);
  align-items: center;
  min-height: var(--control-height-md);
  cursor: pointer;
}

.mcp-grant__operations input {
  flex: none;
  margin: 0;
  width: 1rem;
  height: 1rem;
  accent-color: var(--color-primary);
}

.mcp-grant__operations p { grid-column: 1 / -1; }
.mcp-grant p.mcp-grant__warning {
  display: flex;
  align-items: baseline;
  gap: var(--space-1-5);
  color: var(--color-warning-text);
}
.mcp-grant__warning span { flex: none; }

.mcp-grant summary {
  cursor: pointer;
  padding-block: var(--space-2);
}

.mcp-grant__quota-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 210px), 1fr));
  gap: var(--space-3);
}

.mcp-grant :deep(.base-segmented) {
  flex-wrap: wrap;
  overflow: visible;
}

.mcp-grant :deep(.base-segmented__item) {
  flex: 1 1 auto;
  white-space: normal;
  padding-inline: var(--space-2);
}

.mcp-grant__datetime {
  width: 100%;
  max-width: 280px;
  min-width: 0;
  min-height: var(--control-height-md);
  padding: var(--space-1-5) var(--space-3);
  border: 1px solid var(--color-border-control);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-sm);
  box-sizing: border-box;
}

.mcp-grant__datetime:focus {
  outline: none;
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

@media (max-width: 480px) {
  .mcp-grant :deep(.mcp-grant__presets:lang(en) .base-segmented__item) {
    flex-basis: 45%;
  }

  .mcp-grant__operations label { min-height: 44px; }

  .mcp-grant :deep(.base-segmented--sm .base-segmented__item) {
    flex: 1 1 30%;
    padding-inline: var(--space-1);
  }
}
</style>
