<template>
  <aside ref="sidebar" class="sidebar" :class="{ 'sidebar--collapsed': collapsed }" data-testid="sidebar">
    <div class="sidebar__header">
      <RouterLink to="/" class="sidebar__brand-link" :aria-label="t('brand.homeAria', { brand: BRAND_NAME })" :title="BRAND_NAME">
        <span class="sidebar__logo"><BrandMark /></span>
        <span v-show="!collapsed" class="sidebar__brand">{{ BRAND_NAME }}</span>
      </RouterLink>
      <span
        v-if="!collapsed && panelVersion"
        :title="panelVersion"
        class="sidebar__version"
        data-testid="sidebar-version"
      >{{ panelVersion }}</span>
      <button
        class="sidebar__collapse-btn"
        type="button"
        :aria-label="collapsed ? t('nav.expandSidebar') : t('nav.collapseSidebar')"
        :aria-pressed="collapsed ? 'true' : 'false'"
        :title="collapsed ? t('nav.expandSidebar') : t('nav.collapseSidebar')"
        @click="toggleCollapse"
        @mouseenter="collapsed && showTooltip($event, t('nav.expandSidebar'))"
        @mouseleave="hideTooltip"
        @focus="collapsed && showTooltip($event, t('nav.expandSidebar'))"
        @blur="hideTooltip"
      >
        <span class="i-ph-sidebar-simple sidebar__collapse-icon" aria-hidden="true"></span>
      </button>
    </div>

    <div v-if="$slots.search" class="sidebar__search">
      <slot name="search" :collapsed="collapsed" />
    </div>

    <!-- Expanded navigation: flat domain sections with lightweight collapsible headings -->
    <nav v-show="!collapsed" class="sidebar__nav" :aria-label="t('nav.mainNavAria')">
      <template v-for="section in sections" :key="section.key">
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
            <NavIcon :name="item.icon" :filled="isActive(item)" />
            <span class="sidebar__nav-label">{{ item.label }}</span>
            <span
              v-if="navBadge(item.key)"
              class="sidebar__nav-badge"
              :class="`sidebar__nav-badge--${navBadge(item.key).tone}`"
              :data-testid="`nav-item-badge-${item.key}`"
              aria-hidden="true"
            ><StatusMark v-if="navBadge(item.key).tone !== 'neutral'" :tone="navBadge(item.key).tone" />{{ navBadge(item.key).text }}</span>
          </RouterLink>
        </div>

        <div v-else class="nav-section" :data-nav-section="section.key">
          <button
            type="button"
            class="nav-section__header"
            :class="{
              'nav-section__header--active': isSectionActive(section),
              'nav-section__header--active-collapsed': isSectionActive(section) && !isGroupOpen(section.key)
            }"
            :aria-expanded="isGroupOpen(section.key) ? 'true' : 'false'"
            :aria-controls="`sidebar-group-${section.key}`"
            :data-nav-group-toggle="section.key"
            @click="toggleGroup(section.key)"
          >
            <span class="nav-section__label">{{ section.label }}</span>
            <span
              v-if="section.externalList && section.items.length"
              class="nav-section__badge"
              :data-testid="`nav-group-count-${section.key}`"
              aria-hidden="true"
            >{{ section.items.length }}</span>
            <span
              v-if="isSectionActive(section) && !isGroupOpen(section.key)"
              class="nav-section__active-dot"
              aria-hidden="true"
            ></span>
            <span
              class="nav-section__chevron i-ph-caret-down"
              :class="{ 'nav-section__chevron--open': isGroupOpen(section.key) }"
              aria-hidden="true"
            ></span>
          </button>

          <div
            :id="`sidebar-group-${section.key}`"
            class="nav-section__collapse"
            :class="{ 'nav-section__collapse--open': isGroupOpen(section.key) }"
            :aria-hidden="isGroupOpen(section.key) ? 'false' : 'true'"
          >
            <div class="nav-section__collapse-inner">
              <div class="nav-section__items">
                <template v-if="section.externalList">
                  <a
                    v-for="app in visiblePluginApps(section.items)"
                    :key="app.key"
                    :href="app.href"
                    class="sidebar__nav-item sidebar__nav-item--app"
                    :title="app.title || app.label"
                    :tabindex="isGroupOpen(section.key) ? undefined : -1"
                  >
                    <NavIcon :name="app.icon" />
                    <span class="sidebar__nav-label">{{ app.label }}</span>
                    <span class="sidebar__nav-ext i-ph-arrow-up-right" aria-hidden="true"></span>
                  </a>
                  <button
                    v-if="section.items.length > MAX_INLINE_PLUGIN_APPS"
                    type="button"
                    class="nav-section__more-btn"
                    data-testid="plugin-apps-toggle"
                    :aria-expanded="showAllPluginApps ? 'true' : 'false'"
                    :tabindex="isGroupOpen(section.key) ? undefined : -1"
                    @click="showAllPluginApps = !showAllPluginApps"
                  >
                    <span>
                      {{ showAllPluginApps
                        ? t('shell.nav.showLessApps')
                        : t('shell.nav.showMoreApps', { count: section.items.length - MAX_INLINE_PLUGIN_APPS }) }}
                    </span>
                  </button>
                </template>
                <template v-else>
                  <RouterLink
                    v-for="item in section.items"
                    :key="item.key"
                    :to="item.to"
                    class="sidebar__nav-item"
                    :class="{ 'sidebar__nav-item--active': isActive(item) }"
                    :title="item.title || undefined"
                    :aria-label="ariaLabel(item)"
                    :aria-current="isActive(item) ? 'page' : undefined"
                    :tabindex="isGroupOpen(section.key) ? undefined : -1"
                  >
                    <NavIcon :name="item.icon" :filled="isActive(item)" />
                    <span class="sidebar__nav-label">{{ item.label }}</span>
                    <span
                      v-if="navBadge(item.key)"
                      class="sidebar__nav-badge"
                      :class="`sidebar__nav-badge--${navBadge(item.key).tone}`"
                      :data-testid="`nav-item-badge-${item.key}`"
                      aria-hidden="true"
                    ><StatusMark v-if="navBadge(item.key).tone !== 'neutral'" :tone="navBadge(item.key).tone" />{{ navBadge(item.key).text }}</span>
                  </RouterLink>
                </template>
              </div>
            </div>
          </div>
        </div>
      </template>
    </nav>

    <!-- Collapsed navigation: direct icon rail for in-app pages + flyout for plugin apps -->
    <nav
      v-show="collapsed"
      class="sidebar__nav sidebar__nav--collapsed"
      :aria-label="t('nav.mainNavAria')"
      @scroll="hideTooltip"
    >
      <template v-for="(section, idx) in sections" :key="section.key">
        <div
          v-if="idx > 0"
          class="sidebar__rail-divider"
          role="separator"
        ></div>

        <div
          v-if="!section.externalList"
          class="sidebar__section sidebar__section--icons"
          :data-nav-section="section.key"
        >
          <RouterLink
            v-for="item in section.items"
            :key="item.key"
            :to="item.to"
            class="sidebar__nav-icon"
            :class="{ 'sidebar__nav-icon--active': isActive(item) }"
            :aria-label="ariaLabel(item) || item.label"
            :aria-current="isActive(item) ? 'page' : undefined"
            @mouseenter="showTooltip($event, item.label)"
            @mouseleave="hideTooltip"
            @focus="showTooltip($event, item.label)"
            @blur="hideTooltip"
          >
            <NavIcon :name="item.icon" :filled="isActive(item)" />
            <span
              v-if="navBadge(item.key) && navBadge(item.key).tone !== 'neutral'"
              class="sidebar__nav-icon-alert"
              :class="`sidebar__nav-icon-alert--${navBadge(item.key).tone}`"
              :data-testid="`nav-icon-alert-${item.key}`"
              aria-hidden="true"
            ><StatusMark :tone="navBadge(item.key).tone" /></span>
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
            <NavIcon :name="section.icon || 'pluginApps'" />
            <span class="sidebar__nav-icon-dot" aria-hidden="true"></span>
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
          <NavIcon :name="item.icon" :filled="isActive(item)" />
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
          <NavIcon :name="item.icon" :filled="isActive(item)" />
        </RouterLink>
      </template>
    </div>
    <div v-if="$slots.account" class="sidebar__account">
      <slot name="account" :collapsed="collapsed" />
    </div>
  </aside>
