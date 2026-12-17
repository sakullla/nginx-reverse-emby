<template>
  <div class="svc-field-stack" data-testid="service-routing-field">
    <BaseField
      :label="t('serviceFields.routing.pathModeLabel')"
      :description="t('serviceFields.routing.pathModeDesc')"
      :error="errors['routing.path_mode']"
      :learn-more-href="SERVICE_DOC_LINKS.relay"
    >
      <div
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
    </BaseField>

    <div v-if="draft.path_mode === 'auto' || draft.path_mode === 'relay'" class="svc-grid-2">
      <BaseField
        :label="t('serviceFields.routing.relayPortLabel')"
        :description="t('serviceFields.routing.relayPortDesc')"
        :error="errors['routing.relay_listen_port']"
        optional
      >
        <BaseInput
          v-model="draft.relay_listen_port"
          input-type="number"
          inputmode="numeric"
          mono
          placeholder="40001"
          data-testid="routing-relay-port"
        />
      </BaseField>

      <BaseField
        :label="t('serviceFields.routing.relayHostLabel')"
        :description="t('serviceFields.routing.relayHostDesc')"
        :error="errors['routing.relay_public_host']"
        optional
      >
        <BaseInput
          v-model="draft.relay_public_host"
          mono
          :placeholder="t('serviceFields.routing.relayHostPlaceholder')"
          data-testid="routing-relay-host"
        />
      </BaseField>
    </div>

    <div v-if="draft.path_mode === 'custom'" class="svc-subcard" data-testid="relay-layers-editor">
      <BaseField
        :label="t('serviceFields.routing.relayLayersLabel')"
        :description="t('serviceFields.routing.relayLayersDesc')"
        :error="errors['routing.relay_layers']"
        :learn-more-href="SERVICE_DOC_LINKS.relay"
      >
        <div class="svc-layers">
          <div
            v-for="(layer, layerIdx) in draft.relay_layers"
            :key="`layer-${layerIdx}`"
            class="svc-layer-card"
            :data-testid="`relay-layer-${layerIdx}`"
          >
            <div class="svc-layer-card__head">
              <span class="svc-layer-card__title">{{ t('serviceFields.routing.layerTitle', { index: layerIdx + 1 }) }}</span>
              <BaseButton variant="danger-soft" size="sm" @click="removeLayer(layerIdx)">
                {{ t('serviceFields.routing.removeLayer') }}
              </BaseButton>
            </div>

            <div v-if="layer.length" class="svc-chip-row">
              <span
                v-for="listenerId in layer"
                :key="`l-${layerIdx}-${listenerId}`"
                class="svc-chip"
              >
                <span>{{ listenerDisplayName(listenerId) }}</span>
                <button
                  type="button"
                  class="svc-chip__remove"
                  :aria-label="t('serviceFields.common.remove')"
                  @click="removeListenerFromLayer(layerIdx, listenerId)"
                >×</button>
              </span>
            </div>

            <div class="svc-layer-add">
              <BaseSelect
                v-if="availableListenerOptions(layerIdx).length"
                :model-value="''"
                :options="availableListenerOptions(layerIdx)"
                :placeholder="t('serviceFields.routing.listenerSelectPlaceholder')"
                :aria-label="t('serviceFields.routing.listenerSelectPlaceholder')"
                size="sm"
                :data-testid="`relay-layer-select-${layerIdx}`"
                @update:model-value="(val) => addListenerToLayer(layerIdx, Number(val))"
              />
              <div class="svc-manual-id">
                <BaseInput
                  v-model="manualListenerIds[layerIdx]"
                  size="sm"
                  input-type="number"
                  inputmode="numeric"
                  mono
                  :placeholder="t('serviceFields.routing.listenerIdPlaceholder')"
                  :data-testid="`relay-layer-manual-${layerIdx}`"
                />
                <BaseButton
                  variant="secondary"
                  size="sm"
                  :data-testid="`relay-layer-add-btn-${layerIdx}`"
                  @click="commitManualListener(layerIdx)"
                >{{ t('serviceFields.routing.addListenerById') }}</BaseButton>
              </div>
            </div>
          </div>

          <p v-if="!relayListeners.length" class="svc-hint">
            {{ t('serviceFields.routing.noListenersHint') }}
          </p>

          <div>
            <BaseButton variant="secondary" size="sm" data-testid="add-relay-layer" @click="addLayer">
              + {{ t('serviceFields.routing.addLayer') }}
            </BaseButton>
          </div>
        </div>
      </BaseField>
    </div>

    <template v-if="showAdvancedOptions">
      <BaseSwitch
        v-model="draft.relay_obfs"
        :disabled="obfsDisabled"
        :label="t('serviceFields.routing.relayObfsLabel')"
        :description="t('serviceFields.routing.relayObfsDesc')"
        data-testid="relay-obfs-switch"
      />

      <BaseField
        :label="t('serviceFields.routing.egressLabel')"
        :description="t('serviceFields.routing.egressDesc')"
        :error="errors['egress_profile_id']"
        :learn-more-href="SERVICE_DOC_LINKS.egress"
      >
        <BaseSelect
          v-model="draft.egress_profile_id"
          :options="egressOptions"
          :aria-label="t('serviceFields.routing.egressLabel')"
          data-testid="egress-profile-select"
        />
      </BaseField>
    </template>
  </div>
