<template>
  <aside class="sidebar" :class="{ 'sidebar--collapsed': collapsed }" data-testid="sidebar">
    <div class="sidebar__header">
      <RouterLink to="/" class="sidebar__brand-link" :aria-label="t('brand.homeAria', { brand: BRAND_NAME })" :title="BRAND_NAME">
        <span class="sidebar__logo"><BrandMark /></span>
        <span v-show="!collapsed" class="sidebar__brand-text">
          <span class="sidebar__brand">{{ BRAND_NAME }}</span>
          <span class="sidebar__brand-sub">{{ t('brand.subtitle') }}</span>
        </span>
      </RouterLink>
    </div>

    <!-- Expanded navigation -->
    <nav v-show="!collapsed" class="sidebar__nav" :aria-label="t('nav.mainNavAria')">
      <template v-for="(section, idx) in sections" :key="section.key">
        <div
          v-if="showDividerBefore(section, idx)"
          class="sidebar__divider"
          role="separator"
        ></div>

        <div v-if="!section.collapsible" class="sidebar__section" :data-nav-section="section.key">
          <RouterLink
            v-for="item in section.items"
            :key="item.key"
            :to="item.to"
            class="sidebar__nav-item"
            :class="{ 'sidebar__nav-item--active': isActive(item) }"
            :title="item.title || undefined"
            :aria-label="ariaLabel(item)"
            :aria-current="isActive(item) ? 'page' : undefined"
          >
            <NavIcon :name="item.icon" />
            <span class="sidebar__nav-label">{{ item.label }}</span>
          </RouterLink>
        </div>

        <div v-else class="nav-group" :data-nav-section="section.key">
          <button
            type="button"
            class="nav-group__header"
            :class="{
              'nav-group__header--active': isSectionActive(section),
              'nav-group__header--active-collapsed': isSectionActive(section) && !isGroupOpen(section.key)
            }"
            :aria-expanded="isGroupOpen(section.key) ? 'true' : 'false'"
            :aria-controls="`sidebar-group-${section.key}`"
            :data-nav-group-toggle="section.key"
            @click="toggleGroup(section.key)"
          >
            <NavIcon :name="section.icon" />
            <span class="nav-group__label">{{ section.label }}</span>
            <span
              v-if="section.pluginApps?.length"
              class="nav-group__badge"
              :data-testid="`nav-group-count-${section.key}`"
              aria-hidden="true"
            >{{ section.pluginApps.length }}</span>
            <span
              v-if="isSectionActive(section) && !isGroupOpen(section.key)"
              class="nav-group__active-dot"
              aria-hidden="true"
            ></span>
            <span
              class="nav-group__chevron i-ph-caret-down"
              :class="{ 'nav-group__chevron--open': isGroupOpen(section.key) }"
              aria-hidden="true"
            ></span>
          </button>

          <div
            :id="`sidebar-group-${section.key}`"
            class="nav-group__collapse"
            :class="{ 'nav-group__collapse--open': isGroupOpen(section.key) }"
            :aria-hidden="isGroupOpen(section.key) ? 'false' : 'true'"
          >
            <div class="nav-group__collapse-inner">
              <div class="nav-group__children">
                <RouterLink
                  v-for="item in section.items"
                  :key="item.key"
                  :to="item.to"
                  class="sidebar__nav-item sidebar__nav-item--child"
                  :class="{ 'sidebar__nav-item--active': isActive(item) }"
                  :title="item.title || undefined"
                  :aria-label="ariaLabel(item)"
                  :aria-current="isActive(item) ? 'page' : undefined"
                  :tabindex="isGroupOpen(section.key) ? undefined : -1"
                >
                  <span class="sidebar__nav-label">{{ item.label }}</span>
                </RouterLink>

                <template v-if="section.pluginApps?.length">
                  <div class="nav-group__subdivider" role="separator"></div>
                  <div class="nav-group__sublabel" data-nav-subsection="pluginApps">
                    <span>{{ t('shell.nav.pluginApps') }}</span>
                  </div>
                  <a
                    v-for="app in visiblePluginApps(section.pluginApps)"
                    :key="app.key"
                    :href="app.href"
                    class="sidebar__nav-item sidebar__nav-item--child sidebar__nav-item--app"
                    :title="app.title || app.label"
                    :tabindex="isGroupOpen(section.key) ? undefined : -1"
                  >
                    <span class="sidebar__nav-label">{{ app.label }}</span>
                    <span class="sidebar__nav-ext i-ph-arrow-up-right" aria-hidden="true"></span>
                  </a>
                  <button
                    v-if="section.pluginApps.length > MAX_INLINE_PLUGIN_APPS"
                    type="button"
                    class="nav-group__more-btn"
                    data-testid="plugin-apps-toggle"
                    :aria-expanded="showAllPluginApps ? 'true' : 'false'"
                    :tabindex="isGroupOpen(section.key) ? undefined : -1"
                    @click="showAllPluginApps = !showAllPluginApps"
                  >
                    <span>
                      {{ showAllPluginApps
                        ? t('shell.nav.showLessApps')
                        : t('shell.nav.showMoreApps', { count: section.pluginApps.length - MAX_INLINE_PLUGIN_APPS }) }}
                    </span>
                  </button>
                </template>
              </div>
            </div>
          </div>
        </div>
      </template>
    </nav>

    <!-- Collapsed navigation: scrollable icon rail with teleported tooltips & flyouts -->
    <nav
      v-show="collapsed"
      class="sidebar__nav sidebar__nav--collapsed"
      :aria-label="t('nav.mainNavAria')"
      @scroll="hideTooltip"
    >
      <template v-for="(section, idx) in sections" :key="section.key">
        <div
          v-if="showDividerBefore(section, idx)"
          class="sidebar__rail-divider"
          role="separator"
        ></div>

        <div v-if="!section.collapsible" class="sidebar__section sidebar__section--icons" :data-nav-section="section.key">
          <RouterLink
            v-for="item in section.items"
            :key="item.key"
            :to="item.to"
            class="sidebar__nav-icon"
            :class="{ 'sidebar__nav-icon--active': isActive(item) }"
            :aria-label="item.label"
            :aria-current="isActive(item) ? 'page' : undefined"
            @mouseenter="showTooltip($event, item.label)"
            @mouseleave="hideTooltip"
            @focus="showTooltip($event, item.label)"
            @blur="hideTooltip"
          >
            <NavIcon :name="item.icon" />
          </RouterLink>
        </div>

        <div
          v-else
          class="sidebar__nav-icon-wrap"
          :class="{ 'sidebar__nav-icon-wrap--pinned': pinnedGroup === section.key }"
        >
          <button
            :ref="(el) => setPinTrigger(section.key, el)"
            type="button"
            class="sidebar__nav-icon"
            :class="{ 'sidebar__nav-icon--active': isSectionActive(section) }"
            :aria-label="section.label"
            aria-haspopup="menu"
            :aria-expanded="openFlyoutKey === section.key ? 'true' : 'false'"
            :aria-controls="`sidebar-popup-${section.key}`"
            :data-nav-group="section.key"
            @click="togglePinnedGroup(section.key)"
            @mouseenter="openHoverGroup(section.key)"
            @mouseleave="scheduleCloseHover"
            @keydown.arrow-down.prevent="openAndFocusFlyout(section.key, 'first')"
            @keydown.arrow-right.prevent="openAndFocusFlyout(section.key, 'first')"
            @keydown.escape.prevent="closeFlyout(true)"
          >
            <NavIcon :name="section.icon || 'advanced'" />
          </button>
        </div>
      </template>
    </nav>

    <SidebarFlyout
      ref="flyoutRef"
      :open="Boolean(collapsed && activeFlyoutSection)"
      :pinned="Boolean(pinnedGroup)"
      :section="activeFlyoutSection"
      :anchor-el="activeFlyoutAnchor"
      :is-item-active="isActive"
      @mouseenter="cancelCloseHover"
      @mouseleave="scheduleCloseHover"
      @close="closeFlyout"
    />

    <Teleport to="body">
      <div
        v-if="collapsed && railTip"
        class="sidebar-rail-tip"
        :style="{ top: `${railTip.top}px`, left: `${railTip.left}px` }"
        role="tooltip"
      >
        {{ railTip.label }}
      </div>
    </Teleport>

    <div class="sidebar__footer">
      <template v-for="item in footerItems" :key="item.key">
        <RouterLink
          v-if="!collapsed"
          :to="item.to"
          class="sidebar__nav-item"
          :class="{ 'sidebar__nav-item--active': isActive(item) }"
          :aria-current="isActive(item) ? 'page' : undefined"
        >
          <NavIcon :name="item.icon" />
          <span class="sidebar__nav-label">{{ item.label }}</span>
        </RouterLink>
        <RouterLink
          v-else
          :to="item.to"
          class="sidebar__nav-icon"
          :class="{ 'sidebar__nav-icon--active': isActive(item) }"
          :aria-label="item.label"
          :aria-current="isActive(item) ? 'page' : undefined"
          @mouseenter="showTooltip($event, item.label)"
          @mouseleave="hideTooltip"
          @focus="showTooltip($event, item.label)"
          @blur="hideTooltip"
        >
          <NavIcon :name="item.icon" />
        </RouterLink>
      </template>
      <button
        class="sidebar__collapse-btn"
        type="button"
        :aria-label="collapsed ? t('nav.expandSidebar') : t('nav.collapseSidebar')"
        :aria-pressed="collapsed ? 'true' : 'false'"
        :title="collapsed ? undefined : t('nav.collapseSidebar')"
        @click="toggleCollapse"
        @mouseenter="collapsed && showTooltip($event, t('nav.expandSidebar'))"
        @mouseleave="hideTooltip"
        @focus="collapsed && showTooltip($event, t('nav.expandSidebar'))"
        @blur="hideTooltip"
      >
        <span class="i-ph-sidebar-simple sidebar__collapse-icon" aria-hidden="true"></span>
        <span v-show="!collapsed">{{ t('nav.collapseSidebarLabel') }}</span>
      </button>
    </div>
  </aside>
