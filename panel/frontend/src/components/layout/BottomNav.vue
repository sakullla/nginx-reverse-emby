<template>
  <nav class="bottom-nav" :aria-label="t('nav.mainNavAria')" data-testid="bottom-nav">
    <RouterLink
      v-for="item in barItems"
      :key="item.key"
      :to="item.to"
      class="nav-item"
      :class="{ active: isActive(item) }"
      :aria-current="isActive(item) ? 'page' : undefined"
    >
      <span class="nav-item__icon"><NavIcon :name="item.icon" :filled="isActive(item)" /></span>
      <span class="nav-item__label">{{ item.label }}</span>
    </RouterLink>
    <button
      ref="moreTriggerRef"
      type="button"
      class="nav-item nav-item--more"
      :class="{ active: isMoreActive }"
      :aria-label="t('common.more')"
      aria-haspopup="dialog"
      :aria-expanded="moreOpen ? 'true' : 'false'"
      aria-controls="mobile-more-drawer"
      data-testid="bottom-nav-more"
      @click="toggleMore"
    >
      <span class="nav-item__icon"><NavIcon name="more" :filled="isMoreActive" /></span>
      <span class="nav-item__label">{{ t('common.more') }}</span>
    </button>
  </nav>

  <Teleport to="body">
    <Transition name="more-sheet">
      <div v-if="moreOpen" class="more-sheet-backdrop" data-testid="more-sheet-backdrop" @click.self="closeMore(true)">
        <div
          id="mobile-more-drawer"
          ref="sheetRef"
          class="more-sheet"
          role="dialog"
          aria-modal="true"
          :aria-labelledby="sheetTitleId"
          tabindex="-1"
          data-testid="more-drawer"
          @keydown="handleSheetKeydown"
        >
          <header
            role="presentation"
            class="more-sheet__header"
            @touchstart.passive="startSwipe"
            @touchend.passive="finishSwipe"
            @touchcancel="swipeY = null"
          >
            <h2 :id="sheetTitleId" class="more-sheet__title">{{ t('shell.more.title') }}</h2>
            <button
              type="button"
              class="more-sheet__close"
              :aria-label="t('common.close')"
              data-testid="more-drawer-close"
              @click="closeMore(true)"
            >
              <span class="i-ph-x" aria-hidden="true"></span>
            </button>
          </header>
          <nav class="more-sheet__body" :aria-label="t('nav.moreNavAria')">
            <section
              v-for="group in drawerGroups"
              :key="group.key"
              class="more-sheet__group"
              :data-nav-section="group.key"
              :aria-labelledby="`more-group-${group.key}`"
            >
              <div class="more-sheet__group-head">
                <h3 :id="`more-group-${group.key}`" class="more-sheet__group-title">{{ group.label }}</h3>
              </div>

              <ul class="more-sheet__list" :class="{ 'more-sheet__list--apps': group.externalList }">
                <li v-for="item in group.items" :key="item.key">
                  <a
                    v-if="item.external || item.href"
                    :href="item.href"
                    class="more-sheet__item more-sheet__row more-sheet__row--app"
                    :title="item.title || item.label"
                    @click="closeMore()"
                  >
                    <NavIcon :name="item.icon || 'pluginApps'" />
                    <span class="more-sheet__row-label">{{ item.label }}</span>
                    <span class="more-sheet__row-trail i-ph-arrow-up-right" aria-hidden="true"></span>
                  </a>
                  <RouterLink
                    v-else
                    :to="item.to"
                    class="more-sheet__item more-sheet__row"
                    :class="{ 'more-sheet__item--active': isActive(item) }"
                    :aria-current="isActive(item) ? 'page' : undefined"
                    @click="closeMore()"
                  >
                    <NavIcon :name="item.icon" />
                    <span class="more-sheet__row-label">{{ item.label }}</span>
                  </RouterLink>
                </li>
              </ul>
            </section>
          </nav>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup>
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { useModalStack } from '../../composables/useModalStack'
import { useAccessControl } from '../../context/useAccessControl'
import { usePluginUIRoutes } from '../../hooks/usePluginUIRoutes'
import { useI18n } from '../../i18n'
import NavIcon from './NavIcon.vue'
import {
  BOTTOM_NAV_KEYS,
  buildNavFooter,
  buildNavSections,
  isNavItemActive
} from './navigation'

