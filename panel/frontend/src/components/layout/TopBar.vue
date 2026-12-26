<template>
  <header class="topbar" :class="{ 'topbar--compact': compact }">
    <div class="topbar__left" :class="{ 'visually-hidden': !compact && !hasParentLink }">
      <RouterLink v-if="compact" to="/" class="topbar__brand" :aria-label="t('brand.homeAria', { brand: BRAND_NAME })">
        <span class="topbar__logo"><BrandMark /></span>
        <span class="topbar__name">{{ BRAND_NAME }}</span>
      </RouterLink>
      <nav v-else-if="crumbs.title" class="topbar__crumbs" :aria-label="t('nav.breadcrumbAria')">
        <template v-for="(ancestor, idx) in crumbs.ancestors" :key="`${idx}-${ancestor.label}`">
          <RouterLink
            v-if="ancestor.to"
            :to="ancestor.to"
            class="topbar__crumb topbar__crumb--muted"
          >{{ ancestor.label }}</RouterLink>
          <span v-else class="topbar__crumb topbar__crumb--muted">{{ ancestor.label }}</span>
          <span class="topbar__crumb-sep i-ph-caret-right" aria-hidden="true"></span>
        </template>
        <span class="topbar__crumb" aria-current="page">{{ crumbs.title }}</span>
      </nav>
    </div>

    <div class="topbar__actions" :class="{ 'topbar__actions--wide': !compact && !hasParentLink }">
      <button
        type="button"
        class="topbar__search"
        :aria-label="t('topbar.globalSearch')"
        aria-keyshortcuts="Control+K Meta+K /"
        :title="t('topbar.globalSearchTitle')"
        data-testid="topbar-search"
        @click="$emit('open-search')"
      >
        <span class="topbar__search-icon i-ph-magnifying-glass" aria-hidden="true"></span>
        <span class="topbar__search-label">{{ t('topbar.searchPlaceholder') }}</span>
        <kbd class="topbar__search-kbd" aria-hidden="true">{{ shortcutLabel }}</kbd>
      </button>

      <button
        v-if="themeContext"
        type="button"
        class="topbar__icon-btn"
        :aria-label="themeAction"
        :title="themeAction"
        data-testid="topbar-switch-mode"
        @click="themeContext.setTheme(nextScheme)"
      >
        <span :class="nextScheme === 'dark' ? 'i-ph-moon' : 'i-ph-sun'" aria-hidden="true"></span>
      </button>
      <button
        type="button"
        class="topbar__icon-btn topbar__help"
        :aria-label="t('help.buttonLabel')"
        :title="t('help.buttonLabel') + '  (?)'"
        aria-keyshortcuts="?"
        aria-haspopup="dialog"
        :aria-expanded="helpOpen ? 'true' : 'false'"
        data-testid="help-entry-btn"
        @click="helpOpen = true"
      >
        <span class="i-ph-question" aria-hidden="true"></span>
      </button>

      <div ref="accountMenuRef" class="topbar__account">
        <button
          ref="accountTriggerRef"
          type="button"
          class="topbar__avatar"
          :class="{ 'topbar__avatar--open': accountMenuOpen }"
          :title="t('topbar.account')"
          :aria-label="t('topbar.account')"
          aria-haspopup="menu"
          :aria-expanded="accountMenuOpen ? 'true' : 'false'"
          aria-controls="topbar-account-menu"
          data-testid="topbar-account"
          @click="toggleAccountMenu"
          @keydown.arrow-down.prevent="openAccountMenu(false)"
          @keydown.arrow-up.prevent="openAccountMenu(true)"
        >
          <span class="topbar__initial" aria-hidden="true">
            <span v-if="accountInitial">{{ accountInitial }}</span>
            <span v-else class="i-ph-user"></span>
          </span>
          <span v-if="!compact" class="topbar__account-label">{{ accountLabel }}</span>
          <span v-if="!compact" class="i-ph-caret-down topbar__caret" aria-hidden="true"></span>
        </button>

        <Transition name="dropdown">
          <div
            v-if="accountMenuOpen"
            id="topbar-account-menu"
            class="topbar__menu"
            role="menu"
            :aria-label="t('topbar.account')"
            data-testid="topbar-account-menu"
            @keydown="onMenuKeydown"
          >
            <div v-if="accountLabel" class="topbar__menu-identity" role="none">
              <span class="topbar__menu-avatar" aria-hidden="true">{{ accountInitial }}</span>
              <span class="topbar__menu-identity-text">
                <strong class="topbar__menu-identity-name">{{ accountLabel }}</strong>
                <span class="topbar__menu-identity-label">{{ t('topbar.currentAccount') }}</span>
              </span>
            </div>

            <template v-if="themeContext">
              <div class="topbar__menu-sep" role="separator"></div>
              <div class="topbar__menu-group" role="group" :aria-label="t('themes.modeGroup')">
                <div class="topbar__menu-heading" aria-hidden="true">{{ t('themes.modeGroup') }}</div>
                <div class="topbar__segment">
                  <button
                    v-for="mode in themeModes"
                    :key="mode.id"
                    type="button"
                    role="menuitemradio"
                    class="topbar__segment-item"
                    :class="{ 'topbar__segment-item--active': currentThemeId === mode.id }"
                    :aria-checked="currentThemeId === mode.id ? 'true' : 'false'"
                    :data-theme-option="mode.id"
                    tabindex="-1"
                    @click="themeContext.setTheme(mode.id)"
                  >
                    <span :class="mode.icon" aria-hidden="true"></span>
                    <span>{{ t(`themes.${mode.id}`) }}</span>
                  </button>
                </div>
              </div>
              <div class="topbar__menu-group" role="group" :aria-label="t('themes.accentGroup')">
                <div class="topbar__menu-heading" aria-hidden="true">{{ t('themes.accentGroup') }}</div>
                <div class="topbar__swatches">
                  <button
                    v-for="accent in accents"
                    :key="accent.id"
                    type="button"
                    role="menuitemradio"
                    class="topbar__swatch-btn"
                    :class="{ 'topbar__swatch-btn--active': currentAccent === accent.id }"
                    :aria-checked="currentAccent === accent.id ? 'true' : 'false'"
                    :aria-label="t(`themes.accents.${accent.id}`)"
                    :title="t(`themes.accents.${accent.id}`)"
                    :data-accent-option="accent.id"
                    tabindex="-1"
                    @click="themeContext.setAccent?.(accent.id)"
                  >
                    <span class="topbar__swatch" :data-theme="resolvedScheme" :data-accent="accent.id" aria-hidden="true"></span>
                  </button>
                </div>
              </div>
            </template>

            <div class="topbar__menu-sep" role="separator"></div>
            <div class="topbar__menu-group" role="group" :aria-label="t('language.label')" data-testid="language-switcher">
              <div class="topbar__menu-heading" aria-hidden="true">{{ t('language.label') }}</div>
              <div class="topbar__segment">
                <button
                  v-for="option in localeOptions"
                  :key="option.value"
                  type="button"
                  role="menuitemradio"
                  class="topbar__segment-item"
                  :class="{ 'topbar__segment-item--active': locale === option.value }"
                  :aria-checked="locale === option.value ? 'true' : 'false'"
                  :data-locale="option.value"
                  :data-testid="`lang-option-${option.value}`"
                  :lang="option.value"
                  tabindex="-1"
                  @click="setLocale(option.value)"
                >
                  {{ option.fullLabel }}
                </button>
              </div>
            </div>

            <div class="topbar__menu-sep" role="separator"></div>
            <RouterLink
              to="/settings"
              class="topbar__menu-item"
              role="menuitem"
              tabindex="-1"
              data-testid="topbar-settings"
              @click="closeAccountMenu()"
            >
              <span class="i-ph-gear-six" aria-hidden="true"></span>
              {{ t('topbar.settings') }}
            </RouterLink>
            <button
              type="button"
              class="topbar__menu-item topbar__menu-item--danger"
              role="menuitem"
              tabindex="-1"
              data-testid="topbar-logout"
              @click="handleLogout"
            >
              <span class="i-ph-sign-out" aria-hidden="true"></span>
              {{ t('topbar.logout') }}
            </button>
          </div>
        </Transition>
      </div>
    </div>

    <HelpDrawer v-model="helpOpen" :completed-steps="onboardingCompletedSteps" />
  </header>
