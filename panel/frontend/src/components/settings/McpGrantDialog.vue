<template>
  <BaseDrawer
    :model-value="true"
    :title="client ? t('mcpCenter.grant.restrictTitle') : t('mcpCenter.grant.createTitle')"
    :subtitle="client ? t('mcpCenter.grant.restrictSubtitle') : t('mcpCenter.grant.createSubtitle')"
    size="lg"
    :prevent-close="busy"
    show-footer
    data-testid="mcp-grant-drawer"
    @update:model-value="$emit('cancel')"
  >
    <div class="mcp-grant">
      <BaseCallout v-if="client" tone="info" compact>
        {{ t('mcpCenter.grant.restrictNotice') }}
      </BaseCallout>

      <BaseField :label="t('mcpCenter.grant.nameLabel')" required>
        <BaseInput
          v-model="draft.name"
          maxlength="128"
          :placeholder="t('mcpCenter.grant.namePlaceholder')"
          data-testid="mcp-name"
        />
      </BaseField>

      <section v-if="!client" class="mcp-grant__section">
        <div class="mcp-grant__section-head">
          <h4 class="mcp-grant__section-title">{{ t('mcpCenter.grant.presetsTitle') }}</h4>
          <p class="mcp-grant__section-desc">{{ t('mcpCenter.grant.presetsDesc') }}</p>
        </div>
        <div class="mcp-grant__presets">
          <button
            v-for="preset in availablePresets"
            :key="preset.id"
            type="button"
            class="mcp-grant__preset"
            :class="{ 'mcp-grant__preset--active': activePresetId === preset.id }"
            :data-testid="'mcp-preset-' + preset.id"
            @click="applyPreset(preset)"
          >
            <div class="mcp-grant__preset-head">
              <strong>{{ t(`mcpCenter.grant.presets.${preset.i18nKey}.title`) }}</strong>
              <BaseBadge :tone="presetTone(preset.id)" size="sm">
                {{ t(`mcpCenter.grant.presets.${preset.i18nKey}.badge`) }}
              </BaseBadge>
            </div>
            <p class="mcp-grant__preset-desc">{{ t(`mcpCenter.grant.presets.${preset.i18nKey}.desc`) }}</p>
          </button>
        </div>
      </section>

      <section class="mcp-grant__section">
        <div class="mcp-grant__section-head">
          <h4 class="mcp-grant__section-title">{{ t('mcpCenter.grant.actionsTitle') }}</h4>
        </div>

        <div class="mcp-grant__action-groups">
          <div v-for="group in visibleActionGroups" :key="group.id" class="mcp-grant__action-group">
            <span class="mcp-grant__group-label">{{ t(`mcpCenter.actionGroups.${group.id}`) }}</span>
            <div class="mcp-grant__action-grid">
              <label
                v-for="action in group.actions"
                :key="action"
                class="mcp-grant__action-chip"
                :class="{
                  'mcp-grant__action-chip--checked': draft.actions.includes(action),
                  'mcp-grant__action-chip--write': !NON_WRITE_ACTIONS.has(action)
                }"
              >
                <input
                  v-model="draft.actions"
                  type="checkbox"
                  :value="action"
                  :data-testid="'mcp-action-' + action"
                />
                <span>{{ t(`mcpCenter.actions.${action}`) }}</span>
              </label>
            </div>
          </div>
        </div>

        <BaseCallout v-if="hasWriteActions" tone="warning" :title="t('mcpCenter.grant.writeWarningTitle')">
          {{ t('mcpCenter.grant.writeWarningBody') }}
        </BaseCallout>
      </section>

      <section class="mcp-grant__section">
        <div class="mcp-grant__section-head">
          <h4 class="mcp-grant__section-title">{{ t('mcpCenter.grant.scopeTitle') }}</h4>
          <p class="mcp-grant__section-desc">{{ t('mcpCenter.grant.scopeDesc') }}</p>
        </div>

        <BaseCallout v-if="optionsLoadError" tone="neutral" compact>
          {{ t('mcpCenter.errors.loadOptionsFallback') }}
        </BaseCallout>

        <div class="mcp-grant__scope-stack">
          <BaseField
            :label="t('mcpCenter.scope.service_ids.label')"
            :description="t('mcpCenter.scope.service_ids.hint')"
          >
            <McpResourceSelector
              v-model="draft.service_ids"
              :options="serviceOptions"
              :loading="loadingOptions"
              :numeric="true"
              :disabled="busy"
              :restrict-to="client?.service_ids?.length ? client.service_ids : null"
              :search-placeholder="t('mcpCenter.scope.service_ids.placeholder')"
              :manual-placeholder="t('mcpCenter.scope.service_ids.manualPlaceholder')"
              data-testid="mcp-service_ids"
            />
          </BaseField>

          <BaseField
            :label="t('mcpCenter.scope.resource_groups.label')"
            :description="t('mcpCenter.scope.resource_groups.hint')"
            :required="draft.actions.includes('create')"
          >
            <McpResourceSelector
              v-model="draft.resource_groups"
              :options="groupOptions"
              :loading="loadingOptions"
              :disabled="busy"
              :restrict-to="client?.resource_groups?.length ? client.resource_groups : null"
              :search-placeholder="t('mcpCenter.scope.resource_groups.placeholder')"
              :manual-placeholder="t('mcpCenter.scope.resource_groups.manualPlaceholder')"
              data-testid="mcp-resource_groups"
            />
          </BaseField>
        </div>
      </section>

      <section class="mcp-grant__section">
        <div class="mcp-grant__section-head mcp-grant__section-head--row">
          <div>
            <h4 class="mcp-grant__section-title">{{ t('mcpCenter.grant.networkTitle') }}</h4>
            <p class="mcp-grant__section-desc">
              {{ needsNetworkBoundaries ? t('mcpCenter.grant.networkDesc') : t('mcpCenter.grant.networkOptionalNote') }}
            </p>
          </div>
          <BaseButton
            v-if="showNetworkSection"
            size="sm"
            variant="secondary"
            :disabled="busy || !selectedServiceIds.length"
            data-testid="mcp-autofill-boundaries"
            @click="autoFillBoundaries"
          >
            {{ t('mcpCenter.grant.autoFillBtn') }}
          </BaseButton>
          <BaseButton
            v-else
            size="sm"
            variant="ghost"
            @click="forceShowNetwork = true"
          >
            {{ t('common.advanced') }}
          </BaseButton>
        </div>

        <BaseCallout v-if="autoFillMessage" :tone="autoFillTone" compact live>
          {{ autoFillMessage }}
        </BaseCallout>

        <div v-if="showNetworkSection" class="mcp-grant__scope-stack">
          <BaseField
            :label="t('mcpCenter.scope.agent_ids.label')"
            :description="t('mcpCenter.scope.agent_ids.hint')"
            :required="needsNetworkBoundaries"
          >
            <McpResourceSelector
              v-model="draft.agent_ids"
              :options="agentOptions"
              :loading="loadingOptions"
              :disabled="busy"
              :restrict-to="client ? (client.agent_ids || []) : null"
              :search-placeholder="t('mcpCenter.scope.agent_ids.placeholder')"
              :manual-placeholder="t('mcpCenter.scope.agent_ids.manualPlaceholder')"
              data-testid="mcp-agent_ids"
            />
          </BaseField>

          <BaseField
            :label="t('mcpCenter.scope.domains.label')"
            :description="t('mcpCenter.scope.domains.hint')"
          >
            <McpTagInput
              v-model="draft.domains"
              :placeholder="t('mcpCenter.scope.domains.placeholder')"
              :validator="validateDomainEntry"
              :invalid-hint="t('mcpCenter.grant.invalidDomain')"
              :disabled="busy"
              :restrict-to="client ? (client.domains || []) : null"
              data-testid="mcp-domains"
            />
          </BaseField>

          <BaseField
            :label="t('mcpCenter.scope.ports.label')"
            :description="t('mcpCenter.scope.ports.hint')"
          >
            <McpTagInput
              v-model="draft.ports"
              :placeholder="t('mcpCenter.scope.ports.placeholder')"
              :validator="validatePortEntry"
              :invalid-hint="t('mcpCenter.grant.invalidPort')"
              :disabled="busy"
              :restrict-to="client ? (client.ports || []) : null"
              data-testid="mcp-ports"
            />
          </BaseField>

          <BaseField
            :label="t('mcpCenter.scope.destinations.label')"
            :description="t('mcpCenter.scope.destinations.hint')"
            :required="needsNetworkBoundaries"
          >
            <McpTagInput
              v-model="draft.destinations"
              :placeholder="t('mcpCenter.scope.destinations.placeholder')"
              :validator="validateDestinationEntry"
              :invalid-hint="t('mcpCenter.grant.invalidDestination')"
              :disabled="busy"
              :restrict-to="client ? (client.destinations || []) : null"
              data-testid="mcp-destinations"
            />
          </BaseField>
        </div>
      </section>

      <section class="mcp-grant__section">
        <div class="mcp-grant__section-head">
          <h4 class="mcp-grant__section-title">{{ t('mcpCenter.grant.quotasTitle') }}</h4>
        </div>

        <div class="mcp-grant__quota-grid">
          <BaseField
            :label="t('mcpCenter.grant.rpmLabel')"
            :description="t('mcpCenter.grant.rpmHint')"
          >
            <BaseInput
              v-model="draft.requests_per_minute"
              input-type="number"
              inputmode="numeric"
              :disabled="busy"
              data-testid="mcp-rpm"
            />
          </BaseField>

          <BaseField
            :label="t('mcpCenter.grant.maxDiagLabel')"
            :description="t('mcpCenter.grant.maxDiagHint')"
          >
            <BaseInput
              v-model="draft.max_diagnostics"
              input-type="number"
              inputmode="numeric"
              :disabled="busy"
              data-testid="mcp-max-diagnostics"
            />
          </BaseField>
        </div>

        <BaseField :label="t('mcpCenter.grant.expiryTitle')">
          <div class="mcp-grant__expiry">
            <BaseSegmented
              :model-value="expiryPreset"
              :options="expiryPresetOptions"
              size="sm"
              :aria-label="t('mcpCenter.grant.expiryTitle')"
              data-testid="mcp-expiry-presets"
              @update:model-value="selectExpiryPreset"
            />
            <div v-if="expiryPreset === 'custom'" class="mcp-grant__expiry-custom">
              <label class="mcp-grant__expiry-label">{{ t('mcpCenter.grant.expiryCustomLabel') }}</label>
              <input
                v-model="draft.expires_at"
                class="mcp-grant__datetime"
                type="datetime-local"
                data-testid="mcp-expires-at"
              />
            </div>
          </div>
        </BaseField>
      </section>

      <BaseCallout v-if="validation || error" tone="danger" live>
        {{ validation || error }}
      </BaseCallout>
    </div>

    <template #footer>
      <BaseButton variant="secondary" :disabled="busy" @click="$emit('cancel')">
        {{ t('common.cancel') }}
      </BaseButton>
      <BaseButton variant="primary" data-testid="mcp-grant-save" :loading="busy" @click="save">
        {{ client ? t('mcpCenter.grant.saveRestrict') : t('mcpCenter.grant.saveCreate') }}
      </BaseButton>
    </template>
  </BaseDrawer>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { BaseBadge, BaseButton, BaseCallout, BaseDrawer, BaseField, BaseInput, BaseSegmented } from '../base'