const { t } = useI18n()
const route = useRoute()
const moreOpen = ref(false)
const sheet = useModalStack('navigation')
const sheetRef = ref(null)
const moreTriggerRef = ref(null)
let swipeY = null
const sheetTitleId = 'mobile-more-drawer-title'
const { refreshActor } = useAccessControl()
const { routes: pluginUIRoutes } = usePluginUIRoutes(moreOpen)

const sections = computed(() => buildNavSections(t, pluginUIRoutes.value || []))
const footerItems = computed(() => buildNavFooter(t))

const barItems = computed(() => {
  const all = sections.value.flatMap((section) => section.items)
  return BOTTOM_NAV_KEYS.map((key) => all.find((item) => item.key === key)).filter(Boolean)
})

const drawerGroups = computed(() => [
  ...sections.value.map((section) => ({
    ...section,
    label: section.label || t('shell.more.groups.primary')
  })),
  {
    key: 'system',
    label: t('shell.more.groups.system'),
    items: footerItems.value
  }
].filter((group) => group.items.length))

function isActive(item) {
  return isNavItemActive(item, route)
}

const isMoreActive = computed(() => {
  const onBar = barItems.value.some((item) => isActive(item))
  if (onBar) return false
  return drawerGroups.value.some((group) => group.items.some((item) => isActive(item)))
})

function focusables() {
  return [...(sheetRef.value?.querySelectorAll('a[href], button:not([disabled])') || [])]
}

function navLinks() {
  return [...(sheetRef.value?.querySelectorAll('.more-sheet__item') || [])]
}

async function openMore() {
  sheet.register()
  moreOpen.value = true
  await nextTick()
  const links = navLinks()
  const current = links.find((link) => link.getAttribute('aria-current') === 'page')
  const target = current || links[0] || sheetRef.value
  target?.focus?.()
}

function closeMore(restoreFocus = false) {
  if (!moreOpen.value) return
  sheet.unregister()
  moreOpen.value = false
  if (restoreFocus) nextTick(() => moreTriggerRef.value?.focus())
}

function startSwipe(event) {
  swipeY = event.touches.length === 1 ? event.touches[0].clientY : null
}

function finishSwipe(event) {
  if (swipeY !== null && event.changedTouches[0]?.clientY - swipeY > 48) closeMore(true)
  swipeY = null
}

function toggleMore() {
  if (moreOpen.value) closeMore(true)
  else openMore()
}

function handleSheetKeydown(event) {
  if (!sheet.isTopModal()) return
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    closeMore(true)
    return
  }
  if (event.key === 'Tab') {
    const items = focusables()
    if (!items.length) return
    const first = items[0]
    const last = items[items.length - 1]
    if (event.shiftKey && document.activeElement === first) {
      event.preventDefault()
      last.focus()
    } else if (!event.shiftKey && document.activeElement === last) {
      event.preventDefault()
      first.focus()
    }
    return
  }
  if (!['ArrowDown', 'ArrowUp', 'ArrowRight', 'ArrowLeft', 'Home', 'End'].includes(event.key)) return
  const links = navLinks()
  if (!links.length) return
  event.preventDefault()
  const current = links.indexOf(document.activeElement)
  let index
  if (event.key === 'Home') index = 0
  else if (event.key === 'End') index = links.length - 1
  else {
    const step = event.key === 'ArrowDown' || event.key === 'ArrowRight' ? 1 : -1
    index = current < 0 ? 0 : (current + step + links.length) % links.length
  }
  links[index]?.focus()
}

watch(() => route.fullPath, () => closeMore())
onUnmounted(sheet.unregister)

onMounted(() => {
  refreshActor().catch(() => undefined)
})
</script>

