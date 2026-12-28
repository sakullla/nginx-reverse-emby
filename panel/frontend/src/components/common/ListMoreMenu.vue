<template>
  <div v-if="entries.length" ref="rootRef" class="list-more" @keydown="onKeydown" @focusout="onFocusOut">
    <button
      ref="triggerRef"
      type="button"
      class="list-more__trigger"
      :class="{ 'list-more__trigger--open': open }"
      :title="triggerLabel"
      :aria-label="triggerLabel"
      aria-haspopup="menu"
      :aria-expanded="open ? 'true' : 'false'"
      :aria-controls="open ? menuId : undefined"
      :disabled="disabled"
      data-testid="list-more-trigger"
      @click="toggle"
    >
      <span class="i-ph-dots-three-bold" aria-hidden="true"></span>
      <span class="list-more__trigger-label" aria-hidden="true">{{ triggerLabel }}</span>
    </button>

    <Teleport to="body">
      <div
        v-if="open"
        :id="menuId"
        ref="panelRef"
        class="list-more-panel"
        role="menu"
        :aria-label="triggerLabel"
        :style="panelStyle"
        data-testid="list-more-panel"
        @keydown="onKeydown"
        @focusout="onFocusOut"
      >
        <div
          v-for="section in sections"
          :key="section.id"
          class="list-more-panel__section"
          :role="section.label ? 'group' : 'none'"
          :aria-label="section.label || undefined"
        >
          <div v-if="section.label" class="list-more-panel__heading" aria-hidden="true">{{ section.label }}</div>
          <button
            v-for="entry in section.entries"
            :key="entry.key"
            type="button"
            tabindex="-1"
            class="list-more-panel__item"
            :class="{ 'list-more-panel__item--danger': entry.danger }"
            :role="entry.role"
            :aria-checked="entry.role === 'menuitem' ? undefined : String(entry.checked)"
            :disabled="entry.disabled"
            :data-testid="`list-more-${entry.key}`"
            @click.stop="choose(entry)"
          >
            <span class="list-more-panel__icon" aria-hidden="true"><span v-if="entry.icon" :class="entry.icon"></span></span>
            <span class="list-more-panel__label">{{ entry.label }}</span>
            <span v-if="entry.checked" class="list-more-panel__check i-ph-check" aria-hidden="true"></span>
          </button>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<script setup>
// The "More" entry at the end of every list toolbar. It holds what is used
// now and then: bulk selection, list/card layout, sorting and page extras.
//
//   <FilterToolbar …>
//     <template #more>
//       <ListMoreMenu
//         can-bulk
//         :bulk-mode="bulkMode"
//         v-model:view="view"
//         card-value="cards"
//         v-model:sort="sort"
//         :sort-options="[{ value: 'name', label: t('…') }]"
//         :items="[{ id: 'saved-views', label: t('…'), icon: 'i-ph-bookmark-simple' }]"
//         @toggle-bulk="toggleBulk"
//         @select="(id) => …"
//       />
//     </template>
//   </FilterToolbar>
//
// - Every section is optional: leave out `can-bulk`, `view`, `sort-options`
//   or `items` and it is not rendered. Without any entry nothing is rendered.
// - `view` is 'list' or `card-value` by default. Pass `view-options`
//   ([{ value, label, icon }]) and `view-label` for another single choice.
// - `sort-order` ('asc' | 'desc') adds a direction choice for pages that keep
//   field and direction apart.
// - `items`: { id, label, icon?, disabled?, danger?, checked? }. A boolean
//   `checked` turns the entry into an on/off item. `select` emits the id.
// - Focus is back on the trigger before an event is emitted, so a page can
//   open a dialog or popover from it. `open`, `close` and `focus` are exposed.
// - Active sorting, filters and bulk mode must stay visible on the page
//   (chips, bulk bar): the menu itself does not signal them.
// - Test ids: list-more-trigger, list-more-panel, list-more-bulk,
//   list-more-view-<value>, list-more-sort-<value>, list-more-order-<value>,
//   list-more-item-<id>.
import { computed, reactive, ref, useId } from 'vue'
import { useActionMenu } from '../../composables/useActionMenu'
import { useI18n } from '../../i18n'

const props = defineProps({
  label: { type: String, default: '' },
  disabled: { type: Boolean, default: false },
  canBulk: { type: Boolean, default: false },
  bulkMode: { type: Boolean, default: false },
  bulkDisabled: { type: Boolean, default: false },
  view: { type: String, default: '' },
  cardValue: { type: String, default: 'card' },
  viewOptions: { type: Array, default: null },
  viewLabel: { type: String, default: '' },
  sort: { type: [String, Number], default: '' },
  sortOptions: { type: Array, default: () => [] },
  sortLabel: { type: String, default: '' },
  sortOrder: {
    type: String,
    default: '',
    validator: (value) => ['', 'asc', 'desc'].includes(value),
  },
  items: {
    type: Array,
    default: () => [],
    validator: (list) => list.every((item) => item && item.id !== undefined && typeof item.label === 'string'),
  },
})

const emit = defineEmits(['toggle-bulk', 'update:view', 'update:sort', 'update:sortOrder', 'select', 'open', 'close'])

const { t } = useI18n()
const triggerLabel = computed(() => props.label || t('ui.listMore.label'))

function choices(kind, options, current, event) {
  return options.map((option) => ({
    key: `${kind}-${option.value}`,
    role: 'menuitemradio',
    label: option.label,
    icon: option.icon,
    disabled: Boolean(option.disabled),
    checked: option.value === current,
    run: () => { if (option.value !== current) emit(event, option.value) },
  }))
}

