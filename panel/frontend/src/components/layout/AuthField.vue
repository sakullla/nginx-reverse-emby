<template>
  <div class="auth-field">
    <label :for="id">{{ label }}</label>
    <div class="auth-field__control">
      <input
        ref="input"
        v-bind="$attrs"
        :id="id"
        v-model="value"
        :type="secret && !revealed ? 'password' : 'text'"
        :class="{ 'with-toggle': secret }"
        :disabled="disabled"
        :aria-invalid="error ? 'true' : undefined"
        :aria-describedby="error ? errorId : describedBy"
        autocapitalize="none"
        autocorrect="off"
        spellcheck="false"
      >
      <button
        v-if="secret"
        type="button"
        class="reveal-btn"
        :aria-label="toggleLabel"
        :title="toggleLabel"
        :aria-controls="id"
        :disabled="disabled"
        @click="revealed = !revealed"
      >
        <span :class="revealed ? 'i-ph-eye-slash' : 'i-ph-eye'" aria-hidden="true"></span>
      </button>
    </div>
    <FieldError v-if="error" :id="errorId" :data-testid="errorId">{{ error }}</FieldError>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import FieldError from '../base/FieldError.vue'
import { useI18n } from '../../i18n'

defineOptions({ inheritAttrs: false })
const props = defineProps({
  id: { type: String, required: true },
  label: { type: String, required: true },
  secret: Boolean,
  disabled: Boolean,
  error: { type: String, default: '' },
  errorId: { type: String, required: true },
  describedBy: { type: String, default: undefined }
})
const value = defineModel({ type: String, required: true })
const { t } = useI18n()
const input = ref(null)
const revealed = ref(false)
const toggleLabel = computed(() => t(revealed.value ? 'login.hideField' : 'login.revealField', { label: props.label }))
watch(() => props.disabled, (disabled) => {
  if (disabled) revealed.value = false
})

defineExpose({
  focus: () => input.value?.focus(),
  select: () => input.value?.select()
})
</script>

<style scoped>
.auth-field {
  display: grid;
  gap: var(--space-2);
  min-width: 0;
  font-weight: var(--font-medium);
}

.auth-field__control {
  position: relative;
  display: flex;
  min-width: 0;
}

.auth-field input {
  width: 100%;
  min-width: 0;
  height: 2.75rem;
  padding: 0 var(--space-3-5);
  border: 1px solid var(--color-border-control);
  border-radius: var(--radius-control);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font: var(--text-base)/1.5 var(--font-mono);
  outline: none;
  box-sizing: border-box;
  transition: border-color var(--duration-fast), box-shadow var(--duration-fast);
}

.auth-field input:hover:not(:focus):not(:disabled) {
  border-color: var(--color-border-control-hover);
}

.auth-field input::placeholder {
  font-family: var(--font-sans);
  color: var(--color-text-muted);
}

.auth-field input:focus {
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.auth-field input[aria-invalid="true"] { border-color: var(--color-danger); }
.auth-field input[aria-invalid="true"]:focus { box-shadow: var(--shadow-focus-danger); }
.auth-field input.with-toggle { padding-right: 2.875rem; }
.auth-field input:disabled { color: var(--color-text-muted); }
.auth-field :deep(.form-error) { font-size: var(--text-sm); font-weight: var(--font-normal); }

.reveal-btn {
  position: absolute;
  inset: 1px 1px 1px auto;
  display: grid;
  place-items: center;
  width: 2.75rem;
  font-size: 1.125rem;
  color: var(--color-text-tertiary);
  border: 0;
  border-radius: var(--radius-control);
  background: transparent;
  cursor: pointer;
}

.reveal-btn:hover:not(:disabled) { color: var(--color-primary); }
.reveal-btn:focus-visible { outline: 2px solid var(--color-primary); outline-offset: -3px; }
.reveal-btn:disabled { cursor: default; }

@media (pointer: coarse) {
  .auth-field input { font-size: 1rem; }
}
</style>