import McpResourceSelector from '../mcp/McpResourceSelector.vue'
import McpTagInput from '../mcp/McpTagInput.vue'
import * as api from '../../api'
import { fetchResourceGroups } from '../../api/access'
import { useI18n } from '../../i18n'
import {
  ACTION_GROUPS,
  NON_WRITE_ACTIONS,
  READ_ONLY_ACTIONS,
  ROLE_PRESETS,
  deriveBoundariesFromServices,
  grantDraft,
  grantInput,
  localTime,
  splitList,
  validateDestinationEntry,
  validateDomainEntry,
  validateGrant,
  validatePortEntry
} from './mcpModel'

const props = defineProps({
  client: { type: Object, default: null },
  actions: { type: Array, default: () => [] },
  busy: { type: Boolean, default: false },
  error: { type: String, default: '' }
})

const emit = defineEmits(['cancel', 'save'])

const { t } = useI18n()
const draft = ref(grantDraft(props.client))
const validation = ref('')
const loadingOptions = ref(false)
const optionsLoadError = ref(false)
const rawServices = ref([])
const rawAgents = ref([])
const rawGroups = ref([])
const forceShowNetwork = ref(false)
const autoFillMessage = ref('')
const autoFillTone = ref('success')
const expiryPreset = ref(props.client?.expires_at ? 'custom' : 'never')