</template>

<script setup>
import { computed, inject, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import { RouterLink, useRoute } from 'vue-router'
import { useAccessControl } from '../../context/useAccessControl'
import BrandMark from '../base/BrandMark.vue'
import StatusMark from '../base/StatusMark.vue'
import NavIcon from './NavIcon.vue'
import SidebarFlyout from './SidebarFlyout.vue'
import { usePluginUIRoutes } from '../../hooks/usePluginUIRoutes'
import { connectedAgentCount } from '../../utils/agentHelpers'
import { statusTone } from '../../utils/statusSemantics'
import { BRAND_NAME } from '../../constants/brand'
import { useI18n } from '../../i18n'
import {
  COLLAPSIBLE_GROUP_KEYS,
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
const queryClient = inject('VUE_QUERY_CLIENT', null)

const sections = computed(() => buildNavSections(t, pluginUIRoutes.value || []))
const footerItems = computed(() => buildNavFooter(t))

// Passive telemetry reader: reflects cached query data (version, service/node
// counts, expiring certs, firing alerts) without issuing extra requests.
const TELEMETRY_QUERY_ROOTS = new Set(['system-info', 'dashboard-attention', 'services', 'agents', 'alert-rules'])
const ALL_FILTER_VALUES = new Set(['', 'all', '__all__', '*'])
const cacheTick = ref(0)
let unsubscribeCache = null

function formatPanelVersion(raw) {
  const clean = String(raw || '').trim()
  if (!clean) return ''
  return /^\d/.test(clean) ? `v${clean}` : clean
}

function hasNarrowingAgentFilter(params) {
  if (!params || typeof params !== 'object') return false
  if (String(params.q ?? '').trim()) return true
  const mode = String(params.mode ?? '').trim().toLowerCase()
  if (!ALL_FILTER_VALUES.has(mode)) return true
  if (String(params.tag ?? '').trim()) return true
  // Unlike status tabs, these conditions narrow the counts themselves.
  if (Number(params.offline_for) > 0) return true
  if ([params.upgrade, params.sync, params.connection].some(value => !ALL_FILTER_VALUES.has(String(value ?? '').trim()))) return true
  const ids = Array.isArray(params.ids)
    ? params.ids.map((id) => String(id ?? '').trim()).filter(Boolean)
    : String(params.ids ?? '').split(',').map((id) => id.trim()).filter(Boolean)
  return ids.length > 0
}

function hasValidCountsAll(counts) {
  return Boolean(counts && counts.all != null && counts.all !== '' && Number.isFinite(Number(counts.all)))
}

// Every unfiltered page carries totals for the full visible list. Be
// conservative about unfamiliar filters so a subset never replaces the total.
const SERVICE_PAGE_OPTIONS = new Set(['page', 'page_size', 'sort', 'facets'])
function hasNarrowingServiceFilter(params) {
  return Object.keys(params || {}).some(key => !SERVICE_PAGE_OPTIONS.has(key))
}

function readPageCounts(client, resource, hasFilter, since = 0) {
  const queries = client?.getQueryCache?.()?.findAll?.({ queryKey: [resource, 'page'] })
  if (Array.isArray(queries)) {
    let latestCounts = null
    let latestUpdatedAt = since
    for (const query of queries) {
      if (hasFilter(query?.queryKey?.[2])) continue
      const counts = query?.state?.data?.counts
      if (!hasValidCountsAll(counts)) continue
      const updatedAt = Number(query?.state?.dataUpdatedAt) || 0
      if (updatedAt >= latestUpdatedAt) {
        latestCounts = counts
        latestUpdatedAt = updatedAt
      }
    }
    return latestCounts
  }
  const entries = client?.getQueriesData?.({ queryKey: [resource, 'page'] }) || []
  for (const [queryKey, data] of entries) {
    if (hasFilter(queryKey?.[2])) continue
    if (hasValidCountsAll(data?.counts)) {
      return data.counts
    }
  }
  return null
}

const panelVersion = computed(() => {
  void cacheTick.value
  const info = queryClient?.getQueryData?.(['system-info'])
  return formatPanelVersion(info?.app_version || info?.version)
})

const navBadges = computed(() => {
  void cacheTick.value
  if (!queryClient?.getQueryData) return {}
  const badges = {}
  const info = queryClient.getQueryData(['system-info'])
  const attention = queryClient.getQueryData(['dashboard-attention'])

  const attentionTime = queryClient.getQueryState?.(['dashboard-attention'])?.dataUpdatedAt
  const serviceCounts = readPageCounts(queryClient, 'services', hasNarrowingServiceFilter, attentionTime)
  const servicesTotal = Number(serviceCounts?.all ?? attention?.services?.total)
  if (Number.isFinite(servicesTotal) && servicesTotal > 0) {
    badges.services = { text: String(servicesTotal), tone: 'neutral' }
  }

  const nodeCounts = readPageCounts(queryClient, 'agents', hasNarrowingAgentFilter)
  if (nodeCounts) {
    const online = Math.max(0, connectedAgentCount(nodeCounts) ?? 0)
    const all = Math.max(0, Number(nodeCounts.all) || 0)
    if (all > 0) badges.nodes = { text: `${online}/${all}`, tone: 'neutral' }
  } else {
    const agentsList = queryClient.getQueryData(['agents'])
    if (Array.isArray(agentsList) && agentsList.length > 0) {
      const online = agentsList.filter((a) => a?.status === 'online').length
      badges.nodes = { text: `${online}/${agentsList.length}`, tone: 'neutral' }
    } else {
      const totalAgents = Number(info?.total_agents)
      if (Number.isFinite(totalAgents) && totalAgents > 0) {
        const onlineAgents = Math.max(0, Number(info?.online_agents) || 0)
        badges.nodes = { text: `${onlineAgents}/${totalAgents}`, tone: 'neutral' }
      }
    }
  }

  const expiringCerts = Number(attention?.expiring_certs?.count) || 0
  if (expiringCerts > 0) {
    // Still valid, so this needs planning rather than fixing.
    badges.certificates = { text: String(expiringCerts), tone: statusTone('expiring') }
  }

  const alertRules = queryClient.getQueryData(['alert-rules'])
  let firingAlerts = 0
  if (Array.isArray(alertRules)) {
    for (const rule of alertRules) {
      if (rule?.enabled === false) continue
      firingAlerts += Math.max(0, Number(rule?.firing_count) || 0)
    }
  } else {
    const attentionAlerts = Number(attention?.alerts?.firing ?? attention?.active_alerts) || 0
    firingAlerts = Math.max(0, attentionAlerts)
  }
  if (firingAlerts > 0) {
    badges.notifications = { text: String(firingAlerts), tone: 'danger' }
  }

  return badges
})

function navBadge(key) {
  return navBadges.value[key] || null
}

// All streamlined domain sections start expanded. Preserve explicit user choices.
// Legacy/retired group keys (e.g. 'network', 'security', 'advanced', 'extend') are ignored safely.
const COLLAPSED_GROUPS_KEY = 'sidebar_collapsed_groups'

function loadCollapsedGroups() {
  try {
    const raw = localStorage.getItem(COLLAPSED_GROUPS_KEY)
    if (raw === null) return new Set()
    const parsed = JSON.parse(raw)
    if (!Array.isArray(parsed)) return new Set()
    return new Set(parsed.filter((key) => COLLAPSIBLE_GROUP_KEYS.includes(key)))
  } catch {
    return new Set()
  }
}

const sidebar = ref(null)
const collapsedGroups = ref(loadCollapsedGroups())
const narrowDesktop = useMediaQuery('(max-width: 1179px)')
const collapsePreference = ref(loadCollapsePreference())
const collapsed = computed(() => collapsePreference.value ?? narrowDesktop.value)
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
  return sections.value.find((section) => section.externalList && section.key === openFlyoutKey.value) || null
})
const activeFlyoutAnchor = computed(() => {
  if (!openFlyoutKey.value) return null
  return pinTriggers.get(openFlyoutKey.value) || null
})

