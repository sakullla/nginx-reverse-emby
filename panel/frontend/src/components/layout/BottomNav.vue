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
      <span class="nav-item__icon"><NavIcon :name="item.icon" /></span>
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
      <span class="nav-item__icon"><NavIcon name="more" /></span>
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
          <div class="more-sheet__grip" aria-hidden="true"></div>
          <header class="more-sheet__header">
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
                <span v-if="group.externalList && group.items?.length" class="more-sheet__group-count" aria-hidden="true">
                  {{ group.items.length }}
                </span>
              </div>

              <!-- Short-label primary grid (4-up compact tiles) -->
              <ul v-if="group.layout === 'tiles'" class="more-sheet__grid">
                <li v-for="item in group.items" :key="item.key">
                  <RouterLink
                    :to="item.to"
                    class="more-sheet__item more-sheet__tile"
                    :class="{ 'more-sheet__item--active': isActive(item) }"
                    :aria-current="isActive(item) ? 'page' : undefined"
                    @click="closeMore()"
                  >
                    <span class="more-sheet__item-icon"><NavIcon :name="item.icon" /></span>
                    <span class="more-sheet__item-label">{{ item.label }}</span>
                  </RouterLink>
                </li>
              </ul>

              <!-- 2-column horizontal pills for Observe -->
              <ul v-else-if="group.layout === 'compact'" class="more-sheet__pair">
                <li v-for="item in group.items" :key="item.key">
                  <RouterLink
                    :to="item.to"
                    class="more-sheet__item more-sheet__pill"
                    :class="{ 'more-sheet__item--active': isActive(item) }"
                    :aria-current="isActive(item) ? 'page' : undefined"
                    @click="closeMore()"
                  >
                    <span class="more-sheet__item-icon"><NavIcon :name="item.icon" /></span>
                    <span class="more-sheet__item-label">{{ item.label }}</span>
                  </RouterLink>
                </li>
              </ul>

              <!-- Full-width readable list rows for domain groups, Plugin Apps & System -->
              <div v-else class="more-sheet__card">
                <ul class="more-sheet__list" :class="{ 'more-sheet__list--apps': group.externalList }">
                  <li v-for="item in group.items" :key="item.key">
                    <a
                      v-if="item.external || item.href"
                      :href="item.href"
                      class="more-sheet__item more-sheet__row more-sheet__row--app"
                      :title="item.title || item.label"
                      @click="closeMore()"
                    >
                      <span class="more-sheet__item-icon"><NavIcon :name="item.icon || 'pluginApps'" /></span>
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
                      <span class="more-sheet__item-icon"><NavIcon :name="item.icon" /></span>
                      <span class="more-sheet__row-label">{{ item.label }}</span>
                      <span class="more-sheet__row-trail i-ph-caret-right" aria-hidden="true"></span>
                    </RouterLink>
                  </li>
                </ul>
              </div>
            </section>
          </nav>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup>
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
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
const sheetRef = ref(null)
const moreTriggerRef = ref(null)
const sheetTitleId = 'mobile-more-drawer-title'
const { refreshActor } = useAccessControl()
const { routes: pluginUIRoutes } = usePluginUIRoutes(moreOpen)

const sections = computed(() => buildNavSections(t, pluginUIRoutes.value || []))
const footerItems = computed(() => buildNavFooter(t))

const barItems = computed(() => {
  const all = sections.value.flatMap((section) => section.items)
  return BOTTOM_NAV_KEYS.map((key) => all.find((item) => item.key === key)).filter(Boolean)
})

// Mirror the domain-grouped sidebar: 2-column pills for compact two-item groups
// (primary, observe) and full-width readable list rows for Network, Security,
// Plugins, Plugin Apps and System so longer labels never wrap awkwardly.
const drawerGroups = computed(() => {
  const groupLabels = {
    primary: t('shell.more.groups.primary'),
    network: t('shell.nav.network'),
    security: t('shell.nav.security'),
    observe: t('shell.more.groups.observe'),
    plugins: t('shell.nav.plugins'),
    pluginApps: t('shell.nav.pluginApps')
  }
  const groupLayouts = {
    primary: 'compact',
    observe: 'compact'
  }
  return [
    ...sections.value.map((section) => ({
      key: section.key,
      label: groupLabels[section.key] || section.label,
      layout: groupLayouts[section.key] || 'list',
      externalList: Boolean(section.externalList),
      items: section.items
    })),
    {
      key: 'system',
      label: t('shell.more.groups.system'),
      layout: 'list',
      externalList: false,
      items: footerItems.value
    }
  ].filter((group) => group.items.length)
})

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
  moreOpen.value = true
  await nextTick()
  const links = navLinks()
  const current = links.find((link) => link.getAttribute('aria-current') === 'page')
  ;(current || links[0] || sheetRef.value)?.focus?.()
}

function closeMore(restoreFocus = false) {
  if (!moreOpen.value) return
  moreOpen.value = false
  if (restoreFocus) nextTick(() => moreTriggerRef.value?.focus())
}

function toggleMore() {
  if (moreOpen.value) closeMore(true)
  else openMore()
}

