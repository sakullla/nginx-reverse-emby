<template>
  <div class="log-choices" role="group" :aria-label="label" :data-testid="groupId">
    <span class="log-choices__label">{{ label }}</span>
    <div class="log-choices__items">
      <button
        v-for="option in options"
        :key="option.key"
        type="button"
        :aria-pressed="modelValue === option.value"
        :data-testid="prefix + '-' + option.key"
        @click="$emit('update:modelValue', option.value)"
      >{{ option.label }}</button>
    </div>
  </div>
</template>

<script setup>
defineProps({
  label: { type: String, required: true },
  modelValue: { type: String, default: '' },
  options: { type: Array, required: true },
  prefix: { type: String, required: true },
  groupId: { type: String, required: true }
})
defineEmits(['update:modelValue'])
</script>

<style scoped>
.log-choices {
  display: grid;
  gap: var(--space-1-5);
  min-width: 0;
}

.log-choices__label {
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
}

.log-choices__items {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1);
}

.log-choices__items button {
  flex: 1 0 auto;
  min-height: 2.125rem;
  padding: var(--space-1) var(--space-1-5);
  border: 0;
  border-radius: var(--radius-control);
  color: var(--color-text-secondary);
  background: transparent;
  font: inherit;
  font-size: var(--text-sm);
  cursor: pointer;
}

.log-choices__items button:hover { background: var(--color-bg-hover); }
.log-choices__items button[aria-pressed="true"] {
  color: var(--color-primary);
  background: var(--color-primary-50);
  font-weight: var(--font-semibold);
}
.log-choices__items button:focus-visible { box-shadow: var(--shadow-focus); }

@media (pointer: coarse) {
  .log-choices__items button { min-height: 2.5rem; }
}
</style>
