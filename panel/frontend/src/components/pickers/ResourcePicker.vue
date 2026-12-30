<template>
  <div
    ref="rootRef"
    class="resource-picker"
    :class="{
      'resource-picker--open': open,
      'resource-picker--invalid': invalid,
      'resource-picker--disabled': disabled,
      'resource-picker--multiple': multiple
    }"
  >
    <div class="resource-picker__control" @click="onControlClick" @pointerenter="onIntent" @focusin="onIntent">
      <ul
        v-if="multiple && selectedKeys.length"
        class="resource-picker__chips"
        :aria-label="pickerText('selectedItems')"
      >
        <li
          v-for="key in visibleChipKeys"
          :key="String(key)"
          class="resource-picker__chip"
          :title="labelOfKey(key)"
        >
          <span class="resource-picker__chip-label">{{ labelOfKey(key) }}</span>
          <button
            v-if="!disabled"
            type="button"
            class="resource-picker__chip-remove"
            :aria-label="pickerText('removeItem', { label: labelOfKey(key) })"
            :data-remove-key="String(key)"
            @click.stop="removeKey(key)"
            @keydown="onChipKeydown($event, key)"
          >
            <svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.6" aria-hidden="true"><path d="M18 6 6 18M6 6l12 12" /></svg>
          </button>
        </li>
      </ul>
      <button
        :id="triggerId"
        ref="triggerRef"
        type="button"
        class="resource-picker__trigger"
        aria-haspopup="listbox"
        :aria-expanded="open ? 'true' : 'false'"
        :aria-controls="open ? panelId : undefined"
        :aria-label="triggerLabel"
        :aria-invalid="invalid ? 'true' : undefined"
        :aria-describedby="ariaDescribedby || undefined"
        :disabled="disabled"
        @click="toggle"
        @keydown="onTriggerKeydown"
      >
        <span v-if="!selectedKeys.length" class="resource-picker__placeholder">{{ placeholder || pickerText('placeholder') }}</span>
        <span v-else-if="!multiple" class="resource-picker__value" :title="labelOfKey(selectedKeys[0])">
          <slot name="value" :item="lookup(selectedKeys[0])" :value="selectedKeys[0]">{{ labelOfKey(selectedKeys[0]) }}</slot>
        </span>
        <span v-else-if="hiddenChipCount > 0" class="resource-picker__chip resource-picker__chip--more" :title="pickerText('more', { count: hiddenChipCount })">+{{ hiddenChipCount }}</span>
        <svg class="resource-picker__chevron" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="m6 9 6 6 6-6" /></svg>
      </button>
    </div>
    <button
      v-if="clearable && selectedKeys.length && !disabled"
      type="button"
      class="resource-picker__clear"
      :aria-label="pickerText('clearSelection')"
      :title="pickerText('clearSelection')"
      @click.stop="clearSelection"
    >
      <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true"><path d="M18 6 6 18M6 6l12 12" /></svg>
    </button>

    <Teleport to="body">
      <div
        v-if="open && sheet"
        ref="backdropRef"
        class="resource-picker__backdrop"
        :style="backdropStyle"
        aria-hidden="true"
        @mousedown.prevent="close({ focusTrigger: false })"
        @touchstart.prevent="close({ focusTrigger: false })"
      />
      <div
        v-if="open"
        :id="panelId"
        ref="panelRef"
        class="resource-picker__panel"
        :class="{ 'resource-picker__panel--sheet': sheet }"
        :style="panelStyle"
        role="dialog"
        :aria-modal="sheet ? 'true' : undefined"
        :aria-label="ariaLabel || placeholder || pickerText('placeholder')"
        @keydown="onPanelKeydown"
      >
        <div class="resource-picker__search">
          <svg class="resource-picker__search-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><circle cx="11" cy="11" r="7" /><path d="m20 20-3.5-3.5" /></svg>
          <input
            :id="searchId"
            ref="searchRef"
            class="resource-picker__search-input"
            type="text"
            role="combobox"
            autocomplete="off"
            spellcheck="false"
            aria-autocomplete="list"
            aria-expanded="true"
            :aria-controls="listId"
            :aria-activedescendant="activeRow ? optionId(activeIndex) : undefined"
            :aria-label="searchPlaceholder || pickerText('searchPlaceholder')"
            :placeholder="searchPlaceholder || pickerText('searchPlaceholder')"
            v-model="searchTerm"
            autocapitalize="none"
            @keydown="onSearchKeydown"
          />
          <span v-if="searching && !loading" class="resource-picker__searching" role="status">{{ pickerText('searching') }}</span>
          <button
            v-if="sheet"
            type="button"
            :class="multiple ? 'resource-picker__done' : 'resource-picker__icon-button'"
            :aria-label="pickerText(multiple ? 'done' : 'close')"
            @click="close()"
          >
            <span v-if="multiple">{{ pickerText('done') }}</span>
            <svg v-else width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true"><path d="M18 6 6 18M6 6l12 12" /></svg>
          </button>
        </div>

        <div v-for="group in filterGroups" :key="group.key" class="resource-picker__filters" role="group" :aria-label="group.label">
          <button
            v-for="option in group.options"
            :key="String(option.value)"
            type="button"
            class="resource-picker__filter"
            :class="{ 'resource-picker__filter--active': filterValue(group) === option.value }"
            :aria-pressed="filterValue(group) === option.value ? 'true' : 'false'"
            :data-filter="`${group.key}:${option.value}`"
            @click="setFilter(group, option.value)"
          >{{ option.label }}</button>
        </div>
        <slot name="filters" />

        <div v-if="multiple" class="resource-picker__bulk">
          <span class="resource-picker__bulk-count">{{ pickerText('selectedCount', { count: selectedKeys.length }) }}</span>
          <span class="resource-picker__bulk-actions">
            <button
              v-if="fetchAllIds && selectAllTotal > 0"
              type="button"
              class="resource-picker__link"
              data-action="select-all-matching"
              :disabled="selectAll.busy || loading || searching"
              @click="selectAllMatching"
            >{{ selectAll.busy ? pickerText('selectingAll') : pickerText('selectAllMatching', { count: selectAllTotal }) }}</button>
            <button
              type="button"
              class="resource-picker__link"
              data-action="clear"
              :disabled="!selectedKeys.length && !selectAll.busy"
              @click="clearSelection"
            >{{ pickerText('clear') }}</button>
          </span>
        </div>
        <p v-if="selectAll.message" class="resource-picker__notice" :class="{ 'resource-picker__notice--error': selectAll.failed }" role="status">{{ selectAll.message }}</p>

        <div v-if="error && !items.length" class="resource-picker__state resource-picker__state--error" role="alert">
          <span class="resource-picker__state-title">{{ pickerText('error') }}</span>
          <span v-if="errorText" class="resource-picker__state-hint">{{ errorText }}</span>
          <button type="button" class="resource-picker__retry" data-action="retry" @click="emit('retry')">{{ pickerText('retry') }}</button>
        </div>
        <div v-else-if="loading && !items.length && !rows.length" class="resource-picker__state" role="status">
          <span v-for="n in 4" :key="n" class="resource-picker__skeleton" aria-hidden="true" />
          <span class="resource-picker__sr-only">{{ pickerText('loading') }}</span>
        </div>
        <div v-else-if="!rows.length" class="resource-picker__state">
          <span class="resource-picker__state-title">{{ emptyText || pickerText('empty') }}</span>
          <span class="resource-picker__state-hint">{{ pickerText('emptyHint') }}</span>
        </div>
        <VirtualList
          v-show="rows.length && !(error && !items.length)"
          :id="listId"
          ref="listRef"
          class="resource-picker__list"
          role="listbox"
          :aria-multiselectable="multiple ? 'true' : undefined"
          :aria-label="ariaLabel || placeholder || pickerText('placeholder')"
          :aria-busy="loading || loadingMore ? 'true' : undefined"
          :items="rows"
          :item-height="itemHeight"
          :height="effectiveListHeight"
          :overscan="overscan"
          :active-index="activeIndex"
          item-key="key"
          @reach-end="requestMore"
        >
          <template #default="{ item: row, index }">
            <div
              v-if="row.type === 'header'"
              class="resource-picker__group-label"
              role="presentation"
              :style="{ height: `${itemHeight}px` }"
            >{{ row.label }}</div>
            <div
              v-else
              :id="optionId(index)"
              class="resource-picker__option"
              :class="{
                'resource-picker__option--active': index === activeIndex,
                'resource-picker__option--selected': isSelected(row.itemKey),
                'resource-picker__option--disabled': Boolean(row.reason)
              }"
              :style="{ height: `${itemHeight}px` }"
              role="option"
              :aria-selected="isSelected(row.itemKey) ? 'true' : 'false'"
              :aria-disabled="row.reason ? 'true' : undefined"
              :title="row.reason || undefined"
              :data-key="String(row.itemKey)"
              :data-pinned="row.pinned ? 'true' : undefined"
              @mousedown.prevent
              @mousemove="hover(index)"
              @click="choose(row)"
            >
              <span v-if="multiple" class="resource-picker__check" aria-hidden="true">
                <svg v-if="isSelected(row.itemKey)" width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3.2"><path d="m5 12 5 5 9-10" /></svg>
              </span>
              <span class="resource-picker__option-body">
                <slot
                  name="option"
                  :item="row.item"
                  :selected="isSelected(row.itemKey)"
                  :disabled="Boolean(row.reason)"
                  :reason="row.reason"
                  :active="index === activeIndex"
                >
                  <span class="resource-picker__option-label">{{ itemLabel(row.item) }}</span>
                  <span v-if="row.reason" class="resource-picker__option-reason">{{ row.reason }}</span>
                </slot>
              </span>
              <svg v-if="!multiple && isSelected(row.itemKey)" class="resource-picker__tick" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" aria-hidden="true"><path d="m5 12 5 5 9-10" /></svg>
            </div>
          </template>
        </VirtualList>

        <div v-if="showFooter" class="resource-picker__footer">
          <span v-if="loadingMore" role="status">{{ pickerText('loadingMore') }}</span>
          <template v-else-if="error && items.length">
            <span class="resource-picker__footer-error" role="alert">{{ pickerText('error') }}</span>
            <button type="button" class="resource-picker__link" data-action="retry" @click="emit('retry')">{{ pickerText('retry') }}</button>
          </template>
          <span v-else-if="total > 0">{{ pickerText('loadedOf', { loaded: items.length, total }) }}</span>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<script setup>
