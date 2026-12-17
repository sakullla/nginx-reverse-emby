<template>
  <aside class="sidebar" :class="{ 'sidebar--collapsed': collapsed }">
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
    <nav class="sidebar__nav" v-show="!collapsed" :aria-label="t('nav.mainNavAria')">
      <template v-for="item in navItems" :key="item.key || item.to">
        <!-- Single item -->
        <RouterLink v-if="item.type === 'item'" :to="item.to" class="sidebar__nav-item" :class="getItemActiveClass(item)" :aria-current="isItemActive(item) ? 'page' : undefined">
          <component :is="item.icon" />
          <span>{{ item.label }}</span>
        </RouterLink>

        <!-- Group item -->
        <div v-else class="nav-group">
          <button type="button" class="nav-group__header" :class="{ 'nav-group__header--active': isGroupActive(item) }" :aria-expanded="isGroupOpen(item.key) ? 'true' : 'false'" @click="toggleGroup(item.key)">
            <component :is="item.icon" />
            <span>{{ item.label }}</span>
            <svg class="nav-group__chevron" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" :class="{ 'nav-group__chevron--open': isGroupOpen(item.key) }">
              <polyline points="6 9 12 15 18 9"/>
            </svg>
          </button>
          <Transition name="nav-group">
            <div v-show="isGroupOpen(item.key)" class="nav-group__children">
              <template v-for="child in item.children" :key="child.href || child.to">
                <a
                  v-if="child.href"
                  :href="child.href"
                  class="sidebar__nav-item sidebar__nav-item--child"
                  :title="child.title || child.label"
                  :aria-label="navItemAriaLabel(child)"
                >
                  <component :is="child.icon" />
                  <span>{{ child.label }}</span>
                </a>
                <RouterLink
                  v-else
                  :to="child.to"
                  class="sidebar__nav-item sidebar__nav-item--child"
                  :class="{
                    'sidebar__nav-item--child-active': isChildActive(child),
                    'sidebar__nav-item--advanced': child.advanced,
                  }"
                  :title="child.title || child.label"
                  :aria-label="navItemAriaLabel(child)"
                  :aria-current="isChildActive(child) ? 'page' : undefined"
                >
                  <component :is="child.icon" />
                  <span>{{ child.label }}</span>
                  <span v-if="child.advanced" class="sidebar__nav-badge">{{ t('common.advanced') }}</span>
                </RouterLink>
              </template>
            </div>
          </Transition>
        </div>
      </template>
    </nav>

    <!-- Collapsed navigation with hover popup -->
    <nav class="sidebar__nav sidebar__nav--collapsed" v-show="collapsed" :aria-label="t('nav.mainNavAria')">
      <template v-for="item in navItems" :key="item.key || item.to">
        <RouterLink
          v-if="item.type === 'item'"
          :to="item.to"
          class="sidebar__nav-icon"
          :title="item.label"
          :class="{ 'sidebar__nav-icon--active': isItemActive(item) }"
          :aria-current="isItemActive(item) ? 'page' : undefined"
        >
          <component :is="item.icon" />
        </RouterLink>

        <div v-else class="sidebar__nav-icon-wrap" :class="{ 'sidebar__nav-icon-wrap--pinned': pinnedGroup === item.key }" @keydown.escape="pinnedGroup = null">
          <button
            type="button"
            class="sidebar__nav-icon"
            :class="{ 'sidebar__nav-icon--active': isGroupActive(item) }"
            :title="item.label"
            :aria-label="item.label"
            :aria-expanded="pinnedGroup === item.key"
            @click="togglePinnedGroup(item.key)"
          >
            <component :is="item.icon" />
          </button>
          <div class="sidebar__hover-popup">
            <template v-for="child in item.children" :key="child.href || child.to">
              <a
                v-if="child.href"
                :href="child.href"
                class="sidebar__hover-popup__item"
                :title="child.title || child.label"
                :aria-label="navItemAriaLabel(child)"
              >
                <component :is="child.icon" />
                <span>{{ child.label }}</span>
              </a>
              <RouterLink
                v-else
                :to="child.to"
                class="sidebar__hover-popup__item"
                :class="{
                  'sidebar__hover-popup__item--active': isChildActive(child),
                  'sidebar__hover-popup__item--advanced': child.advanced,
                }"
                :title="child.title || child.label"
                :aria-label="navItemAriaLabel(child)"
                :aria-current="isChildActive(child) ? 'page' : undefined"
              >
                <component :is="child.icon" />
                <span>{{ child.label }}</span>
                <span v-if="child.advanced" class="sidebar__nav-badge">{{ t('common.advanced') }}</span>
              </RouterLink>
            </template>
          </div>
        </div>
      </template>
    </nav>

    <div class="sidebar__footer">
      <button class="sidebar__collapse-btn" type="button" @click="toggleCollapse" :aria-label="collapsed ? t('nav.expandSidebar') : t('nav.collapseSidebar')" :title="collapsed ? t('nav.expandSidebar') : t('nav.collapseSidebar')">
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <rect x="3" y="4" width="18" height="16" rx="2.5"/>
          <path d="M9 4v16"/>
          <path v-if="collapsed" d="m13 10 2 2-2 2"/>
          <path v-else d="m15 10-2 2 2 2"/>
        </svg>
        <span v-show="!collapsed">{{ t('nav.collapseSidebarLabel') }}</span>
      </button>
    </div>
  </aside>
