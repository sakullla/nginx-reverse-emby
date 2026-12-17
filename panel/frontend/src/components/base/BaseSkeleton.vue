<template>
  <div
    class="base-skeleton"
    :role="label ? 'status' : undefined"
    :aria-busy="label ? 'true' : undefined"
    :aria-hidden="label ? undefined : 'true'"
  >
    <span v-if="label" class="visually-hidden">{{ label }}</span>
    <template v-if="variant === 'text'">
      <span
        v-for="line in lines"
        :key="line"
        class="base-skeleton__block base-skeleton__line"
        :class="{ 'base-skeleton__block--static': !animated }"
        :style="{ width: line === lines && lines > 1 ? '62%' : width }"
        aria-hidden="true"
      ></span>
    </template>
    <span
      v-else
      class="base-skeleton__block"
      :class="[`base-skeleton__block--${variant}`, { 'base-skeleton__block--static': !animated }]"
      :style="{ width, height }"
      aria-hidden="true"
    ></span>
  </div>
</template>

<script setup>
defineProps({
  variant: {
    type: String,
    default: 'text',
    validator: (value) => ['text', 'rect', 'circle'].includes(value),
  },
  lines: { type: Number, default: 1 },
  width: { type: String, default: '100%' },
  height: { type: String, default: '1rem' },
  animated: { type: Boolean, default: true },
  // When set, the placeholder is announced as a loading region.
  label: { type: String, default: '' },
})
</script>

<style scoped>
.base-skeleton {
  display: grid;
  gap: var(--space-2);
  min-width: 0;
}

.base-skeleton__block {
  display: block;
  border-radius: var(--radius-sm);
  background:
    linear-gradient(90deg, transparent, color-mix(in srgb, var(--color-bg-surface) 60%, transparent), transparent) no-repeat,
    var(--color-bg-active);
  background-size: 200% 100%, auto;
  animation: base-skeleton-shimmer 1.4s linear infinite;
}

.base-skeleton__block--static {
  animation: none;
}

.base-skeleton__line {
  height: 0.75rem;
}

.base-skeleton__block--circle {
  border-radius: var(--radius-full);
}

.base-skeleton__block--rect {
  border-radius: var(--radius-md);
}

@keyframes base-skeleton-shimmer {
  from { background-position: 150% 0, 0 0; }
  to { background-position: -50% 0, 0 0; }
}
</style>
