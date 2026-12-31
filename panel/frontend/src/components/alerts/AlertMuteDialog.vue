<template>
  <BaseModal
    :model-value="modelValue"
    :title="t(currentMute?.active ? 'settings.alerts.adjustMuteTitle' : 'settings.alerts.muteModalTitle')"
    :subtitle="t('settings.alerts.muteModalSubtitle')"
    size="md"
    show-footer
    :prevent-close="saving"
    data-test="alert-mute-modal"
    @update:model-value="handleClose"
  >
    <form class="mute-modal" novalidate @submit.prevent="submit">
      <BaseCallout v-if="error && !localError" tone="danger" compact live data-testid="mute-error">
        {{ error }}
      </BaseCallout>

      <BaseField :label="t('settings.alerts.muteDurationLabel')" required>
        <div class="mute-modal__presets" role="group" :aria-label="t('settings.alerts.muteDurationLabel')">
          <button
            v-for="preset in presets"
            :key="preset.value"
            type="button"
            class="mute-preset"
            :class="{ 'mute-preset--active': selectedMode === String(preset.value) }"
            :aria-pressed="selectedMode === String(preset.value) ? 'true' : 'false'"
            data-testid="mute-preset-btn"
            :data-duration="preset.value"
            @click="selectPreset(String(preset.value))"
          >
            {{ t(`settings.alerts.${preset.key}`) }}
          </button>
          <button
            type="button"
            class="mute-preset"
            :class="{ 'mute-preset--active': selectedMode === 'custom' }"
            :aria-pressed="selectedMode === 'custom' ? 'true' : 'false'"
            data-testid="mute-preset-btn"
            data-duration="custom"
            @click="selectPreset('custom')"
          >
            {{ t('settings.alerts.mutePresetCustom') }}
          </button>
        </div>
      </BaseField>

      <BaseField
        v-if="selectedMode === 'custom'"
        :label="t('settings.alerts.muteCustomUntilLabel')"
        :hint="t('settings.alerts.muteWindow')"
        :error="localError"
        :data-testid="localError ? 'mute-error' : undefined"
        required
      >
        <template #default="{ id, describedBy, invalid }">
          <input
            :id="id"
            ref="untilField"
            v-model="customUntil"
            :min="minTime"
            :max="maxTime"
            @input="localError = ''"
            type="datetime-local"
            class="mute-modal__datetime"
            :aria-describedby="describedBy"
            :aria-invalid="invalid ? 'true' : undefined"
            data-testid="mute-custom-until-input"
          />
        </template>
      </BaseField>

      <div v-if="resume" class="mute-preview" role="status" data-testid="mute-preview">
        <span class="i-ph-clock-countdown" aria-hidden="true"></span>
        <div>
          <span>{{ t('settings.alerts.muteResumeAt') }}</span>
          <time :datetime="resume.iso">{{ resume.time }}</time>
          <span>{{ resume.zone }} · {{ t('settings.alerts.mutePreviewDuration', { duration: resume.duration }) }}</span>
        </div>
      </div>
      <BaseField v-slot="{ id }" :label="t('settings.alerts.muteReasonLabel')" optional>
        <BaseInput
          :id="id"
          v-model="reason"
          :maxlength="200"
          :placeholder="t('settings.alerts.muteReasonPlaceholder')"
          data-testid="mute-reason-input"
        />
      </BaseField>
    </form>

    <template #footer>
      <BaseButton variant="ghost" :disabled="saving" @click="handleClose(false)">
        {{ t('common.cancel') }}
      </BaseButton>
      <BaseButton
        variant="primary"
        :loading="saving"
        data-testid="mute-confirm-btn"
        @click="submit"
      >
        {{ saving ? t('settings.alerts.muteSavingBtn') : t(currentMute?.active ? 'common.save' : 'settings.alerts.muteConfirmBtn') }}
      </BaseButton>
    </template>
  </BaseModal>
</template>

<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { BaseButton, BaseCallout, BaseField, BaseInput, BaseModal } from '../base'
import { formatRemainingDuration, MUTE_DURATION_PRESETS } from './alertModel'
import { useI18n } from '../../i18n'

const MAX_MUTE_MS = 30 * 24 * 60 * 60 * 1000

const props = defineProps({
  modelValue: { type: Boolean, default: false },
  currentMute: { type: Object, default: null },
  saving: { type: Boolean, default: false },
  error: { type: String, default: '' }
})

const emit = defineEmits(['update:modelValue', 'submit'])

const { locale, t } = useI18n()
const presets = MUTE_DURATION_PRESETS

const selectedMode = ref('3600')
const customUntil = ref('')
const untilField = ref(null)
const originalDeadline = ref(null)
const reason = ref('')
const localError = ref('')
const now = ref(Date.now())
const minTime = computed(() => toLocalDateTimeValue(new Date(now.value)))
const maxTime = computed(() => toLocalDateTimeValue(new Date(now.value + MAX_MUTE_MS)))