const allowedActionsSet = computed(() => new Set(props.actions || []))

const visibleActionGroups = computed(() =>
  ACTION_GROUPS
    .map((group) => ({
      ...group,
      actions: group.actions.filter((action) => allowedActionsSet.value.has(action))
    }))
    .filter((group) => group.actions.length > 0)
)

const availablePresets = computed(() =>
  ROLE_PRESETS
    .map((preset) => ({
      ...preset,
      actions: preset.actions.filter((action) => allowedActionsSet.value.has(action))
    }))
    .filter((preset) => preset.actions.length > 0)
)

const activePresetId = computed(() => {
  const current = [...new Set(draft.value.actions)].sort().join(',')
  const hit = availablePresets.value.find((preset) => [...preset.actions].sort().join(',') === current)
  return hit ? hit.id : ''
})

const hasWriteActions = computed(() =>
  draft.value.actions.some((action) => !NON_WRITE_ACTIONS.has(action))
)

const needsNetworkBoundaries = computed(() =>
  draft.value.actions.some((action) => !READ_ONLY_ACTIONS.has(action))
)

const hasExistingNetworkValues = computed(() =>
  Boolean(
    splitList(draft.value.agent_ids).length ||
    splitList(draft.value.domains).length ||
    splitList(draft.value.ports).length ||
    splitList(draft.value.destinations).length
  )
)