function handleSheetKeydown(event) {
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

onMounted(() => {
  refreshActor().catch(() => undefined)
})
</script>

<style scoped>
.bottom-nav {
  display: none;
  position: fixed;
  bottom: 0;
  left: 0;
  right: 0;
  height: calc(var(--bottom-nav-height) + env(safe-area-inset-bottom, 0px));
  padding: 0 var(--space-2) env(safe-area-inset-bottom, 0);
  background: var(--color-bg-chrome);
  border-top: 1px solid var(--color-border-default);
  box-shadow: 0 -4px 24px rgb(var(--shadow-color) / var(--shadow-alpha-sm));
  backdrop-filter: blur(var(--chrome-blur)) saturate(140%);
  -webkit-backdrop-filter: blur(var(--chrome-blur)) saturate(140%);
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
  width: 1.25rem;
  height: 1.25rem;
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
  color: var(--color-primary);
  font-weight: var(--font-semibold);
}

.nav-item.active .nav-item__icon {
  background: var(--color-primary-subtle);
  color: var(--color-primary);
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--color-primary) 26%, transparent);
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
}

.more-sheet {
  width: 100%;
  max-width: 40rem;
  max-height: min(85dvh, 46rem);
  display: flex;
  flex-direction: column;
  border-radius: var(--radius-container-lg, var(--radius-container)) var(--radius-container-lg, var(--radius-container)) 0 0;
  background: var(--color-bg-surface-raised);
  box-shadow: 0 0 0 1px var(--color-border-strong), var(--shadow-xl);
  padding-bottom: env(safe-area-inset-bottom, 0px);
  box-sizing: border-box;
  outline: none;
}

.more-sheet__grip {
  width: 2.5rem;
  height: 4px;
  margin: var(--space-2) auto 0;
  border-radius: var(--radius-pill);
  background: var(--color-border-strong);
}

.more-sheet__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-2) var(--space-4) var(--space-1) var(--space-5);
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
  width: var(--control-height-icon);
  height: var(--control-height-icon);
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
  padding: var(--space-2) var(--space-4) var(--space-5);
}

.more-sheet__group + .more-sheet__group {
  margin-top: var(--space-4);
}

.more-sheet__group-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin: 0 0 var(--space-2);
  padding: 0 var(--space-1);
}

.more-sheet__group-title {
  margin: 0;
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-tertiary);
}

.more-sheet__group-count {
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
  font-variant-numeric: tabular-nums;
  color: var(--color-text-muted);
}

/* Primary 4-column compact tiles */
.more-sheet__grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-2);
  margin: 0;
  padding: 0;
  list-style: none;
}

/* Observe 2-column horizontal pills */
.more-sheet__pair {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-2);
  margin: 0;
  padding: 0;
  list-style: none;
}

.more-sheet__tile {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: var(--space-1-5);
  min-height: 4.25rem;
  padding: var(--space-2) var(--space-1);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  text-align: center;
  text-decoration: none;
  box-sizing: border-box;
  transition: background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.more-sheet__pill {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-height: 2.75rem;
  padding: 0 var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  text-decoration: none;
  box-sizing: border-box;
  transition: background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

/* Full-width grouped list for Plugins, Advanced & System */
.more-sheet__card {
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  overflow: hidden;
}

.more-sheet__list {
  margin: 0;
  padding: 0;
  list-style: none;
}

.more-sheet__list > li + li {
  border-top: 1px solid var(--color-border-subtle);
}

.more-sheet__row {
  position: relative;
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  min-height: 2.75rem;
  padding: 0 var(--space-3-5);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  text-decoration: none;
  box-sizing: border-box;
  transition: background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.more-sheet__row--app {
  min-height: 2.5rem;
  font-weight: var(--font-normal);
}

.more-sheet__row-label {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.more-sheet__row-trail {
  width: 0.875rem;
  height: 0.875rem;
  flex-shrink: 0;
  color: var(--color-text-muted);
  opacity: 0.65;
}

.more-sheet__subhead {
  padding: var(--space-1-5) var(--space-3-5);
  border-top: 1px solid var(--color-border-default);
  border-bottom: 1px solid var(--color-border-subtle);
  background: color-mix(in srgb, var(--color-text-primary) 2.5%, transparent);
  color: var(--color-text-muted);
  font-size: 0.6875rem;
  font-weight: var(--font-semibold);
}

.more-sheet__item:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.more-sheet__item:focus-visible {
  outline: none;
  box-shadow: inset 0 0 0 2px var(--color-primary);
  color: var(--color-text-primary);
}

.more-sheet__item-icon {
  display: inline-flex;
  color: var(--color-text-tertiary);
  flex-shrink: 0;
}

.more-sheet__tile .more-sheet__item-icon :deep(.nav-icon-glyph) {
  width: 1.25rem;
  height: 1.25rem;
}

.more-sheet__item-label {
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.more-sheet__item--active {
  background: var(--color-nav-selected);
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
}

.more-sheet__item--active .more-sheet__item-icon {
  color: var(--color-primary);
}

.more-sheet__row.more-sheet__item--active::before {
  content: '';
  position: absolute;
  left: 0;
  top: 0.5rem;
  bottom: 0.5rem;
  width: 2px;
  border-radius: var(--radius-full);
  background: var(--color-nav-indicator);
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
