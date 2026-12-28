<template>
  <div class="svc-field-stack" data-testid="service-routing-field">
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
      >
        <button
          v-for="option in pathModeOptions"
          :key="option.value"
          type="button"
          role="radio"
          class="svc-path-btn"
          :class="{ 'svc-path-btn--active': draft.path_mode === option.value }"
          :aria-checked="draft.path_mode === option.value ? 'true' : 'false'"
          :data-value="option.value"
          @click="draft.path_mode = option.value"
        >
          {{ option.label }}
        </button>
      </div>
    </ServiceField>

    <div v-if="draft.path_mode === 'auto' || draft.path_mode === 'relay'" class="svc-grid-2">
      <ServiceField
        v-slot="{ id, describedBy }"
        :label="t('serviceFields.routing.relayPortLabel')"
        :description="t('serviceFields.routing.relayPortDesc')"
        :error="errors['routing.relay_listen_port']"
        optional
      >
        <BaseInput
          :id="id"
          :aria-describedby="describedBy"
          v-model="draft.relay_listen_port"
          input-type="number"
          inputmode="numeric"
          mono
          :placeholder="t('serviceFields.routing.relayPortPlaceholder')"
          data-testid="routing-relay-port"
        />
      </ServiceField>

      <ServiceField
        v-slot="{ id, describedBy }"
        :label="t('serviceFields.routing.relayHostLabel')"
        :description="t('serviceFields.routing.relayHostDesc')"
        :error="errors['routing.relay_public_host']"
        optional
      >
        <BaseInput
          :id="id"
          :aria-describedby="describedBy"
          v-model="draft.relay_public_host"
          mono
          :placeholder="t('serviceFields.routing.relayHostPlaceholder')"
          data-testid="routing-relay-host"
        />
      </ServiceField>
    </div>

    <ServiceField
      v-slot="{ describedBy }"
      v-if="draft.path_mode === 'custom'"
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

    <template v-if="showAdvancedOptions">
      <ServiceSwitch
        v-model="draft.relay_obfs"
        :disabled="obfsDisabled"
        :label="t('serviceFields.routing.relayObfsLabel')"
        :description="t('serviceFields.routing.relayObfsDesc')"
        data-testid="relay-obfs-switch"
      />

      <ServiceField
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
    </template>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { BaseButton, BaseIconButton, BaseInput, BaseSelect } from '../../base'
import RelayListenerPicker from '../../pickers/RelayListenerPicker.vue'
import ServiceField from './ServiceField.vue'
import ServiceSwitch from './ServiceSwitch.vue'
import { SERVICE_DOC_LINKS } from '../../../constants/docLinks'
import { canUseRelayObfs } from './serviceFormModel'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  errors: { type: Object, default: () => ({}) },
  egressProfiles: { type: Array, default: () => [] },
  showAdvancedOptions: { type: Boolean, default: true }
})

const { t } = useI18n()

const pathModeOptions = computed(() => [
  { value: 'auto', label: t('serviceFields.routing.pathModes.auto') },
  { value: 'direct', label: t('serviceFields.routing.pathModes.direct') },
  { value: 'relay', label: t('serviceFields.routing.pathModes.relay') },
  { value: 'custom', label: t('serviceFields.routing.pathModes.custom') }
])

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

// Listeners picked in the other hops, with their hop number, so the picker
// shows them disabled ("已在第 N 跳使用") instead of hiding them.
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
  gap: var(--space-3-5);
  min-width: 0;
}

.svc-path-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-1-5);
  min-width: 0;
}

.svc-path-btn {
  min-height: var(--control-height-sm);
  padding: var(--space-1-5) var(--space-2);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  text-align: center;
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default), background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.svc-path-btn:hover {
  border-color: var(--color-border-strong);
  color: var(--color-text-primary);
}

.svc-path-btn--active {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-weight: var(--font-semibold);
}

.svc-path-btn:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.svc-grid-2 {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
  min-width: 0;
}

/* Hops: one row each (label, picker, remove), separated by hairlines; no
   nested cards. */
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
  padding-top: var(--space-2-5);
}

@media (max-width: 720px) {
  .svc-path-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 640px) {
  .svc-grid-2 {
    grid-template-columns: minmax(0, 1fr);
  }

  .svc-hop {
    grid-template-columns: minmax(0, 1fr) auto;
  }

  .svc-hop__index {
    grid-column: 1 / -1;
  }
}
</style>
