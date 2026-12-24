<template>
  <BaseDrawer
    :model-value="true"
    :title="client ? t('mcpCenter.grant.restrictTitle') : t('mcpCenter.grant.createTitle')"
    :subtitle="client ? t('mcpCenter.grant.restrictSubtitle') : t('mcpCenter.grant.createSubtitle')"
    size="md"
    :prevent-close="busy"
    show-footer
    data-testid="mcp-grant-drawer"
    @update:model-value="$emit('cancel')"
  >
    <div class="mcp-grant">
      <BaseField :label="t('mcpCenter.grant.nameLabel')" required>
        <BaseInput
          v-model="draft.name"
          maxlength="128"
          :placeholder="t('mcpCenter.grant.namePlaceholder')"
          data-testid="mcp-name"
        />
      </BaseField>

      <section class="mcp-grant__section">
        <h4>{{ t('mcpCenter.grant.actionsTitle') }}</h4>
        <div v-if="!client" class="mcp-grant__choices">
          <button
            v-for="item in ['full', 'readonly', 'custom']"
            :key="item"
            type="button"
            :data-testid="'mcp-preset-' + item"
            :disabled="busy || (item === 'readonly' && !actions.includes('read'))"
            :aria-pressed="preset === item"
            @click="choosePreset(item)"
          >{{ t(`mcpCenter.grant.${item}`) }}</button>
        </div>
        <p v-if="preset !== 'custom'">{{ t(`mcpCenter.grant.${preset}Hint`) }}</p>
        <McpResourceSelector
          v-else
          v-model="draft.actions"
          data-testid="mcp-actions"
          actions
          :options="actionOptions"
          :disabled="busy"
          :search-placeholder="t('mcpCenter.grant.findActions')"
        />
        <BaseCallout v-if="hasWrite" compact tone="warning">
          {{ t('mcpCenter.grant.writeHint') }}
        </BaseCallout>
      </section>

      <section v-if="preset === 'custom'" class="mcp-grant__section">
        <h4>{{ t('mcpCenter.grant.scopeTitle') }}</h4>
        <div class="mcp-grant__choices">
          <button
            v-for="scope in ['all', 'selected']"
            :key="scope"
            type="button"
            :data-testid="'mcp-scope-' + scope"
            :disabled="busy || (scope === 'all' && client && client.resource_scope !== 'all')"
            :aria-pressed="draft.resource_scope === scope"
            @click="draft.resource_scope = scope"
          >{{ t(`mcpCenter.grant.${scope}`) }}</button>
        </div>
        <p>{{ t(isSelected ? 'mcpCenter.grant.selectedHint' : 'mcpCenter.grant.allHint') }}</p>
        <template v-if="isSelected">
          <BaseCallout v-if="optionsLoadError || stale" tone="danger" live>
            {{ t(optionsLoadError ? 'mcpCenter.errors.loadOptionsFallback' : 'mcpCenter.grant.stale') }}
            <BaseButton variant="secondary" size="sm" data-testid="mcp-reload" :disabled="loadingOptions" @click="loadOptions">
              {{ t('common.retry') }}
            </BaseButton>
          </BaseCallout>
          <BaseField v-for="key in SCOPE_KEYS" :key="key" :label="t(`mcpCenter.scope.${key}.label`)">
            <McpResourceSelector
              v-model="draft[key]"
              :data-testid="'mcp-' + key"
              :numeric="key === 'service_ids'"
              :options="options[key]"
              :loading="loadingOptions"
              :disabled="busy"
              :restrict-to="client?.[key]?.length ? client[key] : null"
              :search-placeholder="t(`mcpCenter.scope.${key}.placeholder`)"
            />
          </BaseField>
        </template>
      </section>

      <details :open="advanced" @toggle="advanced = $event.target.open">
        <summary>{{ t('mcpCenter.grant.quotasTitle') }}</summary>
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
                :aria-label="t('mcpCenter.grant.expiryCustomLabel')"
                class="mcp-grant__datetime"
                type="datetime-local"
                data-testid="mcp-expires-at"
              />
            </div>
          </div>
        </BaseField>
      </details>

      <BaseCallout v-if="validation || error" tone="danger" live>
        {{ validation || error }}
      </BaseCallout>
    </div>

    <template #footer>
      <BaseButton variant="secondary" :disabled="busy" @click="$emit('cancel')">
        {{ t('common.cancel') }}
      </BaseButton>
      <BaseButton variant="primary" data-testid="mcp-grant-save" :loading="busy" :disabled="busy || (isSelected && (loadingOptions || optionsLoadError || stale))" @click="save">
        {{ client ? t('mcpCenter.grant.saveRestrict') : t('mcpCenter.grant.saveCreate') }}
      </BaseButton>
    </template>
  </BaseDrawer>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { BaseButton, BaseCallout, BaseDrawer, BaseField, BaseInput, BaseSegmented } from '../base'