// Generic async picker. It owns the trigger, popover / bottom sheet,
// keyboard model, selection and recent picks; the data comes from the
// wrapper (NodePicker, RelayListenerPicker): `items` is every loaded row,
// `total` the server total, and the picker asks for more with `load-more`
// and re-queries through `update:search` / `update:filters`.
import { computed, nextTick, onBeforeUnmount, reactive, ref, shallowRef, useId, useSlots, watch } from 'vue'
import { useAnchorTracking } from '../../composables/useAnchorTracking'
import { getTabStops } from '../../composables/useDialogFocus'
import { getViewportBounds } from '../../composables/useOverlayViewport'
import VirtualList from './VirtualList.vue'
import { pickerText } from './pickerMessages.js'
import { useRecentPicks } from './recentPicks.js'
import { insideNestedPicker, pushPicker, removePicker } from './pickerStack.js'

const props = defineProps({
  modelValue: { type: [String, Number, Array], default: null },
  multiple: { type: Boolean, default: false },
  // Recent picks are stored under nre_picker_recent_<kind>.
  kind: { type: String, default: 'resource' },
  items: { type: Array, default: () => [] },
  total: { type: Number, default: 0 },
  hasMore: { type: Boolean, default: false },
  loading: { type: Boolean, default: false },
  loadingMore: { type: Boolean, default: false },
  searching: { type: Boolean, default: false },
  error: { type: [Error, String, Object], default: null },
  // Rows resolved by key (selected values, recent picks) for chips and pins.
  knownItems: { type: Array, default: () => [] },
  itemKey: { type: Function, default: (item) => item?.id },
  itemLabel: { type: Function, default: (item) => String(item?.name ?? item?.id ?? '') },
  // Returns a non-empty reason when the item cannot be picked.
  disabledReason: { type: Function, default: () => '' },
  // [{ key, label, options: [{ value, label }] }]; the first option is the default.
  filterGroups: { type: Array, default: () => [] },
  filters: { type: Object, default: () => ({}) },
  search: { type: String, default: '' },
  // async () => ({ ids, total, truncated }) for "select all matching".
  fetchAllIds: { type: Function, default: null },
  // How many items "select all matching" would add when it differs from
  // `total` (for example offline nodes that cannot be picked); null = total.
  selectAllCount: { type: Number, default: null },
  // (item) => false hides a recent pick outside the picker's fixed scope.
  recentFilter: { type: Function, default: null },
  emptyValue: { type: [String, Number], default: '' },
  placeholder: { type: String, default: '' },
  searchPlaceholder: { type: String, default: '' },
  emptyText: { type: String, default: '' },
  ariaLabel: { type: String, default: '' },
  ariaDescribedby: { type: String, default: '' },
  id: { type: String, default: '' },
  disabled: { type: Boolean, default: false },
  invalid: { type: Boolean, default: false },
  clearable: { type: Boolean, default: true },
  maxChips: { type: Number, default: 3 },
  recent: { type: Boolean, default: true },
  itemHeight: { type: Number, default: 48 },
  listHeight: { type: Number, default: 320 },
  overscan: { type: Number, default: 6 },
  // Viewport width below which the popover becomes a bottom sheet.
  sheetBreakpoint: { type: Number, default: 640 }
})

