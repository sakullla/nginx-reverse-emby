<template>
  <div class="app-shell">
    <a class="skip-link" href="#main-content">{{ t('nav.skipToContent') }}</a>
    <OperationTracker />
    <GlobalSearch
      :open="searchOpen"
      @update:open="searchOpen = $event"
      @create-resource="openCreation"
    />
    <!-- Desktop frame: brand, search, navigation, account and help -->
    <Sidebar v-if="!isMobile">
      <template #search="{ collapsed }">
        <ShellSearch :icon-only="collapsed" @open-search="searchOpen = true" />
      </template>
      <template #account="{ collapsed }">
        <AccountMenu placement="up" :compact="collapsed" />
        <button
          v-if="themeContext"
          type="button"
          class="sidebar-theme-toggle"
          :aria-label="t(isDarkTheme ? 'themes.switchToLight' : 'themes.switchToDark')"
          :title="t(isDarkTheme ? 'themes.switchToLight' : 'themes.switchToDark')"
          :aria-pressed="isDarkTheme ? 'true' : 'false'"
          data-testid="sidebar-theme-toggle"
          @click="toggleColorMode"
        >
          <span :class="isDarkTheme ? 'i-ph-sun' : 'i-ph-moon'" aria-hidden="true"></span>
        </button>
        <HelpEntry />
      </template>
    </Sidebar>
    <div class="app-main">
      <ShellLocation />
      <TopBar v-if="isMobile" :scrolled="contentScrolled" @open-search="searchOpen = true" />
      <main id="main-content" ref="mainRef" class="content" tabindex="-1" @scroll.passive="syncContentScrolled">
        <div class="content__inner">
          <OperationStatusList v-if="showGlobalOperationList" />
          <RouterView v-slot="{ Component }">
            <component :is="Component" ref="currentPage" />
          </RouterView>
        </div>
      </main>
    </div>
    <BottomNav v-if="isMobile" />
  </div>
</template>

<script setup>
import { computed, nextTick, ref, onMounted, onUnmounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AccountMenu from './AccountMenu.vue'
import HelpEntry from './HelpEntry.vue'
import ShellLocation from './ShellLocation.vue'
import ShellSearch from './ShellSearch.vue'
import TopBar from './TopBar.vue'
import Sidebar from './Sidebar.vue'
import BottomNav from './BottomNav.vue'
import GlobalSearch from '../GlobalSearch.vue'
import OperationTracker from '../operations/OperationTracker.vue'
import OperationStatusList from '../operations/OperationStatusList.vue'
import { useOptionalTheme } from '../../context/ThemeContext'
import { useI18n } from '../../i18n'

const { t } = useI18n()
const themeContext = useOptionalTheme()
const isDarkTheme = computed(() => themeContext?.resolvedScheme?.value === 'dark')

function toggleColorMode() {
  themeContext?.setTheme?.(isDarkTheme.value ? 'light' : 'dark')
}

// Pages that render their own OperationStatusList. Routes may also opt in
// with `meta.localOperationList: true`.
const ROUTES_WITH_LOCAL_OPERATION_LIST = new Set([
  'agents',
  'agent-detail',
  'certs',
  'relay-listeners',
])

const route = useRoute()
const router = useRouter()
const mainRef = ref(null)
const currentPage = ref(null)
const searchOpen = ref(false)
const contentScrolled = ref(false)
const isMobile = ref(window.innerWidth < 1024)
const showGlobalOperationList = computed(
  () => !route?.meta?.localOperationList && !ROUTES_WITH_LOCAL_OPERATION_LIST.has(String(route?.name || ''))
)

function syncContentScrolled() {
  contentScrolled.value = (mainRef.value?.scrollTop || 0) > 4
}

watch(() => route.fullPath, syncContentScrolled, { flush: 'post' })

// These actions run only after an explicit selection in the palette. In
// particular, returning to a URL must never mint a new enrollment token.
async function openCreation(name) {
  if (name !== 'agents' && name !== 'certs') return
  if (route.name !== name && await router.push({ name })) return
  await nextTick()
  if (route.name === name) currentPage.value?.startCreate?.()
}

function checkMobile() {
  isMobile.value = window.innerWidth < 1024
}

onMounted(() => {
  window.addEventListener('resize', checkMobile)
  syncContentScrolled()
})

onUnmounted(() => {
  window.removeEventListener('resize', checkMobile)
})
</script>

<style scoped>
/* The frame is a tinted ground; pages sit on one inset sheet. */
.app-shell {
  background: var(--color-bg-sidebar);
  height: 100dvh;
  display: flex;
  overflow: hidden;
}

.app-main {
  position: relative;
  display: flex;
  flex-direction: column;
  flex: 1;
  min-width: 0;
  min-height: 0;
  margin: var(--space-2) var(--space-2) var(--space-2) 0;
  overflow: hidden;
  border: 1px solid var(--color-sidebar-border);
  border-radius: var(--radius-2xl);
  background: var(--color-bg-canvas);
  box-shadow: var(--shadow-sm);
}

.app-main::before {
  content: '';
  position: absolute;
  inset: 0 0 auto 0;
  height: clamp(14rem, 28vh, 22rem);
  background: var(--gradient-atmosphere);
  pointer-events: none;
  z-index: 0;
}

.sidebar-theme-toggle {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: var(--control-height-icon);
  height: var(--control-height-icon);
  padding: 0;
  border: 0;
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--color-sidebar-muted);
  cursor: pointer;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default),
    transform var(--duration-fast) var(--ease-default);
}

