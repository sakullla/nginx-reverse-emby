<template>
  <div :class="['card', `card--pad-${padding}`, { 'card-hover': hover, 'card-glass': glass }]">
    <div v-if="$slots.header || title" class="card-header">
      <slot name="header">
        <h3 class="card-title">{{ title }}</h3>
      </slot>
      <div v-if="$slots.actions" class="card-actions">
        <slot name="actions" />
      </div>
    </div>
    <div class="card-body">
      <slot />
    </div>
    <div v-if="$slots.footer" class="card-footer">
      <slot name="footer" />
    </div>
  </div>
</template>

<script setup>
defineProps({
  title: {
    type: String,
    default: ''
  },
  hover: {
    type: Boolean,
    default: true
  },
  glass: {
    type: Boolean,
    default: false
  },
  padding: {
    type: String,
    default: 'md',
    validator: (value) => ['none', 'sm', 'md', 'lg'].includes(value)
  }
})
</script>

<style scoped>
.card {
  background: var(--color-bg-panel, var(--color-bg-surface));
  border: var(--border-width-thin) solid transparent;
  border-radius: var(--radius-card);
  padding: var(--space-5);
  box-shadow: var(--shadow-surface);
  transition: box-shadow var(--duration-normal) var(--ease-default),
              border-color var(--duration-normal) var(--ease-default);
  position: relative;
}

.card--pad-none { padding: 0; }
.card--pad-sm { padding: var(--space-3); }
.card--pad-lg { padding: var(--space-6); }

/* Hover is a quiet shadow lift, never a jump. */
.card-hover:hover {
  box-shadow: var(--shadow-surface-hover);
}

.card-glass {
  background: var(--color-bg-surface);
}

.card-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  margin-bottom: var(--space-4);
}

.card-title {
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  margin: 0;
  letter-spacing: -0.01em;
}

.card-actions {
  display: flex;
  align-items: center;
  gap: var(--space-2);
}

.card-body {
  color: var(--color-text-secondary);
  line-height: 1.6;
}

.card-footer {
  margin-top: var(--space-4);
  padding-top: var(--space-4);
  border-top: var(--border-width-thin) solid var(--color-border-subtle);
}
</style>
