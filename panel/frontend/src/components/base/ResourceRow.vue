<template>
  <li
    class="resource-row"
    :class="{
      'resource-row--selected': selected,
      'resource-row--muted': muted,
      'resource-row--clickable': clickable,
      'resource-row--selectable': selectable,
      'resource-row--has-leading': Boolean($slots.leading),
    }"
    :tabindex="clickable && !to && !href ? 0 : null"
    @click="onRowClick"
    @keydown.enter.self="onRowKey"
    @keydown.space.self.prevent="onRowKey"
  >
    <span v-if="selectable" class="resource-row__select">
      <input
        type="checkbox"
        class="resource-row__checkbox"
        :checked="selected"
        :aria-label="selectLabel || t('ui.table.selectRow', { name: title })"
        data-testid="resource-row-select"
        @change="emit('update:selected', $event.target.checked)"
      />
    </span>

    <span v-if="$slots.leading" class="resource-row__leading" aria-hidden="true">
      <slot name="leading" />
    </span>

    <div class="resource-row__main">
      <div class="resource-row__title-line">
        <slot name="title">
          <component
            :is="titleTag"
            v-bind="titleAttrs"
            class="resource-row__title"
            data-testid="resource-row-title"
          >{{ title }}</component>
        </slot>
        <span v-if="$slots.badges" class="resource-row__badges"><slot name="badges" /></span>
      </div>
      <div v-if="$slots.subtitle || subtitle" class="resource-row__subtitle">
        <slot name="subtitle">{{ subtitle }}</slot>
      </div>
    </div>

    <div v-if="$slots.meta" class="resource-row__meta">
      <slot name="meta" />
    </div>

    <div v-if="$slots.status || status" class="resource-row__status">
      <slot name="status">
        <StatusPill :status="status" :label="statusLabel" size="sm" />
      </slot>
    </div>

    <div v-if="$slots.actions" class="resource-row__actions" data-testid="resource-row-actions">
      <slot name="actions" />
    </div>
  </li>
</template>

<script setup>
import { computed, resolveComponent } from 'vue'
import { useI18n } from '../../i18n'
import StatusPill from './StatusPill.vue'

// Compact list row: optional checkbox, leading icon, title + one secondary
// line, inline metadata, a status pill and row actions. On wide screens the
// parts sit on one line; at phone widths the row folds into 2–3 lines
// (title + status/actions, secondary text, metadata) without hiding anything.
const props = defineProps({
  title: { type: String, default: '' },
  subtitle: { type: String, default: '' },
  // Title link: `to` renders a RouterLink, `href` an anchor.
  to: { type: [String, Object], default: null },
  href: { type: String, default: '' },
  status: { type: String, default: '' },
  statusLabel: { type: String, default: '' },
  selectable: { type: Boolean, default: false },
  selected: { type: Boolean, default: false },
  selectLabel: { type: String, default: '' },
  // Whole-row click (emits `open`) for rows without a title link. Clickable
  // rows are also focusable; Enter/Space on the row itself emit `open`.
  clickable: { type: Boolean, default: false },
  // Disabled / paused resources render quieter.
  muted: { type: Boolean, default: false },
})

const emit = defineEmits(['update:selected', 'open'])

const { t } = useI18n()

const titleTag = computed(() => {
  if (props.to) return resolveComponent('RouterLink')
  if (props.href) return 'a'
  return 'span'
})

const titleAttrs = computed(() => {
  if (props.to) return { to: props.to }
  if (props.href) return { href: props.href }
  return {}
})

const INTERACTIVE = 'a, button, input, select, textarea, label, summary, [role="button"], [role="menuitem"], [role="switch"]'

function onRowClick(event) {
  if (!props.clickable) return
  if (event.target instanceof Element && event.target.closest(INTERACTIVE)) return
  const selection = window.getSelection?.()
  if (selection && !selection.isCollapsed && event.currentTarget.contains(selection.anchorNode)) return
  emit('open', event)
}

// Keyboard activation only when the row itself has focus (`.self`), so
// Enter/Space inside buttons, menus or the checkbox keep their own meaning.
function onRowKey(event) {
  if (!props.clickable) return
  emit('open', event)
}
</script>