import McpResourceSelector from '../mcp/McpResourceSelector.vue'
import { fetchServicesPage, fetchAgentOptions } from '../../api'
import { useI18n } from '../../i18n'
import { NON_WRITE_ACTIONS, SCOPE_KEYS, grantDraft, grantInput, localTime, validateGrant } from './mcpModel'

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
const advanced = ref(false)
const validation = ref('')
const loadingOptions = ref(false)
const optionsLoadError = ref(false)
const rawServices = ref([])
const rawAgents = ref([])
const expiryPreset = ref(props.client?.expires_at ? 'custom' : 'never')
const isSelected = computed(() => draft.value.resource_scope === 'selected')
const pinned = computed(() => isSelected.value && draft.value.service_ids.length > 0)
const hasWrite = computed(() => draft.value.actions.some((action) => !NON_WRITE_ACTIONS.has(action)))
const actionOptions = computed(() => props.actions
  .filter((id) => !pinned.value || id !== 'create')
  .map((id) => ({ id, label: t(`mcpCenter.actions.${id}`) })))

watch(pinned, (active) => {
  if (active) draft.value.actions = draft.value.actions.filter((id) => id !== 'create')
})

function choosePreset(item) {
  if (item === 'full' || item === 'readonly') {
    draft.value.actions = item === 'full' ? [...props.actions] : ['read']
    draft.value.resource_scope = 'all'
  }
  preset.value = item
  validation.value = ''
}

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
const stale = computed(() => !loadingOptions.value && isSelected.value && SCOPE_KEYS.some((key) => {
  const ids = new Set(options.value[key].map((item) => item.id))
  return draft.value[key].some((id) => !ids.has(id))
}))

async function loadPages(fetchPage) {
  const rows = new Map()
  for (let page = 1; ; page++) {
    const result = await fetchPage({ page, pageSize: 100 })
    const size = rows.size
    for (const item of result.items) rows.set(String(item.id), item)
    if (result.total == null || rows.size >= result.total) return [...rows.values()]
    if (rows.size === size) throw new Error('Incomplete resource list')
  }
}

async function loadOptions() {
  if (loadingOptions.value) return
  loadingOptions.value = true
  optionsLoadError.value = false
  const results = await Promise.allSettled([loadPages(fetchServicesPage), loadPages(fetchAgentOptions)])
  rawServices.value = results[0].value || []
  rawAgents.value = results[1].value || []
  optionsLoadError.value = results.some((result) => result.status === 'rejected')
  loadingOptions.value = false
}

watch(isSelected, (selected) => {
  if (selected) loadOptions()
}, { immediate: true })

function save() {
  if (props.busy || (isSelected.value && (loadingOptions.value || optionsLoadError.value || stale.value))) return
  const grant = grantInput(draft.value)
  validation.value = expiryPreset.value === 'custom' && !grant.expires_at
    ? t('mcpCenter.grant.validation.futureExpiry')
    : validateGrant(grant, t, props.client)
  if (!validation.value) emit('save', grant)
  else if (expiryPreset.value === 'custom' || grant.expires_at || props.client) advanced.value = true
}
</script>

<style scoped>
.mcp-grant,
.mcp-grant__section,
.mcp-grant details[open] {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-3);
  min-width: 0;
}

.mcp-grant {
  gap: var(--space-5);
}

.mcp-grant h4,
.mcp-grant summary {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.mcp-grant p {
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  line-height: 1.6;
  margin: 0;
}

.mcp-grant summary {
  cursor: pointer;
  padding-block: var(--space-3);
  border-top: 1px solid var(--color-border-subtle);
}

.mcp-grant__choices {
  display: flex;
  flex-wrap: wrap;
  padding: var(--space-1);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
  border-radius: var(--radius-lg);
  gap: var(--space-1);
}

.mcp-grant__choices button {
  flex: 1 1 auto;
  min-height: 36px;
  padding: var(--space-1) var(--space-2);
  font: inherit;
  font-size: var(--text-sm);
  background: transparent;
  color: var(--color-text-secondary);
  border-radius: var(--radius-md);
  border: 1px solid transparent;
  cursor: pointer;
}

.mcp-grant__choices button:hover:not(:disabled) {
  color: var(--color-primary);
}

.mcp-grant__choices button[aria-pressed="true"] {
  color: var(--color-primary);
  background: var(--color-bg-surface);
  border-color: var(--color-primary);
  font-weight: var(--font-semibold);
}

.mcp-grant__choices button:disabled {
  opacity: .5;
  cursor: not-allowed;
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
