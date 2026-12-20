<template>
  <div class="filter-toolbar" data-testid="filter-toolbar">
    <div class="filter-toolbar__bar">
      <label v-if="showSearch" class="filter-toolbar__search">
        <span class="visually-hidden">{{ searchLabel || t('ui.filter.searchLabel') }}</span>
        <span class="filter-toolbar__search-icon i-ph-magnifying-glass" aria-hidden="true"></span>
        <input
          ref="searchRef"
          class="filter-toolbar__search-input"
          type="search"
          :value="search"
          :placeholder="searchPlaceholder || t('ui.filter.searchPlaceholder')"
          :aria-keyshortcuts="searchShortcut || undefined"
          autocomplete="off"
          spellcheck="false"
          data-testid="filter-toolbar-search"
          @input="emit('update:search', $event.target.value)"
          @focus="searchFocused = true"
          @blur="searchFocused = false"
          @keydown.escape="onSearchEscape"
        />
        <kbd
          v-if="searchShortcut && !search && !searchFocused"
          class="filter-toolbar__search-kbd"
          aria-hidden="true"
          data-testid="filter-toolbar-search-shortcut"
        >{{ searchShortcut }}</kbd>
        <button
          v-if="search"
          type="button"
          class="filter-toolbar__search-clear"
          :aria-label="t('ui.filter.clearSearch')"
          data-testid="filter-toolbar-search-clear"
          @click="clearSearch"
        >
          <span class="i-ph-x" aria-hidden="true"></span>
        </button>
      </label>

      <BaseSegmented
        v-if="segments.length"
        class="filter-toolbar__segments"
        :model-value="segment"
        :options="segments"
        :aria-label="segmentLabel"
        size="sm"
        @update:model-value="emit('update:segment', $event)"
      />

      <div v-if="hasFilters || $slots.actions" class="filter-toolbar__tools">
        <div v-if="hasFilters" ref="popoverAnchorRef" class="filter-toolbar__filter">
          <button
            ref="triggerRef"
            type="button"
            class="filter-toolbar__trigger"
            :class="{ 'filter-toolbar__trigger--active': activeCount > 0, 'filter-toolbar__trigger--open': open }"
            :aria-expanded="open ? 'true' : 'false'"
            :aria-controls="open ? panelId : undefined"
            aria-haspopup="dialog"
            data-testid="filter-toolbar-trigger"
            @click="toggle"
          >
            <span class="i-ph-funnel-simple" aria-hidden="true"></span>
            <span>{{ filterLabel || t('ui.filter.button') }}</span>
            <span v-if="activeCount > 0" class="filter-toolbar__count" :aria-label="t('ui.filter.activeCount', { count: activeCount })">{{ activeCount }}</span>
          </button>

          <div
            v-if="open && resolvedMode === 'popover'"
            :id="panelId"
            ref="panelRef"
            class="filter-toolbar__popover"
            :class="`filter-toolbar__popover--${align}`"
            role="dialog"
            :aria-label="filterTitle || t('ui.filter.title')"
            tabindex="-1"
            data-testid="filter-toolbar-panel"
            @keydown.escape.stop="close(true)"
          >
            <div class="filter-toolbar__panel-body"><slot name="filters" :close="close" /></div>
            <div class="filter-toolbar__panel-footer">
              <button
                v-if="chips.length"
                type="button"
                class="btn btn--ghost btn--sm"
                data-testid="filter-toolbar-clear"
                @click="emit('clear-all')"
              >{{ t('ui.filter.clearAll') }}</button>
              <button type="button" class="btn btn--primary btn--sm" data-testid="filter-toolbar-done" @click="close(true)">{{ t('ui.filter.done') }}</button>
            </div>
          </div>
        </div>
        <slot name="actions" />
      </div>
    </div>

    <ul v-if="chips.length" class="filter-toolbar__chips" :aria-label="t('ui.filter.activeLabel')" data-testid="filter-toolbar-chips">
      <li v-for="chip in chips" :key="chip.key" class="filter-toolbar__chip" :data-testid="`filter-chip-${chip.key}`">
        <span class="filter-toolbar__chip-label">{{ chip.label }}</span>
        <button
          type="button"
          class="filter-toolbar__chip-remove"
          :aria-label="t('ui.filter.removeChip', { label: chip.label })"
          @click="emit('remove-chip', chip.key)"
        >
          <span class="i-ph-x" aria-hidden="true"></span>
        </button>
      </li>
      <li v-if="chips.length > 1">
        <button type="button" class="filter-toolbar__clear-all" data-testid="filter-toolbar-chips-clear" @click="emit('clear-all')">
          {{ t('ui.filter.clearAll') }}
        </button>
      </li>
    </ul>

    <BaseDrawer
      v-if="hasFilters && resolvedMode === 'drawer'"
      :model-value="open"
      :title="filterTitle || t('ui.filter.title')"
      size="md"
      data-testid="filter-toolbar-drawer"
      show-footer
      @update:model-value="(value) => (value ? null : close(true))"
    >
      <div :id="panelId" class="filter-toolbar__drawer-body"><slot name="filters" :close="close" /></div>
      <template #footer>
        <button
          type="button"
          class="btn btn--secondary"
          :disabled="!chips.length"
          data-testid="filter-toolbar-clear"
          @click="emit('clear-all')"
        >{{ t('ui.filter.clearAll') }}</button>
        <button type="button" class="btn btn--primary" data-testid="filter-toolbar-done" @click="close(true)">{{ t('ui.filter.done') }}</button>
      </template>
    </BaseDrawer>
  </div>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, useId, useSlots } from 'vue'
