<template>
  <BaseDrawer
    :model-value="true"
    :title="client ? t('mcpCenter.grant.restrictTitle') : t('mcpCenter.grant.createTitle')"
    :subtitle="client ? t('mcpCenter.grant.restrictSubtitle') : ''"
    size="md"
    :prevent-close="busy"
    show-footer
    data-testid="mcp-grant-drawer"
    @update:model-value="emit('cancel')"
  >
    <div ref="form" class="mcp-grant">
      <BaseField v-slot="field" :label="t('mcpCenter.grant.nameLabel')" required :error="message('name')" data-field="name">
        <BaseInput
          v-model="draft.name"
          :id="field.id"
          :invalid="field.invalid"
          :aria-describedby="field.describedBy"
          maxlength="128"
          :disabled="busy"
          :placeholder="t('mcpCenter.grant.namePlaceholder')"
          data-testid="mcp-name"
        />
      </BaseField>

      <section class="mcp-grant__section" data-field="actions">
        <h4>{{ t('mcpCenter.grant.actionsTitle') }}</h4>
        <BaseSegmented
          v-if="!client"
          :model-value="preset"
          :options="presets"
          :aria-label="t('mcpCenter.grant.actionsTitle')"
          block
          @update:model-value="choosePreset"
        />
        <McpResourceSelector
          v-if="preset === 'custom'"
          v-model="draft.actions"
          data-testid="mcp-actions"
          actions
          :label="t('mcpCenter.grant.actionsTitle')"
          :options="actionOptions"
          :disabled="busy"
        />
        <p v-if="message('actions')" class="mcp-grant__error" role="alert">{{ message('actions') }}</p>
        <BaseCallout v-if="hasWrite" compact tone="warning">
          {{ t('mcpCenter.grant.writeHint') }}
        </BaseCallout>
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
        <p v-else>{{ t(isSelected ? 'mcpCenter.grant.selectedHint' : 'mcpCenter.grant.allHint') }}</p>
        <template v-if="isSelected">
          <BaseCallout v-if="optionsLoadError || staleCount" tone="danger" live compact>
            {{ optionsLoadError ? t('mcpCenter.errors.loadOptionsFallback') : t('mcpCenter.grant.stale', { count: staleCount }) }}
            <template #actions>
              <BaseButton v-if="staleCount" variant="secondary" size="sm" data-testid="mcp-remove-stale" :disabled="busy" @click="removeStale">
                {{ t('mcpCenter.grant.removeStale') }}
              </BaseButton>
              <BaseButton variant="ghost" size="sm" data-testid="mcp-reload" :disabled="busy" @click="loadOptions">
                {{ t('common.retry') }}
              </BaseButton>
            </template>
          </BaseCallout>
          <div v-for="key in SCOPE_KEYS" :key="key" :data-field="key">
            <p v-if="message(key)" class="mcp-grant__error" role="alert">{{ message(key) }}</p>
            <template v-if="key === 'agent_ids' && missingNodes.length">
              <BaseCallout compact live tone="warning">
                {{ t('mcpCenter.grant.missingNodes', { count: missingNodes.length, nodes: missingNames }) }}
                <template v-if="canIncludeNodes" #actions>
                  <BaseButton size="sm" variant="secondary" data-testid="mcp-include-nodes" :disabled="busy" @click="includeNodes">
                    {{ t('mcpCenter.grant.includeNodes') }}
                  </BaseButton>
                </template>
                <span v-if="!canIncludeNodes">{{ t('mcpCenter.grant.unavailableNodes') }}</span>
              </BaseCallout>
            </template>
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
      </section>

      <details ref="limits">
        <summary>{{ t('mcpCenter.grant.quotasTitle') }}</summary>
        <div class="mcp-grant__quota-grid">
          <BaseField
            v-slot="field"
            data-field="rpm"
            :label="t('mcpCenter.grant.rpmLabel')"
            :description="t('mcpCenter.grant.range', { max: maxRpm })"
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
            :description="t('mcpCenter.grant.range', { max: maxDiagnostics })"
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
      <BaseButton variant="ghost" :disabled="busy" @click="emit('cancel')">{{ t('common.cancel') }}</BaseButton>
      <BaseButton variant="primary" data-testid="mcp-grant-save" :loading="busy" :disabled="blocked" @click="save">
        {{ client ? t('mcpCenter.grant.saveRestrict') : t('mcpCenter.grant.saveCreate') }}
      </BaseButton>
    </template>
  </BaseDrawer>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { BaseButton, BaseCallout, BaseDrawer, BaseField, BaseInput, BaseSegmented } from '../base'
import McpResourceSelector from '../mcp/McpResourceSelector.vue'
import { fetchServicesPage, fetchAgentOptions } from '../../api'
import { serviceAgentIds } from '../../api/serviceModel'
import { useI18n } from '../../i18n'
import { NON_WRITE_ACTIONS, SCOPE_KEYS, grantDraft, grantInput, grantProblem, localTime } from './mcpModel'