const emit = defineEmits(['update:modelValue', 'update:search', 'update:filters', 'change', 'load-more', 'retry', 'open', 'close', 'intent'])

const slots = useSlots()
const uid = useId()
const triggerId = props.id || `resource-picker-${uid}`
const panelId = `${triggerId}-panel`
const searchId = `${triggerId}-search`
const listId = `${triggerId}-listbox`

const rootRef = ref(null)
const triggerRef = ref(null)
const panelRef = ref(null)
const searchRef = ref(null)
const listRef = ref(null)
const open = ref(false)
const sheet = ref(false)
const panelStyle = ref({})
const query = ref(props.search || '')
const searchTerm = computed({ get: () => query.value, set: setQuery })
const activeIndex = ref(-1)
const viewportHeight = ref(typeof window !== 'undefined' ? window.innerHeight : 800)
const desktopMaxHeight = ref(null)
const measuredChromeHeight = ref(0)
const selectAll = reactive({ busy: false, message: '', failed: false })
let selectionRequest = 0
const recentPicks = useRecentPicks(props.kind)
const layer = ref(0)
const backdropRef = ref(null)
// A nested sheet's backdrop belongs to the nested picker: tapping it closes
// only that picker, not its parent. touchstart.prevent on the backdrop also
// stops the follow-up mouse events from landing on the parent's backdrop.
const stackEntry = {
  contains: (target) => Boolean(panelRef.value?.contains(target) || backdropRef.value?.contains(target))
}

watch(() => props.search, (value) => {
  if ((value || '') !== query.value) query.value = value || ''
})

// Every row seen so far, so chips keep their labels after the search moves on.
const seen = shallowRef(new Map())
watch(() => [props.knownItems, props.items], ([known, loaded]) => {
  const next = new Map(seen.value)
  for (const item of [...(known || []), ...(loaded || [])]) {
    const key = keyOf(item)
    if (key !== undefined && key !== null && key !== '') next.set(String(key), item)
  }
  seen.value = next
}, { immediate: true })

function keyOf(item) {
  return item == null ? undefined : props.itemKey(item)
}

function lookup(key) {
  return seen.value.get(String(key)) || null
}

function labelOfKey(key) {
  const item = lookup(key)
  return item ? props.itemLabel(item) : String(key)
}

const selectedKeys = computed(() => {
  const value = props.modelValue
  if (props.multiple) return Array.isArray(value) ? value.filter((key) => key !== '' && key != null) : []
  if (Array.isArray(value)) return value.length ? [value[0]] : []
  return value === '' || value == null ? [] : [value]
})
const selectedSet = computed(() => new Set(selectedKeys.value.map(String)))
const visibleChipKeys = computed(() => selectedKeys.value.slice(0, Math.max(1, props.maxChips)))
const hiddenChipCount = computed(() => Math.max(0, selectedKeys.value.length - visibleChipKeys.value.length))
const selectAllTotal = computed(() => (props.selectAllCount == null ? props.total : Math.max(0, props.selectAllCount)))