import { useI18n } from '../../i18n'
import BaseDrawer from './BaseDrawer.vue'
import BaseSegmented from './BaseSegmented.vue'

// Shared list filter bar: an always-visible search box, an optional segmented
// switch (e.g. All / Web / Port with counts) and a "Filters" button. The
// filter controls come from the #filters slot and open in a popover on wide
// screens or a bottom drawer on phones. Active conditions are shown as
// removable chips; the owner keeps the filter state (and URL) itself.
const props = defineProps({
  search: { type: String, default: '' },
  showSearch: { type: Boolean, default: true },
  searchPlaceholder: { type: String, default: '' },
  searchLabel: { type: String, default: '' },
  searchShortcut: { type: String, default: '' },
  segment: { type: [String, Number], default: '' },
  segments: { type: Array, default: () => [] },
  segmentLabel: { type: String, default: '' },
  // [{ key, label }] — active filter conditions.
  chips: { type: Array, default: () => [] },
  // Badge count on the Filters button; defaults to the chip count.
  filterCount: { type: Number, default: null },
  filterLabel: { type: String, default: '' },
  filterTitle: { type: String, default: '' },
  // 'auto' follows the viewport (drawer at ≤ 640px), or force one mode.
  mode: {
    type: String,
    default: 'auto',
    validator: (value) => ['auto', 'popover', 'drawer'].includes(value),
  },
  align: {
    type: String,
    default: 'end',
    validator: (value) => ['start', 'end'].includes(value),
  },
})

const emit = defineEmits(['update:search', 'update:segment', 'remove-chip', 'clear-all', 'open', 'close'])

const { t } = useI18n()
const slots = useSlots()
const panelId = `filter-toolbar-panel-${useId()}`
const open = ref(false)
const triggerRef = ref(null)
const panelRef = ref(null)
const popoverAnchorRef = ref(null)
const searchRef = ref(null)
const searchFocused = ref(false)
const narrow = ref(false)
let media = null

const hasFilters = computed(() => Boolean(slots.filters))
const activeCount = computed(() => (props.filterCount == null ? props.chips.length : props.filterCount))
const resolvedMode = computed(() => {
  if (props.mode !== 'auto') return props.mode
  return narrow.value ? 'drawer' : 'popover'
})

function onMediaChange(event) {
  narrow.value = Boolean(event.matches)
}

onMounted(() => {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return
  media = window.matchMedia('(max-width: 640px)')
  narrow.value = Boolean(media.matches)
  media.addEventListener?.('change', onMediaChange)
})

function onDocumentPointerDown(event) {
  if (resolvedMode.value !== 'popover') return
  if (popoverAnchorRef.value?.contains(event.target)) return
  close(false)
}

async function openPanel() {
  if (open.value) return
  open.value = true
  emit('open')
  document.addEventListener('pointerdown', onDocumentPointerDown, true)
  await nextTick()
  if (resolvedMode.value === 'popover') panelRef.value?.focus({ preventScroll: true })
}

async function close(restoreFocus = false) {
  if (!open.value) return
  open.value = false
  document.removeEventListener('pointerdown', onDocumentPointerDown, true)
  emit('close')
  if (restoreFocus) {
    await nextTick()
    triggerRef.value?.focus({ preventScroll: true })
  }
}

function toggle() {
  if (open.value) close(true)
  else openPanel()
}

function clearSearch() {
  emit('update:search', '')
  searchRef.value?.focus()
}

function onSearchEscape(event) {
  if (!props.search) return
  event.stopPropagation()
  emit('update:search', '')
}

onBeforeUnmount(() => {
  document.removeEventListener('pointerdown', onDocumentPointerDown, true)
  media?.removeEventListener?.('change', onMediaChange)
})

defineExpose({ open: openPanel, close, isOpen: open })
</script>

<style scoped>
.filter-toolbar {
  display: grid;
  gap: var(--space-2-5);
  min-width: 0;
}

.filter-toolbar__bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.filter-toolbar__search {
  position: relative;
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex: 1 1 16rem;
  min-width: 0;
  max-width: 26rem;
  min-height: var(--control-height-md);
  padding: 0 var(--space-1-5) 0 var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-control);
  background: var(--color-bg-surface);
  box-sizing: border-box;
  transition: border-color var(--duration-fast) var(--ease-default), box-shadow var(--duration-fast) var(--ease-default);
}

.filter-toolbar__search:hover {
  border-color: var(--color-border-strong);
}

