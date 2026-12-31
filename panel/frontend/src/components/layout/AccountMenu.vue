<template>
  <div ref="accountMenuRef" class="topbar__account" :class="[`topbar__account--${placement}`, { 'topbar__account--compact': compact }]">
    <button
      ref="accountTriggerRef"
      type="button"
      class="topbar__avatar"
      :class="{ 'topbar__avatar--open': accountMenuOpen }"
      :title="t('topbar.account')"
      :aria-label="compact || !accountLabel ? t('topbar.account') : undefined"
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
      <span v-if="!compact" class="topbar__account-label" :title="accountLabel">{{ accountLabel }}</span>
      <span v-if="!compact && accountLabel" class="visually-hidden">{{ t('topbar.account') }}</span>
      <span v-if="!compact" class="i-ph-caret-up-down topbar__caret" aria-hidden="true"></span>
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
            <div class="topbar__menu-heading" aria-hidden="true">
              {{ t('themes.accentGroup') }}
              <span class="topbar__menu-current" data-testid="account-menu-accent-name">{{ t(`themes.accents.${currentAccent}`) }}</span>
            </div>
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
</template>

<script setup>
// Account menu: identity, appearance, language, settings and sign-out.
// `placement` says where the panel opens: down from the mobile top bar, or up
// from the foot of the sidebar.
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { logout } from '../../api/access'
import { useAccessControl } from '../../context/useAccessControl'
import { DEFAULT_ACCENT, accents, useOptionalTheme } from '../../context/ThemeContext'
import { useI18n } from '../../i18n'

defineProps({
  // Avatar only: the name moves into the menu.
  compact: { type: Boolean, default: false },
  placement: { type: String, default: 'down', validator: (value) => ['down', 'up'].includes(value) }
})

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
  if (!accountMenuOpen.value || event.isComposing || event.keyCode === 229) return
  // Return to the trigger before the document shortcut records its opener.
  const searchShortcut = (event.ctrlKey || event.metaKey) && event.key?.toLowerCase() === 'k'
  const plainShortcut = !event.altKey && !event.ctrlKey && !event.metaKey && ['?', '/'].includes(event.key)
  if (!event.defaultPrevented && !event.repeat && (searchShortcut || plainShortcut)) {
    closeAccountMenu(true)
    return
  }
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
.topbar__account {
  display: flex;
  align-items: center;
  position: relative;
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
  box-shadow: inset 0 0 0 1px var(--color-primary-100);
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
  overscroll-behavior: contain;
  scroll-padding-block: var(--space-2);
  padding: var(--space-2);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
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

.topbar__menu-current {
  float: right;
  color: var(--color-text-primary);
}

.topbar__segment {
  display: flex;
  gap: 2px;
  padding: 2px;
  border-radius: var(--radius-control);
  background: var(--color-segment-bg, var(--color-bg-subtle));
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
  background: var(--color-segment-active-bg, var(--color-bg-surface));
  color: var(--color-text-primary);
  box-shadow: 0 0 0 1px var(--color-segment-active-border, var(--color-border-subtle));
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
  width: 1.375rem;
  height: 1.375rem;
  border-radius: var(--radius-full);
  background: var(--color-button-bg);
  box-shadow:
    inset 0 1px 0 rgb(255 255 255 / 0.28),
    0 0 0 2px var(--color-bg-surface-raised);
  transition: transform var(--duration-fast) var(--ease-default), box-shadow var(--duration-fast) var(--ease-default);
}

.topbar__swatch-btn:hover .topbar__swatch {
  transform: scale(1.08);
  box-shadow:
    inset 0 1px 0 rgb(255 255 255 / 0.35),
    0 0 0 2px var(--color-bg-surface-raised),
    0 0 0 4px var(--color-border-strong);
}

.topbar__swatch-btn--active .topbar__swatch {
  box-shadow:
    inset 0 1px 0 rgb(255 255 255 / 0.35),
    0 0 0 2px var(--color-bg-surface-raised),
    0 0 0 4px var(--color-primary);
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
  margin: var(--space-1-5) var(--space-1);
  background: var(--color-border-subtle);
  opacity: 0.7;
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

/* Opening upwards from the sidebar foot. */
.topbar__account--up { flex: 1; min-width: 0; }
.topbar__account--up .topbar__avatar {
  justify-content: flex-start;
  width: 100%;
  padding-inline: var(--space-1);
  gap: var(--space-1-5);
  margin-right: 0;
}
.topbar__account--up .topbar__account-label {
  flex: 1;
  max-width: none;
  text-align: left;
}
.topbar__account--up .topbar__initial { width: 2rem; height: 2rem; }
.topbar__account--up .topbar__menu {
  top: auto;
  bottom: calc(100% + var(--space-2));
  right: auto;
  left: 0;
  max-height: calc(100dvh - 5rem);
}
.topbar__account--up.topbar__account--compact { flex: none; }
.topbar__account--up.topbar__account--compact .topbar__avatar {
  justify-content: center;
  width: 2.5rem;
  padding: 0;
}

@media (max-width: 1023px) {
  .topbar__avatar {
    margin-right: 0;
    min-width: 2.75rem;
    height: 2.75rem;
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

@media (min-width: 600px) and (max-width: 1023px) and (max-height: 575px) {
  .topbar__menu {
    width: 36rem;
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    align-items: end;
  }
  .topbar__menu-sep { display: none; }
  .topbar__menu-identity { grid-column: 1 / -1; border-bottom: 1px solid var(--color-border-subtle); }
  .topbar__menu-group { grid-column: span 2; }
  .topbar__menu-item { margin-bottom: var(--space-1-5); }
}

@media (prefers-reduced-motion: reduce) {
  .dropdown-enter-active,
  .dropdown-leave-active {
    transition: none;
  }
}
</style>
