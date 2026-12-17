<template>
  <nav class="bottom-nav" :aria-label="t('nav.mainNavAria')">
    <RouterLink
      v-for="item in primaryItems"
      :key="item.to"
      :to="item.to"
      class="nav-item"
      :class="{ active: item.active }"
      :aria-label="item.label"
      :aria-current="item.active ? 'page' : undefined"
    >
      <svg class="nav-icon" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path v-for="d in ICON_PATHS[item.icon]" :key="d" :d="d" />
      </svg>
      <span>{{ item.label }}</span>
    </RouterLink>
    <div
      ref="moreRef"
      class="nav-more"
      @keydown="handleMenuKeydown"
      @focusout="handleFocusOut"
    >
      <button
        ref="moreTriggerRef"
        type="button"
        class="nav-item nav-item--dropdown"
        :class="{ active: isMoreActive }"
        :aria-label="t('common.more')"
        aria-haspopup="menu"
        :aria-expanded="moreOpen"
        aria-controls="mobile-more-menu"
        @click="toggleMore"
      >
        <svg class="nav-icon" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
          <circle cx="12" cy="6" r="1.5" fill="currentColor" stroke="none"/>
          <circle cx="12" cy="12" r="1.5" fill="currentColor" stroke="none"/>
          <circle cx="12" cy="18" r="1.5" fill="currentColor" stroke="none"/>
        </svg>
        <span>{{ t('common.more') }}</span>
      </button>
      <Transition name="more-pop">
        <div v-if="moreOpen" id="mobile-more-menu" class="more-dropdown" role="menu" :aria-label="t('nav.moreNavAria')">
          <template v-for="(group, groupIndex) in moreGroups" :key="group.key">
            <div v-if="groupIndex > 0" class="more-dropdown__sep" role="separator"></div>
            <div v-if="group.label" class="more-dropdown__heading" aria-hidden="true">{{ group.label }}</div>
            <template v-for="item in group.items" :key="item.href || item.to">
              <a
                v-if="item.href"
                :href="item.href"
                class="more-dropdown__item"
                role="menuitem"
                @click.stop="moreOpen = false"
              >
                <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                  <path v-for="d in ICON_PATHS[item.icon]" :key="d" :d="d" />
                </svg>
                {{ item.label }}
              </a>
              <RouterLink
                v-else
                :to="item.to"
                class="more-dropdown__item"
                role="menuitem"
                :class="{ 'more-dropdown__item--active': item.active }"
                :aria-current="item.active ? 'page' : undefined"
                @click.stop="moreOpen = false"
              >
                <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                  <path v-for="d in ICON_PATHS[item.icon]" :key="d" :d="d" />
                </svg>
                {{ item.label }}
              </RouterLink>
            </template>
          </template>
        </div>
      </Transition>
    </div>
  </nav>
</template>

<script setup>
import { ref, computed, nextTick, watch, onMounted, onUnmounted } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { useAccessControl } from '../../context/useAccessControl'
import { usePluginUIRoutes } from '../../hooks/usePluginUIRoutes'
import { useI18n } from '../../i18n'

const { t } = useI18n()
const route = useRoute()
const moreOpen = ref(false)
const moreRef = ref(null)
const moreTriggerRef = ref(null)
const { refreshActor } = useAccessControl()
const { routes: pluginUIRoutes } = usePluginUIRoutes(moreOpen)

const ICON_PATHS = {
  overview: ['M3 3h7v9H3z', 'M14 3h7v5h-7z', 'M14 12h7v9h-7z', 'M3 16h7v5H3z'],
  services: ['M4 5h16v5H4z', 'M4 14h16v5H4z', 'M8 7.5h.01', 'M8 16.5h.01'],
  nodes: ['M2 3h20v14H2z', 'M8 21h8', 'M12 17v4'],
  certificates: ['M12 3 4.5 6v5.5c0 4.6 3.2 8.4 7.5 9.5 4.3-1.1 7.5-4.9 7.5-9.5V6L12 3z', 'm9 12 2 2 4-4'],
  logs: ['M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z', 'M14 2v6h6', 'M8 13h8', 'M8 17h5'],
  notifications: ['M18 8a6 6 0 0 0-12 0c0 7-3 9-3 9h18s-3-2-3-9', 'M13.73 21a2 2 0 0 1-3.46 0'],
  plugins: ['M21 8 12 3 3 8v8l9 5 9-5V8z', 'm3 8 9 5 9-5', 'M12 13v8'],
  marketplace: ['M4 9V19a1 1 0 0 0 1 1h14a1 1 0 0 0 1-1V9', 'M3 5h18l-1.5 4a2.5 2.5 0 0 1-4.5 0 2.5 2.5 0 0 1-5 0 2.5 2.5 0 0 1-4.5 0L3 5z', 'M10 20v-5h4v5'],
  plugin: ['M21 2l-2 2m-7.61 7.61a5.5 5.5 0 1 1-7.778 7.778 5.5 5.5 0 0 1 7.777-7.777zm0 0L15.5 7.5m0 0l3 3L22 7l-3-3m-3.5 3.5L19 4'],
  relay: ['M8 12h8', 'M6 8h12', 'M10 16h4'],
  egress: ['M7 17 17 7', 'M8 7h9v9'],
  pki: ['M3 11h18v11H3z', 'M7 11V7a5 5 0 0 1 10 0v4'],
  settings: ['M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6z', 'M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1 0 2.83 2 2 0 0 1-2.83 0l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83-2.83l.06-.06A1.65 1.65 0 0 0 4.68 15a1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 2.83-2.83l.06.06A1.65 1.65 0 0 0 9 4.68a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z'],
}