<style scoped>
.resource-row {
  --row-gap: var(--space-3);
  --row-select-size: 1rem;
  --row-leading-size: 2rem;
  display: flex;
  align-items: center;
  gap: var(--row-gap);
  min-height: 3.25rem;
  padding: var(--space-2) 0;
  background: transparent;
  box-sizing: border-box;
  transition: background-color var(--duration-fast) var(--ease-default), box-shadow var(--duration-fast) var(--ease-default);
}

/* Row text lines up with the page title. The fill bleeds past both ends so
   it never touches the text, without changing the layout. */
.resource-row:hover {
  background: var(--color-bg-subtle);
  box-shadow: -0.5rem 0 0 var(--color-bg-subtle), 0.5rem 0 0 var(--color-bg-subtle);
}

.resource-row--clickable {
  cursor: pointer;
}

.resource-row--clickable:focus-visible {
  outline: var(--focus-outline-width) solid var(--color-focus-ring);
  outline-offset: 1px;
}

/* The accent tint is translucent, so the bleed reuses the same colour. */
.resource-row--selected,
.resource-row--selected:hover {
  background: var(--color-primary-50);
  box-shadow: -0.5rem 0 0 var(--color-primary-50), 0.5rem 0 0 var(--color-primary-50);
}

.resource-row--muted .resource-row__title,
.resource-row--muted .resource-row__subtitle {
  color: var(--color-text-tertiary);
}

.resource-row__select {
  display: inline-flex;
  align-items: center;
  flex-shrink: 0;
}

.resource-row__checkbox {
  width: var(--row-select-size);
  height: var(--row-select-size);
  margin: 0;
  accent-color: var(--color-primary);
  cursor: pointer;
}

.resource-row__leading {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: var(--row-leading-size);
  height: var(--row-leading-size);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  flex-shrink: 0;
}

.resource-row__main {
  flex: 1 1 0;
  display: grid;
  gap: 2px;
  min-width: 0;
}

.resource-row__title-line {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.resource-row__title {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-primary);
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  text-decoration: none;
}

a.resource-row__title:hover {
  color: var(--color-primary);
}

a.resource-row__title:focus-visible {
  outline: none;
  border-radius: var(--radius-xs);
  box-shadow: var(--shadow-focus);
}

.resource-row__badges {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1);
  min-width: 0;
}

.resource-row__subtitle {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
}

.resource-row__meta {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  min-width: 0;
  flex: 0 1 auto;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}

.resource-row__status {
  display: inline-flex;
  align-items: center;
  justify-content: flex-end;
  flex-shrink: 0;
}

.resource-row__actions {
  display: inline-flex;
  align-items: center;
  justify-content: flex-end;
  gap: var(--space-1);
  flex-shrink: 0;
}

/* Phone widths: fold into lines. Line 1 keeps the title with status and
   actions, the secondary text wraps under the title, and metadata moves to
   its own line aligned with the title. Nothing is hidden. */
@media (max-width: 640px) {
  .resource-row {
    --row-gap: var(--space-2-5);
    --row-indent: 0px;
    flex-wrap: wrap;
    align-items: flex-start;
    row-gap: var(--space-1-5);
    padding: var(--space-3) 0;
  }

  .resource-row--selectable {
    --row-indent: calc(var(--row-select-size) + var(--row-gap));
  }

  .resource-row--has-leading {
    --row-indent: calc(var(--row-leading-size) + var(--row-gap));
  }

  .resource-row--selectable.resource-row--has-leading {
    --row-indent: calc(var(--row-select-size) + var(--row-leading-size) + var(--row-gap) * 2);
  }

  .resource-row__select {
    min-height: 1.5rem;
  }

  .resource-row__title-line {
    flex-wrap: wrap;
    row-gap: 2px;
  }

  .resource-row__subtitle {
    white-space: normal;
    overflow-wrap: anywhere;
    display: -webkit-box;
    -webkit-line-clamp: 2;
    -webkit-box-orient: vertical;
  }

  .resource-row__meta {
    order: 10;
    flex: 1 0 100%;
    flex-wrap: wrap;
    gap: var(--space-1-5) var(--space-3);
    margin-left: var(--row-indent);
    max-width: calc(100% - var(--row-indent));
    font-size: var(--text-xs);
  }
}
</style>
