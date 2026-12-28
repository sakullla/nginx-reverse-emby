<template>
  <component
    :is="as"
    class="section-block"
    :class="[`section-block--pad-${padding}`, { 'section-block--quiet': quiet }]"
    :aria-labelledby="title ? headingId : undefined"
  >
    <header v-if="title || $slots.title || $slots.actions" class="section-block__header">
      <div class="section-block__heading">
        <component :is="headingTag" v-if="title || $slots.title" :id="headingId" class="section-block__title">
          <slot name="title">{{ title }}</slot>
        </component>
        <p v-if="description || $slots.description" class="section-block__description">
          <slot name="description">{{ description }}</slot>
        </p>
      </div>
      <div v-if="$slots.actions" class="section-block__actions"><slot name="actions" /></div>
    </header>
    <div class="section-block__body"><slot /></div>
    <footer v-if="$slots.footer" class="section-block__footer"><slot name="footer" /></footer>
  </component>
</template>

<script setup>
import { useId } from 'vue'

// Titled page block. It draws no frame, no fill and no side padding: the
// heading and the vertical spacing group the content, which lines up with the
// page title. A SectionCard nested in another one becomes a sub-section
// separated by a single hairline.
defineProps({
  title: { type: String, default: '' },
  description: { type: String, default: '' },
  as: { type: String, default: 'section' },
  headingTag: {
    type: String,
    default: 'h2',
    validator: (value) => ['h2', 'h3', 'h4'].includes(value),
  },
  // Vertical breathing space only; side padding exists on quiet blocks.
  padding: {
    type: String,
    default: 'md',
    validator: (value) => ['none', 'sm', 'md', 'lg'].includes(value),
  },
  // Tinted block for a secondary group inside a drawer or dialog.
  quiet: { type: Boolean, default: false },
})

const headingId = `section-card-${useId()}`
</script>

<style scoped>
/* The block padding is symmetric, so sections placed side by side stay
   aligned while stacked ones get extra distance on top of the page gap. */
.section-block {
  --section-pad: var(--space-2);
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  min-width: 0;
  padding-block: var(--section-pad);
  box-sizing: border-box;
}

.section-block--pad-none { --section-pad: 0px; }
.section-block--pad-sm { --section-pad: var(--space-1); }
.section-block--pad-lg { --section-pad: var(--space-4); }

/* Quiet: a tinted block for secondary content */
.section-block--quiet {
  padding: var(--space-4);
  background: var(--color-bg-subtle);
  border-radius: var(--radius-lg);
}

.section-block--quiet.section-block--pad-none { padding: 0; }

/* One level only: a section inside a section is a hairline-separated
   sub-section. */
.section-block .section-block {
  padding: var(--space-4) 0 0;
  border-top: 1px solid var(--color-border-subtle);
  border-radius: 0;
  background: transparent;
}

.section-block__header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
  min-width: 0;
}

.section-block__heading {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.section-block__title {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
  overflow-wrap: anywhere;
  letter-spacing: -0.01em;
  line-height: var(--leading-tight);
}

h3.section-block__title,
h4.section-block__title {
  font-size: var(--text-base);
}

.section-block__description {
  margin: 0;
  color: var(--color-text-tertiary);
  overflow-wrap: anywhere;
  font-size: var(--text-sm);
  line-height: 1.5;
}

.section-block__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: var(--space-2);
  flex-shrink: 0;
  min-width: 0;
  max-width: 100%;
}

.section-block__body {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  min-width: 0;
}

.section-block__footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: var(--space-2);
  padding-top: var(--space-4);
  border-top: 1px solid var(--color-border-subtle);
}

@media (max-width: 640px) {
  .section-block__header {
    flex-wrap: wrap;
  }

  .section-block__actions {
    flex-shrink: 1;
    justify-content: flex-start;
  }
}
</style>