</template>

<script setup>
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { useAccessControl } from '../../context/useAccessControl'
import BrandMark from '../base/BrandMark.vue'
import NavIcon from './NavIcon.vue'
import SidebarFlyout from './SidebarFlyout.vue'
import { usePluginUIRoutes } from '../../hooks/usePluginUIRoutes'
import { BRAND_NAME } from '../../constants/brand'
import { useI18n } from '../../i18n'
import {
  ADVANCED_GROUP_KEY,
  COLLAPSIBLE_GROUP_KEYS,
  PLUGINS_GROUP_KEY,
  buildNavFooter,
  buildNavSections,
  isNavItemActive,
  isNavSectionActive
} from './navigation'

const MAX_INLINE_PLUGIN_APPS = 5
const HOVER_CLOSE_DELAY_MS = 120

const { refreshActor } = useAccessControl()
const { t } = useI18n()
const route = useRoute()
const { routes: pluginUIRoutes } = usePluginUIRoutes()

const sections = computed(() => buildNavSections(t, pluginUIRoutes.value || []))
const footerItems = computed(() => buildNavFooter(t))

// Collapsible groups: Plugins and Advanced. Both start collapsed on a first
// visit so the sidebar stays calm regardless of installed plugin count; manual
// toggles persist in localStorage. Unknown/legacy keys are ignored.
const COLLAPSED_GROUPS_KEY = 'sidebar_collapsed_groups'
const DEFAULT_COLLAPSED = [PLUGINS_GROUP_KEY, ADVANCED_GROUP_KEY]