function isPathActive(to) {
  return Boolean(to) && (route.path === to || route.path.startsWith(`${to}/`))
}

// Bottom navigation: 概览、服务、节点、更多.
const primaryItems = computed(() => [
  { to: '/', icon: 'overview', label: t('shell.nav.overview'), active: route.path === '/' },
  { to: '/services', icon: 'services', label: t('shell.nav.services'), active: isPathActive('/services') },
  { to: '/agents', icon: 'nodes', label: t('shell.nav.nodes'), active: isPathActive('/agents') },
])

const moreGroups = computed(() => [
  {
    key: 'resources',
    label: '',
    items: [
      { to: '/certs', icon: 'certificates', label: t('shell.nav.certificates'), active: isPathActive('/certs') },
    ],
  },
  {
    key: 'observe',
    label: t('shell.nav.observe'),
    items: [
      { to: '/logs', icon: 'logs', label: t('shell.nav.logs'), active: isPathActive('/logs') },
      { to: '/notifications', icon: 'notifications', label: t('shell.nav.notifications'), active: isPathActive('/notifications') },
    ],
  },
  {
    key: 'extend',
    label: t('shell.nav.extend'),
    items: [
      { to: '/plugins', icon: 'plugins', label: t('shell.nav.plugins'), active: route.name === 'plugins' || route.name === 'plugin-detail' },
      { to: '/plugins/marketplace', icon: 'marketplace', label: t('shell.nav.marketplace'), active: isPathActive('/plugins/marketplace') || route.name === 'plugin-repositories' },
      ...(pluginUIRoutes.value || []).map((pluginRoute) => ({ href: pluginRoute.href, icon: 'plugin', label: pluginRoute.label })),
    ],
  },
  {
    key: 'advanced',
    label: t('shell.nav.advanced'),
    items: [
      { to: '/relay-listeners', icon: 'relay', label: t('shell.nav.relayListeners'), active: isPathActive('/relay-listeners') },
      { to: '/egress-profiles', icon: 'egress', label: t('shell.nav.egressProfiles'), active: isPathActive('/egress-profiles') },
      { to: '/pki', icon: 'pki', label: t('shell.nav.pki'), active: isPathActive('/pki') },
    ],
  },
  {
    key: 'system',
    label: '',
    items: [
      { to: '/settings', icon: 'settings', label: t('shell.nav.settings'), active: isPathActive('/settings') },
    ],
  },
])

const isMoreActive = computed(() => moreGroups.value.some((group) => group.items.some((item) => item.active)))

function menuItems() {
  return [...(moreRef.value?.querySelectorAll('.more-dropdown__item') || [])]
}

async function openMore(last = false) {
  moreOpen.value = true
  await nextTick()
  const items = menuItems()
  items[last ? items.length - 1 : 0]?.focus()
}

function closeMore(restoreFocus = false) {
  moreOpen.value = false
  if (restoreFocus) moreTriggerRef.value?.focus()
}

function toggleMore() {
  if (moreOpen.value) closeMore()
  else openMore()
}