</template>

<script setup>
import { ref, computed, h, onMounted, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { useAccessControl } from '../../context/useAccessControl'
import BrandMark from '../base/BrandMark.vue'
import { usePluginUIRoutes } from '../../hooks/usePluginUIRoutes'
import { BRAND_NAME } from '../../constants/brand'
import { useI18n } from '../../i18n'

// --- Icon components ---
const ICON_ATTRS = { width: '16', height: '16', viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', 'stroke-width': '1.8', 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true' }
const makeIcon = (paths) => () => h('svg', ICON_ATTRS, paths.map(d => h('path', { d })))
const makeIconMixed = (els) => () => h('svg', ICON_ATTRS, els.map(e => {
  const attrs = { ...e.attrs }
  if (e.tag === 'path') return h('path', { d: attrs.d, ...attrs })
  if (e.tag === 'line') return h('line', { x1: attrs.x1, y1: attrs.y1, x2: attrs.x2, y2: attrs.y2 })
  if (e.tag === 'circle') return h('circle', { cx: attrs.cx, cy: attrs.cy, r: attrs.r })
  if (e.tag === 'rect') return h('rect', { x: attrs.x, y: attrs.y, width: attrs.width, height: attrs.height, rx: attrs.rx, ry: attrs.ry })
  if (e.tag === 'polyline') return h('polyline', { points: attrs.points })
  return null
}))

const icons = {
  home: makeIconMixed([{ tag: 'path', attrs: { d: 'M3 9l9-7 9 7v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z' } }, { tag: 'polyline', attrs: { points: '9 22 9 12 15 12 15 22' } }]),
  traffic: makeIcon(['M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71', 'M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71']),
  lock: makeIcon(['M3 11h18a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-9a2 2 0 0 1 2-2z', 'M7 11V7a5 5 0 0 1 10 0v4']),
  key: makeIcon(['M21 2l-2 2m-7.61 7.61a5.5 5.5 0 1 1-7.778 7.778 5.5 5.5 0 0 1 7.777-7.777zm0 0L15.5 7.5m0 0l3 3L22 7l-3-3m-3.5 3.5L19 4']),
  relay: makeIcon(['M8 12h8', 'M6 8h12', 'M10 16h4']),
  service: makeIcon(['M4 5h16v5H4z', 'M4 14h16v5H4z']),
  monitor: () => h('svg', ICON_ATTRS, [h('rect', { x: '2', y: '3', width: '20', height: '14', rx: '2' }), h('line', { x1: '8', y1: '21', x2: '16', y2: '21' }), h('line', { x1: '12', y1: '17', x2: '12', y2: '21' })]),
  settings: () => h('svg', ICON_ATTRS, [h('circle', { cx: '12', cy: '12', r: '3' }), h('path', { d: 'M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1 0 2.83 2 2 0 0 1-2.83 0l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83-2.83l.06-.06A1.65 1.65 0 0 0 4.68 15a1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 2.83-2.83l.06.06A1.65 1.65 0 0 0 9 4.68a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z' })]),
  infra: makeIconMixed([{ tag: 'rect', attrs: { x: '2', y: '2', width: '20', height: '8', rx: '2', ry: '2' } }, { tag: 'rect', attrs: { x: '2', y: '14', width: '20', height: '8', rx: '2', ry: '2' } }, { tag: 'line', attrs: { x1: '6', y1: '6', x2: '6.01', y2: '6' } }, { tag: 'line', attrs: { x1: '6', y1: '18', x2: '6.01', y2: '18' } }]),
  globe: makeIconMixed([{ tag: 'circle', attrs: { cx: '12', cy: '12', r: '9' } }, { tag: 'path', attrs: { d: 'M3 12h18' } }, { tag: 'path', attrs: { d: 'M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18' } }]),
  layers: makeIcon(['M12 3 3 8l9 5 9-5-9-5z', 'm3 13 9 5 9-5', 'm3 17.5 9 5 9-5']),
  shield: makeIcon(['M12 3 4.5 6v5.5c0 4.6 3.2 8.4 7.5 9.5 4.3-1.1 7.5-4.9 7.5-9.5V6L12 3z', 'm9 12 2 2 4-4']),
  store: makeIcon(['M4 9V19a1 1 0 0 0 1 1h14a1 1 0 0 0 1-1V9', 'M3 5h18l-1.5 4a2.5 2.5 0 0 1-4.5 0 2.5 2.5 0 0 1-5 0 2.5 2.5 0 0 1-4.5 0L3 5z', 'M10 20v-5h4v5']),
  package: makeIcon(['M21 8 12 3 3 8v8l9 5 9-5V8z', 'm3 8 9 5 9-5', 'M12 13v8']),
  plugin: makeIcon(['M8.5 3a2.5 2.5 0 1 0 5 0H18a2 2 0 0 1 2 2v4.5a2.5 2.5 0 1 1 0 5V19a2 2 0 0 1-2 2h-4.5a2.5 2.5 0 1 0-5 0H4a2 2 0 0 1-2-2v-4.5a2.5 2.5 0 1 0 0-5V5a2 2 0 0 1 2-2z']),
  logs: makeIcon(['M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z', 'M14 2v6h6', 'M8 13h8', 'M8 17h5']),
  bell: makeIcon(['M18 8a6 6 0 0 0-12 0c0 7-3 9-3 9h18s-3-2-3-9', 'M13.73 21a2 2 0 0 1-3.46 0']),
}

const { refreshActor } = useAccessControl()
const { t } = useI18n()
const route = useRoute()

// Everyday groups start open; the Advanced group starts collapsed on initial
// visit to reduce visual noise. Manual toggles persist in localStorage.
const COLLAPSED_GROUPS_KEY = 'sidebar_collapsed_groups'
const DEFAULT_COLLAPSED_GROUPS = ['advanced']

function loadCollapsedGroups() {
  try {
    const raw = localStorage.getItem(COLLAPSED_GROUPS_KEY)
    if (raw === null) return new Set(DEFAULT_COLLAPSED_GROUPS)
    const parsed = JSON.parse(raw)
    return new Set(Array.isArray(parsed) ? parsed.filter((key) => typeof key === 'string') : DEFAULT_COLLAPSED_GROUPS)
  } catch {
    return new Set(DEFAULT_COLLAPSED_GROUPS)
  }
}

function isPathActive(to) {
  return Boolean(to) && (route.path === to || route.path.startsWith(`${to}/`))
}

// --- Nav config: task-oriented information architecture ---
// 概览 · 服务 · 节点 · 证书 · 观测 · 扩展 · 高级 · 设置
const { routes: pluginUIRoutes } = usePluginUIRoutes()

const navItems = computed(() => [
  { type: 'item', key: 'overview', label: t('shell.nav.overview'), to: '/', icon: icons.home, activeMatch: (name) => name === 'dashboard' },
  {
    type: 'item', key: 'services', label: t('shell.nav.services'), to: '/services', icon: icons.service,
    activeMatch: (name) => name === 'services' || name === 'service-create' || name === 'service-detail',
  },
  {
    type: 'item', key: 'nodes', label: t('shell.nav.nodes'), to: '/agents', icon: icons.monitor,
    activeMatch: (name) => name === 'agents' || name === 'agent-detail',
  },
  { type: 'item', key: 'certificates', label: t('shell.nav.certificates'), to: '/certs', icon: icons.shield, activeMatch: (name) => name === 'certs' },
  {
    type: 'group', key: 'observe', label: t('shell.nav.observe'), icon: icons.logs,
    children: [
      { label: t('shell.nav.logs'), to: '/logs', icon: icons.logs, activeMatch: (name) => name === 'logs' },
      { label: t('shell.nav.notifications'), to: '/notifications', icon: icons.bell, activeMatch: (name) => name === 'notifications' },
    ],
  },
  {
    type: 'group', key: 'extend', label: t('shell.nav.extend'), icon: icons.plugin,
    children: [
      {
        label: t('shell.nav.plugins'),
        title: t('nav.installedPluginsTitle'),
        to: '/plugins',
        icon: icons.package,
        activeMatch: (name) => name === 'plugins' || name === 'plugin-detail',
      },
      {
        label: t('shell.nav.marketplace'),
        title: t('nav.marketplaceTitle'),
        to: '/plugins/marketplace',
        icon: icons.store,
        activeMatch: (name) =>
          name === 'plugin-marketplace'
          || name === 'plugin-marketplace-detail'
          || name === 'plugin-repositories',
      },
      ...(pluginUIRoutes.value || []).map((pluginRoute) => ({
        label: pluginRoute.label,
        href: pluginRoute.href,
        id: pluginRoute.id,
        icon: icons.key,
      })),
    ],
  },
  {
    type: 'group', key: 'advanced', label: t('shell.nav.advanced'), icon: icons.infra,
    children: [
      { label: t('shell.nav.relayListeners'), to: '/relay-listeners', icon: icons.relay, activeMatch: (name) => name === 'relay-listeners' },
      { label: t('shell.nav.egressProfiles'), to: '/egress-profiles', icon: icons.globe, activeMatch: (name) => name === 'egress-profiles' },
      { label: t('shell.nav.pki'), to: '/pki', icon: icons.key, activeMatch: (name) => name === 'pki' },
    ],
  },
  { type: 'item', key: 'settings', label: t('shell.nav.settings'), to: '/settings', icon: icons.settings, activeMatch: (name) => name === 'settings' },
])

const collapsed = ref(localStorage.getItem('sidebar_collapsed') === 'true')
const pinnedGroup = ref(null)

function togglePinnedGroup(key) {
  pinnedGroup.value = pinnedGroup.value === key ? null : key
}

const collapsedGroups = ref(loadCollapsedGroups())

function isItemActive(item) { return item.activeMatch ? item.activeMatch(route.name) : isPathActive(item.to) }
function isChildActive(child) { return child.activeMatch ? child.activeMatch(route.name) : isPathActive(child.to) }
function navItemAriaLabel(item) {
  return item.title && item.title !== item.label ? `${item.label}，${item.title}` : item.label
}
function isGroupOpen(key) { return !collapsedGroups.value.has(key) }
function isGroupActive(group) {
  if (group.children.some((child) => isChildActive(child))) return true
  return Boolean(group.activePathPrefix && route.path.startsWith(group.activePathPrefix))
}

function toggleGroup(key) {
  const next = new Set(collapsedGroups.value)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  collapsedGroups.value = next
  saveGroups()
}

function getItemActiveClass(item) {
  return isItemActive(item) ? (item.activeMatch ? 'active' : 'sidebar__nav-item--active') : ''
}

function saveGroups() { localStorage.setItem(COLLAPSED_GROUPS_KEY, JSON.stringify([...collapsedGroups.value])) }

function toggleCollapse() {
  collapsed.value = !collapsed.value
  localStorage.setItem('sidebar_collapsed', String(collapsed.value))
}

// The group holding the current page is always expanded (not persisted).
function openActiveGroups() {
  const next = new Set(collapsedGroups.value)
  let changed = false
  for (const item of navItems.value) {
    if (item.type === 'group' && isGroupActive(item) && next.has(item.key)) {
      next.delete(item.key)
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
watch(() => navItems.value.map((item) => item.key).join(), openActiveGroups)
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
  box-shadow: 1px 0 12px -6px rgb(var(--shadow-color) / var(--shadow-alpha-sm));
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
  padding: 0 var(--space-3-5);
  border-bottom: 1px solid var(--color-border-subtle);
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
  border-radius: var(--radius-md);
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
  width: 30px;
  height: 30px;
  border-radius: var(--radius-md);
  background: var(--color-brand-bg);
  color: var(--color-brand-ink);
  box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.25), var(--shadow-sm);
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
  letter-spacing: -0.02em;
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
  padding: var(--space-3) var(--space-2-5) var(--space-4);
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
  padding: 0 var(--space-2-5) 0 var(--space-3);
  border-radius: var(--radius-md);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  text-decoration: none;
  transition:
    background var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.sidebar__nav-item svg {
  flex-shrink: 0;
  color: var(--color-text-tertiary);
  transition: color var(--duration-fast) var(--ease-default);
}

.sidebar__nav-item span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sidebar__nav-item:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.sidebar__nav-item:hover svg {
  color: var(--color-text-secondary);
}

.sidebar__nav-item.active,
.sidebar__nav-item--active,
.sidebar__nav-item--child-active {
  background: var(--color-nav-selected);
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
  box-shadow: inset 0 0 0 1px var(--color-primary-200);
}

.sidebar__nav-item.active::before,
.sidebar__nav-item--active::before,
.sidebar__nav-item--child-active::before {
  content: '';
  position: absolute;
  left: 0;
  top: 50%;
  transform: translateY(-50%);
  width: 3px;
  height: 18px;
  border-radius: 0 var(--radius-full) var(--radius-full) 0;
  background: var(--color-primary);
}

.sidebar__nav-item.active:hover,
.sidebar__nav-item--active:hover,
.sidebar__nav-item--child-active:hover {
  background: var(--color-nav-selected);
  color: var(--color-text-primary);
}

.sidebar__nav-item.active svg,
.sidebar__nav-item--active svg,
.sidebar__nav-item--child-active svg,
.sidebar__nav-item.active:hover svg,
.sidebar__nav-item--active:hover svg,
.sidebar__nav-item--child-active:hover svg {
  color: var(--color-primary);
}

.sidebar__nav-badge {
  margin-left: auto;
  padding: 0 var(--space-1-5);
  border-radius: var(--radius-xs);
  background: var(--color-bg-active);
  color: var(--color-text-tertiary);
  font-size: var(--text-2xs);
  font-weight: var(--font-medium);
}

.sidebar__nav:not(.sidebar__nav--collapsed) > .sidebar__nav-item:last-child {
  margin-top: var(--space-2);
}

/* Section captions double as collapsible group toggles */
.nav-group {
  display: flex;
  flex-direction: column;
  margin-top: var(--space-2);
  padding-top: var(--space-2);
  border-top: 1px solid var(--color-border-subtle);
}

.nav-group:last-of-type {
  padding-bottom: var(--space-2);
  border-bottom: 1px solid var(--color-border-subtle);
}

.nav-group__header {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  width: 100%;
  min-height: 1.75rem;
  padding: 0 var(--space-2) 0 var(--space-3);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-tertiary);
  font: inherit;
  font-size: var(--text-2xs);
  font-weight: var(--font-semibold);
  letter-spacing: 0.04em;
  cursor: pointer;
  text-align: left;
  transition: background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.nav-group__header > svg:first-child {
  display: none;
}

.nav-group__header span {
  flex: 1;
}

.nav-group__header:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-secondary);
}

.nav-group__header--active {
  color: var(--color-text-secondary);
}

.nav-group__chevron {
  flex-shrink: 0;
  opacity: 0.65;
  transform: rotate(-90deg);
  transition: transform var(--duration-normal) var(--ease-default), opacity var(--duration-fast) var(--ease-default);
}

.nav-group__header:hover .nav-group__chevron,
.nav-group__header:focus-visible .nav-group__chevron,
.nav-group__chevron:not(.nav-group__chevron--open) {
  opacity: 1;
}

.nav-group__chevron--open {
  transform: rotate(0deg);
}

.nav-group__children {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin-top: var(--space-1);
}

.nav-group-enter-active,
.nav-group-leave-active {
  transition: opacity var(--duration-fast) var(--ease-default), transform var(--duration-fast) var(--ease-default);
}

.nav-group-enter-from,
.nav-group-leave-to {
  opacity: 0;
  transform: translateY(-3px);
}

/* ---------- Collapsed nav ---------- */
.sidebar__nav--collapsed {
  align-items: center;
  padding: var(--space-3) 0;
  gap: var(--space-1-5);
  overflow: visible;
}

.sidebar__nav-icon {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 36px;
  height: 36px;
  border: 0;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--color-text-tertiary);
  cursor: pointer;
  transition:
    background var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.sidebar__nav-icon:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.sidebar__nav-icon--active {
  background: var(--color-nav-selected);
  color: var(--color-primary);
  box-shadow: inset 0 0 0 1px var(--color-primary-200);
}

.sidebar__nav-icon--active::before {
  content: '';
  position: absolute;
  left: 0;
  top: 50%;
  transform: translateY(-50%);
  width: 3px;
  height: 18px;
  border-radius: 0 var(--radius-full) var(--radius-full) 0;
  background: var(--color-primary);
}

.sidebar__nav-icon--active:hover {
  background: var(--color-nav-selected);
  color: var(--color-primary);
}

.sidebar__nav-icon-wrap {
  position: relative;
}

.sidebar__hover-popup {
  position: absolute;
  left: calc(100% + var(--space-2));
  top: 0;
  z-index: var(--z-popover);
  min-width: 11.5rem;
  padding: var(--space-1-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface-raised);
  box-shadow: var(--shadow-lg);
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
.sidebar__nav-icon-wrap--pinned .sidebar__hover-popup,
.sidebar__hover-popup:hover {
  opacity: 1;
  visibility: visible;
  transform: translateX(0);
}

.sidebar__hover-popup__item {
  position: relative;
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

.sidebar__hover-popup__item svg {
  color: var(--color-text-tertiary);
}

.sidebar__hover-popup__item:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.sidebar__hover-popup__item--active {
  background: var(--color-nav-selected);
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
}

.sidebar__hover-popup__item--active::before {
  content: '';
  position: absolute;
  left: 0;
  top: 50%;
  transform: translateY(-50%);
  width: 3px;
  height: 16px;
  border-radius: 0 var(--radius-full) var(--radius-full) 0;
  background: var(--color-primary);
}

.sidebar__hover-popup__item--active svg {
  color: var(--color-primary);
}

/* ---------- Footer ---------- */
.sidebar__footer {
  flex-shrink: 0;
  padding: var(--space-2-5) var(--space-2-5);
  border-top: 1px solid var(--color-border-subtle);
}

.sidebar--collapsed .sidebar__footer {
  display: flex;
  justify-content: center;
  padding-inline: 0;
}

.sidebar__collapse-btn {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  width: 100%;
  min-height: 2.125rem;
  padding: 0 var(--space-3);
  border: 0;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--color-text-tertiary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
  transition: background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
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