const props = defineProps({
  client: { type: Object, default: null },
  actions: { type: Array, default: () => [] },
  busy: { type: Boolean, default: false },
  error: { type: String, default: '' }
})

const emit = defineEmits(['cancel', 'save'])
const { t } = useI18n()
const draft = ref(grantDraft(props.client, props.actions))
if (!props.client) draft.value.name = t('mcpCenter.grant.defaultName')
const preset = ref(props.client ? 'custom' : 'full')
const form = ref(null)
const limits = ref(null)
const submitError = ref(null)
const issue = ref(null)
const maxRpm = props.client ? props.client.requests_per_minute || 60 : 6000
const maxDiagnostics = props.client ? props.client.max_diagnostics || 2 : 16
const loadingOptions = ref(false)
const failedKeys = ref([])
const optionsLoadError = computed(() => Boolean(failedKeys.value.length))
const rawServices = shallowRef([])
const rawAgents = shallowRef([])
const expiryPreset = ref(props.client?.expires_at ? 'custom' : 'never')
const isSelected = computed(() => draft.value.resource_scope === 'selected')
const pinned = computed(() => isSelected.value && draft.value.service_ids.length > 0)
const hasWrite = computed(() => draft.value.actions.some(action => !NON_WRITE_ACTIONS.has(action)))
const actionOptions = computed(() => props.actions
  .filter(id => !pinned.value || id !== 'create')
  .map(id => ({ id, label: t('mcpCenter.actions.' + id) })))
const presets = computed(() => ['full', 'readonly', 'custom'].map(value => ({
  value,
  testId: 'mcp-preset-' + value,
  label: t('mcpCenter.grant.' + value),
  disabled: props.busy || (value === 'readonly' && !props.actions.includes('read'))
})))
const scopes = computed(() => ['all', 'selected'].map(value => ({
  value,
  testId: 'mcp-scope-' + value,
  label: t('mcpCenter.grant.' + value),
  disabled: props.busy || (value === 'all' && props.client && props.client.resource_scope !== 'all')
})))

watch(pinned, active => {
  if (active) draft.value.actions = draft.value.actions.filter(id => id !== 'create')
  else if (preset.value === 'full') draft.value.actions = [...props.actions]
}, { immediate: true })

function choosePreset(value) {
  if (value === 'full') draft.value.actions = actionOptions.value.map(item => item.id)
  if (value === 'readonly') draft.value.actions = ['read']
  preset.value = value
}

const serviceOptions = computed(() => rawServices.value.map(svc => {
  const entry = svc.entry?.frontend_url
    || (svc.entry?.listen_port ? (svc.entry.protocol || 'tcp').toUpperCase() + ' :' + svc.entry.listen_port : '')
  const warning = ['degraded', 'failed', 'blocked'].includes(svc.status)
  return {
    id: String(svc.id),
    label: svc.name || '#' + svc.id,
    meta: [entry, svc.entry_agent_id].filter(Boolean).join(' · '),
    statusLabel: warning ? t('serviceCenter.status.' + svc.status) : '',
    warning
  }
}))
const agentOptions = computed(() => rawAgents.value.map(agent => {
  const online = typeof agent.online === 'boolean' ? agent.online : String(agent.status || '').toLowerCase() === 'online'
  return {
    id: String(agent.id),
    label: agent.name || String(agent.id),
    meta: agent.address || agent.host || '',
    statusLabel: online ? t('common.online') : t('common.offline')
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
  const names = new Map(agentOptions.value.map(item => [item.id, item.label]))
  return missingNodes.value.map(id => names.get(id) || id).join(', ')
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

async function loadOptions() {
  if (loadingOptions.value) return
  const request = ++revision
  loadingOptions.value = true
  failedKeys.value = []
  const results = await Promise.allSettled([loadPages(fetchServicesPage, request), loadPages(fetchAgentOptions, request)])
  if (request !== revision) return
  rawServices.value = results[0].value || []
  rawAgents.value = results[1].value || []
  failedKeys.value = SCOPE_KEYS.filter((key, index) => results[index].status === 'rejected')
  loadingOptions.value = false
}

watch(isSelected, selected => {
  if (selected) loadOptions()
  else {
    revision++
    loadingOptions.value = false
  }
}, { immediate: true })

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

.mcp-grant summary {
  cursor: pointer;
  padding-block: var(--space-2);
  border-top: 1px solid var(--color-border-subtle);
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
  border: 1px solid var(--color-border-default);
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
  .mcp-grant :deep(.base-segmented--sm .base-segmented__item) {
    flex: 1 1 30%;
    padding-inline: var(--space-1);
  }
}
</style>