// The trigger's accessible name carries the selection, because in multi mode
// the chips (with their remove buttons) sit outside it.
const triggerLabel = computed(() => {
  const base = props.ariaLabel || ''
  if (!selectedKeys.value.length) {
    const hint = props.placeholder || pickerText('placeholder')
    return base && !base.includes(hint) ? [base, hint].join(' · ') : base || undefined
  }
  if (props.multiple) {
    const count = pickerText('selectedCount', { count: selectedKeys.value.length })
    return `${base || props.placeholder || pickerText('placeholder')}: ${count}`
  }
  return base ? `${base}: ${labelOfKey(selectedKeys.value[0])}` : undefined
})

function isSelected(key) {
  return selectedSet.value.has(String(key))
}

function reasonOf(item) {
  const reason = props.disabledReason(item)
  return reason ? String(reason) : ''
}

function filterValue(group) {
  const fallback = group.options?.[0]?.value
  const value = props.filters?.[group.key]
  return value === undefined ? fallback : value
}

const filtersAtDefault = computed(() => props.filterGroups.every((group) => filterValue(group) === group.options?.[0]?.value))

// Recent keys are captured when the panel opens, so picking an item does not
// shift the rows under the pointer during the same session.
const pinnedKeys = ref([])
const pinnedItems = computed(() => {
  if (!props.recent || query.value.trim() || !filtersAtDefault.value) return []
  const items = pinnedKeys.value.map(lookup).filter(Boolean)
  return props.recentFilter ? items.filter((item) => props.recentFilter(item) !== false) : items
})

const rows = computed(() => {
  const result = []
  const pinned = pinnedItems.value
  if (pinned.length) {
    result.push({ type: 'header', key: 'header:recent', label: pickerText('recent') })
    for (const item of pinned) {
      const itemKey = keyOf(item)
      result.push({ type: 'item', key: `recent:${itemKey}`, item, itemKey, reason: reasonOf(item), pinned: true })
    }
    if (props.items.length) result.push({ type: 'header', key: 'header:all', label: pickerText('all') })
  }
  for (const item of props.items) {
    const itemKey = keyOf(item)
    result.push({ type: 'item', key: `item:${itemKey}`, item, itemKey, reason: reasonOf(item) })
  }
  return result
})

const activeRow = computed(() => {
  const row = rows.value[activeIndex.value]
  return row && row.type === 'item' ? row : null
})

const errorText = computed(() => {
  const error = props.error
  if (!error) return ''
  if (typeof error === 'string') return error
  return error.message ? String(error.message) : ''
})

const showFooter = computed(() => props.loadingMore || (props.error && props.items.length) || (
  props.total > 0 && props.items.length > 0 && (
    props.total > props.items.length || rows.value.length * props.itemHeight > effectiveListHeight.value
  )
))

const estimatedChromeHeight = computed(() => {
  let height = 58
  height += props.filterGroups.length * 36
  if (slots.filters) height += 36
  if (props.multiple) height += 28
  if (selectAll.message) height += 24
  if (props.loadingMore || (props.error && props.items.length) || (props.total > 0 && props.items.length > 0)) {
    height += 34
  }
  return height
})

const effectiveListHeight = computed(() => {
  if (sheet.value) {
    return Math.max(props.itemHeight * 2, Math.min(480, Math.round(viewportHeight.value * 0.5)))
  }
  if (desktopMaxHeight.value == null) return props.listHeight
  const chrome = measuredChromeHeight.value > 0 ? measuredChromeHeight.value : estimatedChromeHeight.value
  const available = desktopMaxHeight.value - chrome
  return Math.max(props.itemHeight, Math.min(props.listHeight, Math.floor(available)))
})

function measureChrome() {
  const panel = panelRef.value
  if (!panel || sheet.value) {
    measuredChromeHeight.value = 0
    return
  }
  const panelRect = panel.getBoundingClientRect?.()
  if (!panelRect || panelRect.height <= 0) {
    measuredChromeHeight.value = 0
    return
  }
  const style = window.getComputedStyle(panel)
  const padY = (parseFloat(style.paddingTop) || 0) + (parseFloat(style.paddingBottom) || 0)
  const borderY = (parseFloat(style.borderTopWidth) || 0) + (parseFloat(style.borderBottomWidth) || 0)
  const gap = parseFloat(style.rowGap || style.gap) || 0
  let chrome = padY + borderY
  let visibleChildren = 0
  let hasFooter = false
  for (const child of panel.children) {
    if (window.getComputedStyle(child).display === 'none') continue
    visibleChildren += 1
    if (child.classList.contains('resource-picker__list') || child.classList.contains('resource-picker__state')) continue
    if (child.classList.contains('resource-picker__footer')) hasFooter = true
    chrome += child.getBoundingClientRect().height
  }
  if (visibleChildren > 1) chrome += gap * (visibleChildren - 1)
  if (!hasFooter && props.total > 0 && props.items.length > 0 && desktopMaxHeight.value != null) {
    if (rows.value.length * props.itemHeight > desktopMaxHeight.value - chrome) chrome += 30 + gap
  }
  measuredChromeHeight.value = Math.ceil(chrome)
}

function optionId(index) {
  return `${listId}-option-${index}`
}

function selectable(row) {
  return Boolean(row && row.type === 'item' && !row.reason)
}

function firstEnabled(from = 0, step = 1) {
  const list = rows.value
  for (let index = from; index >= 0 && index < list.length; index += step) {
    if (selectable(list[index])) return index
  }
  return -1
}

function initialActive() {
  if (!props.multiple && selectedKeys.value.length) {
    const selected = String(selectedKeys.value[0])
    const index = rows.value.findIndex((row) => row.type === 'item' && !row.pinned && String(row.itemKey) === selected)
    if (index >= 0 && selectable(rows.value[index])) return index
  }
  return firstEnabled(0, 1)
}

// Keep a valid active row while pages arrive or the list is re-queried.
watch(rows, () => {
  if (!open.value) return
  if (!selectable(rows.value[activeIndex.value])) activeIndex.value = initialActive()
})