<style scoped>
.bottom-nav {
  display: none;
  position: relative;
  flex-shrink: 0;
  height: calc(var(--bottom-nav-height) + env(safe-area-inset-bottom, 0px));
  padding: 0 var(--space-2) env(safe-area-inset-bottom, 0);
  padding-inline: max(var(--space-2), env(safe-area-inset-left)) max(var(--space-2), env(safe-area-inset-right));
  background: var(--color-bg-surface);
  border-top: 1px solid var(--color-border-default);
  box-shadow: 0 -2px 8px -4px rgb(var(--shadow-color) / var(--shadow-alpha-xs));
  z-index: var(--z-fixed);
  box-sizing: border-box;
}

@media (max-width: 1023px) {
  .bottom-nav { display: flex; justify-content: space-evenly; }
}

.nav-item {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 2px;
  min-width: 0;
  padding: var(--space-1-5) var(--space-1);
  border: 0;
  background: transparent;
  color: var(--color-text-tertiary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  text-decoration: none;
  cursor: pointer;
  -webkit-tap-highlight-color: transparent;
  transition: color var(--duration-fast) var(--ease-default);
}

.nav-item__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 3rem;
  height: 1.75rem;
  border-radius: var(--radius-pill);
  transition: background var(--duration-normal) var(--ease-default);
}

.nav-item__icon :deep(.nav-icon-glyph) {
  width: 1.375rem;
  height: 1.375rem;
}

.nav-item__label {
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.nav-item:focus-visible {
  outline: none;
}

.nav-item:focus-visible .nav-item__icon {
  box-shadow: var(--shadow-focus);
}

.nav-item.active {
  color: var(--color-nav-selected-text);
  font-weight: var(--font-semibold);
}

.nav-item.active .nav-item__icon {
  background: var(--color-nav-selected);
  color: var(--color-nav-selected-text);
}

@media (min-width: 641px) {
  .nav-item {
    flex-direction: row;
    max-width: 12rem;
    font-size: var(--text-base);
    gap: var(--space-2);
  }

  .nav-item__icon {
    width: 2rem;
  }
}

/* Use the space in the header without moving keyboard focus or remounting
   the open drawer during rotation. Keep the same four navigation actions. */
@media (568px <= width < 1024px) and (max-height: 480px) {
  .bottom-nav {
    --nav-brand-space: 6rem;
    position: absolute;
    top: env(safe-area-inset-top, 0px);
    left: calc(max(var(--content-gutter), env(safe-area-inset-left)) + var(--nav-brand-space));
    right: calc(max(var(--space-2), env(safe-area-inset-right)) + 9rem);
    z-index: calc(var(--z-fixed) + 2);
    margin: 0 auto;
    height: var(--header-height);
    max-width: 34rem;
    padding: 0;
    background: transparent;
    border: 0;
    box-shadow: none;
  }
  .nav-item {
    flex-direction: row;
    gap: var(--space-1);
    font-size: var(--text-sm);
    padding: 0 var(--space-1);
  }
  .nav-item__label { min-width: 0; }
  .nav-item__icon { width: 1.625rem; flex-shrink: 0; }
  .nav-item__icon :deep(.nav-icon-glyph) { width: 1.125rem; height: 1.125rem; }
}

@media (568px <= width < 768px) and (max-height: 480px) {
  .bottom-nav { --nav-brand-space: 2.5rem; }
  .nav-item { font-size: var(--text-xs); padding-inline: 0; }
}

/* ---------- More drawer (bottom sheet) ---------- */
.more-sheet-backdrop {
  position: fixed;
  inset: 0;
  z-index: var(--z-modal);
  display: flex;
  align-items: flex-end;
  justify-content: center;
  background: var(--color-overlay);
  backdrop-filter: blur(4px);
  -webkit-backdrop-filter: blur(4px);
}

.more-sheet {
  width: 100%;
  max-width: 40rem;
  max-height: min(90dvh, 46rem);
  display: flex;
  flex-direction: column;
  border-radius: var(--radius-container-lg, var(--radius-container)) var(--radius-container-lg, var(--radius-container)) 0 0;
  background: var(--color-bg-surface-raised);
  border-top: 1px solid var(--color-border-default);
  box-shadow: var(--shadow-xl);
  padding-bottom: env(safe-area-inset-bottom, 0px);
  box-sizing: border-box;
  outline: none;
}

.more-sheet__header::before {
  content: '';
  position: absolute;
  left: 50%;
  top: var(--space-2);
  transform: translateX(-50%);
  width: 2.25rem;
  height: 4px;
  border-radius: var(--radius-pill);
  background: var(--color-border-default);
}

.more-sheet__header {
  position: relative;
  touch-action: none;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-4) var(--space-3) 0 var(--space-5);
}