const showNetworkSection = computed(() =>
  needsNetworkBoundaries.value || hasExistingNetworkValues.value || forceShowNetwork.value
)

const selectedServiceIds = computed(() =>
  splitList(draft.value.service_ids).map(Number).filter((n) => Number.isSafeInteger(n) && n > 0)
)

const serviceOptions = computed(() =>
  rawServices.value.map((svc) => {
    const entryMeta = svc.entry?.frontend_url
      || (svc.entry?.listen_port ? `${(svc.entry.protocol || 'tcp').toUpperCase()} :${svc.entry.listen_port}` : '')
    return {
      id: String(svc.id),
      label: svc.name || `#${svc.id}`,
      meta: [entryMeta, svc.entry_agent_id].filter(Boolean).join(' · '),
      statusLabel: svc.status || '',
      statusTone: svc.status === 'active' ? 'success' : (svc.status === 'failed' || svc.status === 'degraded' ? 'danger' : 'neutral')
    }
  })
)

const groupOptions = computed(() =>
  rawGroups.value.map((group) => ({
    id: String(group.id),
    label: group.name || group.id,
    meta: group.description || ''
  }))
)

const agentOptions = computed(() =>
  rawAgents.value.map((agent) => {
    const online = typeof agent.online === 'boolean'
      ? agent.online
      : String(agent.status || '').toLowerCase() === 'online'
    return {
      id: String(agent.id),
      label: agent.name || agent.id,
      meta: agent.address || agent.host || '',
      statusLabel: online ? t('common.online') : t('common.offline'),
      statusTone: online ? 'success' : 'neutral'
    }
  })
)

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
    disabled: isExpiryPresetDisabled(id)
  }))
)

function presetTone(id) {
  if (id === 'readonly') return 'success'
  if (id === 'diagnostics') return 'primary'
  if (id === 'operations') return 'warning'
  return 'danger'
}

function applyPreset(preset) {
  draft.value.actions = [...preset.actions]
  draft.value.requests_per_minute = preset.requests_per_minute
  draft.value.max_diagnostics = preset.max_diagnostics
  validation.value = ''
}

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

function mergeCSV(existingCSV, incoming, restrictAllowed = null) {
  const existing = splitList(existingCSV)
  const restrictSet = Array.isArray(restrictAllowed) ? new Set(restrictAllowed) : null
  const filtered = restrictSet ? incoming.filter((item) => restrictSet.has(item)) : incoming
  const merged = [...new Set([...existing, ...filtered])]
  return {
    value: merged.join(', '),
    added: merged.length - existing.length
  }
}

function autoFillBoundaries() {
  const selectedSet = new Set(selectedServiceIds.value)
  const matched = rawServices.value.filter((svc) => selectedSet.has(Number(svc.id)))
  if (!matched.length) {
    autoFillTone.value = 'warning'
    autoFillMessage.value = t('mcpCenter.grant.autoFillEmpty')
    return
  }
  const derived = deriveBoundariesFromServices(matched)
  const isRestrict = Boolean(props.client)
  let totalAdded = 0

  const applyField = (key, values) => {
    const allowed = isRestrict ? (props.client[key] || []) : null
    const next = mergeCSV(draft.value[key], values, allowed)
    draft.value[key] = next.value
    totalAdded += next.added
  }

  applyField('agent_ids', derived.agent_ids)
  if (derived.resource_groups.length && (!isRestrict || props.client.resource_groups?.length)) {
    applyField('resource_groups', derived.resource_groups)
  }
  applyField('domains', derived.domains)
  applyField('ports', derived.ports)
  applyField('destinations', derived.destinations)

  if (totalAdded > 0) {
    autoFillTone.value = 'success'
    autoFillMessage.value = t('mcpCenter.grant.autoFillSuccess', { count: matched.length })
  } else {
    autoFillTone.value = 'info'
    autoFillMessage.value = t('mcpCenter.grant.autoFillNoBoundary')
  }
}

function resolveOptionalFn(getter) {
  try {
    const fn = getter()
    return typeof fn === 'function' ? fn : null
  } catch {
    return null
  }
}

