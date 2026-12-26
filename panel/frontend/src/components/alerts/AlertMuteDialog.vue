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
    <form class="mute-modal" @submit.prevent="submit">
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
        :description="!localError ? t('settings.alerts.muteCustomUntilHint') : ''"
        :error="localError"
        :data-testid="localError ? 'mute-error' : undefined"
        required
      >
        <template #default="{ id, describedBy, invalid }">
          <input
            :id="id"
            ref="untilField"
            v-model="customUntil"
            @input="localError = ''"
            type="datetime-local"
            class="mute-modal__datetime"
            :aria-describedby="describedBy"
            :aria-invalid="invalid ? 'true' : undefined"
            data-testid="mute-custom-until-input"
          />
        </template>
      </BaseField>

      <BaseField v-slot="{ id }" :label="t('settings.alerts.muteReasonLabel')" optional>
        <BaseInput
          :id="id"
          v-model="reason"
          :maxlength="200"
          :placeholder="t('settings.alerts.muteReasonPlaceholder')"
          data-testid="mute-reason-input"
        />
      </BaseField>

      <p class="mute-modal__note">{{ t('settings.alerts.muteNoteManualAllowed') }}</p>
    </form>

    <template #footer>
      <BaseButton variant="secondary" :disabled="saving" @click="handleClose(false)">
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
import { nextTick, ref, watch } from 'vue'
import { BaseButton, BaseCallout, BaseField, BaseInput, BaseModal } from '../base'
import { MUTE_DURATION_PRESETS } from './alertModel'
import { useI18n } from '../../i18n'

const MAX_MUTE_MS = 30 * 24 * 60 * 60 * 1000

const props = defineProps({
  modelValue: { type: Boolean, default: false },
  currentMute: { type: Object, default: null },
  saving: { type: Boolean, default: false },
  error: { type: String, default: '' }
})

const emit = defineEmits(['update:modelValue', 'submit'])

const { t } = useI18n()
const presets = MUTE_DURATION_PRESETS

const selectedMode = ref('3600')
const customUntil = ref('')
const untilField = ref(null)
const originalDeadline = ref(null)
const reason = ref('')
const localError = ref('')

function toLocalDateTimeValue(date) {
  const pad = (n) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`
}

watch(
  () => props.modelValue,
  (open) => {
    if (!open) return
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
  const trimmedReason = String(reason.value || '').trim().slice(0, 200)
  if (selectedMode.value === 'custom') {
    if (!customUntil.value) {
      return failTime('settings.alerts.muteErrorInvalid')
    }
    // The editor shows minutes. Preserve exact seconds when only the reason changes.
    const original = originalDeadline.value
    const parsed = original && customUntil.value === toLocalDateTimeValue(original)
      ? original
      : new Date(customUntil.value)
    if (Number.isNaN(parsed.getTime())) {
      return failTime('settings.alerts.muteErrorInvalid')
    }
    const now = Date.now()
    if (parsed.getTime() <= now) {
      return failTime('settings.alerts.muteErrorPast')
    }
    if (parsed.getTime() - now > MAX_MUTE_MS) {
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
  gap: var(--space-4);
}

.mute-modal__presets {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.mute-preset {
  flex: 1 1 auto;
  min-height: var(--control-height-md);
  padding: 0 var(--space-3);
  border: 0;
  border-radius: var(--radius-control);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default),
    background var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.mute-preset:hover {
  border-color: var(--color-border-strong);
  color: var(--color-text-primary);
  background: var(--color-bg-hover);
}

.mute-preset--active {
  background: var(--color-primary-50);
  font-weight: var(--font-semibold);
  color: var(--color-primary);
}

.mute-preset:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.mute-modal__note {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  line-height: 1.6;
}

.mute-modal__datetime[aria-invalid="true"] { border-color: var(--color-danger); }

.mute-modal__datetime {
  width: 100%;
  min-height: var(--control-height-md);
  padding: var(--space-2) var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-control);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-sm);
  box-shadow: var(--shadow-xs);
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