function setPinTrigger(key, el) {
  if (el) pinTriggers.set(key, el)
  else pinTriggers.delete(key)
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

function loadCollapsePreference() {
  try {
    const saved = localStorage.getItem('sidebar_collapsed')
    if (saved === 'true' || saved === 'false') return saved === 'true'
  } catch {
    // Storage can be unavailable in embedded browsers.
  }
  return null
}

function saveGroups() {
  try {
    localStorage.setItem(COLLAPSED_GROUPS_KEY, JSON.stringify([...collapsedGroups.value]))
  } catch {
    // Keep the in-memory selection.
  }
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
  collapsePreference.value = !collapsed.value
  try {
    localStorage.setItem('sidebar_collapsed', String(collapsed.value))
  } catch {
    // The rail is still usable without persistence.
  }
}

// The domain section holding the current page opens automatically (not persisted).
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
  if (queryClient?.getQueryCache?.()?.subscribe) {
    unsubscribeCache = queryClient.getQueryCache().subscribe((event) => {
      if (!event) {
        cacheTick.value += 1
        return
      }
      if (event.type !== 'updated' && event.type !== 'added' && event.type !== 'removed') return
      const rootKey = event.query?.queryKey?.[0]
      if (!rootKey || TELEMETRY_QUERY_ROOTS.has(rootKey)) {
        cacheTick.value += 1
      }
    })
  }
})