</template>

<script setup>
import { computed, inject, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { fetchDashboardAttention } from '../../api'
import { createPanelQueryClient } from '../../api/queryClient'
import { onboardingNodeIssue, agentsPageQueryOptions, ATTENTION_NODES_PAGE_SIZE, fleetCountsQueryOptions, onboardingServicesQueryOptions, serviceAccessConfirmed } from '../dashboard/fleetQueries'
import { logout } from '../../api/access'
import { useAccessControl } from '../../context/useAccessControl'
import { hasOpenModal } from '../../composables/useModalStack'
import { DEFAULT_ACCENT, accents, useOptionalTheme } from '../../context/ThemeContext'
import BrandMark from '../base/BrandMark.vue'
import HelpDrawer from '../help/HelpDrawer.vue'
import { normalizeOnboardingState, useOnboardingPreference } from '../dashboard/onboardingState'
import { BRAND_NAME } from '../../constants/brand'
import { useI18n } from '../../i18n'
import { translateZhText } from '../../i18n/domTranslator'
import { navBreadcrumbs } from './navigation'

defineProps({
  compact: { type: Boolean, default: false }
})
defineEmits(['open-search'])

const router = useRouter()
const route = useRoute()
const { actor } = useAccessControl()
const { locale, localeOptions, setLocale, t } = useI18n()
const themeContext = useOptionalTheme()

const themeModes = [
  { id: 'system', icon: 'i-ph-circle-half' },
  { id: 'light', icon: 'i-ph-sun' },
  { id: 'dark', icon: 'i-ph-moon' }
]
const currentThemeId = computed(() => themeContext?.currentThemeId?.value ?? 'system')
const currentAccent = computed(() => themeContext?.currentAccent?.value ?? DEFAULT_ACCENT)
const resolvedScheme = computed(() => themeContext?.resolvedScheme?.value ?? 'light')
const nextScheme = computed(() => resolvedScheme.value === 'dark' ? 'light' : 'dark')
const themeAction = computed(() => `${t('themes.modeGroup')} · ${t('themes.' + nextScheme.value)}`)

const isMac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/i.test(navigator.platform || navigator.userAgent || '')
const shortcutLabel = isMac ? '⌘K' : 'Ctrl K'

const ROUTE_TITLE_KEYS = {
  setup: 'routes.setup',
  login: 'routes.login',
  dashboard: 'routes.dashboard',
  services: 'routes.services',
  'service-create': 'routes.serviceCreate',
  'service-detail': 'routes.serviceDetail',
  agents: 'routes.agents',
  'agent-detail': 'routes.agentDetail',
  logs: 'routes.logs',
  notifications: 'routes.notifications',
  certs: 'routes.certs',
  pki: 'routes.pki',
  'relay-listeners': 'routes.relayListeners',
  'egress-profiles': 'routes.egressProfiles',
  plugins: 'routes.plugins',
  'plugin-marketplace': 'routes.pluginMarketplace',
  'plugin-marketplace-detail': 'routes.pluginMarketplaceDetail',
  'plugin-repositories': 'routes.pluginRepositories',
  'plugin-detail': 'routes.pluginDetail',
  settings: 'routes.settings',
  'design-system': 'routes.designSystem'
}

// Keep search anchored on first-level pages. Only nested routes need a
// visible path back to a parent list. Screen readers retain the full trail.
const crumbs = computed(() => {
  const ancestors = navBreadcrumbs(route.name, t)
  // The desktop brand lives in the Sidebar; a route without a title shows no crumbs.
  let rawTitle = ''
  if (route.meta?.titleKey) {
    rawTitle = t(route.meta.titleKey)
  } else if (route.meta?.title) {
    const routeKey = ROUTE_TITLE_KEYS[route.name]
    rawTitle = routeKey ? t(routeKey) : (locale.value === 'en-US' ? translateZhText(String(route.meta.title)) : String(route.meta.title))
  }
  const title = String(rawTitle || '').split(' · ')[0]
  return { ancestors, title }
})
const hasParentLink = computed(() => crumbs.value.ancestors.some(item => item.to))

const helpOpen = ref(false)

// Onboarding progress for the help drawer ("2/3 done"), counted like the
// overview checklist: an online node, a published service, confirmed access.
// It reads the overview's cached queries when the drawer opens (node counts,
// the attention summary, one short services page) instead of loading every
// node and service; the query cache (30s) serves repeated opens. On failure
// the drawer simply omits the progress.
const onboardingPref = useOnboardingPreference()
const onboardingFacts = ref(null)
let onboardingLoadSeq = 0
// The app shares one query client; mounted alone (tests) a local one keeps
// the same caching rules.
const queryClient = inject('VUE_QUERY_CLIENT', null) || createPanelQueryClient()

async function loadOnboardingFacts() {
  const seq = ++onboardingLoadSeq
  try {
    const [fleet, attention] = await Promise.all([
      queryClient.fetchQuery(fleetCountsQueryOptions()),
      queryClient.fetchQuery({ queryKey: ['dashboard-attention'], queryFn: fetchDashboardAttention })
    ])
    if (seq !== onboardingLoadSeq) return
    const servicesTotal = Number(attention?.services?.total) || 0
    let accessConfirmed = false
    if (servicesTotal > 0) {
      const sample = await queryClient.fetchQuery(onboardingServicesQueryOptions())
      if (seq !== onboardingLoadSeq) return
      accessConfirmed = (sample?.items || []).some(serviceAccessConfirmed)
    }
    const upgrades = fleet?.counts?.upgrade > 0
      ? await queryClient.fetchQuery(agentsPageQueryOptions({ page: 1, pageSize: ATTENTION_NODES_PAGE_SIZE, status: 'upgrade' }))
      : null
    if (seq !== onboardingLoadSeq) return
    onboardingFacts.value = {
      hasOnlineAgent: !onboardingNodeIssue(fleet?.counts, upgrades?.items),
      hasServices: servicesTotal > 0,
      accessConfirmed
    }
  } catch {
    if (seq === onboardingLoadSeq) onboardingFacts.value = null
  }
}

watch(helpOpen, (open) => {
  if (open) loadOnboardingFacts()
})

const onboardingCompletedSteps = computed(() => {
  const facts = onboardingFacts.value
  if (!facts) return null
  const verified = facts.hasServices && (facts.accessConfirmed || normalizeOnboardingState(onboardingPref.value).verifyDone)
  return (facts.hasOnlineAgent ? 1 : 0) + (facts.hasServices ? 1 : 0) + (verified ? 1 : 0)
})
const accountMenuRef = ref(null)
const accountTriggerRef = ref(null)
const accountMenuOpen = ref(false)

const accountLabel = computed(() => String(actor.value?.display_name || actor.value?.username || '').trim())
const accountInitial = computed(() => Array.from(accountLabel.value)[0]?.toUpperCase() || '')

function menuItems() {
  return [...(accountMenuRef.value?.querySelectorAll('[role="menuitem"], [role="menuitemradio"]') || [])]
}

async function openAccountMenu(focusLast = false) {
  accountMenuOpen.value = true
  await nextTick()
  const items = menuItems()
  items[focusLast ? items.length - 1 : 0]?.focus()
}

function closeAccountMenu(restoreFocus = false) {
  accountMenuOpen.value = false
  if (restoreFocus) accountTriggerRef.value?.focus()
}

function toggleAccountMenu() {
  if (accountMenuOpen.value) closeAccountMenu()
  else openAccountMenu(false)
}

function onMenuKeydown(event) {
  if (!accountMenuOpen.value) return
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    closeAccountMenu(true)
    return
  }
  if (event.key === 'Tab') {
    closeAccountMenu()
    return
  }
  if (!['ArrowDown', 'ArrowUp', 'ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return
  event.preventDefault()
  const items = menuItems()
  if (!items.length) return
  const current = items.indexOf(document.activeElement)
  let index
  if (event.key === 'Home') index = 0
  else if (event.key === 'End') index = items.length - 1
  else {
    const step = event.key === 'ArrowDown' || event.key === 'ArrowRight' ? 1 : -1
    index = (current + step + items.length) % items.length
  }
  items[index]?.focus()
}

function onDocumentClick(event) {
  if (accountMenuOpen.value && accountMenuRef.value && !accountMenuRef.value.contains(event.target)) {
    closeAccountMenu()
  }
}

function onDocumentKeydown(event) {
  if (event.defaultPrevented || event.isComposing) return
  if (event.key === 'Escape' && accountMenuOpen.value) closeAccountMenu(true)
  if (event.key !== '?' || event.ctrlKey || event.altKey || event.metaKey || hasOpenModal()) return
  if (event.target?.isContentEditable || event.target?.closest?.('input, textarea, select, [role="textbox"], [role="combobox"]')) return
  event.preventDefault()
  closeAccountMenu()
  helpOpen.value = true
}

watch(() => route.path, () => closeAccountMenu())

onMounted(() => {
  document.addEventListener('click', onDocumentClick)
  document.addEventListener('keydown', onDocumentKeydown)
})

onUnmounted(() => {
  document.removeEventListener('click', onDocumentClick)
  document.removeEventListener('keydown', onDocumentKeydown)
})

async function handleLogout() {
  closeAccountMenu(true)
  await logout().catch(() => undefined)
  localStorage.removeItem('selected_agent_id')
  await router.replace({ name: 'login' })
}
</script>

<style scoped>
.topbar {
  height: var(--header-height);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-4);
  padding-inline: var(--content-gutter);
  background: var(--color-bg-chrome);
  border-bottom: 1px solid var(--color-border-subtle);
  position: sticky;
  top: 0;
  z-index: var(--z-sticky);
  flex-shrink: 0;
  box-sizing: border-box;
}

.topbar--compact {
  height: calc(3.5rem + env(safe-area-inset-top, 0px));
  gap: var(--space-2);
  padding-top: env(safe-area-inset-top, 0px);
  padding-inline: max(var(--content-gutter), env(safe-area-inset-left)) max(var(--space-2), env(safe-area-inset-right));
}

.topbar__left {
  display: flex;
  align-items: center;
  min-width: 0;
}

.topbar__brand {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  min-width: 0;
  color: var(--color-text-primary);
  text-decoration: none;
}

.topbar__logo {
  display: flex;
  width: 30px;
  height: 30px;
  border-radius: var(--radius-md);
  background: var(--color-brand-bg);
  color: var(--color-brand-ink);
  flex-shrink: 0;
}

.topbar__name {
  font-size: var(--text-xl);
  font-weight: var(--font-bold);
  letter-spacing: -0.035em;
  white-space: nowrap;
}

.topbar__crumbs {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
  font-size: var(--text-sm);
}

.topbar__crumb {
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  text-decoration: none;
}

.topbar__crumb--muted {
  color: var(--color-text-tertiary);
  font-weight: var(--font-medium);
}

a.topbar__crumb--muted:hover {
  color: var(--color-text-primary);
}

.topbar__crumb-sep {
  width: 0.875rem;
  height: 0.875rem;
  color: var(--color-text-muted);
  flex-shrink: 0;
}

.topbar__actions {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  flex-shrink: 0;
}

.topbar__actions--wide {
  flex: 1;
}

.topbar__actions--wide .topbar__search {
  margin-right: auto;
}

.topbar__search {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  width: clamp(17rem, 27vw, 22rem);
  height: var(--control-height-icon);
  padding: 0 var(--space-2) 0 var(--space-3);
  margin-right: var(--space-2);
  border: 1px solid transparent;
  border-radius: var(--radius-control);
  background: var(--color-bg-subtle);
  color: var(--color-text-muted);
  font: inherit;
  cursor: pointer;
  transition:
    color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default);
}

