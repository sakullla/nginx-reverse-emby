<template>
  <div class="base-field" :class="{ 'base-field--invalid': Boolean(error), 'base-field--inline': inline }">
    <div v-if="label || headLearnMore || $slots['label-extra']" class="base-field__head">
      <label v-if="label" :id="labelId" :for="controlId" class="base-field__label">
        {{ label }}
        <span v-if="required" class="base-field__required" aria-hidden="true">*</span>
        <span v-else-if="optional" class="base-field__optional">{{ t('ui.field.optional') }}</span>
      </label>
      <slot name="label-extra" />
      <a
        v-if="headLearnMore"
        class="base-field__learn"
        :href="learnMoreHref"
        target="_blank"
        rel="noopener noreferrer"
      >
        {{ learnMoreLabel || t('ui.field.learnMore') }}
        <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M7 17 17 7M8 7h9v9" /></svg>
      </a>
    </div>
    <div class="base-field__control">
      <slot
        :id="controlId"
        :describedBy="describedBy"
        :invalid="Boolean(error)"
        :labelId="labelId"
      />
    </div>
    <p v-if="description" :id="descriptionId" class="base-field__description">{{ description }}</p>
    <FieldHint
      v-if="hint"
      :id="hintId"
      class="base-field__hint"
      :text="hint"
      :show="Boolean(error)"
      :learn-more-href="learnMoreHref"
      :learn-more-label="learnMoreLabel"
    />
    <FieldError v-if="error" :id="errorId">{{ error }}</FieldError>
  </div>
</template>

<script setup>
import { computed, useId } from 'vue'
import FieldError from './FieldError.vue'
import FieldHint from './FieldHint.vue'
import { useI18n } from '../../i18n'

const props = defineProps({
  label: { type: String, default: '' },
  // Always visible. Use it only when the field cannot be filled in without it.
  description: { type: String, default: '' },
  // Shown under the control while the field has focus or an error; always part
  // of `describedBy`, so bind that slot prop to the control. The learn-more
  // link moves into the hint when there is one.
  hint: { type: String, default: '' },
  error: { type: String, default: '' },
  required: { type: Boolean, default: false },
  optional: { type: Boolean, default: false },
  learnMoreHref: { type: String, default: '' },
  learnMoreLabel: { type: String, default: '' },
  inline: { type: Boolean, default: false },
  id: { type: String, default: '' },
})

const { t } = useI18n()
const uid = useId()
const controlId = props.id || `base-field-${uid}`
const labelId = `${controlId}-label`
const descriptionId = `${controlId}-description`
const hintId = `${controlId}-hint`
const errorId = `${controlId}-error`
const headLearnMore = computed(() => Boolean(props.learnMoreHref) && !props.hint)

// Space-separated ids for the control's aria-describedby (description, hint
// and error).
const describedBy = computed(() => {
  const ids = []
  if (props.description) ids.push(descriptionId)
  if (props.hint) ids.push(hintId)
  if (props.error) ids.push(errorId)
  return ids.length ? ids.join(' ') : undefined
})
</script>

<style scoped>
.base-field {
  display: grid;
  gap: var(--space-1-5);
  min-width: 0;
}

.base-field--inline {
  grid-template-columns: minmax(8rem, 14rem) minmax(0, 1fr);
  align-items: start;
  column-gap: var(--space-4);
}

.base-field--inline .base-field__description,
.base-field--inline .base-field__hint,
.base-field--inline :deep(.form-error) {
  grid-column: 2;
}

.base-field__head {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-2);
  min-width: 0;
}

.base-field__label {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  overflow-wrap: anywhere;
  font-weight: var(--font-medium);
}

.base-field__required {
  margin-left: 2px;
  color: var(--color-danger);
}

.base-field__optional {
  margin-left: var(--space-1-5);
  color: var(--color-text-muted);
  font-size: var(--text-xs);
  font-weight: var(--font-normal);
}

.base-field__learn {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  margin-left: auto;
  color: var(--color-primary);
  font-size: var(--text-xs);
  text-decoration: none;
  white-space: nowrap;
}

.base-field__learn:hover {
  text-decoration: underline;
}

.base-field__control {
  min-width: 0;
}

.base-field__description {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  line-height: 1.5;
}

@media (max-width: 640px) {
  .base-field--inline {
    grid-template-columns: minmax(0, 1fr);
  }

  .base-field--inline .base-field__description,
  .base-field--inline .base-field__hint,
  .base-field--inline :deep(.form-error) {
    grid-column: 1;
  }
}
</style>
