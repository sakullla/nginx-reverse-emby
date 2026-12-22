<template>
  <BaseModal
    :model-value="modelValue"
    :title="t('settings.alerts.muteModalTitle')"
    :subtitle="t('settings.alerts.muteModalSubtitle')"
    size="md"
    show-footer
    :prevent-close="saving"
    data-test="alert-mute-modal"
    @update:model-value="handleClose"
  >
    <div class="mute-modal">
      <BaseCallout v-if="localError || error" tone="danger" compact live data-testid="mute-error">
        {{ localError || error }}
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
        :description="t('settings.alerts.muteCustomUntilHint')"
        required
      >
        <template #default="{ id, describedBy, invalid }">
          <input
            :id="id"
            v-model="customUntil"
            type="datetime-local"
            class="mute-modal__datetime"
            :aria-describedby="describedBy"
            :aria-invalid="invalid ? 'true' : undefined"
            data-testid="mute-custom-until-input"
          />
        </template>
      </BaseField>

      <BaseField :label="t('settings.alerts.muteReasonLabel')" optional>
        <BaseInput
          v-model="reason"
          :placeholder="t('settings.alerts.muteReasonPlaceholder')"
          data-testid="mute-reason-input"
        />
      </BaseField>

      <BaseCallout tone="info" compact>
        {{ t('settings.alerts.muteNoteManualAllowed') }}
      </BaseCallout>
    </div>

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
        {{ saving ? t('settings.alerts.muteSavingBtn') : t('settings.alerts.muteConfirmBtn') }}
      </BaseButton>
    </template>
  </BaseModal>
</template>

<script setup>
import { ref, watch } from 'vue'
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
    selectedMode.value = '3600'
    const defaultCustom = new Date(Date.now() + 2 * 3600 * 1000)
    customUntil.value = props.currentMute?.active && props.currentMute?.muted_until
      ? toLocalDateTimeValue(new Date(props.currentMute.muted_until))
      : toLocalDateTimeValue(defaultCustom)
    reason.value = props.currentMute?.reason || ''
  }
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

function submit() {
  localError.value = ''
  const trimmedReason = String(reason.value || '').trim().slice(0, 200)
  if (selectedMode.value === 'custom') {
    if (!customUntil.value) {
      localError.value = t('settings.alerts.muteErrorInvalid')
      return
    }
    const parsed = new Date(customUntil.value)
    if (Number.isNaN(parsed.getTime())) {
      localError.value = t('settings.alerts.muteErrorInvalid')
      return
    }
    const now = Date.now()
    if (parsed.getTime() <= now) {
      localError.value = t('settings.alerts.muteErrorPast')
      return
    }
    if (parsed.getTime() - now > MAX_MUTE_MS) {
      localError.value = t('settings.alerts.muteErrorMax')
      return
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
  min-height: var(--control-height-sm);
  padding: 0 var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-control);
  background: var(--color-bg-surface);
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
  border-color: var(--color-primary);
  background: var(--color-primary-subtle);
  color: var(--color-primary);
}

.mute-preset:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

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
