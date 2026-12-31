<template>
  <div class="svc-field-stack" data-testid="service-routing-field">
    <template v-if="showForwardingMode">
      <ServiceField
        v-slot="{ describedBy }"
        :label="t('serviceFields.routing.pathModeLabel')"
        :description="t('serviceFields.routing.pathModeDesc')"
        :error="errors['routing.path_mode']"
        :learn-more-href="SERVICE_DOC_LINKS.relay"
      >
        <div
          :aria-describedby="describedBy"
          class="svc-path-grid"
          role="radiogroup"
          :aria-label="t('serviceFields.routing.pathModeLabel')"
          data-testid="routing-path-mode"
          @keydown="onDirectionKey"
        >
          <button
            v-for="option in forwardingOptions"
            :key="option.value"
            type="button"
            role="radio"
            class="svc-path-btn"
            :class="{ 'svc-path-btn--active': selectedMode === option.value }"
            :aria-checked="selectedMode === option.value ? 'true' : 'false'"
            :tabindex="(selectedMode || 'direct') === option.value ? 0 : -1"
            :data-value="option.value"
            @click="selectForwardingMode(option.value)"
          >
            {{ option.label }}
          </button>
        </div>
      </ServiceField>

      <BaseCallout
        v-if="draft.legacy_routing_preserved"
        tone="info"
        compact
        data-testid="routing-legacy-notice"
      >
        <strong>{{ t('serviceFields.routing.legacyNoticeTitle') }}</strong>:
        {{ t('serviceFields.routing.legacyNoticeBody', { summary: legacySummary }) }}
      </BaseCallout>

      <template v-if="!draft.legacy_routing_preserved && draft.path_mode === 'custom'">
        <ServiceField
          v-slot="{ describedBy }"
          :label="t('serviceFields.routing.relayLayersLabel')"
          :description="t('serviceFields.routing.relayLayersDesc')"
          :error="errors['routing.relay_layers']"
          :learn-more-href="SERVICE_DOC_LINKS.relay"
        >
          <ol class="svc-hops" :aria-describedby="describedBy" data-testid="relay-layers-editor">
            <li
              v-for="(layer, layerIdx) in draft.relay_layers"
              :key="`layer-${layerIdx}`"
              class="svc-hop"
              :data-testid="`relay-layer-${layerIdx}`"
            >
              <span class="svc-hop__index">{{ t('serviceFields.routing.layerTitle', { index: layerIdx + 1 }) }}</span>
              <RelayListenerPicker
                class="svc-hop__picker"
                multiple
                kind="service_relay_hop"
                :model-value="layerIds(layer)"
                :exclude-ids="usedByOtherHops(layerIdx)"
                :placeholder="t('serviceFields.routing.listenerSelectPlaceholder')"
                :aria-label="t('serviceFields.routing.hopPickerAria', { index: layerIdx + 1 })"
                :max-chips="2"
                :data-testid="`relay-layer-picker-${layerIdx}`"
                @update:model-value="(ids) => setLayer(layerIdx, ids)"
              />
              <BaseIconButton
                :title="t('serviceFields.routing.removeLayerNamed', { index: layerIdx + 1 })"
                size="md"
                tone="danger"
                :data-testid="`relay-layer-remove-${layerIdx}`"
                @click="removeLayer(layerIdx)"
              >
                <span class="i-ph-trash" aria-hidden="true"></span>
              </BaseIconButton>
            </li>
            <li class="svc-hops__footer">
              <BaseButton variant="secondary" size="sm" data-testid="add-relay-layer" @click="addLayer">
                + {{ t('serviceFields.routing.addLayer') }}
              </BaseButton>
            </li>
          </ol>
        </ServiceField>

        <ServiceSwitch
          v-model="draft.relay_obfs"
          :disabled="obfsDisabled"
          :label="t('serviceFields.routing.relayObfsLabel')"
          :description="t('serviceFields.routing.relayObfsDesc')"
          data-testid="relay-obfs-switch"
        />
      </template>
    </template>

    <ServiceField
      v-if="showEgress && showAdvancedOptions"
      v-slot="{ id, describedBy }"
      :label="t('serviceFields.routing.egressLabel')"
      :description="t('serviceFields.routing.egressDesc')"
      :error="errors['egress_profile_id']"
      :learn-more-href="SERVICE_DOC_LINKS.egress"
    >
      <BaseSelect
        :id="id"
        :aria-describedby="describedBy"
        v-model="draft.egress_profile_id"
        :options="egressOptions"
        :aria-label="t('serviceFields.routing.egressLabel')"
        data-testid="egress-profile-select"
      />
    </ServiceField>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { BaseButton, BaseCallout, BaseIconButton, BaseSelect } from '../../base'
import RelayListenerPicker from '../../pickers/RelayListenerPicker.vue'
import ServiceField from './ServiceField.vue'
import ServiceSwitch from './ServiceSwitch.vue'
import { SERVICE_DOC_LINKS } from '../../../constants/docLinks'
import { canUseRelayObfs } from './serviceFormModel'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  errors: { type: Object, default: () => ({}) },
  agents: { type: Array, default: () => [] },
  egressProfiles: { type: Array, default: () => [] },
  showForwardingMode: { type: Boolean, default: true },
  showEgress: { type: Boolean, default: true },
  showAdvancedOptions: { type: Boolean, default: true }
})

const { t } = useI18n()

const forwardingOptions = computed(() => [
  { value: 'direct', label: t('serviceFields.routing.directSimple') },
  { value: 'custom', label: t('serviceFields.routing.relaySimple') }
])

const selectedMode = computed(() => {
  if (props.draft.legacy_routing_preserved) return ''
  return props.draft.path_mode === 'custom' ? 'custom' : 'direct'
})