onUnmounted(() => {
  cancelCloseHover()
  unsubscribeCache?.()
  unsubscribeCache = null
})

watch(() => [route.name, route.path], openActiveGroups, { immediate: true })
watch([() => route.path, collapsed], async () => {
  closeFlyout(false)
  hideTooltip()
  await nextTick()
  const nav = sidebar.value?.querySelector(collapsed.value ? '.sidebar__nav--collapsed' : '.sidebar__nav:not(.sidebar__nav--collapsed)')
  nav?.querySelector('[aria-current="page"]')?.scrollIntoView?.({ block: 'nearest' })
}, { immediate: true })
</script>

<style scoped>
.sidebar {
  --nav-item-height: 2.5rem;
  --nav-offset: 0.75rem;
  position: relative;
  z-index: var(--z-sticky);
  display: flex;
  flex-direction: column;
  width: var(--sidebar-width);
  flex-shrink: 0;
  box-sizing: border-box;
  padding-left: env(safe-area-inset-left, 0px);
  background: var(--color-bg-sidebar);
  color: var(--color-sidebar-text);
  transition: width var(--duration-normal) var(--ease-default);
}

.sidebar--collapsed {
  width: var(--sidebar-width-collapsed);
}

.sidebar__header {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-shrink: 0;
  min-height: 4.875rem;
  padding-inline: var(--space-6) var(--space-3);
}

