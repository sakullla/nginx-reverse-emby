<template>
  <div class="app-shell">
    <a class="skip-link" href="#main-content">{{ t('nav.skipToContent') }}</a>
    <OperationTracker />
    <!-- Keep the active help topic and local search when the navigation moves. -->
    <ShellHelp v-model="helpOpen" />
    <GlobalSearch
      :open="searchOpen"
      @update:open="searchOpen = $event"
      @create-resource="openCreation"
      @open-help="helpOpen = true"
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
        <HelpEntry :open="helpOpen" @open="helpOpen = true" />
      </template>
    </Sidebar>
    <div class="app-main">
      <TopBar
        v-if="isMobile"
        :scrolled="contentScrolled"
        :help-open="helpOpen"
        @open-search="searchOpen = true"
        @open-help="helpOpen = true"
      />
      <main id="main-content" ref="mainRef" class="content" tabindex="-1" @scroll.passive="syncContentScrolled">
        <ShellLocation />
        <div class="content__inner">
          <OperationStatusList v-if="showGlobalOperationList" :inline-service-id="currentPage?.inlineServiceId" />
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
import ShellHelp from './ShellHelp.vue'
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
const helpOpen = ref(false)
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
.app-shell {
  background: var(--color-bg-canvas);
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
  overflow: hidden;
  border-left: 1px solid var(--color-sidebar-border);
  background: var(--color-bg-canvas);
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
  width: 1.125rem;
  height: 1.125rem;
}

.sidebar-theme-toggle:hover {
  background: var(--color-sidebar-hover);
  color: var(--color-sidebar-strong);
}

.sidebar-theme-toggle:active {
  transform: scale(0.95);
}

.sidebar-theme-toggle:focus-visible {
  outline: 2px solid var(--color-sidebar-focus);
  outline-offset: -2px;
}

.content {
  position: relative;
  z-index: 1;
  flex: 1;
  min-width: 0;
  overflow-y: auto;
  scrollbar-gutter: stable;
  --content-inset-top: var(--space-7);
  --content-inset-bottom: var(--space-10);
  padding: var(--content-inset-top) var(--content-gutter) var(--content-inset-bottom);
  overscroll-behavior-y: contain;
  scroll-padding-block: var(--space-4);
}

/* Keyboard navigation should land below the sticky tab strip. */
@media (min-height: 34rem) {
  .content:has(.base-tabs--page) {
    scroll-padding-top: calc(2.75rem + var(--space-4));
  }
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
    border-left: 0;
    overflow: visible;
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
    --content-gutter: var(--space-4);
  }

  .content {
    --content-inset-top: var(--space-4);
  }
}

@media (max-width: 1023px) and (max-height: 480px) {
  .app-shell {
    --header-height: 3rem;
    --bottom-nav-height: 3.5rem;
  }
  .content { --content-inset-top: var(--space-3); }
}

/* The navigation fits between the brand and actions on a short, wide screen. */
@media (568px <= width < 1024px) and (max-height: 480px) {
  .app-shell { --bottom-nav-height: 0px; }
  .content {
    --content-inset-top: var(--space-2);
    --content-inset-bottom: max(var(--space-4), env(safe-area-inset-bottom));
  }
}
</style>