function loadCollapsedGroups() {
  try {
    const raw = localStorage.getItem(COLLAPSED_GROUPS_KEY)
    if (raw === null) return new Set(DEFAULT_COLLAPSED)
    const parsed = JSON.parse(raw)
    if (!Array.isArray(parsed)) return new Set(DEFAULT_COLLAPSED)
    return new Set(parsed.filter((key) => COLLAPSIBLE_GROUP_KEYS.includes(key)))
  } catch {
    return new Set(DEFAULT_COLLAPSED)
  }
}

const collapsedGroups = ref(loadCollapsedGroups())
const collapsed = ref(localStorage.getItem('sidebar_collapsed') === 'true')
const showAllPluginApps = ref(false)
const pinnedGroup = ref(null)
const hoveredGroup = ref(null)
const railTip = ref(null)
const flyoutRef = ref(null)
const pinTriggers = new Map()
let hoverCloseTimer = null

const openFlyoutKey = computed(() => pinnedGroup.value || hoveredGroup.value)
const activeFlyoutSection = computed(() => {
  if (!openFlyoutKey.value) return null
  return sections.value.find((section) => section.collapsible && section.key === openFlyoutKey.value) || null
})
const activeFlyoutAnchor = computed(() => {
  if (!openFlyoutKey.value) return null
  return pinTriggers.get(openFlyoutKey.value) || null
})