// Pickers live in the popover layer, above every stacked modal and drawer
// (they use --z-modal + depth * 10); a nested picker sits above its parent.
function layerZ(offset = 0) {
  const step = layer.value * 2 + offset
  return step ? `calc(var(--z-popover) + ${step})` : 'var(--z-popover)'
}

const backdropStyle = computed(() => ({ zIndex: layerZ(0) }))

function setPanelStyle(style) {
  const current = panelStyle.value
  const keys = Object.keys(style)
  if (keys.length === Object.keys(current).length && keys.every((key) => current[key] === style[key])) return
  panelStyle.value = style
}

function position() {
  if (typeof window === 'undefined') return
  const viewport = getViewportBounds()
  viewportHeight.value = viewport.height
  sheet.value = window.innerWidth < props.sheetBreakpoint
    || (viewport.height < 420 && window.matchMedia?.('(pointer: coarse)')?.matches)
  if (sheet.value) {
    desktopMaxHeight.value = null
    measuredChromeHeight.value = 0
    setPanelStyle({
      zIndex: layerZ(1),
      bottom: `${Math.max(0, window.innerHeight - viewport.bottom)}px`,
      maxHeight: `${Math.floor(Math.min(window.innerHeight * 0.85, viewport.height - 12))}px`
    })
    return
  }
  const el = rootRef.value
  if (!el || typeof el.getBoundingClientRect !== 'function') return
  const rect = el.getBoundingClientRect()
  const inFilterPopover = Boolean(el.closest?.('.filter-toolbar__popover, .filter-toolbar__drawer-body'))
  const minWidth = inFilterPopover && rect.width > 0 ? 240 : 320
  const width = Math.min(Math.max(rect.width, minWidth), window.innerWidth - 16)
  const left = Math.max(8, Math.min(rect.left, window.innerWidth - width - 8))
  const below = viewport.bottom - rect.bottom
  const above = rect.top - viewport.top
  const chrome = measuredChromeHeight.value > 0 ? measuredChromeHeight.value : estimatedChromeHeight.value
  const placeAbove = below < props.listHeight + chrome + 16 && above > below
  const maxHeight = Math.max(144, Math.floor((placeAbove ? above : below) - 12))
  desktopMaxHeight.value = maxHeight
  const style = {
    position: 'fixed',
    left: `${Math.round(left)}px`,
    width: `${Math.round(width)}px`,
    maxHeight: `${maxHeight}px`,
    zIndex: layerZ(1)
  }
  if (placeAbove) style.bottom = `${Math.round(window.innerHeight - rect.top + 4)}px`
  else style.top = `${Math.round(rect.bottom + 4)}px`
  setPanelStyle(style)
}

function openPanel(seed = '') {
  if (props.disabled || open.value) return
  layer.value = pushPicker(stackEntry)
  position()
  pinnedKeys.value = [...recentPicks.keys.value]
  open.value = true
  selectAll.message = ''
  if (seed) setQuery(seed)
  activeIndex.value = initialActive()
  emit('open')
  nextTick(() => {
    measureChrome()
    searchRef.value?.focus({ preventScroll: true })
    if (activeIndex.value >= 0) listRef.value?.scrollToIndex(activeIndex.value)
  })
}

function close({ focusTrigger = true } = {}) {
  if (!open.value) return
  open.value = false
  desktopMaxHeight.value = null
  measuredChromeHeight.value = 0
  cancelPendingSelection()
  removePicker(stackEntry)
  activeIndex.value = -1
  if (query.value) setQuery('')
  emit('close')
  if (focusTrigger) nextTick(() => triggerRef.value?.focus({ preventScroll: true }))
}

function onIntent() {
  if (!props.disabled && !open.value) emit('intent')
}

function toggle() {
  if (open.value) close()
  else openPanel()
}

function setQuery(value) {
  cancelPendingSelection()
  query.value = value
  emit('update:search', value)
  activeIndex.value = -1
  nextTick(() => listRef.value?.scrollToTop())
}

function setFilter(group, value) {
  if (filterValue(group) === value) return
  cancelPendingSelection()
  emit('update:filters', { ...props.filters, [group.key]: value })
  activeIndex.value = -1
  nextTick(() => listRef.value?.scrollToTop())
}

function hover(index) {
  if (selectable(rows.value[index]) && activeIndex.value !== index) activeIndex.value = index
}

function requestMore() {
  if (props.hasMore && !props.loadingMore && !props.loading && !props.error) emit('load-more')
}

function emitValue(value, items) {
  emit('update:modelValue', value)
  emit('change', items)
}

function choose(row) {
  if (!selectable(row)) return
  cancelPendingSelection()
  const key = row.itemKey
  if (!props.multiple) {
    recentPicks.remember(key)
    emitValue(key, row.item)
    close()
    return
  }
  const current = selectedKeys.value
  if (isSelected(key)) {
    const next = current.filter((value) => String(value) !== String(key))
    emitValue(next, next.map(lookup).filter(Boolean))
  } else {
    recentPicks.remember(key)
    const next = [...current, key]
    emitValue(next, next.map(lookup).filter(Boolean))
  }
  activeIndex.value = rows.value.indexOf(row)
}

function removeKey(key) {
  if (props.disabled) return
  cancelPendingSelection()
  const current = selectedKeys.value
  const index = current.findIndex((value) => String(value) === String(key))
  if (index < 0) return
  const next = current.filter((_, position) => position !== index)
  emitValue(next, next.map(lookup).filter(Boolean))
  // Keep keyboard focus on the chip row: the chip now at this index, the
  // previous one, or the trigger once no chip is left.
  nextTick(() => {
    const buttons = rootRef.value ? Array.from(rootRef.value.querySelectorAll('.resource-picker__chip-remove')) : []
    const target = buttons[Math.min(index, buttons.length - 1)]
    if (target) target.focus()
    else triggerRef.value?.focus()
  })
}

