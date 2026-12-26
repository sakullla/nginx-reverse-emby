<template>
  <div
    ref="rootRef"
    class="svc-views"
    data-testid="services-saved-views"
    @keydown.esc="onEscape"
    @focusout="onFocusOut"
  >
    <button
      ref="triggerRef"
      type="button"
      class="svc-views__trigger"
      :class="{ 'svc-views__trigger--active': Boolean(activeView) }"
      :title="activeView?.name || t('serviceCenter.views.title')"
      :aria-label="activeView ? t('serviceCenter.views.title') + ' · ' + activeView.name : t('serviceCenter.views.title')"
      aria-haspopup="dialog"
      :aria-expanded="open ? 'true' : 'false'"
      :aria-controls="open ? panelId : undefined"
      data-testid="services-saved-views-trigger"
      @click="toggle"
    >
      <span class="i-ph-bookmark-simple" aria-hidden="true"></span>
      <span class="svc-views__trigger-label">{{ activeView ? activeView.name : t('serviceCenter.views.title') }}</span>
      <span v-if="!activeView && views.length" class="svc-views__count">{{ views.length }}</span>
    </button>

    <div
      v-if="open"
      :id="panelId"
      ref="panelRef"
      class="svc-views__panel"
      :style="panelStyle"
      role="dialog"
      tabindex="-1"
      :aria-labelledby="`${panelId}-title`"
      data-testid="services-saved-views-panel"
    >
      <div class="svc-views__heading">
        <h3 :id="`${panelId}-title`">{{ t('serviceCenter.views.panelTitle') }}</h3>
        <button type="button" class="svc-views__close" :aria-label="t('common.close')" @click="close(true)">
          <span class="i-ph-x" aria-hidden="true"></span>
        </button>
      </div>
      <ul v-if="views.length" class="svc-views__list">
        <li v-for="view in views" :key="view.id" class="svc-views__item">
          <button
            type="button"
            class="svc-views__apply"
            :class="{ 'svc-views__apply--active': activeView?.id === view.id }"
            :title="summarize(view.query)"
            :aria-current="activeView?.id === view.id ? 'true' : undefined"
            :data-testid="`services-view-apply-${view.name}`"
            @click="apply(view)"
          >
            <span class="svc-views__name">
              <span v-if="activeView?.id === view.id" class="i-ph-check-bold" aria-hidden="true"></span>
              {{ view.name }}
            </span>
            <span class="svc-views__summary">{{ summarize(view.query) }}</span>
          </button>
          <button
            type="button"
            class="svc-views__delete"
            :aria-label="t('serviceCenter.views.deleteNamed', { name: view.name })"
            :title="t('serviceCenter.views.deleteNamed', { name: view.name })"
            :data-testid="`services-view-delete-${view.name}`"
            @click="remove(view)"
          >
            <span class="i-ph-trash" aria-hidden="true"></span>
          </button>
        </li>
      </ul>
      <p v-else class="svc-views__empty">{{ t('serviceCenter.views.empty') }}</p>

      <form class="svc-views__save" @submit.prevent="save">
        <label class="svc-views__save-label" :for="inputId">{{ t('serviceCenter.views.saveLabel') }}</label>
        <p v-if="!hasActiveQuery" class="svc-views__hint" data-testid="services-view-no-filters-hint">
          {{ t('serviceCenter.views.noFiltersHint') }}
        </p>
        <p v-else class="svc-views__current-summary" :title="currentSummary" data-testid="services-view-current-summary">
          {{ t('serviceCenter.views.currentConditions', { summary: currentSummary }) }}
        </p>
        <div class="svc-views__save-row">
          <input
            :id="inputId"
            ref="inputRef"
            v-model="draftName"
            autocomplete="off"
            class="svc-views__input"
            type="text"
            maxlength="40"
            :placeholder="t('serviceCenter.views.namePlaceholder')"
            data-testid="services-view-name"
            @keydown.enter="guardEnter"
            @input="onInput"
          />
          <BaseButton
            type="submit"
            variant="primary"
            size="sm"
            :disabled="!draftName.trim()"
            data-testid="services-view-save"
          >
            {{ t(replacing ? 'serviceCenter.views.update' : 'serviceCenter.views.save') }}
          </BaseButton>
        </div>
        <p v-if="!replacing && views.length >= SAVED_VIEWS_LIMIT" class="svc-views__hint">
          {{ t('serviceCenter.views.atLimit', { count: SAVED_VIEWS_LIMIT }) }}
        </p>
      </form>
      <p v-if="storageError" role="alert" class="svc-views__error">{{ t('serviceCenter.views.storageError') }}</p>
      <div v-if="removed || savedName" class="svc-views__feedback" role="status">
        <span v-if="removed">{{ t('serviceCenter.views.removed', { name: removed.name }) }}</span>
        <span v-else>{{ t('serviceCenter.views.updated', { name: savedName }) }}</span>
        <button v-if="removed" ref="undoRef" type="button" @click="undo">
          {{ t('serviceCenter.views.undo') }}
        </button>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, ref, useId, watch } from 'vue'
