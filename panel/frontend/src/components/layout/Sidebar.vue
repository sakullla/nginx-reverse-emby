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
      <template v-for="section in sections" :key="section.key">
        <div v-if="!section.collapsible" class="sidebar__section" :data-nav-section="section.key">
          <template v-for="item in section.items" :key="item.key">
            <a
              v-if="item.href"
              :href="item.href"
              class="sidebar__nav-item"
              :title="item.title || item.label"
            >
              <NavIcon :name="item.icon" />
              <span class="sidebar__nav-label">{{ item.label }}</span>
            </a>
            <RouterLink
              v-else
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
          </template>
        </div>

        <div v-else class="nav-group" :data-nav-section="section.key">
          <button
            type="button"
            class="nav-group__header"
            :class="{ 'nav-group__header--active': isSectionActive(section) }"
            :aria-expanded="isGroupOpen(section.key) ? 'true' : 'false'"
            :aria-controls="`sidebar-group-${section.key}`"
            @click="toggleGroup(section.key)"
          >
            <span class="nav-group__label">{{ section.label }}</span>
            <span class="nav-group__chevron i-ph-caret-down" :class="{ 'nav-group__chevron--open': isGroupOpen(section.key) }" aria-hidden="true"></span>
          </button>
          <div v-show="isGroupOpen(section.key)" :id="`sidebar-group-${section.key}`" class="nav-group__children">
            <template v-for="item in section.items" :key="item.key">
              <a
                v-if="item.href"
                :href="item.href"
                class="sidebar__nav-item sidebar__nav-item--child"
                :title="item.title || item.label"
              >
                <NavIcon :name="item.icon" />
                <span class="sidebar__nav-label">{{ item.label }}</span>
              </a>
              <RouterLink
                v-else
                :to="item.to"
                class="sidebar__nav-item sidebar__nav-item--child"
                :class="{ 'sidebar__nav-item--active': isActive(item) }"
                :title="item.title || undefined"
                :aria-label="ariaLabel(item)"
                :aria-current="isActive(item) ? 'page' : undefined"
              >
                <NavIcon :name="item.icon" />
                <span class="sidebar__nav-label">{{ item.label }}</span>
              </RouterLink>
            </template>
          </div>
        </div>
      </template>
    </nav>

    <!-- Collapsed navigation: icons with hover labels; Advanced opens a popup -->
    <nav v-show="collapsed" class="sidebar__nav sidebar__nav--collapsed" :aria-label="t('nav.mainNavAria')">
      <template v-for="section in sections" :key="section.key">
        <div v-if="!section.collapsible" class="sidebar__section sidebar__section--icons" :data-nav-section="section.key">
          <template v-for="item in section.items" :key="item.key">
            <a
              v-if="item.href"
              :href="item.href"
              class="sidebar__nav-icon"
              :aria-label="item.label"
            >
              <NavIcon :name="item.icon" />
              <span class="sidebar__icon-tip" aria-hidden="true">{{ item.label }}</span>
            </a>
            <RouterLink
              v-else
              :to="item.to"
              class="sidebar__nav-icon"
              :class="{ 'sidebar__nav-icon--active': isActive(item) }"
              :aria-label="item.label"
              :aria-current="isActive(item) ? 'page' : undefined"
            >
              <NavIcon :name="item.icon" />
              <span class="sidebar__icon-tip" aria-hidden="true">{{ item.label }}</span>
            </RouterLink>
          </template>
        </div>

        <div
          v-else
          class="sidebar__nav-icon-wrap"
          :class="{ 'sidebar__nav-icon-wrap--pinned': pinnedGroup === section.key }"
          @keydown.escape="releasePinned"
        >
          <button
            :ref="(el) => setPinTrigger(section.key, el)"
            type="button"
            class="sidebar__nav-icon"
            :class="{ 'sidebar__nav-icon--active': isSectionActive(section) }"
            :aria-label="section.label"
            :aria-expanded="pinnedGroup === section.key ? 'true' : 'false'"
            :aria-controls="`sidebar-popup-${section.key}`"
            :data-nav-group="section.key"
            @click="togglePinnedGroup(section.key)"
          >
            <NavIcon :name="section.icon || 'advanced'" />
          </button>
          <div :id="`sidebar-popup-${section.key}`" class="sidebar__hover-popup">
            <div class="sidebar__hover-popup__title" aria-hidden="true">{{ section.label }}</div>
            <template v-for="item in section.items" :key="item.key">
              <a
                v-if="item.href"
                :href="item.href"
                class="sidebar__hover-popup__item"
              >
                <NavIcon :name="item.icon" />
                <span>{{ item.label }}</span>
              </a>
              <RouterLink
                v-else
                :to="item.to"
                class="sidebar__hover-popup__item"
                :class="{ 'sidebar__hover-popup__item--active': isActive(item) }"
                :aria-current="isActive(item) ? 'page' : undefined"
              >
                <NavIcon :name="item.icon" />
                <span>{{ item.label }}</span>
              </RouterLink>
            </template>
          </div>
        </div>
      </template>
    </nav>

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
        >
          <NavIcon :name="item.icon" />
          <span class="sidebar__icon-tip" aria-hidden="true">{{ item.label }}</span>
        </RouterLink>
      </template>
      <button
        class="sidebar__collapse-btn"
        type="button"
        :aria-label="collapsed ? t('nav.expandSidebar') : t('nav.collapseSidebar')"
        :aria-pressed="collapsed ? 'true' : 'false'"
        :title="collapsed ? t('nav.expandSidebar') : t('nav.collapseSidebar')"
        @click="toggleCollapse"
      >
        <span class="i-ph-sidebar-simple sidebar__collapse-icon" aria-hidden="true"></span>
        <span v-show="!collapsed">{{ t('nav.collapseSidebarLabel') }}</span>
      </button>
    </div>
  </aside>
