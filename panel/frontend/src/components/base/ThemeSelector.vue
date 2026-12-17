<template>
  <div
    v-if="themeContext"
    ref="selectorRef"
    class="theme-selector"
    @keydown="handleKeydown"
    @focusout="handleFocusOut"
  >
    <button
      ref="triggerRef"
      type="button"
      class="theme-trigger"
      :class="{ 'theme-trigger--open': isOpen }"
      :title="t('themes.triggerTitle', { label: themeLabel(currentTheme.id) })"
      :aria-label="t('themes.triggerAria', { label: themeLabel(currentTheme.id) })"
      aria-haspopup="menu"
      :aria-expanded="isOpen ? 'true' : 'false'"
      :aria-controls="isOpen ? menuId : undefined"
      @click="toggleMenu"
    >
      <ThemeIcon :name="resolvedScheme === 'dark' ? 'moon' : 'sun'" />
    </button>

    <Transition name="dropdown">
      <div
        v-if="isOpen"
        :id="menuId"
        ref="menuRef"
        class="theme-menu"
        role="menu"
        :aria-label="t('themes.label')"
      >
        <div class="theme-menu__group" role="group" :aria-label="t('themes.modeGroup')">
          <div class="theme-menu__heading" aria-hidden="true">{{ t('themes.modeGroup') }}</div>
          <button
            v-for="(theme, index) in themes"
            :key="theme.id"
            type="button"
            role="menuitemradio"
            class="theme-menu__item"
            :class="{ 'theme-menu__item--active': currentThemeId === theme.id }"
            :data-theme-option="theme.id"
            :tabindex="index === focusedIndex ? 0 : -1"
            :aria-checked="currentThemeId === theme.id ? 'true' : 'false'"
            @click="selectTheme(theme.id)"
            @focus="focusedIndex = index"
          >
            <span v-if="theme.id === 'system'" class="theme-menu__swatch theme-menu__swatch--split" aria-hidden="true">
              <span :data-theme="SYSTEM_LIGHT_THEME"></span><span :data-theme="SYSTEM_DARK_THEME"></span>
            </span>
            <span v-else class="theme-menu__swatch theme-menu__swatch--mode" :data-theme="theme.id" aria-hidden="true"></span>
            <span class="theme-menu__label">{{ themeLabel(theme.id) }}</span>
            <svg v-if="currentThemeId === theme.id" class="theme-menu__check" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" aria-hidden="true">
              <polyline points="20 6 9 17 4 12" />
            </svg>
          </button>
        </div>
        <div class="theme-menu__sep" role="separator"></div>
        <div class="theme-menu__group" role="group" :aria-label="t('themes.accentGroup')">
          <div class="theme-menu__heading" aria-hidden="true">{{ t('themes.accentGroup') }}</div>
          <button
            v-for="(accent, accentIndex) in accents"
            :key="accent.id"
            type="button"
            role="menuitemradio"
            class="theme-menu__item"
            :class="{ 'theme-menu__item--active': currentAccent === accent.id }"
            :data-accent-option="accent.id"
            :tabindex="themes.length + accentIndex === focusedIndex ? 0 : -1"
            :aria-checked="currentAccent === accent.id ? 'true' : 'false'"
            @click="selectAccent(accent.id)"
            @focus="focusedIndex = themes.length + accentIndex"
          >
            <span class="theme-menu__swatch" :data-theme="resolvedScheme" :data-accent="accent.id" aria-hidden="true"></span>
            <span class="theme-menu__label">{{ t(`themes.accents.${accent.id}`) }}</span>
            <svg v-if="currentAccent === accent.id" class="theme-menu__check" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" aria-hidden="true">
              <polyline points="20 6 9 17 4 12" />
            </svg>
          </button>
        </div>
      </div>
    </Transition>
  </div>
</template>

<script setup>
import { computed, h, nextTick, onMounted, onUnmounted, ref, useId } from 'vue'
import { DEFAULT_ACCENT, SYSTEM_DARK_THEME, SYSTEM_LIGHT_THEME, accents, themes, useOptionalTheme } from '../../context/ThemeContext'
import { useI18n } from '../../i18n'

const { t } = useI18n()
function themeLabel(id) {
  return t(`themes.${id}`)
}

const ICONS = {
  sun: [h('circle', { cx: 12, cy: 12, r: 4 }), h('path', { d: 'M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M4.93 19.07l1.41-1.41M17.66 6.34l1.41-1.41' })],
  moon: [h('path', { d: 'M20.5 14.5A8.5 8.5 0 0 1 9.5 3.5a8.5 8.5 0 1 0 11 11z' })],
  system: [h('rect', { x: 3, y: 4, width: 18, height: 12, rx: 2 }), h('path', { d: 'M8 20h8M12 16v4' })],
}

const ThemeIcon = (props) => h('svg', {
  width: 16, height: 16, viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor',
  'stroke-width': 1.8, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true'
}, ICONS[props.name] || ICONS.system)
ThemeIcon.props = ['name']

const themeContext = useOptionalTheme()
const isOpen = ref(false)
const focusedIndex = ref(0)
const selectorRef = ref(null)
const triggerRef = ref(null)
const menuRef = ref(null)
const menuId = `theme-menu-${useId()}`