function onChipKeydown(event, key) {
  if (event.key === 'Backspace' || event.key === 'Delete') {
    event.preventDefault()
    removeKey(key)
  }
}

function onControlClick(event) {
  // Clicks on the chips area (not on a button) open the picker too.
  if (props.disabled || event.target?.closest?.('button')) return
  toggle()
  if (!open.value) triggerRef.value?.focus()
}

function cancelPendingSelection() {
  selectionRequest += 1
  selectAll.busy = false
  selectAll.message = ''
}

function clearSelection() {
  cancelPendingSelection()
  if (props.multiple) emitValue([], [])
  else emitValue(props.emptyValue, null)
  if (open.value) nextTick(() => searchRef.value?.focus())
}

async function selectAllMatching() {
  if (!props.fetchAllIds || selectAll.busy || props.loading || props.searching) return
  const request = ++selectionRequest
  selectAll.busy = true
  selectAll.message = ''
  selectAll.failed = false
  try {
    const result = await props.fetchAllIds()
    if (request !== selectionRequest) return
    const ids = Array.isArray(result?.ids) ? result.ids : []
    const merged = [...selectedKeys.value]
    const present = new Set(merged.map(String))
    for (const id of ids) {
      if (present.has(String(id))) continue
      present.add(String(id))
      merged.push(id)
    }
    emitValue(merged, merged.map(lookup).filter(Boolean))
    if (result?.truncated) selectAll.message = pickerText('selectAllTruncated', { count: ids.length })
  } catch {
    if (request !== selectionRequest) return
    selectAll.failed = true
    selectAll.message = pickerText('selectAllFailed')
  } finally {
    if (request === selectionRequest) {
      selectAll.busy = false
      if (open.value) nextTick(() => searchRef.value?.focus({ preventScroll: true }))
    }
  }
}

function moveTo(index) {
  if (index >= 0) activeIndex.value = index
}

function move(step) {
  const list = rows.value
  if (!list.length) return
  const from = activeIndex.value < 0 ? (step > 0 ? 0 : list.length - 1) : activeIndex.value + step
  const next = firstEnabled(from, step)
  if (next >= 0) moveTo(next)
  else if (step > 0) requestMore()
}

function pageStep() {
  const height = listRef.value?.$el?.clientHeight || effectiveListHeight.value
  return Math.max(1, Math.floor(height / props.itemHeight) - 1)
}

function onSearchKeydown(event) {
  if (event.isComposing || event.keyCode === 229 || event.defaultPrevented) return
  switch (event.key) {
    case 'ArrowDown':
      event.preventDefault()
      move(1)
      break
    case 'ArrowUp':
      event.preventDefault()
      move(-1)
      break
    case 'PageDown':
      event.preventDefault()
      moveTo(firstEnabled(Math.min(rows.value.length - 1, Math.max(activeIndex.value, 0) + pageStep()), -1))
      break
    case 'PageUp':
      event.preventDefault()
      moveTo(firstEnabled(Math.max(0, activeIndex.value - pageStep()), 1))
      break
    case 'Home':
      event.preventDefault()
      moveTo(firstEnabled(0, 1))
      break
    case 'End':
      event.preventDefault()
      moveTo(firstEnabled(rows.value.length - 1, -1))
      requestMore()
      break
    case 'Enter':
      if (activeRow.value) {
        event.preventDefault()
        choose(activeRow.value)
      }
      break
    case 'Escape':
      event.preventDefault()
      event.stopPropagation()
      close()
      break
    default:
      break
  }
}

// The panel is a small dialog: Tab cycles through its controls (search,
// filter chips, nested node filter, select all, clear, retry, close) and Esc
// closes it back to the trigger. Tab never leaks to an enclosing drawer's trap.
function onPanelKeydown(event) {
  if (event.isComposing || event.keyCode === 229 || event.defaultPrevented) return
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    close()
    return
  }
  if (event.key !== 'Tab') return
  event.stopPropagation()
  const focusables = getTabStops(panelRef.value)
  event.preventDefault()
  if (!focusables.length) return
  const index = focusables.indexOf(document.activeElement)
  const step = event.shiftKey ? -1 : 1
  const next = index < 0 ? (event.shiftKey ? focusables.length - 1 : 0) : (index + step + focusables.length) % focusables.length
  focusables[next].focus()
}

function isPrintable(event) {
  return event.key && event.key.length === 1 && !event.ctrlKey && !event.metaKey && !event.altKey && event.key !== ' '
}

function onTriggerKeydown(event) {
  if (event.isComposing || event.keyCode === 229 || event.defaultPrevented) return
  if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
    event.preventDefault()
    openPanel()
  } else if (event.key === 'Escape' && open.value) {
    event.preventDefault()
    close()
  } else if (isPrintable(event) && !open.value) {
    // Type-ahead: the first character opens the picker and starts the search.
    event.preventDefault()
    openPanel(event.key)
  }
}

function onDocumentPointer(event) {
  const target = event.target
  if (rootRef.value?.contains(target) || panelRef.value?.contains(target)) return
  if (insideNestedPicker(stackEntry, target)) return
  close({ focusTrigger: false })
}

function onViewportChange(event) {
  if (!open.value) return
  // Scrolling a picker's own list does not move the anchor.
  const target = event?.type === 'scroll' ? event.target : null
  if (target && typeof target.closest === 'function' && target.closest('.resource-picker__panel')) return
  position()
}

useAnchorTracking(open, () => rootRef.value, position)