.topbar__search:hover {
  border-color: var(--color-border-default);
  color: var(--color-text-primary);
}

.topbar__search-icon {
  width: 1.125rem;
  height: 1.125rem;
  flex-shrink: 0;
}

.topbar__search-label {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  text-align: left;
  font-size: var(--text-sm);
}

.topbar__search-kbd {
  padding: 2px var(--space-1-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xs);
  background: var(--color-bg-surface);
  color: var(--color-text-tertiary);
  font-family: var(--font-sans);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  line-height: 1.25;
  white-space: nowrap;
}

.topbar__icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: var(--control-height-icon);
  height: var(--control-height-icon);
  border: 0;
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--color-text-tertiary);
  cursor: pointer;
  transition: background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.topbar__icon-btn:focus-visible,
.topbar__search:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.topbar__icon-btn > span[aria-hidden] {
  width: 1.25rem;
  height: 1.25rem;
}

.topbar__icon-btn:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.topbar__account {
  display: flex;
  align-items: center;
  position: relative;
}

.topbar:not(.topbar--compact) .topbar__account::before {
  content: '';
  width: 1px;
  height: 1.5rem;
  background: var(--color-border-default);
  margin: 0 var(--space-3) 0 var(--space-1-5);
}

.topbar__avatar {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: var(--space-2);
  min-height: 2.5rem;
  padding: var(--space-1) var(--space-1-5);
  margin-right: calc(-1 * var(--space-1-5));
  border: 0;
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  cursor: pointer;
  transition: background var(--duration-fast) var(--ease-default);
}

