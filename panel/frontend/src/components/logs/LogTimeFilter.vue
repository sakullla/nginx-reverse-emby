<template>
  <LogFilterChoices
    :label="t('logs.timeRangeLabel')"
    :model-value="range"
    :options="logTimeOptions(t)"
    :prefix="kind + '-time-pill'"
    :group-id="kind + '-filter-time-range'"
    @update:model-value="chooseRange"
  />
  <form v-if="range === 'custom'" ref="form" class="logs-custom-time" @submit.prevent="apply() && $emit('done')">
    <span class="logs-custom-time__zone">
      <span class="i-ph-globe" aria-hidden="true"></span>
      {{ t('logs.localZone', { zone: timeZone }) }}
    </span>
    <label>
      {{ t('logs.startTime') }}
      <input
        ref="startInput"
        v-model="since"
        type="datetime-local"
        step="1"
        :aria-invalid="error === 'empty' || undefined"
        :aria-describedby="error ? errorId : undefined"
        :data-testid="kind + '-filter-since'"
        @input="error = ''"
        @keydown.enter.prevent="apply() && $emit('done')"
      />
    </label>
    <label>
      {{ t('logs.endTime') }}
      <input
        ref="endInput"
        v-model="until"
        type="datetime-local"
        step="1"
        :aria-invalid="error === 'order' || undefined"
        :aria-describedby="error ? errorId : undefined"
        :data-testid="kind + '-filter-until'"
        @input="error = ''"
        @keydown.enter.prevent="apply() && $emit('done')"
      />
    </label>
    <p v-if="error" :id="errorId" role="alert">{{ t(error === 'empty' ? 'logs.timeMissing' : 'logs.timeOrder') }}</p>
  </form>
</template>

<script setup>
import { nextTick, ref, watch, useId } from 'vue'
import { useI18n } from '../../i18n'
import LogFilterChoices from './LogFilterChoices.vue'
import { logTimeOptions } from './logHelpers'

const props = defineProps({
  kind: { type: String, required: true },
  filter: { type: Object, required: true }
})
const emit = defineEmits(['change', 'done'])
const { t } = useI18n()
const timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone
const form = ref(null)
const startInput = ref(null)
const endInput = ref(null)
const errorId = useId()
const range = ref('')
const since = ref('')
const until = ref('')
const error = ref('')

// Keep incomplete dates local until the user submits the filter panel.
watch(() => [props.filter.timeRange, props.filter.since, props.filter.until], ([preset, start, end]) => {
  range.value = preset
  since.value = start
  until.value = end
  error.value = ''
}, { immediate: true })

function chooseRange(value) {
  error.value = ''
  range.value = value
  if (value !== 'custom') emit('change', value)
}

function invalidRange(reason, field) {
  error.value = reason
  field?.focus({ preventScroll: true })
  nextTick(() => form.value?.scrollIntoView?.({ block: 'nearest' }))
  return false
}

function apply() {
  if (range.value !== 'custom') return true
  // Unchanged bounds may refer to distinct instants with the same wall
  // time across a transition out of daylight saving time.
  if (props.filter.timeRange === 'custom' && since.value === props.filter.since && until.value === props.filter.until) return true
  if (!since.value && !until.value) {
    return invalidRange('empty', startInput.value)
  }
  if (since.value && until.value && new Date(since.value) >= new Date(until.value)) {
    return invalidRange('order', endInput.value)
  }
  emit('change', 'custom', since.value, until.value)
  return true
}

defineExpose({ apply })
</script>

<style scoped>
.logs-custom-time,
.logs-custom-time label {
  min-width: 0;
  display: grid;
  gap: var(--space-1-5);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.logs-custom-time { gap: var(--space-3); }
.logs-custom-time__zone { display: flex; gap: var(--space-1); align-items: center; overflow-wrap: break-word; }
.logs-custom-time input {
  width: 100%;
  min-width: 0;
  min-height: var(--control-height-md);
  padding: var(--space-1) var(--space-2);
  border-radius: var(--radius-control);
  border: 1px solid var(--color-border-control);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-sm);
  box-sizing: border-box;
}

.logs-custom-time input:focus { outline: none; box-shadow: var(--shadow-focus); }
.logs-custom-time input[aria-invalid="true"] { border-color: var(--color-danger); }
.logs-custom-time p { margin: 0; color: var(--color-danger); }
</style>