.sidebar__version {
  min-width: 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  color: var(--color-sidebar-muted);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  font-variant-numeric: tabular-nums;
  line-height: 1.4;
}

.sidebar__search {
  flex-shrink: 0;
  padding: 0 var(--space-4) var(--space-4);
}

.sidebar__search :deep(.topbar__search) {
  width: 100%;
  margin: 0;
  border-color: var(--color-border-default);
  background: var(--color-bg-surface);
  box-shadow: none;
  color: var(--color-sidebar-text);
}

.sidebar__search :deep(.topbar__search-kbd) {
  border: 0;
  background: transparent;
  color: var(--color-sidebar-muted);
  padding-inline: 0;
}

.sidebar__search :deep(.topbar__search:hover) {
  border-color: var(--color-sidebar-muted);
  background: var(--color-sidebar-hover);
  color: var(--color-sidebar-strong);
}

.sidebar__search :deep(.topbar__search:hover .topbar__search-icon) {
  color: var(--color-sidebar-strong);
}

.sidebar__search :deep(.topbar__search:focus-visible),
.sidebar__account :deep(.topbar__avatar:focus-visible),
.sidebar__account :deep(.topbar__icon-btn:focus-visible) {
  outline: 2px solid var(--color-sidebar-focus);
  outline-offset: -2px;
  box-shadow: none;
}