</template>

<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { useAccessControl } from '../../context/useAccessControl'
import BrandMark from '../base/BrandMark.vue'
import NavIcon from './NavIcon.vue'
import { usePluginUIRoutes } from '../../hooks/usePluginUIRoutes'
import { BRAND_NAME } from '../../constants/brand'
import { useI18n } from '../../i18n'
import {
  ADVANCED_GROUP_KEY,
  COLLAPSIBLE_GROUP_KEYS,
  buildNavFooter,
  buildNavSections,
  isNavItemActive,
  isNavSectionActive
} from './navigation'

const { refreshActor } = useAccessControl()
const { t } = useI18n()
const route = useRoute()
const { routes: pluginUIRoutes } = usePluginUIRoutes()

const sections = computed(() => buildNavSections(t, pluginUIRoutes.value || []))
const footerItems = computed(() => buildNavFooter(t))

// Collapsible groups: Plugin apps and Advanced. Advanced starts collapsed on
// a first visit, Plugin apps starts open; manual toggles persist in
// localStorage. Unknown (legacy) keys are ignored.
const COLLAPSED_GROUPS_KEY = 'sidebar_collapsed_groups'
const DEFAULT_COLLAPSED = [ADVANCED_GROUP_KEY]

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
const pinnedGroup = ref(null)
const pinTriggers = new Map()