async function loadOptions() {
  const loadServices = resolveOptionalFn(() => api.fetchServicesPage)
  const loadAgents = resolveOptionalFn(() => api.fetchAgentOptions)
  const loadGroups = resolveOptionalFn(() => fetchResourceGroups)
  if (!loadServices && !loadAgents && !loadGroups) return

  loadingOptions.value = true
  optionsLoadError.value = false
  let anyFailure = false

  const tasks = [
    loadServices
      ? loadServices({ page: 1, pageSize: 100 }).then((res) => {
        rawServices.value = Array.isArray(res?.items) ? res.items : []
      }).catch(() => { anyFailure = true })
      : Promise.resolve(),
    loadAgents
      ? loadAgents({ page: 1, pageSize: 200 }).then((res) => {
        rawAgents.value = Array.isArray(res?.items) ? res.items : []
      }).catch(() => { anyFailure = true })
      : Promise.resolve(),
    loadGroups
      ? loadGroups().then((list) => {
        rawGroups.value = Array.isArray(list) ? list : []
      }).catch(() => { anyFailure = true })
      : Promise.resolve()
  ]

  await Promise.all(tasks)
  optionsLoadError.value = anyFailure
  loadingOptions.value = false
}

function save() {
  const grant = grantInput(draft.value)
  validation.value = validateGrant(grant, t, props.client)
  if (!validation.value) emit('save', grant)
}

onMounted(loadOptions)
</script>

<style scoped>
.mcp-grant {
  display: grid;
  gap: var(--space-5);
  min-width: 0;
}

.mcp-grant__section {
  display: grid;
  gap: var(--space-3);
  padding-top: var(--space-4);
  border-top: 1px solid var(--color-border-subtle);
  min-width: 0;
}

.mcp-grant__section-head {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.mcp-grant__section-head--row {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-2);
}

.mcp-grant__section-title {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.mcp-grant__section-desc {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  line-height: 1.5;
}

.mcp-grant__presets {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 240px), 1fr));
  gap: var(--space-2-5);
}

.mcp-grant__preset {
  display: grid;
  align-content: start;
  gap: var(--space-1-5);
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  color: var(--color-text-primary);
  text-align: left;
  font: inherit;
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default), background var(--duration-fast) var(--ease-default);
}

.mcp-grant__preset:hover {
  border-color: var(--color-border-strong);
}

.mcp-grant__preset--active {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
}

.mcp-grant__preset-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  font-size: var(--text-sm);
}

.mcp-grant__preset-desc {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  line-height: 1.45;
}

.mcp-grant__action-groups {
  display: grid;
  gap: var(--space-3);
}

.mcp-grant__action-group {
  display: grid;
  gap: var(--space-1-5);
}

.mcp-grant__group-label {
  font-size: var(--text-2xs);
  font-weight: var(--font-semibold);
  text-transform: uppercase;
  letter-spacing: 0.03em;
  color: var(--color-text-tertiary);
}

.mcp-grant__action-grid {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.mcp-grant__action-chip {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  padding: var(--space-1-5) var(--space-2-5);
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  cursor: pointer;
  user-select: none;
  transition: border-color var(--duration-fast) var(--ease-default), background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.mcp-grant__action-chip input {
  margin: 0;
  accent-color: var(--color-primary);
}

.mcp-grant__action-chip--checked {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
  color: var(--color-text-primary);
  font-weight: var(--font-medium);
}

.mcp-grant__action-chip--checked.mcp-grant__action-chip--write {
  border-color: var(--color-warning-border);
  background: var(--color-warning-soft);
}

.mcp-grant__scope-stack {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.mcp-grant__quota-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 220px), 1fr));
  gap: var(--space-3);
}

.mcp-grant__expiry {
  display: grid;
  gap: var(--space-2-5);
  min-width: 0;
}

.mcp-grant__expiry :deep(.base-segmented) {
  flex-wrap: wrap;
  overflow-x: visible;
}

.mcp-grant__expiry-custom {
  display: grid;
  gap: var(--space-1);
  max-width: 280px;
}

.mcp-grant__expiry-label {
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.mcp-grant__datetime {
  width: 100%;
  min-height: var(--control-height-md);
  padding: var(--space-1-5) var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font-family: inherit;
  font-size: var(--text-sm);
  box-sizing: border-box;
}

.mcp-grant__datetime:focus {
  outline: none;
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

@media (max-width: 640px) {
  .mcp-grant__expiry :deep(.base-segmented) {
    display: flex;
    width: 100%;
  }

  .mcp-grant__expiry :deep(.base-segmented__item) {
    flex: 1 1 auto;
  }
}
</style>