.sidebar--collapsed .sidebar__search {
  display: flex;
  justify-content: center;
  padding-inline: 0;
}
.sidebar--collapsed .sidebar__search :deep(.topbar__search) { width: 2.25rem; height: 2.25rem; }

.sidebar__account {
  display: flex;
  align-items: center;
  gap: var(--space-1);
  flex-shrink: 0;
  padding: var(--space-2) var(--space-2) max(var(--space-3), env(safe-area-inset-bottom));
}

.sidebar--collapsed .sidebar__account {
  flex-direction: column-reverse;
  padding-inline: 0;
}

.sidebar__account :deep(.topbar__avatar) { color: var(--color-sidebar-text); }
.sidebar__account :deep(.topbar__initial) {
  background: var(--color-sidebar-active-bg);
  box-shadow: inset 0 0 0 1px var(--color-sidebar-border);
  color: var(--color-sidebar-active-text);
}

.sidebar__account :deep(.topbar__avatar:hover),
.sidebar__account :deep(.topbar__avatar--open),
.sidebar__account :deep(.topbar__icon-btn:hover) { background: var(--color-sidebar-hover); }
.sidebar__account :deep(.topbar__icon-btn) { color: var(--color-sidebar-muted); }
.sidebar__account :deep(.topbar__icon-btn:hover) { color: var(--color-sidebar-strong); }

.sidebar__brand-link {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  flex-shrink: 0;
  border-radius: var(--radius-control);
  color: var(--color-sidebar-strong);
  text-decoration: none;
}

.sidebar__logo {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 2.125rem;
  height: 2.125rem;
  border-radius: var(--radius-lg);
  background: var(--color-brand-bg);
  color: var(--color-brand-ink);
  flex-shrink: 0;
  transition: transform var(--duration-fast) var(--ease-default), background-color var(--duration-fast) var(--ease-default);
}

.sidebar__brand-link:hover .sidebar__logo {
  background: var(--color-button-hover-bg);
}

.sidebar__brand {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 1.1875rem;
  font-weight: var(--font-bold);
  letter-spacing: -0.015em;
  line-height: 1.2;
}

.sidebar__nav,
.sidebar__section,
.nav-section__items {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.sidebar__nav {
  flex: 1;
  min-height: 0;
  overflow: hidden auto;
  overscroll-behavior: contain;
  scrollbar-width: thin;
  scrollbar-color: var(--color-sidebar-border) transparent;
  padding: var(--space-1) var(--space-4) var(--space-4);
  scroll-padding-block: var(--space-3);
}

.sidebar__section,
.nav-section {
  flex-shrink: 0;
}

.nav-section {
  margin-top: var(--space-5);
}

.nav-section__header,
.nav-section__more-btn {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  width: 100%;
  min-height: 1.875rem;
  margin-bottom: 2px;
  padding: 0 var(--nav-offset);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-sidebar-muted);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  letter-spacing: 0.025em;
  text-align: left;
  cursor: pointer;
  transition: color var(--duration-fast) var(--ease-default);
}