function setPinTrigger(key, el) {
  if (el) pinTriggers.set(key, el)
  else pinTriggers.delete(key)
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

function togglePinnedGroup(key) {
  pinnedGroup.value = pinnedGroup.value === key ? null : key
}

function releasePinned() {
  if (!pinnedGroup.value) return
  const trigger = pinTriggers.get(pinnedGroup.value)
  pinnedGroup.value = null
  trigger?.focus?.()
}

function toggleCollapse() {
  collapsed.value = !collapsed.value
  pinnedGroup.value = null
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
watch(() => [route.name, route.path], openActiveGroups, { immediate: true })
watch(() => route.path, () => { pinnedGroup.value = null })
</script>

<style scoped>
.sidebar {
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
  overflow: visible;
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
  background: var(--color-bg-hover);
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
  padding: var(--space-2) var(--space-3) var(--space-4);
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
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
  min-height: 2rem;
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
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sidebar__nav-item:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.sidebar__nav-item:hover :deep(.nav-icon-glyph) {
  color: var(--color-text-secondary);
}

/* Flat selection: a neutral fill plus a thin accent indicator */
.sidebar__nav-item--active,
.sidebar__nav-item--active:hover {
  background: var(--color-nav-selected);
  color: var(--color-text-primary);
}

.sidebar__nav-item--active::before {
  content: '';
  position: absolute;
  left: 0;
  top: 0.5rem;
  bottom: 0.5rem;
  width: 2px;
  border-radius: var(--radius-full);
  background: var(--color-nav-indicator);
}

.sidebar__nav-item--active :deep(.nav-icon-glyph),
.sidebar__nav-item--active:hover :deep(.nav-icon-glyph) {
  color: var(--color-primary);
}

/* Advanced: the only collapsible group */
.nav-group {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.nav-group__header {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  width: 100%;
  min-height: 1.75rem;
  padding: 0 var(--space-2-5);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-tertiary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  cursor: pointer;
  text-align: left;
  transition: background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.nav-group__label {
  flex: 1;
}

.nav-group__header:hover,
.nav-group__header--active {
  color: var(--color-text-secondary);
}

.nav-group__header:hover {
  background: var(--color-bg-hover);
}

.nav-group__chevron {
  width: 0.875rem;
  height: 0.875rem;
  flex-shrink: 0;
  transform: rotate(-90deg);
  transition: transform var(--duration-normal) var(--ease-default);
}

.nav-group__chevron--open {
  transform: rotate(0deg);
}

.nav-group__children {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

/* ---------- Collapsed nav ---------- */
.sidebar__nav--collapsed {
  align-items: center;
  padding: var(--space-2) 0;
  gap: var(--space-3);
  overflow: visible;
}

.sidebar__section--icons {
  align-items: center;
  gap: var(--space-1);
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
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.sidebar__nav-icon:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.sidebar__nav-icon--active,
.sidebar__nav-icon--active:hover {
  background: var(--color-nav-selected);
  color: var(--color-primary);
}

/* Label bubble so collapsed icons stay discoverable on hover and focus */
.sidebar__icon-tip {
  position: absolute;
  left: calc(100% + var(--space-2));
  top: 50%;
  z-index: var(--z-tooltip);
  padding: var(--space-1) var(--space-2-5);
  border-radius: var(--radius-control);
  background: var(--color-text-primary);
  color: var(--color-bg-surface);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  white-space: nowrap;
  pointer-events: none;
  opacity: 0;
  transform: translate(-4px, -50%);
  transition: opacity var(--duration-fast) var(--ease-default), transform var(--duration-fast) var(--ease-default);
}

.sidebar__nav-icon:hover .sidebar__icon-tip,
.sidebar__nav-icon:focus-visible .sidebar__icon-tip {
  opacity: 1;
  transform: translate(0, -50%);
}

.sidebar__nav-icon-wrap {
  position: relative;
}

.sidebar__hover-popup {
  position: absolute;
  left: calc(100% + var(--space-2));
  top: 0;
  z-index: var(--z-popover);
  min-width: 12rem;
  padding: var(--space-1-5);
  border: 0;
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface-raised);
  box-shadow: var(--shadow-popover, var(--shadow-lg));
  opacity: 0;
  visibility: hidden;
  transform: translateX(-4px);
  transition: opacity var(--duration-fast) var(--ease-default), transform var(--duration-fast) var(--ease-default), visibility var(--duration-fast);
}

/* Invisible bridge so the pointer can travel from icon to popup */
.sidebar__hover-popup::before {
  content: '';
  position: absolute;
  top: 0;
  bottom: 0;
  left: calc(-1 * var(--space-2) - 2px);
  width: calc(var(--space-2) + 2px);
}

.sidebar__nav-icon-wrap:hover .sidebar__hover-popup,
.sidebar__nav-icon-wrap:focus-within .sidebar__hover-popup,
.sidebar__nav-icon-wrap--pinned .sidebar__hover-popup {
  opacity: 1;
  visibility: visible;
  transform: translateX(0);
}

.sidebar__hover-popup__title {
  padding: var(--space-1) var(--space-2-5) var(--space-1-5);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
}

.sidebar__hover-popup__item {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-height: 2rem;
  padding: 0 var(--space-2-5);
  border-radius: var(--radius-sm);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  text-decoration: none;
  white-space: nowrap;
  transition: background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.sidebar__hover-popup__item :deep(.nav-icon-glyph) {
  color: var(--color-text-tertiary);
}

.sidebar__hover-popup__item:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.sidebar__hover-popup__item--active {
  background: var(--color-nav-selected);
  color: var(--color-text-primary);
}

.sidebar__hover-popup__item--active :deep(.nav-icon-glyph) {
  color: var(--color-primary);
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
  transition: background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.sidebar__collapse-icon {
  width: 1.125rem;
  height: 1.125rem;
  flex-shrink: 0;
}

.sidebar--collapsed .sidebar__collapse-btn {
  width: 36px;
  justify-content: center;
  padding: 0;
}

.sidebar__collapse-btn:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}
</style>
