<template>
  <header class="page-header" :class="{ 'page-header--compact': compact }">
    <div class="page-header__main">
      <div v-if="$slots.eyebrow || eyebrow" class="page-header__eyebrow">
        <slot name="eyebrow">{{ eyebrow }}</slot>
      </div>
      <div class="page-header__title-row">
        <slot name="leading" />
        <h1 class="page-header__title">{{ title }}</h1>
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
  description: { type: String, default: '' },
  eyebrow: { type: String, default: '' },
  compact: { type: Boolean, default: false },
})
</script>

<style scoped>
.page-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-4);
  margin-bottom: var(--space-5);
}

.page-header--compact {
  margin-bottom: var(--space-4);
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
  gap: var(--space-2-5);
  min-width: 0;
}

.page-header__title {
  margin: 0;
  min-width: 0;
  overflow-wrap: anywhere;
  color: var(--color-text-primary);
  font-size: clamp(var(--text-2xl), 1.8vw, 1.625rem);
  font-weight: var(--font-bold);
  letter-spacing: -0.02em;
  line-height: var(--leading-tight);
}

.page-header--compact .page-header__title {
  font-size: clamp(1.1875rem, 1.6vw, var(--text-2xl));
}

.page-header__description {
  margin: 0;
  max-width: 44rem;
  color: var(--color-text-secondary);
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
    flex-direction: column;
    align-items: stretch;
    gap: var(--space-3);
    margin-bottom: var(--space-4);
  }

  .page-header__title {
    font-size: var(--text-xl);
    white-space: normal;
  }

  .page-header__actions:empty { display: none; }

  .page-header__actions {
    justify-content: flex-start;
  }
}
</style>