import { BaseButton } from '../../base'
import { useI18n } from '../../../i18n'
import { getViewportBounds } from '../../../composables/useOverlayViewport'
import { deleteView, readSavedViews, saveView, sameViewQuery, SAVED_VIEWS_LIMIT } from './savedViews.js'

const props = defineProps({
  // Current list query (viewQueryFromRoute shape).
  query: { type: Object, required: true },
  // Labels for the summary: { agent_id: 'name', via_agent_id: 'name' }.
  labels: { type: Object, default: () => ({}) },
  sortOptions: { type: Array, default: () => [] }
})

const emit = defineEmits(['apply'])

const { t } = useI18n()
const panelId = `svc-views-${useId()}`
const inputId = `${panelId}-name`
const rootRef = ref(null)
const triggerRef = ref(null)
const inputRef = ref(null)
const panelRef = ref(null)
const undoRef = ref(null)
const open = ref(false)
// Horizontal shift (px) that keeps the right-anchored panel inside the
// viewport, e.g. when the phone layout turns the trigger icon-only and it sits
// left of the panel width.
const panelShift = ref(0)
const panelLift = ref(0)
const panelMaxHeight = ref(0)
const panelStyle = computed(() => {
  if (!panelShift.value && !panelLift.value && !panelMaxHeight.value) return undefined
  return {
    transform: panelShift.value ? `translateX(${panelShift.value}px)` : undefined,
    marginTop: panelLift.value ? `-${panelLift.value}px` : undefined,
    maxHeight: panelMaxHeight.value ? `${panelMaxHeight.value}px` : undefined
  }
})
const VIEWPORT_INSET = 16
const draftName = ref('')
const views = ref(readSavedViews())
const removed = ref(null)
const savedName = ref('')
const storageError = ref(false)
const replacing = computed(() => views.value.some(view => view.name === draftName.value.trim()))

const activeView = computed(() => views.value.find((view) => sameViewQuery(view.query, props.query)) || null)
const hasActiveQuery = computed(() => Object.values(props.query || {}).some((value) => String(value || '').trim() !== ''))
const currentSummary = computed(() => summarize(props.query))

function summarize(query = {}) {
  const parts = []
  if (query.kind) parts.push(t(`serviceShell.kinds.${query.kind}`))
  if (query.agent_id) parts.push(`${t('serviceCenter.fields.entryNode')}: ${props.labels[query.agent_id] || query.agent_id}`)
  if (query.via_agent_id) parts.push(`${t('serviceCenter.filters.viaNode')}: ${props.labels[query.via_agent_id] || query.via_agent_id}`)
  if (query.status) {
    const key = `serviceCenter.status.${query.status}`
    const label = t(key)
    parts.push(label === key ? query.status : label)
  }
  if (query.tag) parts.push(`#${query.tag}`)
  if (query.q) parts.push(`“${query.q}”`)
  if (query.sort) parts.push(props.sortOptions.find(option => option.value === query.sort)?.label || query.sort)
  if (query.page_size) parts.push(t('serviceCenter.list.pageSizeOption', { size: query.page_size }))
  return parts.join(' · ') || t('serviceCenter.views.allServices')
}