function bindGlobal(active) {
  if (typeof window === 'undefined') return
  const method = active ? 'addEventListener' : 'removeEventListener'
  document[method]('mousedown', onDocumentPointer, true)
  document[method]('touchstart', onDocumentPointer, true)
  window[method]('resize', onViewportChange)
  window[method]('scroll', onViewportChange, true)
  window.visualViewport?.[method]('resize', onViewportChange)
  window.visualViewport?.[method]('scroll', onViewportChange)
}

watch(
  () => [props.filterGroups.length, props.multiple, Boolean(selectAll.message), props.loading, rows.value.length, props.total, showFooter.value],
  () => {
    if (open.value && !sheet.value) nextTick(measureChrome)
  }
)

watch(open, (value) => bindGlobal(value))
onBeforeUnmount(() => {
  cancelPendingSelection()
  bindGlobal(false)
  removePicker(stackEntry)
})

defineExpose({
  open: openPanel,
  close,
  focus: () => triggerRef.value?.focus(),
  isOpen: () => open.value
})
</script>

<style scoped>
.resource-picker {
  position: relative;
  display: flex;
  align-items: center;
  width: 100%;
  min-width: 0;
}

/* The control is the visible field; in multi mode it holds the removable
   chips next to the trigger button, which fills the remaining space. */
.resource-picker__control {
  display: flex;
  align-items: center;
  gap: var(--space-1);
  width: 100%;
  min-width: 0;
  min-height: var(--control-height-md);
  padding: 0 2rem 0 var(--space-3);
  border: 1px solid var(--color-border-control);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  cursor: pointer;
  box-sizing: border-box;
  transition: border-color var(--duration-fast) var(--ease-default), box-shadow var(--duration-fast) var(--ease-default);
}

.resource-picker__control:has(+ .resource-picker__clear) {
  padding-right: 3.5rem;
}

.resource-picker--multiple .resource-picker__control {
  padding-left: var(--space-1-5);
}

.resource-picker__control:hover {
  border-color: var(--color-border-control-hover);
}

.resource-picker__control:focus-within,
.resource-picker--open .resource-picker__control {
  border-color: var(--color-border-focus);
  box-shadow: var(--shadow-focus);
}

.resource-picker--invalid .resource-picker__control {
  border-color: var(--color-danger);
}

.resource-picker--disabled .resource-picker__control {
  opacity: 0.5;
  border-color: var(--color-border-default);
  background: var(--color-bg-subtle);
  cursor: not-allowed;
}

.resource-picker__trigger {
  display: flex;
  flex: 1 1 auto;
  align-items: center;
  gap: var(--space-2);
  min-width: 2.5rem;
  min-height: calc(var(--control-height-md) - 2px);
  padding: 0;
  border: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
  outline: none;
}

.resource-picker__trigger:disabled {
  cursor: not-allowed;
}

.resource-picker__placeholder {
  overflow: hidden;
  color: var(--color-text-tertiary);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.resource-picker__value {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.resource-picker__chips {
  display: flex;
  flex: 0 1 auto;
  flex-wrap: nowrap;
  gap: var(--space-1);
  min-width: 0;
  margin: 0;
  padding: 0;
  overflow: hidden;
  list-style: none;
}

.resource-picker__chip {
  display: inline-flex;
  flex: 0 1 auto;
  align-items: center;
  gap: 2px;
  min-width: 0;
  max-width: 10rem;
  padding: 1px 2px 1px var(--space-2);
  border-radius: var(--radius-sm);
  background: var(--color-bg-active);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.5;
  white-space: nowrap;
}

.resource-picker__chip-label {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
}

.resource-picker__chip-remove {
  display: inline-flex;
  flex: 0 0 auto;
  align-items: center;
  justify-content: center;
  width: 16px;
  height: 16px;
  padding: 0;
  border: 0;
  border-radius: var(--radius-xs);
  background: transparent;
  color: var(--color-text-tertiary);
  cursor: pointer;
}

.resource-picker__chip-remove:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.resource-picker__chip-remove:focus-visible {
  outline: 2px solid var(--color-border-focus);
  outline-offset: 0;
}

.resource-picker__chip--more {
  flex: 0 0 auto;
  padding: 1px var(--space-2);
  background: var(--color-primary-subtle);
  color: var(--color-primary);
  font-weight: var(--font-medium);
}

.resource-picker__chevron {
  position: absolute;
  right: var(--space-3);
  color: var(--color-text-tertiary);
  pointer-events: none;
}

.resource-picker__clear {
  position: absolute;
  right: 1.875rem;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  padding: 0;
  border: 0;
  border-radius: var(--radius-full);
  background: transparent;
  color: var(--color-text-tertiary);
  cursor: pointer;
}

.resource-picker__clear:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.resource-picker__clear:focus-visible {
  outline: 2px solid var(--color-border-focus);
  outline-offset: 0;
}

.resource-picker__backdrop {
  position: fixed;
  inset: 0;
  z-index: var(--z-popover);
  background: var(--color-overlay);
}

.resource-picker__panel {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  padding: var(--space-2);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface-raised);
  box-shadow: var(--shadow-popover);
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  box-sizing: border-box;
  overscroll-behavior: contain;
  overflow-y: auto;
}

.resource-picker__panel--sheet {
  position: fixed;
  right: 0;
  bottom: 0;
  left: 0;
  z-index: calc(var(--z-popover) + 1);
  max-height: 85vh;
  padding: var(--space-3) var(--space-3) calc(var(--space-3) + env(safe-area-inset-bottom, 0px));
  border-width: 1px 0 0;
  border-radius: var(--radius-xl) var(--radius-xl) 0 0;
}

.resource-picker__search {
  display: flex;
  flex-shrink: 0;
  align-items: center;
  gap: var(--space-2);
  padding: 0 var(--space-2);
  border: 1px solid var(--color-border-control);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
}

.resource-picker__search:focus-within {
  border-color: var(--color-border-focus);
  box-shadow: var(--shadow-focus);
}

.resource-picker__search-icon {
  flex: 0 0 auto;
  color: var(--color-text-tertiary);
}

.resource-picker__search-input {
  flex: 1 1 auto;
  min-width: 0;
  min-height: var(--control-height-sm);
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--color-text-primary);
  font: inherit;
  outline: none;
}

