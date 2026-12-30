<template>
  <div class="settings-filters" role="group" :aria-label="label">
    <button
      v-for="option in options"
      :key="option.key"
      type="button"
      :data-filter="option.key"
      :data-tone="option.tone"
      :aria-pressed="modelValue === option.key"
      :disabled="!option.count && modelValue !== option.key && option.key !== 'all'"
      @click="emit('update:modelValue', modelValue === option.key ? 'all' : option.key)"
    >
      <span :class="option.icon" aria-hidden="true"></span>
      <span>{{ option.label }}</span>
      <b>{{ option.count }}</b>
    </button>
  </div>
</template>

<script setup>
defineProps({
  label: { type: String, required: true },
  options: { type: Array, required: true },
  modelValue: { type: String, required: true }
})
const emit = defineEmits(['update:modelValue'])
</script>

<style scoped>
.settings-filters {
  container: settings-filters / inline-size;
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-1);
  padding: var(--space-1);
  background: var(--color-bg-subtle);
  border-radius: var(--radius-lg);
}
button {
  --filter-color: var(--color-text-secondary);
  display: flex;
  align-items: center;
  justify-content: center;
  gap: var(--space-2);
  min-width: 0;
  padding: var(--space-2);
  min-height: var(--control-height-md);
  border: 1px solid transparent;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  line-height: 1.35;
  overflow-wrap: anywhere;
  cursor: pointer;
}
button[data-tone="warning"] { --filter-color: var(--color-warning-text); }
button[data-tone="danger"] { --filter-color: var(--color-danger-text); }
button[aria-pressed="true"] {
  --filter-color: var(--color-primary);
  border-color: var(--color-border-subtle);
  background: var(--color-bg-surface);
  color: var(--color-primary);
  box-shadow: var(--shadow-sm);
}
button:disabled { --filter-color: currentColor; color: var(--color-text-muted); cursor: default; }
button:enabled:hover { color: var(--color-primary); }
button > [aria-hidden] { flex-shrink: 0; font-size: 1rem; color: var(--filter-color); }
b { color: var(--filter-color); font-weight: var(--font-semibold); font-variant-numeric: tabular-nums; }

@container (max-width: 630px) {
  .settings-filters { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@container settings-filters (max-width: 585px) {
  button { font-size: var(--text-xs); padding-inline: var(--space-1); gap: var(--space-1); }
}
@container settings-filters (max-width: 275px) {
  button > [aria-hidden] { display: none; }
}
</style>