function setPinTrigger(key, el) {
  if (el) pinTriggers.set(key, el)
  else pinTriggers.delete(key)
}

function showDividerBefore(section, idx) {
  if (idx === 0) return false
  const prev = sections.value[idx - 1]
  // Separate primary -> observe -> collapsible groups; keep collapsible groups together.
  if (section.collapsible && prev?.collapsible) return false
  return true
}

function visiblePluginApps(apps) {
  if (!Array.isArray(apps)) return []
  if (showAllPluginApps.value || apps.length <= MAX_INLINE_PLUGIN_APPS) return apps
  return apps.slice(0, MAX_INLINE_PLUGIN_APPS)
}

function isActive(item) {
  return isNavItemActive(item, route)
}

function isSectionActive(section) {
  return isNavSectionActive(section, route)
}

function ariaLabel(item) {
  if (!item.title) return undefined
  return t('shell.nav.withHint', { label: item.label, hint: item.title })
}

function isGroupOpen(key) {
  return !collapsedGroups.value.has(key)
}

function saveGroups() {
  localStorage.setItem(COLLAPSED_GROUPS_KEY, JSON.stringify([...collapsedGroups.value]))
}

function toggleGroup(key) {
  const next = new Set(collapsedGroups.value)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  collapsedGroups.value = next
  saveGroups()
}

function cancelCloseHover() {
  if (hoverCloseTimer !== null) {
    clearTimeout(hoverCloseTimer)
    hoverCloseTimer = null
  }
}

function openHoverGroup(key) {
  cancelCloseHover()
  hideTooltip()
  if (pinnedGroup.value && pinnedGroup.value !== key) {
    pinnedGroup.value = null
  }
  hoveredGroup.value = key
}

function scheduleCloseHover() {
  if (pinnedGroup.value) return
  cancelCloseHover()
  hoverCloseTimer = setTimeout(() => {
    hoverCloseTimer = null
    hoveredGroup.value = null
  }, HOVER_CLOSE_DELAY_MS)
}

function togglePinnedGroup(key) {
  cancelCloseHover()
  hideTooltip()
  if (pinnedGroup.value === key) {
    pinnedGroup.value = null
    hoveredGroup.value = null
  } else {
    pinnedGroup.value = key
    hoveredGroup.value = null
  }
}

async function openAndFocusFlyout(key, mode = 'first') {
  cancelCloseHover()
  hideTooltip()
  pinnedGroup.value = key
  hoveredGroup.value = null
  await nextTick()
  flyoutRef.value?.focusItem?.(mode)
}

function closeFlyout(restoreFocus = false) {
  cancelCloseHover()
  const key = pinnedGroup.value || hoveredGroup.value
  pinnedGroup.value = null
  hoveredGroup.value = null
  if (restoreFocus && key) {
    pinTriggers.get(key)?.focus?.()
  }
}

function showTooltip(event, label) {
  if (!collapsed.value || !label) return
  const target = event?.currentTarget
  if (!target?.getBoundingClientRect) return
  const rect = target.getBoundingClientRect()
  railTip.value = {
    label,
    top: Math.round(rect.top + rect.height / 2),
    left: Math.round(rect.right + 10)
  }
}

function hideTooltip() {
  railTip.value = null
}

function toggleCollapse() {
  collapsed.value = !collapsed.value
  closeFlyout(false)
  hideTooltip()
  localStorage.setItem('sidebar_collapsed', String(collapsed.value))
}