.more-sheet__title {
  margin: 0;
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.more-sheet__close {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2.75rem;
  height: 2.75rem;
  border: 0;
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--color-text-secondary);
  cursor: pointer;
}

.more-sheet__close:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.more-sheet__body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overscroll-behavior: contain;
  padding: var(--space-2) max(var(--space-4), env(safe-area-inset-right)) var(--space-5) max(var(--space-4), env(safe-area-inset-left));
  scroll-padding-block: var(--space-3);
}

.more-sheet__group + .more-sheet__group {
  margin-top: var(--space-4);
}

.more-sheet__group-head {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  margin: 0 0 var(--space-2);
  padding: 0 var(--space-1);
}

.more-sheet__group-head::after {
  content: '';
  height: 1px;
  flex: 1;
  background: var(--color-border-subtle);
}

.more-sheet__group-title {
  margin: 0;
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-tertiary);
}

.more-sheet__list {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-2);
  margin: 0;
  padding: 0;
  list-style: none;
}

.more-sheet__list--apps { grid-template-columns: minmax(0, 1fr); }
.more-sheet__list > :only-child { grid-column: 1 / -1; }
@media (max-width: 639px) {
  .more-sheet__list > :last-child:nth-child(odd) { grid-column: 1 / -1; }
}

.more-sheet__item {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  height: 100%;
  min-height: 3rem;
  padding: var(--space-2) var(--space-3);
  box-sizing: border-box;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  color: var(--color-text-primary);
  background: var(--color-bg-surface);
  font-size: var(--text-base);
  line-height: 1.35;
  font-weight: var(--font-medium);
  text-decoration: none;
  transition: background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.more-sheet__item :deep(.nav-icon-glyph) { color: var(--color-text-secondary); }

.more-sheet__item:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.more-sheet__row-label {
  min-width: 0;
  flex: 1;
  overflow-wrap: anywhere;
}

.more-sheet__row-trail {
  width: 1rem;
  height: 1rem;
  flex-shrink: 0;
  color: var(--color-text-muted);
}

.more-sheet__item--active,
.more-sheet__item--active:hover {
  border-color: var(--color-border-strong);
  background: var(--color-nav-selected);
  color: var(--color-nav-selected-text);
  font-weight: var(--font-semibold);
}

.more-sheet__item--active :deep(.nav-icon-glyph) {
  color: var(--color-nav-selected-text);
}

.more-sheet__item--active::after {
  content: '';
  width: 6px;
  height: 10px;
  flex-shrink: 0;
  border: solid currentColor;
  border-width: 0 2px 2px 0;
  transform: rotate(45deg) translateY(-1px);
}

@media (max-width: 359px) {
  .more-sheet__item {
    font-size: var(--text-sm);
    padding-inline: var(--space-2);
    gap: var(--space-2);
  }
}

@media (min-width: 640px) {
  .more-sheet__list--apps { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .more-sheet__list:not(.more-sheet__list--apps):has(> :nth-child(3)) {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}

.more-sheet-enter-active,
.more-sheet-leave-active {
  transition: opacity var(--duration-normal) var(--ease-default);
}

.more-sheet-enter-active .more-sheet,
.more-sheet-leave-active .more-sheet {
  transition: transform var(--duration-normal) var(--ease-default);
}

.more-sheet-enter-from,
.more-sheet-leave-to {
  opacity: 0;
}

.more-sheet-enter-from .more-sheet,
.more-sheet-leave-to .more-sheet {
  transform: translateY(24px);
}

@media (prefers-reduced-motion: reduce) {
  .more-sheet-enter-active,
  .more-sheet-leave-active,
  .more-sheet-enter-active .more-sheet,
  .more-sheet-leave-active .more-sheet {
    transition: none;
  }
}
</style>
