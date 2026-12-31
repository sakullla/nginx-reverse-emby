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

// Titled layered surface block. Renders as a refined surface card on the
// canvas; when nested inside another SectionCard or placed inside a modal/drawer
// overlay, it flattens into a hairline-separated sub-section with no outer box.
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
/* Refined layered surface card on the page canvas. */
.section-block {
  --section-pad: var(--space-5);
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  min-width: 0;
  padding: var(--section-pad);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  box-shadow: var(--shadow-surface);
  box-sizing: border-box;
  transition: border-color var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default);
}

.section-block--pad-none { --section-pad: 0px; }
.section-block--pad-sm { --section-pad: var(--space-4); }
.section-block--pad-lg { --section-pad: var(--space-6); }

/* Quiet: a subtle inset block for secondary content on the canvas */
.section-block--quiet {
  padding: var(--space-4);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  box-shadow: none;
}

.section-block--quiet.section-block--pad-none { padding: 0; }

/* One level only: a section inside a section is a hairline-separated
   sub-section without a second box. */
.section-block .section-block {
  padding: var(--space-4) 0 0;
  border: 0;
  border-top: 1px solid var(--color-border-subtle);
  border-radius: 0;
  background: transparent;
  box-shadow: none;
}

.section-block--pad-none > .section-block__header {
  padding: var(--space-4) var(--space-5) 0;
}

.section-block--pad-none > .section-block__footer {
  padding: var(--space-3-5) var(--space-5);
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
  overflow-wrap: break-word;
  word-break: normal;
  letter-spacing: -0.02em;
  line-height: var(--leading-tight);
}

h3.section-block__title,
h4.section-block__title {
  font-size: var(--text-base);
}

.section-block__description {
  margin: 0;
  color: var(--color-text-tertiary);
  overflow-wrap: break-word;
  word-break: normal;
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
  .section-block {
    --section-pad: var(--space-4);
  }

  .section-block--pad-none { --section-pad: 0px; }
  .section-block--pad-sm { --section-pad: var(--space-3-5); }
  .section-block--pad-lg { --section-pad: var(--space-5); }

  .section-block__header {
    flex-wrap: wrap;
  }

  .section-block__actions {
    flex-shrink: 1;
    justify-content: flex-start;
  }
}
</style>

<style>
/* Overlays (BaseModal / BaseDrawer) are already raised surfaces — flatten
   SectionCard inside them so there are never nested boxes. */
:is([role="dialog"], [role="alertdialog"], .modal, .drawer) .section-block.section-block {
  padding: var(--space-3-5) 0 0;
  border: 0;
  border-radius: 0;
  background: transparent;
  box-shadow: none;
}

:is([role="dialog"], [role="alertdialog"], .modal, .drawer) .section-block.section-block:first-child {
  padding-top: 0;
}

:is([role="dialog"], [role="alertdialog"], .modal, .drawer) .section-block.section-block + .section-block.section-block {
  border-top: 1px solid var(--color-border-subtle);
}

:is([role="dialog"], [role="alertdialog"], .modal, .drawer) .section-block--pad-none > .section-block__header,
:is([role="dialog"], [role="alertdialog"], .modal, .drawer) .section-block--pad-none > .section-block__footer {
  padding-inline: 0;
}
</style>