const legacySummary = computed(() => {
  const parts = []
  const serviceId = String(props.draft.service_agent_id || '').trim()
  const entryId = String(props.draft.entry_agent_id || '').trim()
  if (serviceId && serviceId !== entryId) {
    const found = (props.agents || []).find((a) => a?.id === serviceId)
    parts.push(t('serviceFields.routing.legacySummaryCrossNode', { node: found?.name || serviceId }))
  }
  if (props.draft.path_mode === 'relay') {
    parts.push(t('serviceFields.routing.legacySummaryAutoRelay'))
  }
  if (String(props.draft.relay_listen_port || '').trim()) {
    parts.push(t('serviceFields.routing.legacySummaryRelayPort', { port: String(props.draft.relay_listen_port).trim() }))
  }
  if (String(props.draft.relay_public_host || '').trim()) {
    parts.push(t('serviceFields.routing.legacySummaryRelayHost', { host: String(props.draft.relay_public_host).trim() }))
  }
  return parts.join(' · ') || t('serviceFields.routing.pathModes.auto')
})

const obfsDisabled = computed(() => !canUseRelayObfs(props.draft))

const egressOptions = computed(() => {
  const list = [{ value: '', label: t('serviceFields.routing.egressDefault') }]
  for (const profile of props.egressProfiles || []) {
    if (!profile || profile.enabled === false) continue
    if (props.draft.kind === 'port' && props.draft.protocol === 'udp' && profile.type === 'http') continue
    list.push({
      value: String(profile.id),
      label: `${profile.name || `#${profile.id}`} (${profile.type || 'proxy'})`
    })
  }
  return list
})

function onDirectionKey(event) {
  if (!['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown', 'Home', 'End'].includes(event.key)) return
  event.preventDefault()
  const current = event.target.dataset.value
  const target = event.key === 'Home' ? 'direct' : event.key === 'End' ? 'custom' : current === 'direct' ? 'custom' : 'direct'
  if (current !== target) {
    selectForwardingMode(target)
    event.currentTarget.querySelector(`[data-value="${target}"]`)?.focus()
  }
}

function selectForwardingMode(mode) {
  props.draft.legacy_routing_preserved = false
  props.draft.legacy_routing_snapshot = null
  props.draft.service_agent_id = ''
  props.draft.relay_listen_port = ''
  props.draft.relay_public_host = ''
  if (mode === 'custom') {
    props.draft.path_mode = 'custom'
    if (!Array.isArray(props.draft.relay_layers) || props.draft.relay_layers.length === 0) {
      props.draft.relay_layers = [[]]
    }
    return
  }
  props.draft.path_mode = 'direct'
  props.draft.relay_layers = []
  props.draft.relay_obfs = false
}

function normalizeIds(list) {
  const seen = new Set()
  const ids = []
  for (const raw of Array.isArray(list) ? list : []) {
    const id = Number(raw)
    if (!Number.isInteger(id) || id <= 0 || seen.has(id)) continue
    seen.add(id)
    ids.push(id)
  }
  return ids
}

function layerIds(layer) {
  return normalizeIds(layer)
}

function usedByOtherHops(layerIdx) {
  const used = []
  ;(props.draft.relay_layers || []).forEach((layer, index) => {
    if (index === layerIdx) return
    for (const id of normalizeIds(layer)) used.push({ id, hop: index + 1 })
  })
  return used
}

function setLayer(layerIdx, ids) {
  if (!Array.isArray(props.draft.relay_layers)) props.draft.relay_layers = []
  const blocked = new Set(usedByOtherHops(layerIdx).map((entry) => entry.id))
  props.draft.relay_layers[layerIdx] = normalizeIds(ids).filter((id) => !blocked.has(id))
}

function addLayer() {
  if (!Array.isArray(props.draft.relay_layers)) props.draft.relay_layers = []
  props.draft.relay_layers.push([])
}

function removeLayer(index) {
  props.draft.relay_layers.splice(index, 1)
}
</script>

<style scoped>
.svc-field-stack {
  display: grid;
  gap: var(--space-3);
  min-width: 0;
}

.svc-path-grid {
  display: inline-grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 3px;
  padding: 3px;
  border: 1px solid transparent;
  border-radius: var(--radius-control);
  background: var(--color-segment-bg, var(--color-bg-sunken));
  width: 100%;
  min-width: 0;
}

.svc-path-btn {
  min-height: 2.5rem;
  padding: var(--space-1) var(--space-3);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  text-align: center;
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default), box-shadow var(--duration-fast) var(--ease-default);
}

.svc-path-btn:hover {
  color: var(--color-text-primary);
}

.svc-path-btn--active {
  background: var(--color-segment-active-bg, var(--color-bg-surface));
  color: var(--color-primary);
  font-weight: var(--font-semibold);
  box-shadow: 0 0 0 1px var(--color-segment-active-border);
}

.svc-path-btn:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.svc-hops {
  display: grid;
  margin: 0;
  padding: 0;
  list-style: none;
  min-width: 0;
}

.svc-hop {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  gap: var(--space-2-5);
  padding: var(--space-2) 0;
  border-bottom: 1px solid var(--color-border-subtle);
  min-width: 0;
}

.svc-hop:first-child {
  border-top: 1px solid var(--color-border-subtle);
}

.svc-hop__index {
  min-width: 3.5rem;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  white-space: nowrap;
}

.svc-hop__picker {
  min-width: 0;
}

.svc-hops__footer {
  padding-top: var(--space-2);
}

@media (max-width: 640px) {
  .svc-path-btn {
    min-height: 2.75rem;
    padding-inline: var(--space-1);
  }
  .svc-hop {
    grid-template-columns: minmax(0, 1fr) auto;
  }

  .svc-hop__index {
    grid-column: 1 / -1;
  }
}
</style>