.topbar__avatar:hover,
.topbar__avatar--open {
  background: var(--color-bg-hover);
}

.topbar__initial,
.topbar__menu-avatar {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2rem;
  height: 2rem;
  flex-shrink: 0;
  border-radius: var(--radius-full);
  background: var(--color-primary-subtle);
  color: var(--color-primary);
  font-weight: var(--font-semibold);
}

.topbar__account-label {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: clamp(4rem, 9vw, 10rem);
}

.topbar__account-label:empty {
  display: none;
}

.topbar__caret {
  width: 0.875rem;
  height: 0.875rem;
  transition: transform var(--duration-fast) var(--ease-default);
}

.topbar__avatar--open .topbar__caret {
  transform: rotate(180deg);
}

.topbar__avatar:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.topbar__menu {
  position: absolute;
  top: calc(100% + var(--space-2));
  right: 0;
  z-index: var(--z-dropdown);
  width: 18rem;
  max-width: calc(100vw - var(--space-6));
  max-height: calc(100dvh - var(--header-height) - var(--space-4));
  overflow-y: auto;
  padding: var(--space-2);
  border: 0;
  border-radius: var(--radius-card);
  background: var(--color-bg-surface-raised);
  box-shadow: var(--shadow-popover, var(--shadow-lg));
  box-sizing: border-box;
}