const currentThemeId = computed(() => themeContext?.currentThemeId?.value ?? 'system')
const resolvedScheme = computed(() => themeContext?.resolvedScheme?.value ?? 'light')
const currentAccent = computed(() => themeContext?.currentAccent?.value ?? DEFAULT_ACCENT)
const currentTheme = computed(() => themes.find((t) => t.id === currentThemeId.value) || themes[0])
const optionCount = themes.length + accents.length

function menuItems() {
  return Array.from(menuRef.value?.querySelectorAll('[role="menuitemradio"]') || [])
}

function activeThemeIndex() {
  const index = themes.findIndex((theme) => theme.id === currentThemeId.value)
  return index >= 0 ? index : 0
}

function focusItem(index) {
  const items = menuItems()
  if (!items.length) return
  const normalized = ((index % items.length) + items.length) % items.length
  focusedIndex.value = normalized
  items[normalized]?.focus()
}

async function openMenu(target = 'active') {
  isOpen.value = true
  const initialIndex = target === 'first'
    ? 0
    : target === 'last'
      ? Math.max(0, optionCount - 1)
      : activeThemeIndex()
  focusedIndex.value = initialIndex
  await nextTick()
  focusItem(initialIndex)
}

function closeMenu({ restoreFocus = false } = {}) {
  if (!isOpen.value) return
  isOpen.value = false
  if (restoreFocus) {
    triggerRef.value?.focus()
  }
}

function toggleMenu() {
  if (isOpen.value) closeMenu()
  else openMenu('active')
}

function selectTheme(id) {
  themeContext?.setTheme(id)
  closeMenu({ restoreFocus: true })
}

function selectAccent(id) {
  themeContext?.setAccent?.(id)
  closeMenu({ restoreFocus: true })
}

function handleKeydown(event) {
  if (event.key === 'Escape' && isOpen.value) {
    event.preventDefault()
    event.stopPropagation()
    closeMenu({ restoreFocus: true })
    return
  }

  if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key)) return
  event.preventDefault()

  if (!isOpen.value) {
    if (event.key === 'ArrowUp' || event.key === 'End') {
      openMenu('last')
    } else if (event.key === 'Home') {
      openMenu('first')
    } else {
      openMenu('active')
    }
    return
  }

  const items = menuItems()
  if (!items.length) return
  const current = items.indexOf(document.activeElement)
  const baseIndex = current >= 0 ? current : focusedIndex.value

  if (event.key === 'Home') {
    focusItem(0)
  } else if (event.key === 'End') {
    focusItem(items.length - 1)
  } else if (event.key === 'ArrowDown') {
    focusItem(baseIndex + 1)
  } else if (event.key === 'ArrowUp') {
    focusItem(baseIndex - 1)
  }
}

function handleFocusOut(event) {
  if (isOpen.value && !selectorRef.value?.contains(event.relatedTarget)) {
    closeMenu()
  }
}

function handleClickOutside(e) {
  if (isOpen.value && selectorRef.value && !selectorRef.value.contains(e.target)) {
    closeMenu()
  }
}

onMounted(() => {
  document.addEventListener('click', handleClickOutside)
})

onUnmounted(() => {
  document.removeEventListener('click', handleClickOutside)
})
</script>

<style scoped>
.theme-selector {
  position: relative;
}

.theme-trigger {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: var(--control-height-icon);
  height: var(--control-height-icon);
  border-radius: var(--radius-md);
  border: 1px solid transparent;
  background: transparent;
  color: var(--color-text-secondary);
  cursor: pointer;
  transition: background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.theme-trigger:hover,
.theme-trigger--open {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.theme-menu {
  position: absolute;
  top: calc(100% + var(--space-1-5));
  right: 0;
  z-index: var(--z-dropdown);
  min-width: 12rem;
  padding: var(--space-1);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface-raised);
  box-shadow: var(--shadow-lg);
}

.theme-menu__item {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  width: 100%;
  min-height: 2rem;
  padding: 0 var(--space-2-5);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  text-align: left;
  cursor: pointer;
}

.theme-menu__item:hover,
.theme-menu__item:focus-visible {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
  outline: none;
}

.theme-menu__item--active {
  color: var(--color-text-primary);
  font-weight: var(--font-medium);
}

.theme-menu__label {
  flex: 1;
}

.theme-menu__heading {
  padding: var(--space-1-5) var(--space-2-5) var(--space-1);
  color: var(--color-text-tertiary);
  font-size: var(--text-2xs);
  font-weight: var(--font-medium);
  letter-spacing: 0.02em;
}

/* Mode swatch: canvas of that scheme with a dot of the page accent. */
.theme-menu__swatch--mode {
  background: radial-gradient(circle at 50% 50%, var(--color-primary) 0 32%, var(--color-bg-canvas) 34%);
}

.theme-menu__sep {
  height: 1px;
  margin: var(--space-1) 0;
  background: var(--color-border-subtle);
}

/* Swatches paint with the target tokens via data-theme / data-accent. */
.theme-menu__swatch {
  display: inline-flex;
  width: 16px;
  height: 16px;
  border-radius: var(--radius-full);
  background: var(--color-brand-bg);
  box-shadow: inset 0 0 0 1px rgb(0 0 0 / 0.08), 0 0 0 2px var(--color-bg-canvas);
  overflow: hidden;
  flex-shrink: 0;
}

.theme-menu__swatch--split {
  background: none;
}

.theme-menu__swatch--split > span {
  flex: 1;
  background: var(--color-bg-canvas);
}

.theme-menu__check {
  color: var(--color-primary);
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
</style>