// The group holding the current page is shown expanded (not persisted).
function openActiveGroups() {
  const next = new Set(collapsedGroups.value)
  let changed = false
  for (const section of sections.value) {
    if (section.collapsible && next.has(section.key) && isSectionActive(section)) {
      next.delete(section.key)
      changed = true
    }
  }
  if (changed) collapsedGroups.value = next
}

onMounted(() => {
  refreshActor().catch(() => undefined)
})

onUnmounted(() => {
  cancelCloseHover()
})

watch(() => [route.name, route.path], openActiveGroups, { immediate: true })
watch(() => route.path, () => {
  closeFlyout(false)
  hideTooltip()
})
</script>

<style scoped>
.sidebar {
  --nav-hover-bg: color-mix(in srgb, var(--color-text-primary) 5.5%, transparent);
  --nav-selected-bg: var(--color-nav-selected);
  --nav-rail-line: var(--color-border-default);

  position: relative;
  z-index: var(--z-sticky);
  width: var(--sidebar-width);
  display: flex;
  flex-direction: column;
  background: var(--color-bg-sidebar);
  border-right: 1px solid var(--color-border-default);
  flex-shrink: 0;
  overflow: hidden;
  transition: width var(--duration-normal) var(--ease-default);
}

.sidebar--collapsed {
  width: var(--sidebar-width-collapsed);
}

/* ---------- Brand ---------- */
.sidebar__header {
  display: flex;
  align-items: center;
  height: var(--header-height);
  padding: 0 var(--space-4);
  flex-shrink: 0;
  box-sizing: border-box;
}

.sidebar--collapsed .sidebar__header {
  justify-content: center;
  padding: 0;
}

.sidebar__brand-link {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  min-width: 0;
  padding: var(--space-1) var(--space-1-5);
  margin-left: calc(-1 * var(--space-1-5));
  color: var(--color-text-primary);
  text-decoration: none;
  border-radius: var(--radius-control);
  transition: background var(--duration-fast) var(--ease-default);
}

.sidebar__brand-link:hover {
  background: var(--nav-hover-bg);
}

.sidebar--collapsed .sidebar__brand-link {
  margin-left: 0;
  padding: var(--space-1);
}

.sidebar__logo {
  display: flex;
  width: 28px;
  height: 28px;
  border-radius: var(--radius-sm);
  background: var(--color-brand-bg);
  color: var(--color-brand-ink);
  flex-shrink: 0;
}

.sidebar__brand-text {
  display: grid;
  min-width: 0;
  line-height: 1.2;
}

.sidebar__brand {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  letter-spacing: -0.01em;
  white-space: nowrap;
}

.sidebar__brand-sub {
  font-size: var(--text-2xs);
  color: var(--color-text-tertiary);
  white-space: nowrap;
}