const resolvedViews = computed(() => {
  if (!props.view) return []
  return props.viewOptions || [
    { value: 'list', label: t('common.listView'), icon: 'i-ph-list-bullets' },
    { value: props.cardValue, label: t('common.cardView'), icon: 'i-ph-squares-four' },
  ]
})

const sections = computed(() => [
  {
    id: 'bulk',
    entries: props.canBulk || props.bulkMode ? [{
      key: 'bulk',
      role: 'menuitem',
      label: t(props.bulkMode ? 'ui.listMore.exitBulk' : 'ui.listMore.bulk'),
      icon: props.bulkMode ? 'i-ph-x' : 'i-ph-checks',
      disabled: props.bulkDisabled,
      run: () => emit('toggle-bulk'),
    }] : [],
  },
  {
    id: 'view',
    label: props.viewLabel || t('ui.listMore.view'),
    entries: choices('view', resolvedViews.value, props.view, 'update:view'),
  },
  {
    id: 'sort',
    label: props.sortLabel || t('ui.listMore.sort'),
    entries: choices('sort', props.sortOptions, props.sort, 'update:sort'),
  },
  {
    id: 'order',
    label: t('ui.listMore.order'),
    entries: props.sortOrder ? choices('order', [
      { value: 'asc', label: t('ui.listMore.ascending') },
      { value: 'desc', label: t('ui.listMore.descending') },
    ], props.sortOrder, 'update:sortOrder') : [],
  },
  {
    id: 'items',
    entries: props.items.map((item) => ({
      key: `item-${item.id}`,
      role: typeof item.checked === 'boolean' ? 'menuitemcheckbox' : 'menuitem',
      label: item.label,
      icon: item.icon,
      danger: Boolean(item.danger),
      disabled: Boolean(item.disabled),
      checked: Boolean(item.checked),
      run: () => emit('select', item.id),
    })),
  },
].filter((section) => section.entries.length))
const entries = computed(() => sections.value.flatMap((section) => section.entries))

const rootRef = ref(null)
const triggerRef = ref(null)
const panelRef = ref(null)
const menuId = `list-more-${useId()}`
const { open, panelStyle, openMenu, closeMenu, toggle, choose, onKeydown, onFocusOut } = useActionMenu({
  root: rootRef,
  trigger: triggerRef,
  panel: panelRef,
  props: reactive({ items: entries, disabled: computed(() => props.disabled), align: 'end' }),
  emit: (event, entry) => (event === 'select' ? entry.run() : emit(event)),
  teleported: true,
})

defineExpose({ open: openMenu, close: closeMenu, focus: () => triggerRef.value?.focus({ preventScroll: true }) })
</script>

<style scoped>
.list-more {
  display: inline-flex;
  flex-shrink: 0;
}

.list-more__trigger {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: var(--space-1-5);
  min-height: var(--control-height-md);
  padding: 0 var(--space-3);
  border: 1px solid var(--color-border-control);
  border-radius: var(--radius-control);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  white-space: nowrap;
  cursor: pointer;
  transition: background var(--duration-fast) var(--ease-default), border-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.list-more__trigger:hover:not(:disabled),
.list-more__trigger--open {
  background: var(--color-bg-hover);
  border-color: var(--color-border-control-hover);
  color: var(--color-text-primary);
}

.list-more__trigger:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.list-more__trigger:disabled {
  opacity: 0.53;
  cursor: not-allowed;
}

@media (max-width: 640px) {
  .list-more__trigger {
    min-width: 2.5rem;
    padding: 0 var(--space-2);
    font-size: 1.125rem;
  }

  .list-more__trigger-label { display: none; }
}
</style>

<!-- The panel is teleported to body; its styles stay under one class prefix. -->
<style>
.list-more-panel {
  position: fixed;
  z-index: var(--z-popover);
  box-sizing: border-box;
  width: max-content;
  min-width: 12rem;
  max-width: min(20rem, calc(100vw - 1rem));
  padding: var(--space-1-5);
  overflow-y: auto;
  overscroll-behavior: contain;
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface-raised);
  box-shadow: var(--shadow-popover);
}

.list-more-panel__section + .list-more-panel__section {
  margin-top: var(--space-1-5);
  padding-top: var(--space-1-5);
  border-top: 1px solid var(--color-border-subtle);
}

.list-more-panel__heading {
  padding: var(--space-1) var(--space-2-5);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.list-more-panel__item {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  width: 100%;
  min-height: 2rem;
  padding: var(--space-1) var(--space-2-5);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-sm);
  line-height: 1.35;
  text-align: left;
  cursor: pointer;
}

.list-more-panel__item:hover:not(:disabled),
.list-more-panel__item:focus-visible {
  background: var(--color-bg-hover);
  outline: none;
}

/* Hover and keyboard focus share a fill, so focus adds its own ring. */
.list-more-panel__item:focus-visible {
  box-shadow: inset 0 0 0 1px var(--color-focus-ring);
}

.list-more-panel__item:disabled {
  opacity: 0.48;
  cursor: not-allowed;
}

.list-more-panel__item--danger { color: var(--color-danger); }

.list-more-panel__icon {
  display: inline-flex;
  color: var(--color-text-tertiary);
  font-size: 1rem;
}

.list-more-panel__icon:empty { display: none; }

.list-more-panel__label {
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
}

.list-more-panel__check {
  flex-shrink: 0;
  color: var(--color-primary);
}

@media (pointer: coarse) {
  .list-more-panel__item { min-height: 2.625rem; }
}
</style>