.topbar__menu-identity {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  min-width: 0;
  padding: var(--space-2) var(--space-2);
}

.topbar__menu-identity-text {
  display: grid;
  min-width: 0;
}

.topbar__menu-identity-label {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.topbar__menu-identity-name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
}

.topbar__menu-group {
  padding: var(--space-1) var(--space-1) var(--space-1-5);
}

.topbar__menu-heading {
  padding: var(--space-1) var(--space-1) var(--space-1-5);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.topbar__segment {
  display: flex;
  gap: 2px;
  padding: 2px;
  border-radius: var(--radius-control);
  background: var(--color-bg-subtle);
}

.topbar__segment-item {
  flex: 1;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: var(--space-1);
  min-width: 0;
  min-height: 2rem;
  padding: 0 var(--space-1-5);
  border: 0;
  border-radius: calc(var(--radius-control) - 2px);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  white-space: nowrap;
  cursor: pointer;
  transition: background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.topbar__segment-item[data-theme-option="system"] {
  flex: 1.5;
}

.topbar__segment-item > [aria-hidden] {
  flex-shrink: 0;
}

.topbar__segment-item:hover {
  color: var(--color-text-primary);
}

.topbar__segment-item--active {
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  box-shadow: var(--shadow-xs);
}

.topbar__swatches {
  display: flex;
  gap: var(--space-2);
  padding: 0 var(--space-1);
}

.topbar__swatch-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2rem;
  height: 2rem;
  padding: 0;
  border: 0;
  border-radius: var(--radius-full);
  background: transparent;
  cursor: pointer;
}

.topbar__swatch {
  display: block;
  width: 1.25rem;
  height: 1.25rem;
  border-radius: var(--radius-full);
  background: var(--color-primary);
  box-shadow: 0 0 0 2px var(--color-bg-surface-raised);
}

.topbar__swatch-btn--active .topbar__swatch,
.topbar__swatch-btn:hover .topbar__swatch {
  box-shadow: 0 0 0 2px var(--color-bg-surface-raised), 0 0 0 4px var(--color-border-strong);
}

.topbar__swatch-btn--active .topbar__swatch {
  box-shadow: 0 0 0 2px var(--color-bg-surface-raised), 0 0 0 4px var(--color-text-primary);
}

.topbar__menu-item {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  width: 100%;
  min-height: 2.25rem;
  padding: 0 var(--space-2);
  border: 0;
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  text-align: left;
  text-decoration: none;
  cursor: pointer;
  box-sizing: border-box;
}

.topbar__menu-item > span {
  width: 1rem;
  height: 1rem;
  flex-shrink: 0;
}

.topbar__menu-item:hover,
.topbar__menu-item:focus-visible {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.topbar__menu-item--danger:hover,
.topbar__menu-item--danger:focus-visible {
  color: var(--color-danger-text, var(--color-danger));
  background: var(--color-danger-50);
}

.topbar__menu-sep {
  height: 1px;
  margin: var(--space-1) 0;
  background: var(--color-border-subtle);
}

.dropdown-enter-active,
.dropdown-leave-active {
  transition: opacity var(--duration-fast) var(--ease-default), transform var(--duration-fast) var(--ease-default);
}

.dropdown-enter-from,
.dropdown-leave-to {
  opacity: 0;
  transform: translateY(-4px) scale(0.98);
}

@media (max-width: 1179px) {
  .topbar__account-label {
    display: none;
  }
}

@media (max-width: 1023px) {
  .topbar__actions {
    gap: var(--space-0-5);
  }

  .topbar__avatar {
    margin-right: 0;
  }

  .topbar__icon-btn,
  .topbar__avatar,
  .topbar__search {
    min-width: 2.75rem;
    height: 2.75rem;
  }

  .topbar__search {
    width: clamp(14rem, 35vw, 20rem);
    padding-right: var(--space-2);
  }

  .topbar__search-kbd {
    display: none;
  }

  .topbar__menu {
    max-height: calc(100dvh - var(--header-height) - var(--space-4) - env(safe-area-inset-top) - env(safe-area-inset-bottom));
  }

  .topbar__segment-item,
  .topbar__swatch-btn,
  .topbar__menu-item {
    min-height: 2.5rem;
  }
}

@media (max-width: 640px) {
  .topbar__search-label {
    display: none;
  }

  .topbar__search {
    width: 2.75rem;
    padding: 0;
    margin: 0;
    justify-content: center;
    background: transparent;
    color: var(--color-text-tertiary);
  }

  .topbar__search-icon {
    width: 1.25rem;
    height: 1.25rem;
  }

  .topbar__search:hover {
    background: var(--color-bg-hover);
    border-color: transparent;
  }
}

@media (prefers-reduced-motion: reduce) {
  .dropdown-enter-active,
  .dropdown-leave-active {
    transition: none;
  }
}
</style>