// Measure the unshifted panel and move it back inside the viewport with a
// 1rem inset (the panel width is capped at 100vw - 2rem, so it always fits).
async function clampPanel() {
  if (!open.value) return
  panelShift.value = 0
  panelLift.value = 0
  panelMaxHeight.value = 0
  await nextTick()
  const panel = panelRef.value
  if (!panel || typeof panel.getBoundingClientRect !== 'function') return
  const rect = panel.getBoundingClientRect()
  const viewportWidth = window.innerWidth || document.documentElement.clientWidth || 0
  if (!viewportWidth || !rect.width) return
  let shift = 0
  if (rect.left < VIEWPORT_INSET) shift = VIEWPORT_INSET - rect.left
  else if (rect.right > viewportWidth - VIEWPORT_INSET) shift = viewportWidth - VIEWPORT_INSET - rect.right
  panelShift.value = Math.round(shift)
  const content = rootRef.value?.closest('.content')?.getBoundingClientRect()
  const viewport = getViewportBounds()
  const top = Math.max(viewport.top, content?.top || 0) + 8
  const bottom = Math.min(viewport.bottom, content?.bottom || Infinity) - VIEWPORT_INSET
  // Leave room for at least one saved view and the form when the keyboard opens.
  const space = Math.floor(bottom - rect.top)
  panelLift.value = Math.max(0, Math.ceil(Math.min(rect.top - top, Math.min(308, rect.height) - space)))
  if (rect.height > space + panelLift.value) panelMaxHeight.value = Math.max(64, space + panelLift.value)
  await nextTick()
  // Scroll only the popover. Scrolling the page would move its anchor.
  const focused = storageError.value ? panel.querySelector('[role="alert"]') : document.activeElement
  if (!panel.contains(focused) || focused === panel || panel.scrollHeight <= panel.clientHeight) return
  const area = panel.getBoundingClientRect()
  const control = focused.getBoundingClientRect()
  if (control.bottom > area.bottom) panel.scrollTop += control.bottom - area.bottom + 8
  else if (control.top < area.top) panel.scrollTop -= area.top - control.top + 8
}

function onWindowResize() {
  clampPanel()
}

function onDocumentPointerDown(event) {
  if (rootRef.value?.contains(event.target)) return
  close(false)
}

function onEscape(event) {
  if (!open.value || event.isComposing || event.keyCode === 229) return
  event.stopPropagation()
  event.preventDefault()
  close(true)
}

function guardEnter(event) {
  if (event.isComposing || event.keyCode === 229) event.preventDefault()
}

function onFocusOut(event) {
  if (open.value && event.relatedTarget && !rootRef.value?.contains(event.relatedTarget)) close(false)
}

async function toggle() {
  if (open.value) {
    close(false)
    return
  }
  views.value = readSavedViews()
  open.value = true
  document.addEventListener('pointerdown', onDocumentPointerDown, true)
  window.addEventListener('resize', onWindowResize)
  window.visualViewport?.addEventListener('resize', onWindowResize)
  window.visualViewport?.addEventListener('scroll', onWindowResize)
  await clampPanel()
  const firstView = panelRef.value?.querySelector('.svc-views__apply')
  const target = firstView || (window.matchMedia?.('(pointer: coarse)').matches ? panelRef.value : inputRef.value)
  target?.focus({ preventScroll: true })
}

function close(restoreFocus) {
  if (!open.value) return
  open.value = false
  panelShift.value = 0
  panelMaxHeight.value = 0
  removed.value = null
  savedName.value = ''
  storageError.value = false
  document.removeEventListener('pointerdown', onDocumentPointerDown, true)
  window.removeEventListener('resize', onWindowResize)
  window.visualViewport?.removeEventListener('resize', onWindowResize)
  window.visualViewport?.removeEventListener('scroll', onWindowResize)
  if (restoreFocus) triggerRef.value?.focus({ preventScroll: true })
}

function apply(view) {
  emit('apply', { ...view.query })
  close(true)
}

function remove(view) {
  const next = deleteView(view.id, views.value)
  storageError.value = next === views.value
  if (storageError.value) return
  views.value = next
  savedName.value = ''
  removed.value = view
  nextTick(() => undoRef.value?.focus({ preventScroll: true }))
}

function onInput() {
  savedName.value = ''
  storageError.value = false
}

function persist(name, query) {
  const next = saveView(name, query, views.value)
  storageError.value = next === views.value
  if (storageError.value) return false
  views.value = next
  savedName.value = name
  removed.value = null
  nextTick(() => {
    const list = panelRef.value?.querySelector('.svc-views__list')
    if (list) list.scrollTop = 0
    list?.querySelector('button')?.focus({ preventScroll: true })
  })
  return true
}

function save() {
  const name = draftName.value.trim()
  if (name && persist(name, props.query)) draftName.value = ''
}

function undo() {
  if (removed.value) persist(removed.value.name, removed.value.query)
}

watch([views, storageError, currentSummary], clampPanel, { flush: 'post' })
onBeforeUnmount(() => close(false))
</script>

<style scoped>
.svc-views {
  position: relative;
  display: inline-flex;
}

.svc-views__trigger {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  max-width: 12rem;
  min-height: var(--control-height-md);
  padding: 0 var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-control);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  cursor: pointer;
}