</template>

<script setup>
import { computed, reactive } from 'vue'
import { BaseButton, BaseField, BaseInput, BaseSelect, BaseSwitch } from '../../base'
import { SERVICE_DOC_LINKS } from '../../../constants/docLinks'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  errors: { type: Object, default: () => ({}) },
  relayListeners: { type: Array, default: () => [] },
  egressProfiles: { type: Array, default: () => [] },
  showAdvancedOptions: { type: Boolean, default: true }
})

const { t } = useI18n()
const manualListenerIds = reactive({})

const pathModeOptions = computed(() => [
  { value: 'auto', label: t('serviceFields.routing.pathModes.auto') },
  { value: 'direct', label: t('serviceFields.routing.pathModes.direct') },
  { value: 'relay', label: t('serviceFields.routing.pathModes.relay') },
  { value: 'custom', label: t('serviceFields.routing.pathModes.custom') }
])

const obfsDisabled = computed(() => {
  if (props.draft.kind === 'port' && props.draft.protocol === 'udp') return true
  if (props.draft.path_mode === 'direct') return true
  if (props.draft.path_mode === 'custom' && !(props.draft.relay_layers || []).some((l) => l.length > 0)) return true
  return false
})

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

function usedListenerIds() {
  const used = new Set()
  for (const layer of props.draft.relay_layers || []) {
    for (const id of layer) used.add(Number(id))
  }
  return used
}

function availableListenerOptions() {
  const used = usedListenerIds()
  return (props.relayListeners || [])
    .filter((listener) => listener && listener.enabled !== false && !used.has(Number(listener.id)))
    .map((listener) => ({
      value: String(listener.id),
      label: `#${listener.id} ${listener.name || listener.agent_id} (${listener.public_host || listener.listen_host}:${listener.public_port || listener.listen_port})`
    }))
}

function listenerDisplayName(id) {
  const hit = (props.relayListeners || []).find((item) => Number(item.id) === Number(id))
  return hit ? `#${hit.id} ${hit.name || hit.agent_id}` : `#${id}`
}

function addLayer() {
  if (!Array.isArray(props.draft.relay_layers)) props.draft.relay_layers = []
  props.draft.relay_layers.push([])
}

function removeLayer(index) {
  props.draft.relay_layers.splice(index, 1)
}

function addListenerToLayer(layerIdx, listenerId) {
  if (!Number.isInteger(listenerId) || listenerId <= 0) return
  if (usedListenerIds().has(listenerId)) return
  if (!Array.isArray(props.draft.relay_layers[layerIdx])) props.draft.relay_layers[layerIdx] = []
  props.draft.relay_layers[layerIdx].push(listenerId)
}

function removeListenerFromLayer(layerIdx, listenerId) {
  const layer = props.draft.relay_layers[layerIdx]
  if (!Array.isArray(layer)) return
  const idx = layer.indexOf(listenerId)
  if (idx >= 0) layer.splice(idx, 1)
}

function commitManualListener(layerIdx) {
  const id = Number(manualListenerIds[layerIdx])
  if (Number.isInteger(id) && id > 0) {
    addListenerToLayer(layerIdx, id)
    manualListenerIds[layerIdx] = ''
  }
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
  border-color: var(--color-primary-300);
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

@media (max-width: 720px) {
  .svc-path-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

.svc-grid-2 {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
  min-width: 0;
}

.svc-subcard {
  display: grid;
  gap: var(--space-3);
  padding: var(--space-3-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  min-width: 0;
}

.svc-layers {
  display: grid;
  gap: var(--space-3);
  min-width: 0;
}

.svc-layer-card {
  display: grid;
  gap: var(--space-2-5);
  padding: var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
}

.svc-layer-card__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.svc-layer-card__title {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.svc-chip-row {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}

.svc-chip {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  padding: 2px var(--space-2);
  border: 1px solid var(--color-border-strong);
  border-radius: var(--radius-full);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font-size: var(--text-xs);
  font-family: var(--font-mono);
}

.svc-chip__remove {
  border: 0;
  background: transparent;
  color: var(--color-text-tertiary);
  cursor: pointer;
  padding: 0 2px;
  font-size: var(--text-sm);
  line-height: 1;
}

.svc-chip__remove:hover {
  color: var(--color-danger);
}

.svc-layer-add {
  display: grid;
  gap: var(--space-2);
}

.svc-manual-id {
  display: flex;
  align-items: center;
  gap: var(--space-2);
}

.svc-hint {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

@media (max-width: 640px) {
  .svc-grid-2 {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