.nav-section__more-btn {
  padding-left: calc(var(--nav-offset) + 2rem);
}

.nav-section__header:hover,
.nav-section__more-btn:hover,
.nav-section__header--active-collapsed {
  color: var(--color-sidebar-strong);
}

.nav-section__label,
.sidebar__nav-label {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.nav-section__badge {
  padding: 0;
  background: transparent;
  color: var(--color-sidebar-muted);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  font-variant-numeric: tabular-nums;
  line-height: 1.35;
}

.nav-section__active-dot {
  width: 6px;
  height: 6px;
  border-radius: var(--radius-full);
  background: var(--color-sidebar-focus);
}

.nav-section__chevron {
  width: 0.875rem;
  height: 0.875rem;
  flex-shrink: 0;
  transform: rotate(-90deg);
  transition: transform var(--duration-normal) var(--ease-default), opacity var(--duration-fast) var(--ease-default);
}

.nav-section__chevron--open {
  transform: none;
  opacity: 0.7;
}

.nav-section__header:hover .nav-section__chevron--open,
.nav-section__header:focus-visible .nav-section__chevron--open {
  opacity: 1;
}

.nav-section__collapse {
  display: grid;
  grid-template-rows: 0fr;
  opacity: 0;
  visibility: hidden;
  transition:
    grid-template-rows var(--duration-normal) var(--ease-default),
    opacity var(--duration-fast) var(--ease-default),
    visibility var(--duration-normal) var(--ease-default);
}

.nav-section__collapse--open {
  grid-template-rows: 1fr;
  opacity: 1;
  visibility: visible;
}

.nav-section__collapse-inner {
  overflow: hidden;
  min-height: 0;
}

.sidebar__nav-item,
.sidebar__nav-icon,
.sidebar__collapse-btn {
  position: relative;
  display: flex;
  align-items: center;
  gap: var(--space-3);
  flex-shrink: 0;
  min-height: var(--nav-item-height);
  padding: 0 var(--nav-offset);
  border: 0;
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--color-sidebar-text);
  font: inherit;
  font-weight: var(--font-medium);
  text-decoration: none;
  cursor: pointer;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.sidebar__nav-item :deep(.nav-icon-glyph),
.sidebar__nav-icon :deep(.nav-icon-glyph),
.sidebar__collapse-icon {
  width: 1.25rem;
  height: 1.25rem;
  color: var(--color-sidebar-muted);
}

.sidebar__nav-item:hover,
.sidebar__nav-icon:hover,
.sidebar__collapse-btn:hover {
  background: var(--color-sidebar-hover);
  color: var(--color-sidebar-strong);
}

.sidebar__nav-item--active,
.sidebar__nav-icon--active,
.sidebar__nav-item--active:hover,
.sidebar__nav-icon--active:hover {
  background: var(--color-sidebar-active-bg);
  box-shadow: var(--shadow-sidebar-active);
  color: var(--color-sidebar-active-text);
  font-weight: var(--font-semibold);
}

.sidebar__nav-badge {
  flex-shrink: 0;
  color: var(--color-sidebar-muted);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  font-variant-numeric: tabular-nums;
  line-height: 1.4;
}

.sidebar__nav-item--active .sidebar__nav-badge--neutral {
  color: var(--color-sidebar-active-text);
}

.sidebar__nav-badge--danger,
.sidebar__nav-badge--warning {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 0.25rem;
  padding: 0.0625rem 0.4375rem;
  /* Keeps the edge visible in forced-colors mode. */
  border: 1px solid transparent;
  border-radius: var(--radius-full);
  font-weight: var(--font-semibold);
  box-sizing: border-box;
}

.sidebar__nav-badge--danger {
  background: var(--color-danger-soft);
  color: var(--color-danger-text);
}

.sidebar__nav-badge--warning {
  background: var(--color-warning-soft);
  color: var(--color-warning-text);
}

/* The mark takes the text colour: the status fill is already behind it. */
.sidebar__nav-badge .status-mark {
  --status-mark-size: 0.5rem;
  color: inherit;
}

.sidebar__nav-item:hover :deep(.nav-icon-glyph),
.sidebar__nav-icon:hover :deep(.nav-icon-glyph),
.sidebar__collapse-btn:hover .sidebar__collapse-icon {
  color: var(--color-sidebar-strong);
}

.sidebar__nav-item--active :deep(.nav-icon-glyph),
.sidebar__nav-icon--active :deep(.nav-icon-glyph),
.sidebar__nav-item--active:hover :deep(.nav-icon-glyph),
.sidebar__nav-icon--active:hover :deep(.nav-icon-glyph) {
  color: var(--color-nav-indicator);
}

.sidebar :is(a, button):focus-visible {
  outline: 2px solid var(--color-sidebar-focus);
  outline-offset: -2px;
}

.sidebar__nav-ext {
  width: 0.875rem;
  height: 0.875rem;
  flex-shrink: 0;
  color: var(--color-sidebar-muted);
}

.sidebar__nav--collapsed {
  align-items: center;
  gap: var(--space-1);
  padding-inline: 0;
}

.sidebar__rail-divider {
  width: 1.5rem;
  height: 1px;
  margin: var(--space-1) 0;
  background: var(--color-sidebar-border);
  flex-shrink: 0;
}

.sidebar--collapsed .sidebar__header,
.sidebar__nav-icon,
.sidebar__collapse-btn {
  justify-content: center;
  padding: 0;
}

.sidebar__nav-icon,
.sidebar__collapse-btn {
  width: var(--nav-item-height);
}

.sidebar__nav-icon-dot {
  position: absolute;
  top: 7px;
  right: 7px;
  width: 5px;
  height: 5px;
  border-radius: var(--radius-full);
  background: var(--color-sidebar-muted);
}

/* Text-strength status colours: the lighter mark colours drop below 3:1 on a
   hovered rail item. */
.sidebar__nav-icon-alert {
  position: absolute;
  top: 5px;
  right: 5px;
  display: flex;
}

.sidebar__nav-icon-alert--danger { color: var(--color-danger-text); }
.sidebar__nav-icon-alert--warning { color: var(--color-warning-text); }

.sidebar__nav-icon-alert .status-mark {
  --status-mark-size: 0.5625rem;
  color: inherit;
}

.sidebar__footer {
  display: flex;
  align-items: center;
  gap: var(--space-1);
  flex-shrink: 0;
  padding: var(--space-2) var(--space-3-5);
  border-bottom: 1px solid var(--color-sidebar-border);
}

.sidebar__footer .sidebar__nav-item {
  flex: 1;
  min-width: 0;
}

.sidebar--collapsed .sidebar__footer {
  flex-direction: column;
  padding-inline: 0;
}

.sidebar__collapse-btn {
  margin-left: auto;
  min-height: 2rem;
  width: 2rem;
}

.sidebar--collapsed .sidebar__header {
  flex-direction: column;
  padding-block: var(--space-4) var(--space-2);
}

.sidebar--collapsed .sidebar__collapse-btn {
  margin-left: 0;
}

.sidebar--collapsed .sidebar__collapse-icon {
  transform: scaleX(-1);
}

@media (max-height: 760px) {
  .sidebar {
    --nav-item-height: 2rem;
  }

  .sidebar__header {
    min-height: 3.875rem;
  }

  .nav-section {
    margin-top: var(--space-2);
  }

  .sidebar__nav--collapsed {
    gap: 1px;
  }
}
</style>

<style>
.sidebar-rail-tip {
  position: fixed;
  z-index: var(--z-tooltip);
  transform: translateY(-50%);
  padding: var(--space-1) var(--space-2-5);
  border-radius: var(--radius-control);
  background: var(--color-bg-surface-raised);
  color: var(--color-text-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  white-space: nowrap;
  pointer-events: none;
  box-shadow: var(--shadow-popover);
}
</style>