/* ---------- Expanded nav ---------- */
.sidebar__nav {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
  padding: var(--space-2) var(--space-3) var(--space-4);
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.sidebar__divider {
  height: 1px;
  margin: var(--space-2) var(--space-2);
  background: var(--color-border-subtle);
  flex-shrink: 0;
}

.sidebar__section {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.sidebar__nav-item {
  position: relative;
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  min-height: 2.125rem;
  padding: 0 var(--space-2-5);
  border-radius: var(--radius-sm);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  text-decoration: none;
  transition:
    background var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.sidebar__nav-item:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.sidebar__nav-item :deep(.nav-icon-glyph) {
  color: var(--color-text-tertiary);
  transition: color var(--duration-fast) var(--ease-default);
}

.sidebar__nav-label {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sidebar__nav-item:hover {
  background: var(--nav-hover-bg);
  color: var(--color-text-primary);
}

.sidebar__nav-item:hover :deep(.nav-icon-glyph) {
  color: var(--color-text-secondary);
}

/* Flat selection: neutral fill plus a crisp 2px accent indicator */
.sidebar__nav-item--active,
.sidebar__nav-item--active:hover {
  background: var(--nav-selected-bg);
  color: var(--color-text-primary);
}

.sidebar__nav-item--active::before {
  content: '';
  position: absolute;
  left: 0;
  top: 0.4375rem;
  bottom: 0.4375rem;
  width: 2px;
  border-radius: var(--radius-full);
  background: var(--color-nav-indicator);
}

.sidebar__nav-item--active :deep(.nav-icon-glyph),
.sidebar__nav-item--active:hover :deep(.nav-icon-glyph) {
  color: var(--color-primary);
}

/* ---------- Collapsible L1 groups & indented L2 tree ---------- */
.nav-group {
  display: flex;
  flex-direction: column;
}

.nav-group__header {
  position: relative;
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  width: 100%;
  min-height: 2.125rem;
  padding: 0 var(--space-2-5);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  cursor: pointer;
  text-align: left;
  transition:
    background var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.nav-group__header :deep(.nav-icon-glyph) {
  color: var(--color-text-tertiary);
  transition: color var(--duration-fast) var(--ease-default);
}

.nav-group__header:hover {
  background: var(--nav-hover-bg);
  color: var(--color-text-primary);
}

.nav-group__header:hover :deep(.nav-icon-glyph) {
  color: var(--color-text-secondary);
}

.nav-group__header:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.nav-group__header--active {
  color: var(--color-text-primary);
}

.nav-group__header--active :deep(.nav-icon-glyph) {
  color: var(--color-primary);
}

.nav-group__header--active-collapsed,
.nav-group__header--active-collapsed:hover {
  background: var(--nav-selected-bg);
  color: var(--color-text-primary);
}

.nav-group__header--active-collapsed::before {
  content: '';
  position: absolute;
  left: 0;
  top: 0.4375rem;
  bottom: 0.4375rem;
  width: 2px;
  border-radius: var(--radius-full);
  background: var(--color-nav-indicator);
}

.nav-group__label {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.nav-group__badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 1.25rem;
  height: 1.125rem;
  padding: 0 var(--space-1-5);
  border-radius: var(--radius-pill);
  background: var(--nav-hover-bg);
  color: var(--color-text-muted);
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
  font-variant-numeric: tabular-nums;
  flex-shrink: 0;
}

.nav-group__active-dot {
  width: 5px;
  height: 5px;
  border-radius: var(--radius-full);
  background: var(--color-primary);
  flex-shrink: 0;
}

.nav-group__chevron {
  width: 0.875rem;
  height: 0.875rem;
  color: var(--color-text-muted);
  flex-shrink: 0;
  transform: rotate(-90deg);
  transition: transform var(--duration-normal) var(--ease-default);
}

.nav-group__chevron--open {
  transform: rotate(0deg);
}

/* Smooth grid collapse; hidden state removes links from visual & tab flow */
.nav-group__collapse {
  display: grid;
  grid-template-rows: 0fr;
  opacity: 0;
  visibility: hidden;
  transition:
    grid-template-rows var(--duration-normal) var(--ease-default),
    opacity var(--duration-fast) var(--ease-default),
    visibility var(--duration-normal) var(--ease-default);
}

.nav-group__collapse--open {
  grid-template-rows: 1fr;
  opacity: 1;
  visibility: visible;
}

.nav-group__collapse-inner {
  overflow: hidden;
  min-height: 0;
}

/* Tree guide rail dropped directly from the parent icon's horizontal center (10px + 9px = 19px) */
.nav-group__children {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin: 2px 0 var(--space-1-5) calc(var(--space-2-5) + 0.5625rem);
  padding-left: var(--space-2-5);
  border-left: 1px solid var(--nav-rail-line);
}

.sidebar__nav-item--child {
  min-height: 1.875rem;
  padding: 0 var(--space-2-5);
  font-size: var(--text-sm);
  font-weight: var(--font-normal);
  color: var(--color-text-secondary);
}

.sidebar__nav-item--child.sidebar__nav-item--active {
  font-weight: var(--font-medium);
}

/* Active L2 indicator lights up right on the vertical tree rail */
.sidebar__nav-item--child.sidebar__nav-item--active::before {
  left: calc(-1 * var(--space-2-5) - 1.5px);
  top: 0.375rem;
  bottom: 0.375rem;
}

.nav-group__subdivider {
  height: 1px;
  margin: var(--space-1-5) var(--space-2) var(--space-1);
  background: var(--color-border-subtle);
}

.nav-group__sublabel {
  display: flex;
  align-items: center;
  padding: var(--space-0-5) var(--space-2-5);
  color: var(--color-text-muted);
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
  letter-spacing: 0.01em;
}

.sidebar__nav-item--app {
  min-height: 1.75rem;
  gap: var(--space-1-5);
  color: var(--color-text-secondary);
}

.sidebar__nav-ext {
  width: 0.75rem;
  height: 0.75rem;
  flex-shrink: 0;
  color: var(--color-text-muted);
  opacity: 0.45;
  transition:
    opacity var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default),
    transform var(--duration-fast) var(--ease-default);
}

.sidebar__nav-item--app:hover .sidebar__nav-ext,
.sidebar__nav-item--app:focus-visible .sidebar__nav-ext {
  opacity: 0.95;
  color: var(--color-text-secondary);
  transform: translate(1px, -1px);
}

.nav-group__more-btn {
  display: flex;
  align-items: center;
  width: 100%;
  min-height: 1.75rem;
  padding: 0 var(--space-2-5);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-muted);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  text-align: left;
  cursor: pointer;
  transition:
    background var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.nav-group__more-btn:hover {
  background: var(--nav-hover-bg);
  color: var(--color-text-primary);
}

.nav-group__more-btn:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

/* ---------- Collapsed icon rail ---------- */
.sidebar__nav--collapsed {
  align-items: center;
  padding: var(--space-2) 0;
  gap: var(--space-1);
  overflow-y: auto;
  overflow-x: hidden;
}

.sidebar__rail-divider {
  width: 1.5rem;
  height: 1px;
  margin: var(--space-1-5) 0;
  background: var(--color-border-subtle);
  flex-shrink: 0;
}

.sidebar__section--icons {
  align-items: center;
  gap: var(--space-1);
}

.sidebar__nav-icon-wrap {
  position: relative;
}

.sidebar__nav-icon {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 36px;
  height: 36px;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-tertiary);
  cursor: pointer;
  text-decoration: none;
  transition:
    background var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.sidebar__nav-icon:hover {
  background: var(--nav-hover-bg);
  color: var(--color-text-primary);
}

.sidebar__nav-icon:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.sidebar__nav-icon--active,
.sidebar__nav-icon--active:hover {
  background: var(--nav-selected-bg);
  color: var(--color-primary);
}

.sidebar__nav-icon--active::before {
  content: '';
  position: absolute;
  left: 0;
  top: 0.4375rem;
  bottom: 0.4375rem;
  width: 2px;
  border-radius: var(--radius-full);
  background: var(--color-nav-indicator);
}

/* ---------- Footer ---------- */
.sidebar__footer {
  display: flex;
  flex-direction: column;
  gap: 2px;
  flex-shrink: 0;
  padding: var(--space-2) var(--space-3) var(--space-3);
  border-top: 1px solid var(--color-border-default);
}

.sidebar--collapsed .sidebar__footer {
  align-items: center;
  padding-inline: 0;
}

.sidebar__collapse-btn {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  width: 100%;
  min-height: 2rem;
  padding: 0 var(--space-2-5);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-tertiary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
  transition:
    background var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.sidebar__collapse-icon {
  width: 1.125rem;
  height: 1.125rem;
  flex-shrink: 0;
}

.sidebar--collapsed .sidebar__collapse-btn {
  width: 36px;
  height: 36px;
  justify-content: center;
  padding: 0;
}

.sidebar__collapse-btn:hover {
  background: var(--nav-hover-bg);
  color: var(--color-text-primary);
}

.sidebar__collapse-btn:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}
</style>

<style>
.sidebar-rail-tip {
  position: fixed;
  z-index: var(--z-tooltip);
  transform: translateY(-50%);
  padding: var(--space-1) var(--space-2-5);
  border-radius: var(--radius-control);
  background: var(--color-text-primary);
  color: var(--color-bg-surface);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  white-space: nowrap;
  pointer-events: none;
  box-shadow: var(--shadow-md);
}
</style>