function customDeadline() {
  // A note-only edit must preserve the exact seconds and UTC offset.
  const original = originalDeadline.value
  if (original && customUntil.value === toLocalDateTimeValue(original)) return original
  const date = new Date(customUntil.value)
  // Local times skipped by daylight saving must not silently shift an hour.
  if (!Number.isFinite(date.getTime()) || toLocalDateTimeValue(date) !== customUntil.value) return null
  return date
}

const resume = computed(() => {
  const until = selectedMode.value === 'custom' ? customDeadline() : new Date(now.value + Number(selectedMode.value) * 1000)
  if (!until) return null
  const remaining = until.getTime() - now.value
  if (remaining <= 0 || remaining > MAX_MUTE_MS) return null
  const format = new Intl.DateTimeFormat(locale.value, {
    month: 'short', day: 'numeric', hourCycle: 'h23', hour: '2-digit', minute: '2-digit', timeZoneName: 'shortOffset'
  })
  return {
    iso: until.toISOString(),
    time: format.format(until),
    zone: format.resolvedOptions().timeZone,
    duration: formatRemainingDuration(remaining / 1000, t)
  }
})

function toLocalDateTimeValue(date) {
  const pad = (n) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`
}

watch(
  () => props.modelValue,
  (open, _, onCleanup) => {
    if (!open) return
    now.value = Date.now()
    const timer = setInterval(() => { now.value = Date.now() }, 30000)
    onCleanup(() => clearInterval(timer))
    localError.value = ''
    const until = new Date(props.currentMute?.muted_until || '')
    originalDeadline.value = props.currentMute?.active && Number.isFinite(until.getTime()) ? until : null
    selectedMode.value = originalDeadline.value ? 'custom' : '3600'
    customUntil.value = toLocalDateTimeValue(originalDeadline.value || new Date(Date.now() + 2 * 3600 * 1000))
    reason.value = props.currentMute?.reason || ''
  },
  { immediate: true }
)

function selectPreset(mode) {
  now.value = Date.now()
  selectedMode.value = mode
  localError.value = ''
}

function handleClose(open) {
  if (!open && !props.saving) {
    emit('update:modelValue', false)
  }
}

function failTime(key) {
  localError.value = t(key)
  nextTick(() => {
    untilField.value?.focus({ preventScroll: true })
    untilField.value?.closest('.base-field')?.scrollIntoView?.({ block: 'nearest' })
  })
}

function submit() {
  if (props.saving) return
  localError.value = ''
  const trimmedReason = Array.from(reason.value.trim()).slice(0, 200).join('')
  if (selectedMode.value === 'custom') {
    const parsed = customDeadline()
    if (!parsed) {
      return failTime('settings.alerts.muteErrorInvalid')
    }
    now.value = Date.now()
    if (parsed.getTime() <= now.value) {
      return failTime('settings.alerts.muteErrorPast')
    }
    if (parsed.getTime() - now.value > MAX_MUTE_MS) {
      return failTime('settings.alerts.muteErrorMax')
    }
    emit('submit', {
      muted_until: parsed.toISOString(),
      reason: trimmedReason
    })
    return
  }

  const durationSeconds = Number(selectedMode.value) || 3600
  emit('submit', {
    duration_seconds: durationSeconds,
    reason: trimmedReason
  })
}
</script>

<style scoped>
.mute-modal {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
}

.mute-preview {
  display: flex;
  align-items: center;
  min-width: 0;
  padding: var(--space-3);
  gap: var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-primary-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.5;
  overflow-wrap: break-word; word-break: normal;
}
.mute-preview > span { color: var(--color-primary); font-size: 1.5rem; flex-shrink: 0; }
.mute-preview > :not(:first-child) { min-width: 0; }
.mute-preview time {
  display: block;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  font-variant-numeric: tabular-nums;
}
.mute-modal__presets {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: var(--space-1);
}

.mute-preset {
  min-height: var(--control-height-md);
  padding: var(--space-1);
  border: 0;
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  cursor: pointer;
  transition: background var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.mute-preset:hover {
  color: var(--color-text-primary);
  background: var(--color-bg-hover);
}

@media (max-width: 400px) {
  .mute-modal__presets { grid-template-columns: repeat(3, minmax(0, 1fr)); }
  .mute-preset:last-child { grid-column: span 2; }
}

.mute-preset--active {
  background: var(--color-primary-subtle);
  box-shadow: inset 0 0 0 1px var(--color-primary);
  font-weight: var(--font-semibold);
  color: var(--color-primary);
}

.mute-preset:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.mute-modal__datetime[aria-invalid="true"] { border-color: var(--color-danger); }

.mute-modal__datetime {
  min-width: 0;
  width: 100%;
  min-height: var(--control-height-md);
  padding: var(--space-2) var(--space-3);
  border: 1px solid var(--color-border-control);
  border-radius: var(--radius-control);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-sm);
  box-sizing: border-box;
  outline: none;
  transition: border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.mute-modal__datetime:hover {
  border-color: var(--color-border-strong);
}

.mute-modal__datetime:focus {
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}
</style>