.filter-toolbar__search:focus-within {
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.filter-toolbar__search-icon {
  flex-shrink: 0;
  width: 1rem;
  height: 1rem;
  color: var(--color-text-muted);
}

.filter-toolbar__search-input {
  flex: 1;
  min-width: 0;
  height: calc(var(--control-height-md) - 2px);
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-sm);
  outline: none;
}

.filter-toolbar__search-input::-webkit-search-cancel-button,
.filter-toolbar__search-input::-webkit-search-decoration {
  appearance: none;
}

.filter-toolbar__search-kbd {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  min-width: 1.375rem;
  height: 1.375rem;
  margin-right: var(--space-1);
  padding: 0 var(--space-1);
  border: 1px solid var(--color-border-default);
  border-bottom-width: 2px;
  border-radius: var(--radius-sm);
  background: var(--color-bg-subtle);
  color: var(--color-text-muted);
  font-family: var(--font-mono);
  font-size: 0.6875rem;
  line-height: 1;
  pointer-events: none;
  user-select: none;
}

@media (hover: none) {
  .filter-toolbar__search-kbd {
    display: none;
  }
}

.filter-toolbar__search-clear,
.filter-toolbar__chip-remove {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  padding: 0;
  border: 0;
  border-radius: var(--radius-full);
  background: transparent;
  color: var(--color-text-muted);
  cursor: pointer;
}

.filter-toolbar__search-clear {
  width: 1.75rem;
  height: 1.75rem;
}

.filter-toolbar__search-clear:hover,
.filter-toolbar__chip-remove:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.filter-toolbar__search-clear:focus-visible,
.filter-toolbar__chip-remove:focus-visible,
.filter-toolbar__clear-all:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.filter-toolbar__segments {
  flex-shrink: 0;
}

.filter-toolbar__tools {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  margin-left: auto;
}

.filter-toolbar__filter {
  position: relative;
}

.filter-toolbar__trigger {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-height: var(--control-height-md);
  padding: 0 var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-control);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  white-space: nowrap;
  box-shadow: var(--shadow-xs);
  cursor: pointer;
  transition: background var(--duration-fast) var(--ease-default), border-color var(--duration-fast) var(--ease-default);
}

.filter-toolbar__trigger:hover,
.filter-toolbar__trigger--open {
  background: var(--color-bg-hover);
  border-color: var(--color-border-strong);
}

.filter-toolbar__trigger--active {
  border-color: color-mix(in srgb, var(--color-primary) 40%, var(--color-border-default));
  color: var(--color-primary);
}

.filter-toolbar__trigger:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.filter-toolbar__count {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 1.25rem;
  height: 1.25rem;
  padding: 0 var(--space-1);
  border-radius: var(--radius-full);
  background: var(--color-primary);
  color: var(--color-on-primary);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  box-sizing: border-box;
}

.filter-toolbar__popover {
  position: absolute;
  top: calc(100% + var(--space-2));
  z-index: var(--z-dropdown);
  width: min(22rem, calc(100vw - var(--space-8)));
  max-height: min(70vh, 32rem);
  display: flex;
  flex-direction: column;
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface-raised);
  box-shadow: var(--shadow-popover);
  outline: none;
  overflow: hidden;
  animation: filter-toolbar-in var(--duration-fast) var(--ease-default);
}

.filter-toolbar__popover--end { right: 0; }
.filter-toolbar__popover--start { left: 0; }

.filter-toolbar__panel-body {
  display: grid;
  gap: var(--space-3);
  padding: var(--space-4);
  overflow-y: auto;
}

.filter-toolbar__panel-footer {
  display: flex;
  justify-content: flex-end;
  gap: var(--space-2);
  padding: var(--space-2-5) var(--space-4);
  border-top: 1px solid var(--color-border-subtle);
}

.filter-toolbar__drawer-body {
  display: grid;
  gap: var(--space-4);
}

.filter-toolbar__chips {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
  margin: 0;
  padding: 0;
  list-style: none;
}

.filter-toolbar__chip {
  display: inline-flex;
  align-items: center;
  gap: var(--space-0-5);
  max-width: 100%;
  height: 1.75rem;
  padding: 0 var(--space-1) 0 var(--space-2-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-pill);
  background: var(--color-bg-subtle);
  color: var(--color-text-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  box-sizing: border-box;
}

.filter-toolbar__chip-label {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.filter-toolbar__chip-remove {
  width: 1.375rem;
  height: 1.375rem;
  color: inherit;
}

.filter-toolbar__clear-all {
  padding: var(--space-1) var(--space-2);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  cursor: pointer;
}

.filter-toolbar__clear-all:hover {
  color: var(--color-text-primary);
  background: var(--color-bg-hover);
}

@keyframes filter-toolbar-in {
  from { opacity: 0; transform: translateY(-4px); }
  to { opacity: 1; transform: translateY(0); }
}

@media (max-width: 640px) {
  .filter-toolbar__search {
    flex-basis: 100%;
    max-width: none;
  }

  .filter-toolbar__segments {
    flex: 1 1 auto;
    min-width: 0;
  }

  .filter-toolbar__tools {
    margin-left: auto;
  }
}
</style>
