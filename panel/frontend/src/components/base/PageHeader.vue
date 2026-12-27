<template>
  <header class="page-header" :class="{ 'page-header--compact': compact, 'page-header--inline': inlineActions }">
    <div class="page-header__main">
      <div v-if="$slots.eyebrow || eyebrow" class="page-header__eyebrow">
        <slot name="eyebrow">{{ eyebrow }}</slot>
      </div>
      <div class="page-header__title-row">
        <slot name="leading" />
        <component :is="headingTag" class="page-header__title">{{ title }}</component>
        <slot name="badge" />
      </div>
      <p v-if="$slots.description || description" class="page-header__description">
        <slot name="description">{{ description }}</slot>
      </p>
      <div v-if="$slots.meta" class="page-header__meta"><slot name="meta" /></div>
    </div>
    <div v-if="$slots.actions" class="page-header__actions"><slot name="actions" /></div>
  </header>
</template>

<script setup>
// Compact page header: title, an optional one-sentence description and the
// primary actions. Longer explanations belong in an InfoTip or help link.
defineProps({
  title: { type: String, required: true },
  headingTag: { type: String, default: 'h1', validator: value => ['h1', 'h2', 'h3'].includes(value) },
  description: { type: String, default: '' },
  eyebrow: { type: String, default: '' },
  compact: { type: Boolean, default: false },
  inlineActions: { type: Boolean, default: false },
})
</script>

<style scoped>
.page-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-4);
  margin-bottom: var(--space-6);
}

.page-header--compact {
  margin-bottom: var(--space-4-5);
}

.page-header__main {
  display: grid;
  gap: var(--space-1);
  min-width: 0;
}

.page-header__eyebrow {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.page-header__title-row {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.page-header__title-row :deep(.info-tip__trigger) {
  opacity: 0.48;
}

.page-header__title-row :deep(.info-tip__trigger:hover),
.page-header__title-row :deep(.info-tip__trigger:focus-visible),
.page-header__title-row :deep(.info-tip__trigger--open) {
  opacity: 1;
}

.page-header__title {
  margin: 0;
  min-width: 0;
  overflow-wrap: anywhere;
  color: var(--color-text-primary);
  font-size: clamp(var(--text-2xl), 1.8vw, 1.5625rem);
  font-weight: var(--font-semibold);
  letter-spacing: -0.025em;
  line-height: var(--leading-tight);
}

.page-header--compact .page-header__title {
  font-size: clamp(1.25rem, 1.75vw, 1.5rem);
}

.page-header__description {
  margin: 0;
  max-width: 44rem;
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
  line-height: 1.6;
  overflow-wrap: anywhere;
}

.page-header__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  margin-top: var(--space-1);
}

.page-header__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: var(--space-2);
  min-width: 0;
  max-width: 100%;
}

@media (max-width: 640px) {
  .page-header {
    flex-direction: row;
    align-items: center;
    gap: var(--space-3);
    margin-bottom: var(--space-4);
  }

  .page-header__title {
    font-size: 1.25rem;
    white-space: normal;
  }

  .page-header__actions:empty { display: none; }

  .page-header__actions {
    justify-content: flex-start;
  }

  .page-header--inline:has(.page-header__actions) {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: var(--space-1) var(--space-2);
  }

  .page-header--inline .page-header__main { display: contents; }
  .page-header--inline .page-header__title-row { gap: var(--space-1-5); }
  .page-header--inline .page-header__description,
  .page-header--inline .page-header__meta { grid-column: 1 / -1; }
  .page-header--inline .page-header__actions {
    grid-area: 1 / 2;
    gap: var(--space-1);
  }
}
</style>