function handleMenuKeydown(event) {
  if (event.key === 'Escape' && moreOpen.value) {
    event.preventDefault()
    event.stopPropagation()
    closeMore(true)
    return
  }
  if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key)) return
  event.preventDefault()
  if (!moreOpen.value) {
    openMore(event.key === 'ArrowUp' || event.key === 'End')
    return
  }
  const items = menuItems()
  if (!items.length) return
  const current = items.indexOf(document.activeElement)
  const index = event.key === 'Home' ? 0 : event.key === 'End' ? items.length - 1
    : (current + (event.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length
  items[index]?.focus()
}

function handleFocusOut(event) {
  if (!moreRef.value?.contains(event.relatedTarget)) closeMore()
}

watch(() => route.fullPath, () => closeMore())

function handleClickOutside(e) {
  if (moreRef.value && !moreRef.value.contains(e.target)) {
    moreOpen.value = false
  }
}

onMounted(() => {
  refreshActor().catch(() => undefined)
  document.addEventListener('mousedown', handleClickOutside)
  document.addEventListener('touchstart', handleClickOutside)
})
onUnmounted(() => {
  document.removeEventListener('mousedown', handleClickOutside)
  document.removeEventListener('touchstart', handleClickOutside)
})
</script>

<style scoped>
.bottom-nav {
  display: none;
  position: fixed;
  bottom: 0;
  left: 0;
  right: 0;
  height: calc(60px + env(safe-area-inset-bottom, 0px));
  padding: 0 var(--space-2) env(safe-area-inset-bottom, 0);
  background: color-mix(in srgb, var(--color-bg-surface) 94%, transparent);
  border-top: 1px solid var(--color-border-default);
  box-shadow: 0 -4px 16px rgb(var(--shadow-color) / var(--shadow-alpha-md));
  backdrop-filter: blur(16px) saturate(160%);
  -webkit-backdrop-filter: blur(16px) saturate(160%);
  z-index: var(--z-fixed);
  box-sizing: border-box;
}
@media (max-width: 1023px) {
  .bottom-nav { display: flex; }
}
.nav-item {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 3px;
  text-decoration: none;
  color: var(--color-text-tertiary);
  font-family: inherit;
  font-size: var(--text-2xs);
  border: none;
  background: transparent;
  min-width: 0;
  font-weight: var(--font-medium);
  transition: color var(--duration-fast) var(--ease-default);
  padding: var(--space-1-5) var(--space-1);
  cursor: pointer;
  position: relative;
  -webkit-tap-highlight-color: transparent;
}
.nav-item span {
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.nav-item.active {
  color: var(--color-primary);
  font-weight: var(--font-semibold);
}
.nav-icon {
  width: 22px;
  height: 22px;
  padding: 3px 14px;
  box-sizing: content-box;
  border-radius: var(--radius-full);
  stroke-width: 1.8;
  transition: background var(--duration-normal) var(--ease-default);
}
.nav-item.active > .nav-icon {
  background: var(--color-primary-subtle);
}

/* More Dropdown */
.nav-more {
  flex: 1;
  min-width: 0;
  position: relative;
  display: flex;
}
.more-dropdown {
  position: absolute;
  bottom: calc(100% + var(--space-2));
  right: 0;
  background: var(--color-bg-surface-raised);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  box-shadow: var(--shadow-xl);
  min-width: 210px;
  max-width: calc(100vw - var(--space-6));
  max-height: calc(100dvh - 150px - env(safe-area-inset-bottom, 0px));
  overflow-y: auto;
  overscroll-behavior: contain;
  z-index: calc(var(--z-fixed) + 10);
  padding: var(--space-1-5);
}
.more-pop-enter-active,
.more-pop-leave-active {
  transition: opacity var(--duration-fast) var(--ease-default), transform var(--duration-fast) var(--ease-default);
}
.more-pop-enter-from,
.more-pop-leave-to {
  opacity: 0;
  transform: translateY(6px) scale(0.98);
}
.more-dropdown__item {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  padding: 0 var(--space-3);
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  text-decoration: none;
  text-align: left;
  transition: background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
  white-space: nowrap;
  border-radius: var(--radius-md);
  font-weight: var(--font-medium);
  min-height: 44px;
  box-sizing: border-box;
}
.more-dropdown__item:hover,
.more-dropdown__item:focus-visible {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
  outline: none;
}
.more-dropdown__item--active {
  background: var(--color-primary-subtle);
  color: var(--color-primary);
  font-weight: var(--font-semibold);
}
.more-dropdown__heading {
  padding: var(--space-2) var(--space-3) var(--space-1);
  color: var(--color-text-tertiary);
  font-size: var(--text-2xs);
  font-weight: var(--font-medium);
  letter-spacing: 0.02em;
}
.more-dropdown__sep {
  height: 1px;
  margin: var(--space-1) var(--space-2);
  background: var(--color-border-subtle);
}
.more-dropdown__item svg {
  flex-shrink: 0;
  color: var(--color-text-tertiary);
}
.more-dropdown__item--active svg {
  color: var(--color-primary);
}
</style>