.resource-picker__searching {
  flex: 0 0 auto;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.resource-picker__icon-button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  padding: 0;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-secondary);
  cursor: pointer;
}

.resource-picker__done {
  border: 0;
  flex-shrink: 0;
  background: transparent;
  padding-inline: var(--space-1);
  min-height: 2.5rem;
  color: var(--color-primary);
  font: var(--font-semibold) var(--text-sm)/1.25 var(--font-sans);
  cursor: pointer;
}

.resource-picker__filters {
  display: flex;
  flex-shrink: 0;
  flex-wrap: wrap;
  gap: var(--space-1);
}

.resource-picker__filter {
  padding: 2px var(--space-2-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-pill);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  cursor: pointer;
}

.resource-picker__filter:hover {
  background: var(--color-bg-hover);
}

.resource-picker__filter--active {
  border-color: var(--color-primary);
  background: var(--color-primary-subtle);
  color: var(--color-primary);
  font-weight: var(--font-medium);
}

.resource-picker__bulk {
  display: flex;
  flex-shrink: 0;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: 0 var(--space-1);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.resource-picker__bulk-actions {
  display: inline-flex;
  gap: var(--space-3);
}

.resource-picker__link {
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--color-primary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
}

.resource-picker__link:disabled {
  color: var(--color-text-muted);
  cursor: not-allowed;
}

.resource-picker__notice {
  flex-shrink: 0;
  margin: 0;
  padding: 0 var(--space-1);
  color: var(--color-warning-text);
  font-size: var(--text-xs);
}

.resource-picker__notice--error {
  color: var(--color-danger-text);
}

.resource-picker__state {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--space-1-5);
  padding: var(--space-5) var(--space-3);
  color: var(--color-text-tertiary);
  text-align: center;
}

.resource-picker__state-title {
  color: var(--color-text-secondary);
  font-weight: var(--font-medium);
}

.resource-picker__state--error .resource-picker__state-title {
  color: var(--color-danger-text);
}

.resource-picker__state-hint {
  font-size: var(--text-xs);
}

.resource-picker__retry {
  margin-top: var(--space-1);
  padding: var(--space-1) var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-xs);
  cursor: pointer;
}

.resource-picker__retry:hover {
  background: var(--color-bg-hover);
}

.resource-picker__skeleton {
  align-self: stretch;
  height: 14px;
  border-radius: var(--radius-sm);
  background: var(--color-bg-subtle);
}

.resource-picker__sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip: rect(0 0 0 0);
  white-space: nowrap;
}

.resource-picker__list {
  flex: 1 1 auto;
  margin: 0 calc(-1 * var(--space-1));
  min-height: 0;
}

.resource-picker__group-label {
  display: flex;
  align-items: flex-end;
  padding: 0 var(--space-2-5) var(--space-1);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  box-sizing: border-box;
}

.resource-picker__option {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  margin: 0 var(--space-1);
  padding: 0 var(--space-2);
  overflow: hidden;
  border-radius: var(--radius-sm);
  color: var(--color-text-secondary);
  cursor: pointer;
  box-sizing: border-box;
}

.resource-picker__option--active {
  background: var(--color-primary-subtle);
  color: var(--color-text-primary);
}

.resource-picker__option--selected {
  color: var(--color-text-primary);
}

.resource-picker__option--disabled {
  cursor: not-allowed;
}

.resource-picker__option--disabled .resource-picker__option-body {
  opacity: 0.55;
}

.resource-picker__option-body {
  display: flex;
  flex: 1 1 auto;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.resource-picker__option-label {
  flex: 1 1 auto;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.resource-picker__option-reason {
  flex: 0 1 auto;
  overflow: hidden;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.resource-picker__check {
  display: inline-flex;
  flex: 0 0 auto;
  align-items: center;
  justify-content: center;
  width: 16px;
  height: 16px;
  border: 1px solid var(--color-border-strong);
  border-radius: var(--radius-xs);
  color: var(--color-on-primary);
  box-sizing: border-box;
}

.resource-picker__option--selected .resource-picker__check {
  border-color: var(--color-primary);
  background: var(--color-primary);
}

.resource-picker__tick {
  flex: 0 0 auto;
  color: var(--color-primary);
}

.resource-picker__footer {
  display: flex;
  flex-shrink: 0;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: var(--space-1) var(--space-1) 0;
  border-top: 1px solid var(--color-border-subtle);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.resource-picker__footer-error {
  color: var(--color-danger-text);
}

@media (max-width: 768px), (pointer: coarse) {
  .resource-picker__control { min-height: 2.625rem; }
  .resource-picker__search-input { min-height: 2.625rem; font-size: var(--text-md); }
  .resource-picker__icon-button { width: 2.5rem; height: 2.5rem; }
  .resource-picker__filters { flex-wrap: nowrap; flex-shrink: 0; overflow: auto; }
  .resource-picker__filter { min-height: 2.25rem; flex-shrink: 0; }
  .resource-picker__link { min-height: 2rem; }
}

@media (prefers-reduced-motion: reduce) {
  .resource-picker__control {
    transition: none;
  }
}
</style>
