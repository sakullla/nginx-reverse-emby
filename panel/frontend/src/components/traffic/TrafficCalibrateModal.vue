<template>
  <BaseModal
    :model-value="visible"
    :title="t('agents.trafficTools.calibrate.title')"
    size="md"
    fit-content-on-mobile
    :prevent-close="saving"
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
            ref="input"
            :id="inputId"
            v-model="inputValue"
            class="input-base traffic-calibrate-modal__input"
            type="text"
            inputmode="decimal"
            :placeholder="t('agents.trafficTools.calibrate.placeholder')"
            :disabled="saving"
            :aria-invalid="invalid ? 'true' : undefined"
            :aria-describedby="`${inputId}-hint`"
            @keydown.enter="!$event.isComposing && onConfirm()"
          >
          <BaseSelect
            :disabled="saving"
            v-model="inputUnit"
            :options="unitOptions"
            :aria-label="t('agents.trafficTools.calibrate.unitAria')"
            class="traffic-calibrate-modal__unit"
          />
        </div>
        <span
          :id="`${inputId}-hint`"
          class="traffic-calibrate-modal__field-hint"
          :class="{ 'is-warning': previewBytes === 0 }"
          :role="invalid || error ? 'alert' : 'status'"
        >
          {{ hint }}
        </span>
      </div>

      <div class="traffic-calibrate-modal__actions">
        <BaseButton variant="secondary" class="traffic-calibrate-modal__cancel" :disabled="saving" @click="onCancel">{{ t('agents.trafficTools.calibrate.cancel') }}</BaseButton>
        <BaseButton variant="primary" class="traffic-calibrate-modal__confirm" :loading="saving" @click="onConfirm">{{ t('agents.trafficTools.calibrate.confirm') }}</BaseButton>
      </div>
    </div>
  </BaseModal>
</template>

<script setup>
import { ref, computed, useId, watch } from 'vue'
import BaseButton from '../base/BaseButton.vue'
import BaseModal from '../base/BaseModal.vue'
import BaseSelect from '../base/BaseSelect.vue'
import { formatBytes } from '../../utils/trafficStats.js'
import { useI18n } from '../../i18n/index.js'

const { t, locale } = useI18n()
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
  saving: { type: Boolean, default: false },
  error: { type: String, default: '' },
  currentUsedBytes: { type: Number, default: 0 },
  cycleStart: { type: String, default: '' },
  cycleEnd: { type: String, default: '' }
})

const emit = defineEmits(['update:visible', 'confirm'])

const inputValue = ref('')
const inputUnit = ref('GiB')
const input = ref(null)
const invalid = ref(false)
const previewBytes = computed(() => parseInputToBytes(inputValue.value, inputUnit.value))
const hint = computed(() => {
  if (invalid.value) return t('agents.detail.traffic.invalidCalibration')
  if (props.error) return props.error
  const bytes = previewBytes.value
  if (!Number.isSafeInteger(bytes)) return t('agents.trafficTools.calibrate.fieldHint')
  if (!bytes) return t('agents.trafficTools.calibrate.zeroWarning')
  return t('agents.trafficTools.calibrate.preview', { value: formatBytes(bytes), bytes: bytes.toLocaleString(locale.value) })
})

watch([inputValue, inputUnit], () => { invalid.value = false })
watch([() => props.visible, () => props.agentId], () => {
  inputValue.value = ''
  inputUnit.value = 'GiB'
  invalid.value = false
})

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
  if (props.saving) return
  const bytes = previewBytes.value
  if (!Number.isSafeInteger(bytes) || bytes < 0) {
    invalid.value = true
    input.value?.focus()
    return
  }
  emit('confirm', bytes)
}

function parseInputToBytes(value, unit) {
  const raw = String(value ?? '').trim()
  if (raw === '') return undefined
  const match = raw.match(/^(\d+(?:\.\d*)?|\.\d+)\s*([kmgt]?i?b)?$/i)
  if (match) {
    const num = Number(match[1])
    const parsedUnit = normalizeUnit(match[2] || unit)
    const factors = { B: 1, KiB: 1024, MiB: 1024 ** 2, GiB: 1024 ** 3, TiB: 1024 ** 4 }
    const factor = factors[parsedUnit] || factors[unit] || 1
    const bytes = Math.round(num * factor)
    // A positive fraction of a byte must never turn into a reset.
    return bytes === 0 && /[1-9]/.test(match[1]) ? undefined : bytes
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
.traffic-calibrate-modal__info { display: grid; gap: var(--space-2); margin: 0; }
.traffic-calibrate-modal__info-row { display: flex; flex-wrap: wrap; justify-content: space-between; gap: var(--space-1) var(--space-3); font-size: var(--text-sm); }
.traffic-calibrate-modal__info-label { color: var(--color-text-tertiary); }
.traffic-calibrate-modal__info-value { margin: 0; color: var(--color-text-primary); font-weight: var(--font-medium); font-variant-numeric: tabular-nums; }
.traffic-calibrate-modal__field { display: grid; gap: var(--space-1-5); }
.traffic-calibrate-modal__field-label { color: var(--color-text-primary); font-size: var(--text-sm); font-weight: var(--font-medium); }
.traffic-calibrate-modal__field-inputs { display: flex; gap: var(--space-2); }
.traffic-calibrate-modal__input { flex: 1; min-width: 0; }
.traffic-calibrate-modal__unit { width: 6.5rem; flex-shrink: 0; }
.traffic-calibrate-modal__field-hint { color: var(--color-text-tertiary); font-size: var(--text-xs); }
.traffic-calibrate-modal__field-hint.is-warning { color: var(--color-warning-text); }
.traffic-calibrate-modal__field-hint[role="alert"] { color: var(--color-danger-text); }
.traffic-calibrate-modal__actions { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: var(--space-2); }
</style>