.svc-views__trigger:hover {
  border-color: var(--color-border-strong);
  color: var(--color-text-primary);
}

.svc-views__trigger:focus-visible,
.svc-views__apply:focus-visible,
.svc-views__delete:focus-visible,
.svc-views__input:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.svc-views__trigger--active {
  border-color: color-mix(in srgb, var(--color-primary) 45%, var(--color-border-default));
  color: var(--color-primary);
}

.svc-views__trigger > span:first-child {
  flex-shrink: 0;
  width: 1rem;
  height: 1rem;
}

.svc-views__trigger-label {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.svc-views__count {
  padding: 0 0.375rem;
  border-radius: var(--radius-full);
  background: var(--color-bg-subtle);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.svc-views__panel {
  box-sizing: border-box;
  flex-direction: column;
  overflow-y: auto;
  overscroll-behavior: contain;
  position: absolute;
  top: calc(100% + var(--space-1-5));
  right: 0;
  z-index: var(--z-dropdown, 40);
  display: flex;
  gap: var(--space-2);
  width: min(22rem, calc(100vw - 2rem));
  padding: var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface-raised);
  box-shadow: var(--shadow-popover);
}

.svc-views__panel > :not(.svc-views__list) {
  flex-shrink: 0;
}

.svc-views__heading,
.svc-views__feedback {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.svc-views__heading h3 {
  margin: 0;
  font-size: var(--text-base);
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
}

.svc-views__feedback,
.svc-views__error {
  margin: 0;
  overflow-wrap: anywhere;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.svc-views__error { color: var(--color-danger-text); }
.svc-views__feedback button,
.svc-views__close {
  background: transparent;
  display: inline-grid;
  place-items: center;
  flex-shrink: 0;
  font: inherit;
  min-height: 2rem;
  padding: 0 var(--space-2);
  color: var(--color-primary);
  border: 0;
  cursor: pointer;
  border-radius: var(--radius-sm);
}
.svc-views__close { color: var(--color-text-secondary); }
.svc-views__close:hover, .svc-views__feedback button:hover { background: var(--color-bg-hover); }

.svc-views__list {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  min-height: 3.25rem;
  gap: 2px;
  max-height: 16rem;
  margin: 0;
  padding: 0;
  overflow-y: auto;
  list-style: none;
}

.svc-views__item {
  display: flex;
  align-items: center;
  gap: var(--space-1);
}

.svc-views__apply {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  flex: 1 1 auto;
  gap: 1px;
  min-width: 0;
  padding: var(--space-1-5) var(--space-2);
  border: 0;
  border-radius: var(--radius-md);
  background: transparent;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
}

.svc-views__apply:hover {
  background: var(--color-bg-hover);
}

.svc-views__apply--active {
  background: var(--color-primary-50);
}

.svc-views__name {
  overflow-wrap: anywhere;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

.svc-views__summary {
  overflow: hidden;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.svc-views__delete {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: 1.75rem;
  height: 1.75rem;
  border: 0;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--color-text-muted);
  cursor: pointer;
}

.svc-views__delete:hover {
  background: var(--color-danger-50);
  color: var(--color-danger-text);
}

.svc-views__empty {
  margin: 0;
  padding: var(--space-2);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.svc-views__save {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-1-5);
  padding: var(--space-2) var(--space-1) var(--space-1);
  border-top: 1px solid var(--color-border-subtle);
}

.svc-views__save-label {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.svc-views__hint,
.svc-views__current-summary {
  margin: 0;
  font-size: var(--text-xs);
  line-height: 1.4;
}

.svc-views__hint {
  color: var(--color-text-muted);
}

.svc-views__current-summary {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  overflow: hidden;
  overflow-wrap: anywhere;
  color: var(--color-text-tertiary);
}

.svc-views__save-row {
  display: flex;
  gap: var(--space-1-5);
}

.svc-views__input {
  flex: 1 1 0;
  box-sizing: border-box;
  width: 0;
  min-width: 0;
  height: var(--control-height-sm);
  padding: 0 var(--space-2);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-sm);
}
@media (pointer: coarse) {
  .svc-views__input { font-size: var(--text-md); min-height: 2.375rem; }
  .svc-views__close, .svc-views__delete { width: 2.375rem; height: 2.375rem; }
}

@media (max-height: 420px) {
  .svc-views__panel { gap: var(--space-1); padding: var(--space-1-5); }
  .svc-views__save { gap: 2px; padding-top: var(--space-1); }
  .svc-views__feedback { padding-inline: var(--space-1); }
}
</style>
