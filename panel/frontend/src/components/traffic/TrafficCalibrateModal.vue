<template>
  <BaseModal
    :model-value="visible"
    :title="t('agents.trafficTools.calibrate.title')"
    size="md"
    @update:model-value="$emit('update:visible', $event)"
  >
    <div class="traffic-calibrate-modal">
      <p class="traffic-calibrate-modal__hint">{{ t('agents.trafficTools.calibrate.hint') }}</p>

      <dl class="traffic-calibrate-modal__info">
        <div class="traffic-calibrate-modal__info-row">
          <dt class="traffic-calibrate-modal__info-label">{{ t('agents.trafficTools.calibrate.cycle') }}</dt>
          <dd class="traffic-calibrate-modal__info-value">{{ cycleRangeLabel }}</dd>
        </div>
        <div class="traffic-calibrate-modal__info-row">
          <dt class="traffic-calibrate-modal__info-label">{{ t('agents.trafficTools.calibrate.raw') }}</dt>
          <dd class="traffic-calibrate-modal__info-value">{{ formatBytes(currentUsedBytes) }}</dd>
        </div>
      </dl>

      <div class="traffic-calibrate-modal__field">
        <label :for="inputId" class="traffic-calibrate-modal__field-label">{{ t('agents.trafficTools.calibrate.fieldLabel') }}</label>
        <div class="traffic-calibrate-modal__field-inputs">
          <input
            :id="inputId"
            v-model="inputValue"
            class="input-base traffic-calibrate-modal__input"
            type="text"
            inputmode="decimal"
            :placeholder="t('agents.trafficTools.calibrate.placeholder')"
            :aria-describedby="`${inputId}-hint`"
          >
          <BaseSelect
            v-model="inputUnit"
            :options="unitOptions"
            :aria-label="t('agents.trafficTools.calibrate.unitAria')"
            class="traffic-calibrate-modal__unit"
          />
        </div>
        <span :id="`${inputId}-hint`" class="traffic-calibrate-modal__field-hint">{{ t('agents.trafficTools.calibrate.fieldHint') }}</span>
      </div>

      <div class="traffic-calibrate-modal__actions">
        <button type="button" class="btn btn--secondary traffic-calibrate-modal__cancel" @click="onCancel">{{ t('agents.trafficTools.calibrate.cancel') }}</button>
        <button type="button" class="btn btn--primary traffic-calibrate-modal__confirm" @click="onConfirm">{{ t('agents.trafficTools.calibrate.confirm') }}</button>
      </div>
    </div>
  </BaseModal>
</template>

<script setup>
import { ref, computed, useId } from 'vue'
import BaseModal from '../base/BaseModal.vue'
import BaseSelect from '../base/BaseSelect.vue'
import { formatBytes } from '../../utils/trafficStats.js'
import { useI18n } from '../../i18n/index.js'

const { t } = useI18n()
const inputId = `traffic-calibrate-input-${useId()}`

const unitOptions = [
  { value: 'B', label: 'B' },
  { value: 'KiB', label: 'KiB' },
  { value: 'MiB', label: 'MiB' },
  { value: 'GiB', label: 'GiB' },
  { value: 'TiB', label: 'TiB' }
]

const props = defineProps({
  visible: { type: Boolean, required: true },
  agentId: { type: String, required: true },
  currentUsedBytes: { type: Number, default: 0 },
  cycleStart: { type: String, default: '' },
  cycleEnd: { type: String, default: '' }
})

const emit = defineEmits(['update:visible', 'confirm'])

const inputValue = ref('')
const inputUnit = ref('GiB')

const cycleRangeLabel = computed(() => {
  if (!props.cycleStart || !props.cycleEnd) return '—'
  const start = formatCycleDate(props.cycleStart)
  const end = formatCycleDate(props.cycleEnd)
  return `${start} ~ ${end}`
})

function formatCycleDate(value) {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '—'
  return `${date.getUTCFullYear()}/${date.getUTCMonth() + 1}/${date.getUTCDate()}`
}

function onCancel() {
  emit('update:visible', false)
}

function onConfirm() {
  const bytes = parseInputToBytes(inputValue.value, inputUnit.value)
  if (bytes === undefined) return
  emit('confirm', bytes)
  emit('update:visible', false)
  inputValue.value = ''
}

function parseInputToBytes(value, unit) {
  const raw = String(value ?? '').trim()
  if (raw === '') return undefined
  const match = raw.match(/^(\d+(?:\.\d+)?)\s*([kmgt]?i?b)?$/i)
  if (match) {
    const num = Number(match[1])
    const parsedUnit = normalizeUnit(match[2] || unit)
    const factors = { B: 1, KiB: 1024, MiB: 1024 ** 2, GiB: 1024 ** 3, TiB: 1024 ** 4 }
    const factor = factors[parsedUnit] || factors[unit] || 1
    return Math.round(num * factor)
  }
  const num = Number(raw)
  if (Number.isFinite(num) && num >= 0) {
    const factors = { B: 1, KiB: 1024, MiB: 1024 ** 2, GiB: 1024 ** 3, TiB: 1024 ** 4 }
    const factor = factors[unit] || 1
    return Math.round(num * factor)
  }
  return undefined
}

function normalizeUnit(u) {
  switch (String(u).trim().toLowerCase()) {
    case 'b': return 'B'
    case 'kib': case 'kb': return 'KiB'
    case 'mib': case 'mb': return 'MiB'
    case 'gib': case 'gb': return 'GiB'
    case 'tib': case 'tb': return 'TiB'
    default: return ''
  }
}
</script>

<style scoped>
.traffic-calibrate-modal { display: grid; gap: var(--space-4); }
.traffic-calibrate-modal__hint { margin: 0; color: var(--color-text-secondary); font-size: var(--text-sm); line-height: 1.5; }
.traffic-calibrate-modal__info { display: grid; gap: var(--space-1); margin: 0; padding: var(--space-3) var(--space-4); border-radius: var(--radius-lg); background: var(--color-bg-subtle); }
.traffic-calibrate-modal__info-row { display: flex; justify-content: space-between; gap: var(--space-3); font-size: var(--text-sm); }
.traffic-calibrate-modal__info-label { color: var(--color-text-tertiary); }
.traffic-calibrate-modal__info-value { margin: 0; color: var(--color-text-primary); font-weight: var(--font-medium); font-variant-numeric: tabular-nums; }
.traffic-calibrate-modal__field { display: grid; gap: var(--space-1-5); }
.traffic-calibrate-modal__field-label { color: var(--color-text-primary); font-size: var(--text-sm); font-weight: var(--font-medium); }
.traffic-calibrate-modal__field-inputs { display: flex; gap: var(--space-2); }
.traffic-calibrate-modal__input { flex: 1; min-width: 0; }
.traffic-calibrate-modal__unit { width: 6.5rem; flex-shrink: 0; }
.traffic-calibrate-modal__field-hint { color: var(--color-text-tertiary); font-size: var(--text-xs); }
.traffic-calibrate-modal__actions { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: var(--space-2); }
</style>