.sidebar-theme-toggle > span[aria-hidden] {
  width: 1.1875rem;
  height: 1.1875rem;
}

.sidebar-theme-toggle:hover {
  background: var(--color-sidebar-hover);
  color: var(--color-primary);
}

.sidebar-theme-toggle:active {
  transform: scale(0.95);
}

.sidebar-theme-toggle:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.content {
  position: relative;
  z-index: 1;
  flex: 1;
  min-width: 0;
  overflow-y: auto;
  scrollbar-gutter: stable;
  --content-inset-top: var(--space-7);
  --content-inset-bottom: var(--space-12);
  padding: var(--content-inset-top) var(--content-gutter) var(--content-inset-bottom);
  overscroll-behavior-y: contain;
  scroll-padding-block: var(--space-4);
}

.content__inner {
  width: 100%;
  max-width: var(--page-max-width);
  margin: 0 auto;
}

/* Keyboard-only shortcut into the page — invisible until focused */
.skip-link {
  position: fixed;
  top: var(--space-2);
  left: var(--space-2);
  z-index: var(--z-toast);
  padding: var(--space-2) var(--space-4);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface-raised);
  color: var(--color-text-primary);
  border: var(--border-width-thin) solid var(--color-border-default);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  text-decoration: none;
  transform: translateY(calc(-100% - var(--space-4)));
  transition: transform var(--duration-fast) var(--ease-default);
}

.skip-link:focus-visible {
  box-shadow: var(--shadow-lg);
  transform: translateY(0);
}

#main-content:focus {
  outline: none;
}

@media (max-width: 1023px) {
  .app-shell {
    --content-gutter: var(--space-5);
    flex-direction: column;
  }

  .app-main {
    margin: 0;
    overflow: visible;
    border: 0;
    border-radius: 0;
    box-shadow: none;
  }

  .app-main::before {
    height: 12rem;
  }

  .content {
    scrollbar-gutter: auto;
    --content-inset-top: var(--space-5);
    --content-inset-bottom: var(--space-6);
    padding: var(--content-inset-top) max(var(--content-gutter), env(safe-area-inset-right)) var(--content-inset-bottom) max(var(--content-gutter), env(safe-area-inset-left));
  }
}

@media (max-width: 640px) {
  .app-shell {
    --content-gutter: var(--space-3-5);
  }

  .content {
    --content-inset-top: var(--space-4);
  }
}
</style>
