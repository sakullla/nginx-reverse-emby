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
// Refined layered surface card. Flattens automatically when placed inside a
// modal/drawer overlay or inside a SectionCard to prevent nested boxes.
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
  padding: var(--space-5);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  box-shadow: var(--shadow-surface);
  position: relative;
  box-sizing: border-box;
  transition: border-color var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default),
              transform var(--duration-fast) var(--ease-default);
}

.card-glass {
  background: var(--color-glass-bg, var(--color-bg-surface));
  border-color: var(--color-glass-border, var(--color-border-default));
  backdrop-filter: blur(var(--chrome-blur, 14px));
  -webkit-backdrop-filter: blur(var(--chrome-blur, 14px));
}

.card--pad-none { padding: 0; }
.card--pad-sm { padding: var(--space-4); }
.card--pad-lg { padding: var(--space-6); }

.card-hover:hover {
  border-color: var(--color-border-strong);
  box-shadow: var(--shadow-surface-hover);
  transform: translateY(-1px);
}

@media (max-width: 640px) {
  .card { padding: var(--space-4); }
  .card--pad-none { padding: 0; }
  .card--pad-sm { padding: var(--space-3-5); }
  .card--pad-lg { padding: var(--space-5); }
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

<style>
:is([role="dialog"], [role="alertdialog"], .modal, .drawer, .section-block) .card.card {
  padding: var(--space-3) 0 0;
  background: transparent;
  border: 0;
  border-radius: 0;
  box-shadow: none;
}

:is([role="dialog"], [role="alertdialog"], .modal, .drawer, .section-block) .card.card:hover {
  border-color: transparent;
  box-shadow: none;
  transform: none;
}
</style>
