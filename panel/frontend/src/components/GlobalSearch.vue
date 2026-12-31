<template>
  <Teleport to="body">
    <div
      v-if="open"
      class="global-search-overlay"
      :style="[overlayStyle, viewport]"
      role="dialog"
      aria-modal="true"
      :aria-label="t('globalSearch.dialogAria')"
      @click.self="close"
    >
      <div ref="panelRef" class="global-search-panel" @keydown="handlePanelKeydown">
        <div class="global-search-input-wrap">
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
            <circle cx="11" cy="11" r="8" />
            <line x1="21" y1="21" x2="16.65" y2="16.65" />
          </svg>
          <input
            ref="inputRef"
            v-model="query"
            name="global-search"
            type="text"
            autocomplete="off"
            autocapitalize="none"
            spellcheck="false"
            enterkeyhint="search"
            class="global-search-input"
            :placeholder="t(touchLayout ? 'globalSearch.placeholderShort' : 'globalSearch.placeholder')"
            :aria-label="t('globalSearch.dialogAria')"
            role="combobox"
            :aria-haspopup="hasQuery ? 'grid' : 'listbox'"
            :aria-busy="isLoading"
            :aria-expanded="hasResults ? 'true' : 'false'"
            :aria-controls="hasResults ? 'global-search-results' : undefined"
            aria-autocomplete="list"
            :aria-activedescendant="hasResults && activeIndex >= 0 ? `gs-item-${activeIndex}` : undefined"
          >
          <button
            v-if="query"
            type="button"
            class="clear-btn"
            :aria-label="t('globalSearch.clearAria')"
            @click="clearQuery"
          >
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" aria-hidden="true">
              <line x1="18" y1="6" x2="6" y2="18" />
              <line x1="6" y1="6" x2="18" y2="18" />
            </svg>
          </button>
          <button v-if="touchLayout" type="button" class="gs-close" @click="close">
            {{ t('common.cancel') }}
          </button>
        </div>

        <div v-if="commandsOnly" class="gs-mode">
          <span class="i-ph-command" aria-hidden="true"></span>
          <strong>{{ t('globalSearch.commandsOnly') }}</strong>
          <button type="button" data-testid="gs-all-resources" @click="applyRecentSearch(searchTerm)">
            {{ t('globalSearch.searchAll') }}
            <span class="i-ph-arrow-right" aria-hidden="true"></span>
          </button>
        </div>
        <div
          v-else-if="showScopeBar"
          class="gs-scopes"
          role="group"
          :aria-label="t('globalSearch.scopesAria')"
          data-testid="global-search-scopes"
        >
          <button
            v-for="scope in scopeOptions"
            :key="scope.id"
            type="button"
            class="gs-scope-pill"
            :class="{ 'gs-scope-pill--active': activeScope === scope.id }"
            :aria-pressed="activeScope === scope.id ? 'true' : 'false'"
            :data-testid="`gs-scope-${scope.id}`"
            @click="selectScope(scope.id, $event.currentTarget)"
          >
            <span>{{ scope.label }}</span>
            <span class="gs-scope-pill__count">{{ scope.count }}</span>
          </button>
        </div>

        <span class="visually-hidden" role="status">
          <template v-if="copiedServiceId != null">{{ t('globalSearch.actions.copied') }}</template>
          <template v-else-if="hasQuery && hasResults && !isLoading">{{ t('globalSearch.matchCount', { count: flatEntries.length }) }}</template>
        </span>
        <div v-if="manualCopy" class="gs-manual-copy" role="status">
          <label for="gs-address">{{ t('ui.copy.failed') }}</label>
          <input
            id="gs-address"
            ref="manualCopyRef"
            :value="manualCopy"
            readonly
            @focus="$event.target.select()"
          >
        </div>
        <div ref="bodyRef" class="global-search-body">
          <div
            v-if="failedResources.length"
            class="global-search-partial"
            :class="{ 'global-search-partial--empty': !indexedResults.length }"
            role="status"
          >
            <span class="i-ph-warning-circle" aria-hidden="true"></span>
            <span class="global-search-partial__text">
              <strong>{{ t('globalSearch.partialWarning') }}</strong>
              <span>{{ failedResources.map(name => t('globalSearch.groups.' + name)).join(' · ') }}</span>
            </span>
            <button type="button" class="global-search-partial__retry" @click="refreshSearch">
              {{ t('globalSearch.retry') }}
            </button>
          </div>
          <div v-if="isLoading" class="gs-loading" role="status">
            <div class="spinner" aria-hidden="true"></div>
            <span>{{ t('globalSearch.searching') }}</span>
          </div>
          <template v-if="!hasQuery">
            <div v-if="recentSearches.length" class="gs-recent" data-testid="global-search-recent">
              <div class="gs-recent__head">
                <span class="gs-recent__title">{{ t('globalSearch.recentTitle') }}</span>
                <button
                  type="button"
                  class="gs-recent__clear"
                  data-testid="global-search-recent-clear"
                  @click="clearRecentSearches"
                >
                  {{ t('globalSearch.recentClear') }}
                </button>
              </div>
              <div class="gs-recent__list">
                <button
                  v-for="term in recentSearches"
                  :key="term"
                  type="button"
                  class="gs-recent__chip"
                  data-testid="global-search-recent-chip"
                  @click="applyRecentSearch(term)"
                >
                  {{ term }}
                </button>
              </div>
            </div>

            <div
              class="gs-quick-actions"
              role="group"
              :aria-label="t('globalSearch.quickActionsAria')"
              data-testid="global-search-quick-actions"
            >
              <div class="gs-quick-actions__title">
                {{ t('globalSearch.quickActionsTitle') }}
                <button type="button" class="gs-command-hint" data-testid="gs-commands-only" @click="applyRecentSearch('> ')">
                  <kbd>&gt;</kbd>
                  {{ t('globalSearch.commandsOnly') }}
                </button>
              </div>
              <div class="gs-quick-actions__grid">
                <button
                  v-for="action in quickActions"
                  :key="action.id"
                  type="button"
                  class="gs-quick-action"
                  :class="{ 'gs-quick-action--accent': action.accent }"
                  :data-testid="`gs-quick-action-${action.id}`"
                  @click="runQuickAction(action)"
                >
                  <span class="gs-quick-action__icon" aria-hidden="true">
                    <span :class="action.icon"></span>
                  </span>
                  <span class="gs-quick-action__text">
                    <strong class="gs-quick-action__label">{{ action.label }}</strong>
                    <span class="gs-quick-action__desc">{{ action.desc }}</span>
                  </span>
                </button>
              </div>
            </div>

            <div
              id="global-search-results"
              class="global-search-results"
              role="listbox"
              :aria-label="t('globalSearch.quickNavAria')"
            >
              <div class="result-group">
                <div class="result-group__title">{{ t('globalSearch.quickNavTitle') }}</div>
                <div
                  v-for="(nav, idx) in quickNavItems"
                  :key="nav.id"
                  :id="`gs-item-${idx}`"
                  class="result-item result-item--quick-nav"
                  :class="{ 'result-item--active': idx === activeIndex }"
                  role="option"
                  :aria-selected="idx === activeIndex"
                  @click="navigateToQuickNav(nav)"
                  @mousemove="activeIndex = idx"
                >
                  <span class="gs-item-tray" aria-hidden="true">
                    <NavIcon :name="navIcons[nav.id] || nav.id" />
                  </span>
                  <div class="result-item__info">
                    <div class="result-item__url">{{ nav.label }}</div>
                    <div class="result-item__backend">{{ nav.description }}</div>
                  </div>
                  <span class="result-item__enter i-ph-arrow-elbow-down-left" aria-hidden="true"></span>
                </div>
              </div>
              <div v-if="pluginAppItems.length" class="result-group" data-testid="global-search-plugin-apps">
                <div class="result-group__title">{{ t('shell.nav.pluginApps') }}</div>
                <div
                  v-for="(app, appIdx) in pluginAppItems"
                  :key="app.key"
                  :id="`gs-item-${quickNavItems.length + appIdx}`"
                  class="result-item result-item--plugin-app"
                  :class="{ 'result-item--active': quickNavItems.length + appIdx === activeIndex }"
                  role="option"
                  :aria-selected="quickNavItems.length + appIdx === activeIndex"
                  @click="navigateToPluginApp(app)"
                  @mousemove="activeIndex = quickNavItems.length + appIdx"
                >
                  <span class="gs-item-tray" aria-hidden="true">
                    <NavIcon name="plugins" />
                  </span>
                  <div class="result-item__info">
                    <div class="result-item__url">{{ app.label }}</div>
                    <div class="result-item__backend">{{ app.href }}</div>
                  </div>
                  <span class="result-item__ext i-ph-arrow-up-right" aria-hidden="true"></span>
                </div>
              </div>
            </div>
          </template>
          <div
            v-else-if="!indexedResults.length && !isLoading && !failedResources.length"
            class="global-search-state"
            role="status"
            data-testid="global-search-empty"
          >
            <svg width="40" height="40" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
              <circle cx="11" cy="11" r="8" />
              <line x1="21" y1="21" x2="16.65" y2="16.65" />
            </svg>
            <p class="global-search-state__title">{{ t('globalSearch.empty') }}</p>
            <p class="global-search-state__hint">{{ t(commandsOnly ? 'globalSearch.commandEmpty' : 'globalSearch.emptyHint') }}</p>
            <button class="gs-reset" type="button" @click="clearQuery">{{ t('globalSearch.clearAria') }}</button>
          </div>
          <!-- A result can offer its own copy and open actions. Keep those controls
               in a separate cell instead of nesting them inside a listbox option. -->
          <div v-else-if="indexedResults.length" id="global-search-results" class="global-search-results" role="grid" :aria-label="t('globalSearch.resultsAria')">
            <div v-for="group in indexedResults" :key="group.key" class="result-group" role="rowgroup" :aria-label="group.label">
              <div role="row">
                <div v-if="group.type === 'quick-nav'" role="columnheader" class="result-group__title">{{ group.label }}</div>
                <div v-else role="columnheader" class="result-group__header-row">
                  <button
                    type="button"
                    class="result-group__header"
                    @click="navigateToResult(group)"
                  >
                    <span class="result-group__name">{{ group.label }}</span>
                    <span class="i-ph-caret-right" aria-hidden="true"></span>
                    <span v-if="!showScopeBar" class="result-group__count">{{ t('globalSearch.countSuffix', { count: group.items.length }) }}</span>
                  </button>
                  <button
                    v-if="group.type === 'service' && hasQuery"
                    type="button"
                    class="result-group__filter-btn"
                    data-testid="gs-filter-in-services"
                    @click="filterInServicesPage"
                  >
                    {{ t('globalSearch.filterInServices') }} →
                  </button>
                </div>
              </div>
              <div
                v-for="entry in group.items"
                :key="`${entry.item._type}-${entry.item.id}`"
                :id="`gs-item-${entry.flatIndex}`"
                class="result-item"
                :class="{
                  'result-item--active': entry.flatIndex === activeIndex,
                  'result-item--command': group.type === 'quick-nav',
                  'result-item--service': group.type === 'service'
                }"
                :data-theme-preset="entry.item.accent || undefined"
                role="row"
                :aria-selected="entry.flatIndex === activeIndex"
                @click="navigateToItem(entry.item)"
                @mousemove="activeIndex = entry.flatIndex"
              >
                <span
                  v-if="group.type === 'quick-nav' && entry.item.accent"
                  class="gs-item-tray gs-item-tray--theme"
                  aria-hidden="true"
                >
                  <span
                    class="gs-accent-swatch"
                    :class="{ 'gs-accent-swatch--active': currentAccent === entry.item.accent }"
                    :data-theme="isDarkTheme ? 'dark' : 'light'"
                    :data-accent="entry.item.accent"
                  ></span>
                </span>
                <span
                  v-else-if="group.type === 'quick-nav'"
                  class="gs-item-tray"
                  aria-hidden="true"
                >
                  <NavIcon :name="navIcons[entry.item.id] || entry.item.id" />
                </span>
                <template v-else>
                  <span class="gs-item-tray" aria-hidden="true">
                    <NavIcon :name="resourceIcon(entry.item)" />
                  </span>
                </template>
                <div class="result-item__info" role="gridcell">
                  <span v-if="group.type !== 'quick-nav'" class="visually-hidden">{{ typeLabel(entry.item) }}</span>
                  <div class="result-item__top">
                    <div class="result-item__url" :title="entry.primary">
                      <template v-for="(seg, sIdx) in highlightSegments(entry.primary)" :key="sIdx">
                        <mark v-if="seg.match" class="gs-mark">{{ seg.text }}</mark>
                        <template v-else>{{ seg.text }}</template>
                      </template>
                    </div>
                    <span
                      v-if="entry.status"
                      class="result-item__status"
                      :class="`result-item__status--${entry.status.tone}`"
                      data-testid="gs-status"
                    ><StatusMark :tone="entry.status.tone" />{{ entry.status.label }}</span>
                    <span
                      v-if="entry.node"
                      class="result-item__node"
                      :title="entry.node"
                      data-testid="gs-node-pill"
                    >
                      <template v-for="(seg, sIdx) in highlightSegments(entry.node)" :key="sIdx">
                        <mark v-if="seg.match" class="gs-mark">{{ seg.text }}</mark>
                        <template v-else>{{ seg.text }}</template>
                      </template>
                    </span>
                  </div>
                  <div
                    class="result-item__backend"
                    :title="entry.item._type === 'agent' ? formatAgentSecondary(entry.item).full : entry.secondary"
                  >
                    <template v-for="(seg, sIdx) in highlightSegments(entry.secondary)" :key="sIdx">
                      <mark v-if="seg.match" class="gs-mark">{{ seg.text }}</mark>
                      <template v-else>{{ seg.text }}</template>
                    </template>
                  </div>
                </div>
                <span v-if="group.type === 'quick-nav'" class="result-item__enter i-ph-arrow-elbow-down-left" aria-hidden="true"></span>
                <div
                  v-else-if="entry.copy"
                  role="gridcell"
                  class="result-item__actions"
                >
                  <button
                    type="button"
                    class="result-item__action"
                    :class="{ 'result-item__action--copied': copiedServiceId === entry.item.id }"
                    :aria-label="copiedServiceId === entry.item.id ? t('globalSearch.actions.copied') : entry.copyLabel"
                    :title="copiedServiceId === entry.item.id ? t('globalSearch.actions.copied') : entry.copyLabel"
                    data-testid="gs-action-copy"
                    @click.stop="handleCopyService(entry)"
                  >
                    <svg v-if="copiedServiceId === entry.item.id" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true">
                      <polyline points="20 6 9 17 4 12" />
                    </svg>
                    <svg v-else width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                      <rect x="9" y="9" width="13" height="13" rx="2" ry="2" />
                      <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
                    </svg>
                  </button>
                  <a
                    v-if="entry.href"
                    :href="entry.href"
                    target="_blank"
                    rel="noopener noreferrer"
                    class="result-item__action"
                    :aria-label="t('globalSearch.actions.openUrl')"
                    :title="t('globalSearch.actions.openUrl')"
                    data-testid="gs-action-open"
                    @click.stop
                  >
                    <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                      <path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6" />
                      <polyline points="15 3 21 3 21 9" />
                      <line x1="10" y1="14" x2="21" y2="3" />
                    </svg>
                  </a>
                </div>
              </div>
            </div>
          </div>
        </div>

        <div v-if="!touchLayout" class="global-search-footer">
          <span class="gs-hint"><kbd>↑</kbd><kbd>↓</kbd> {{ t('globalSearch.hintSelect') }}</span>
          <span class="gs-hint"><kbd>Enter</kbd> {{ t('globalSearch.hintOpen') }}</span>
          <span class="gs-hint"><kbd>Esc</kbd> {{ t('globalSearch.hintClose') }}</span>
          <span v-if="selectedService" class="gs-hint gs-copy-hint">
            <kbd>{{ copyShortcut }}</kbd>
            {{ copiedServiceId === selectedService.id ? t('globalSearch.actions.copied') : t(selectedService._access.portOnly ? 'common.copyPort' : 'globalSearch.actions.copyAddress') }}
          </span>
          <span v-if="indexedResults.length > 1" class="gs-hint gs-group-hint">
            <kbd>PgDn</kbd> {{ t('globalSearch.nextGroup') }}
          </span>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<script setup>
import { ref, computed, inject, watch, nextTick, onMounted, onUnmounted } from 'vue'
import { useRouter } from 'vue-router'
import { useMediaQuery } from '@vueuse/core'
import { parseIdQuery } from '../hooks/useIdSearch'
import { useModalStack, hasOpenModal } from '../composables/useModalStack'
import { restoreDialogOpener, trapTab } from '../composables/useDialogFocus'
import { useOverlayViewport } from '../composables/useOverlayViewport'
import { getAgentEndpointLabel, splitDdnsDomains } from '../utils/agentHelpers.js'
import { copyText } from '../utils/clipboard.js'
import { isKnownStatus, nodeStatusId, statusTone } from '../utils/statusSemantics'
import { formatServiceProtocol, serviceReadBlocked } from '../api/serviceModel'
import { serviceBackendLabels, serviceListAccess, serviceHeadline } from './service/list/servicePresenter'
import { safeChangeText } from './service/editor/serviceDiff'
import * as api from '../api'
import { fetchAlertRules } from '../api/alerts'
import { fetchPlugins } from '../api/plugins'
import { formatRuleConditionSummary } from './alerts/alertModel'
import { useI18n } from '../i18n'
import { useResourceAccess } from '../context/resourceAccess.js'
import { useAccessControl } from '../context/useAccessControl.js'
import { DEFAULT_ACCENT, accents, useOptionalTheme } from '../context/ThemeContext'
import { normalizePluginAppItems } from './layout/navigation'
import { presentCertificate } from './certs/certificatePresentation'
import NavIcon from './layout/NavIcon.vue'
import StatusMark from './base/StatusMark.vue'

const CACHE_TTL_MS = 30_000
// Each resource type asks its own global endpoint with q for this many rows.
const SEARCH_LIMIT = 5
// "Theme" matches the light/dark toggle and every palette; show them all.
const COMMAND_LIMIT = accents.length + 1
const RECENT_STORAGE_KEY = 'nre_global_search_recent'
const RECENT_MAX_ITEMS = 4
const RAW_UUID_RE = /^[0-9a-f]{32}$|^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i
const SCOPE_ORDER = ['service', 'agent', 'cert', 'alertRule', 'plugin', 'relay', 'command']

function makeResult(type, key, label, items) {
  return { type, key, label, items }
}

function readRecentSearches() {
  try {
    const raw = globalThis.localStorage?.getItem(RECENT_STORAGE_KEY)
    if (!raw) return []
    const parsed = JSON.parse(raw)
    if (parsed?.scope !== searchScope.value || !Array.isArray(parsed.items)) return []
    return parsed.items
      .map((item) => String(item || '').trim())
      .filter((item) => item.length >= 2)
      .slice(0, RECENT_MAX_ITEMS)
  } catch {
    return []
  }
}

function writeRecentSearches(items) {
  try {
    if (!items.length) {
      globalThis.localStorage?.removeItem(RECENT_STORAGE_KEY)
    } else {
      globalThis.localStorage?.setItem(RECENT_STORAGE_KEY, JSON.stringify({ scope: searchScope.value, items }))
    }
  } catch {
    // Ignore storage quota or private-mode errors.
  }
}

function extractUrlHost(raw) {
  try {
    const parsed = new URL(String(raw || '').trim())
    return parsed.host.toLowerCase()
  } catch {
    return ''
  }
}

function extractUrlSchemeLabel(raw) {
  try {
    const parsed = new URL(String(raw || '').trim())
    if (parsed.protocol === 'https:') return 'HTTPS'
    if (parsed.protocol === 'http:') return 'HTTP'
  } catch {
    // Not a URL.
  }
  return ''
}

function escapeRegExp(value) {
  return value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}

const props = defineProps({
  open: { type: Boolean, default: false }
})

const emit = defineEmits(['update:open', 'select', 'open-help', 'create-resource'])

const router = useRouter()
const touchLayout = useMediaQuery('(max-width: 640px), (pointer: coarse), (max-height: 480px)')
const viewport = useOverlayViewport(() => props.open)
const { locale, toggleLocale, t } = useI18n()
const themeContext = useOptionalTheme()
const { depth, register, unregister, isTopModal } = useModalStack('global-search')
const queryClient = inject('VUE_QUERY_CLIENT', null)
const pluginAppItems = ref([])
const recentSearches = ref([])

function readIsDarkTheme() {
  if (themeContext?.resolvedScheme?.value) return themeContext.resolvedScheme.value === 'dark'
  return typeof document !== 'undefined' && document.documentElement?.dataset?.theme === 'dark'
}

const isDarkTheme = computed(() => readIsDarkTheme())
const currentAccent = computed(() => {
  if (themeContext?.currentAccent?.value) return themeContext.currentAccent.value
  return (typeof document !== 'undefined' ? document.documentElement?.dataset?.accent : '') || DEFAULT_ACCENT
})

function toggleThemeMode() {
  const next = readIsDarkTheme() ? 'light' : 'dark'
  if (themeContext?.setTheme) {
    themeContext.setTheme(next)
  } else if (typeof document !== 'undefined') {
    document.documentElement.dataset.theme = next
    try {
      localStorage.setItem('theme', next)
    } catch {
      // Ignore storage errors.
    }
  }
}

function applyThemePreset(accentId) {
  if (!accentId) return
  if (themeContext?.setAccent) {
    themeContext.setAccent(accentId)
  } else if (typeof document !== 'undefined') {
    document.documentElement.dataset.accent = accentId
    try {
      localStorage.setItem('theme_accent', accentId)
    } catch {
      // Ignore storage errors.
    }
  }
}

const { canRead, canWrite, canAdmin } = useResourceAccess()
const { actor } = useAccessControl()
// Store one history per browser, tied to the last readable identity and
// scope. Never use the panel token as an identifier or persist it here.
const searchScope = computed(() => {
  const current = actor.value
  if (!current) return ''
  return JSON.stringify([
    current.id, current.username, current.permissions?.includes('*'),
    [...(current.visible_resource_groups || [])].sort()
  ])
})

function availableCommand(command) {
  if (command.action || command.id === 'settings') return true
  if (!canRead.value) return false
  if (command.create === 'agents' || ['pki', 'marketplace', 'plugin-repositories'].includes(command.id)) return canAdmin.value
  if (command.create || command.to?.startsWith('/services/new') || command.id === 'alertRule') return canWrite.value
  return true
}

const quickActions = computed(() => [
  {
    id: 'publish',
    icon: 'i-ph-plus-circle',
    accent: true,
    label: t('globalSearch.quickActions.publish'),
    desc: t('globalSearch.quickActions.publishDesc'),
    to: '/services/new'
  },
  {
    id: 'alertRule',
    icon: 'i-ph-bell-ringing',
    accent: false,
    label: t('globalSearch.quickActions.alertRule'),
    desc: t('globalSearch.quickActions.alertRuleDesc'),
    to: '/notifications?view=rules&create=1'
  },
  {
    id: 'node',
    icon: 'i-ph-hard-drives',
    accent: false,
    label: t('globalSearch.quickActions.enrollNode'),
    desc: t('globalSearch.quickActions.enrollNodeDesc'),
    create: 'agents'
  },
  {
    id: 'toggleTheme',
    icon: isDarkTheme.value ? 'i-ph-sun' : 'i-ph-moon',
    accent: false,
    label: t('globalSearch.quickActions.toggleTheme'),
    desc: t(isDarkTheme.value ? 'globalSearch.quickActions.toggleThemeToLight' : 'globalSearch.quickActions.toggleThemeToDark'),
    action: 'toggle-theme'
  },
  {
    id: 'toggleLocale',
    icon: 'i-ph-translate',
    accent: false,
    label: t('globalSearch.quickActions.toggleLocale'),
    desc: t(locale.value === 'en-US' ? 'globalSearch.quickActions.toggleLocaleToZh' : 'globalSearch.quickActions.toggleLocaleToEn'),
    action: 'toggle-locale'
  },
  {
    id: 'guide',
    icon: 'i-ph-book-bookmark',
    accent: false,
    label: t('globalSearch.quickActions.guide'),
    desc: t('globalSearch.quickActions.guideDesc'),
    action: 'help'
  }
].filter(availableCommand))

function resourceIcon(item) {
  if (item._type === 'service') return item.kind === 'port' ? 'relay' : 'egress'
  if (item._type === 'agent') return 'nodes'
  if (item._type === 'cert') return 'certificates'
  if (item._type === 'relay') return 'relay'
  if (item._type === 'alert-rule') return 'alertRule'
  if (item._type === 'plugin' || item._type === 'plugin-app') return 'plugins'
  return 'services'
}

// Both languages of the current name, then the names used before the palettes
// were redrawn, so either finds the theme in either interface language.
const THEME_PRESET_KEYWORDS = {
  blue: 'theme preset accent 靛蓝 indigo blue cobalt pulse 现代蔚蓝 蔚蓝 蓝色 视觉主题 主题预设',
  green: 'theme preset accent 青瓷 celadon teal green emerald studio 翡翠森系 翡翠 绿色 森系 视觉主题 主题预设',
  violet: 'theme preset accent 梅子 plum violet aurora purple 极光紫靛 极光 紫色 视觉主题 主题预设',
  orange: 'theme preset accent 陶土 clay terracotta orange amber flame warm 琥珀暖光 琥珀 橙色 暖光 视觉主题 主题预设',
  graphite: 'theme preset accent 石墨 graphite grey gray black white mono 黑白 灰色 视觉主题 主题预设'
}

const navIcons = {
  publish: 'create',
  'service-create': 'create',
  alertRule: 'alertRule',
  toggleTheme: 'theme',
  toggleLocale: 'language',
  'plugin-repositories': 'plugins',
  'relay-listeners': 'relay',
  'egress-profiles': 'egress',
  agents: 'nodes',
  certs: 'certificates',
  node: 'nodes',
  cert: 'certificates',
  web: 'egress',
  port: 'relay',
  proxy: 'advanced'
}

const quickNavItems = computed(() => [
  { id: 'overview', label: t('globalSearch.quickNav.overview'), description: t('globalSearch.quickNav.overviewDesc'), to: '/' },
  { id: 'services', label: t('globalSearch.quickNav.services'), description: t('globalSearch.quickNav.servicesDesc'), to: '/services' },
  { id: 'service-create', label: t('globalSearch.quickNav.serviceCreate'), description: t('globalSearch.quickNav.serviceCreateDesc'), to: '/services/new' },
  { id: 'agents', label: t('globalSearch.quickNav.agents'), description: t('globalSearch.quickNav.agentsDesc'), to: '/agents' },
  { id: 'certs', label: t('globalSearch.quickNav.certCenter'), description: t('globalSearch.quickNav.certCenterDesc'), to: '/certs' },
  { id: 'pki', label: t('globalSearch.quickNav.pki'), description: t('globalSearch.quickNav.pkiDesc'), to: '/pki' },
  { id: 'relay-listeners', label: t('globalSearch.quickNav.networkRelay'), description: t('globalSearch.quickNav.networkRelayDesc'), to: '/relay-listeners' },
  { id: 'egress-profiles', label: t('globalSearch.quickNav.egressProfiles'), description: t('globalSearch.quickNav.egressProfilesDesc'), to: '/egress-profiles' },
  { id: 'notifications', label: t('globalSearch.quickNav.alertCenter'), description: t('globalSearch.quickNav.alertCenterDesc'), to: '/notifications' },
  { id: 'logs', label: t('globalSearch.quickNav.logs'), description: t('globalSearch.quickNav.logsDesc'), to: '/logs' },
  { id: 'plugins', label: t('globalSearch.quickNav.pluginCenter'), description: t('globalSearch.quickNav.pluginCenterDesc'), to: '/plugins' },
  { id: 'marketplace', label: t('globalSearch.quickNav.marketplace'), description: t('globalSearch.quickNav.marketplaceDesc'), to: '/plugins/marketplace' },
  { id: 'plugin-repositories', label: t('globalSearch.quickNav.pluginRepositories'), description: t('globalSearch.quickNav.pluginRepositoriesDesc'), to: '/plugins/repositories' },
  { id: 'settings', label: t('globalSearch.quickNav.systemSettings'), description: t('globalSearch.quickNav.systemSettingsDesc'), to: '/settings' }
].filter(availableCommand))

// Keep command matches local and place them after existing resources so a
// search for an app can still open the installed service with Enter.
const taskShortcuts = [
  ['web', '/services/new?kind=web', 'website https publish service 域名 发布 发布服务'],
  ['media', '/services/new?kind=web&template=webEmby', 'emby jellyfin 影音库'],
  ['port', '/services/new?kind=port', 'tcp udp port forwarding 端口转发'],
  ['game', '/services/new?kind=port&template=portGameTcp', 'game minecraft 游戏'],
  ['proxy', '/services/new?kind=port&template=portProxy', 'socks proxy 代理'],
  ['alertRule', '/notifications?view=rules&create=1', 'new alert rule alarm 报警 告警 规则 阈值 报警规则 新建报警规则'],
  ['attention', '/services?status=attention', 'troubleshoot unavailable error 打不开 异常 排查'],
  ['toggleTheme', null, 'toggle theme switch theme dark light mode 主题 深色 浅色 暗黑 明亮 切换主题 切换深浅色', 'toggle-theme'],
  ['toggleLocale', null, 'switch language toggle language locale chinese english 语言 中文 英文 切换语言', 'toggle-locale'],
  ['guide', null, 'help guide glossary beginner 新手 指南 帮助 术语 词典', 'help']
]

function navigationMatches(q, commandsOnly = false) {
  const tasks = taskShortcuts.map(([id, to, keywords, action]) => ({
    id, to, keywords, action,
    label: t(`globalSearch.quickNav.${id}`),
    description: t(`globalSearch.quickNav.${id}Desc`)
  }))
  const creation = [
    {
      id: 'node',
      create: 'agents',
      keywords: '接入节点 添加节点',
      label: t('globalSearch.quickActions.enrollNode'),
      description: t('globalSearch.quickActions.enrollNodeDesc')
    },
    {
      id: 'cert',
      create: 'certs',
      keywords: '签发证书 证书',
      label: t('globalSearch.quickActions.cert'),
      description: t('globalSearch.quickActions.certDesc')
    }
  ]
  const themePresets = accents.map((preset) => {
    const name = t(`themes.accents.${preset.id}`)
    return {
      id: `theme-${preset.id}`,
      accent: preset.id,
      action: 'set-accent',
      keywords: THEME_PRESET_KEYWORDS[preset.id] || preset.id,
      label: t('globalSearch.quickActions.themePreset', { name }),
      description: t('globalSearch.quickActions.themePresetDesc', { name })
    }
  })
  const commands = [...tasks, ...creation, ...themePresets, ...quickNavItems.value].filter(availableCommand)
  const tokens = q.split(/\s+/).filter(Boolean)
  return commands
    .filter((nav) => {
      const label = nav.label.toLowerCase()
      const keywords = String(nav.keywords || '').toLowerCase()
      const id = String(nav.id || '').toLowerCase()
      const desc = String(nav.description || '').toLowerCase()
      if (label.includes(q) || keywords.includes(q)) return true
      if (commandsOnly && (id.includes(q) || desc.includes(q))) return true
      if (tokens.length > 1) {
        const haystack = commandsOnly
          ? `${label} ${keywords} ${id} ${desc}`
          : `${label} ${keywords}`
        return tokens.every((token) => haystack.includes(token))
      }
      return false
    })
    .slice(0, commandsOnly ? commands.length : COMMAND_LIMIT)
    .map((nav) => ({ ...nav, _type: 'quick-nav' }))
}

const query = ref('')
const inputRef = ref(null)
const panelRef = ref(null)
const bodyRef = ref(null)
const manualCopy = ref('')
const manualCopyRef = ref(null)
const results = ref([])
const lastMatchedAgents = ref([])
const activeScope = ref('all')
const isLoading = ref(false)
const searchDebounceTimer = ref(null)
const searchId = ref(0)
const activeIndex = ref(0)
const failedResources = ref([])
const copyShortcut = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/i.test(navigator.platform || navigator.userAgent || '') ? '⌘C' : 'Ctrl C'
const copiedServiceId = ref(null)

let accessVersion = 0
let searchCache = null
let alertRulesCache = null
let previousActiveElement = null
let copiedResetTimer = null
let copyRequest = 0

const hasQuery = computed(() => Boolean(query.value?.trim()))
const commandsOnly = computed(() => /^[>＞]/.test(query.value.trim()))
const searchTerm = computed(() => query.value.trim().replace(/^[>＞]\s*/, ''))

const overlayStyle = computed(() => {
  if (depth.value <= 0) return undefined
  return { zIndex: `calc(var(--z-modal) + ${depth.value * 10 + 20})` }
})

const highlightTokens = computed(() => {
  const trimmed = searchTerm.value
  if (!trimmed) return []
  const idQuery = parseIdQuery(trimmed)
  const rawTokens = idQuery ? [idQuery.id] : trimmed.split(/\s+/)
  const unique = [...new Set(rawTokens.map((part) => part.trim()).filter(Boolean))]
  return unique.sort((a, b) => b.length - a.length)
})

function highlightSegments(value) {
  const text = String(value ?? '')
  if (!text) return []
  const tokens = highlightTokens.value
  if (!tokens.length) return [{ text, match: false }]
  const pattern = new RegExp(`(${tokens.map(escapeRegExp).join('|')})`, 'gi')
  const parts = text.split(pattern).filter((part) => part.length > 0)
  const lowerSet = new Set(tokens.map((token) => token.toLowerCase()))
  return parts.map((part) => ({
    text: part,
    match: lowerSet.has(part.toLowerCase())
  }))
}

function groupScopeId(group) {
  if (group.type === 'plugin-app') return 'plugin'
  if (group.type === 'quick-nav') return 'command'
  if (group.type === 'alert-rule') return 'alertRule'
  return group.type
}

const scopeOptions = computed(() => {
  if (!hasQuery.value || isLoading.value || !results.value.length) return []
  const counts = new Map()
  let total = 0
  for (const group of results.value) {
    const count = group.items.length
    total += count
    const scopeId = groupScopeId(group)
    if (SCOPE_ORDER.includes(scopeId)) {
      counts.set(scopeId, (counts.get(scopeId) || 0) + count)
    }
  }
  const options = [{ id: 'all', label: t('globalSearch.scopes.all'), count: total }]
  for (const id of SCOPE_ORDER) {
    const count = counts.get(id) || 0
    if (count > 0) {
      options.push({ id, label: t(`globalSearch.scopes.${id}`), count })
    }
  }
  return options
})

const showScopeBar = computed(() => (
  hasQuery.value
  && !isLoading.value
  && scopeOptions.value.length > 2
))

const matchingActions = computed(() => {
  if (!hasQuery.value || (!commandsOnly.value && parseIdQuery(searchTerm.value))) return []
  const commands = navigationMatches(searchTerm.value.toLowerCase(), commandsOnly.value)
  return commands.length ? [makeResult('quick-nav', '__nav', t('globalSearch.quickNavTitle'), commands)] : []
})

const filteredResults = computed(() => {
  if (commandsOnly.value || (isLoading.value && !results.value.length)) return matchingActions.value
  if (activeScope.value === 'all') return results.value
  return results.value.filter((group) => groupScopeId(group) === activeScope.value)
})

const indexedResults = computed(() => {
  let cursor = 0
  return filteredResults.value.map((group) => ({
    ...group,
    items: group.items.map(item => ({
      item,
      flatIndex: cursor++,
      status: itemStatus(item),
      node: serviceNodeLabel(item),
      primary: itemPrimaryText(item),
      secondary: itemSecondaryText(item),
      copy: item._type === 'service' && item._access.copy,
      href: item._type === 'service' && item.kind === 'web' && !item._access.loopback && item._access.copy,
      copyLabel: t(item._type === 'service' && item._access.portOnly ? 'common.copyPort' : 'globalSearch.actions.copyAddress')
    }))
  }))
})

const flatEntries = computed(() => {
  if (!hasQuery.value) {
    return [
      ...quickNavItems.value.map((nav) => ({ kind: 'quick-nav', item: nav })),
      ...pluginAppItems.value.map((app) => ({ kind: 'plugin-app', item: app }))
    ]
  }
  return filteredResults.value.flatMap((group) =>
    group.items.map((item) => ({ kind: 'result', item }))
  )
})

const hasResults = computed(() => flatEntries.value.length > 0)
const selectedService = computed(() => {
  const item = flatEntries.value[activeIndex.value]?.item
  return item?._type === 'service' && item._access.copy ? item : null
})

watch(flatEntries, (entries) => {
  if (!entries.length) {
    activeIndex.value = -1
  } else if (activeIndex.value < 0 || activeIndex.value >= entries.length) {
    activeIndex.value = isLoading.value ? -1 : 0
  }
}, { immediate: true })

function resetCopyFeedback() {
  copyRequest += 1
  copiedServiceId.value = null
  manualCopy.value = ''
  if (copiedResetTimer !== null) {
    clearTimeout(copiedResetTimer)
    copiedResetTimer = null
  }
}

function invalidateCache() {
  searchCache = null
  alertRulesCache = null
}

defineExpose({ invalidateCache })

function selectScope(scopeId, button) {
  button?.scrollIntoView?.({ inline: 'nearest', block: 'nearest' })
  activeScope.value = scopeId
  resetCopyFeedback()
  if (bodyRef.value) bodyRef.value.scrollTop = 0
  activeIndex.value = flatEntries.value.length ? 0 : -1
  inputRef.value?.focus({ preventScroll: true })
}

function recordRecentSearch(rawTerm) {
  const term = String(rawTerm || '').trim()
  if (!canRead.value || term.length < 2) return
  const next = [
    term,
    ...recentSearches.value.filter((item) => item.toLowerCase() !== term.toLowerCase())
  ].slice(0, RECENT_MAX_ITEMS)
  recentSearches.value = next
  writeRecentSearches(next)
}

function applyRecentSearch(term) {
  query.value = term
  inputRef.value?.focus()
}

function clearRecentSearches() {
  recentSearches.value = []
  writeRecentSearches([])
  inputRef.value?.focus()
}

function handlePanelKeydown(e) {
  if (!isTopModal() || e.defaultPrevented || e.isComposing || e.keyCode === 229) return
  if (e.key === 'Escape') {
    e.preventDefault()
    e.stopPropagation()
    close()
    return
  }
  if (e.key === 'Tab') {
    trapTab(e, panelRef.value)
    return
  }
  if (!hasResults.value || e.target === manualCopyRef.value) return
  const count = flatEntries.value.length
  if (
    e.target === inputRef.value && selectedService.value
    && (e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && e.key?.toLowerCase() === 'c'
    && e.target.selectionStart === e.target.selectionEnd && !window.getSelection()?.toString()
  ) {
    e.preventDefault()
    if (!e.repeat) {
      const item = selectedService.value
      handleCopyService({ item, copy: item._access.copy })
    }
    return
  }
  if (e.key === 'ArrowDown') {
    e.preventDefault()
    activeIndex.value = (activeIndex.value + 1) % count
  } else if (e.key === 'ArrowUp') {
    e.preventDefault()
    activeIndex.value = activeIndex.value < 0 ? count - 1 : (activeIndex.value - 1 + count) % count
  } else if ((e.key === 'PageDown' || e.key === 'PageUp') && indexedResults.value.length > 1) {
    e.preventDefault()
    const starts = indexedResults.value.map(group => group.items[0].flatIndex)
    const index = starts.findLastIndex(start => start <= activeIndex.value)
    const direction = e.key === 'PageDown' ? 1 : -1
    activeIndex.value = starts[(index + direction + starts.length) % starts.length]
  } else if (e.key === 'Enter') {
    const isInteractiveTarget = e.target instanceof HTMLElement && Boolean(e.target.closest('button, a[href]'))
    if (isInteractiveTarget) return
    const entry = flatEntries.value[activeIndex.value]
    if (entry) {
      e.preventDefault()
      if (entry.kind === 'quick-nav') {
        navigateToQuickNav(entry.item)
      } else if (entry.kind === 'plugin-app') {
        navigateToPluginApp(entry.item)
      } else {
        navigateToItem(entry.item)
      }
    }
    return
  } else {
    return
  }
  inputRef.value?.focus({ preventScroll: true })
  scrollToActiveItem()
}

function scrollToActiveItem() {
  document.getElementById(`gs-item-${activeIndex.value}`)?.scrollIntoView?.({ block: 'nearest' })
}

function resolveNodeDisplayName(service, agentId) {
  const id = String(agentId || '').trim()
  if (!id) return ''
  const nodes = Array.isArray(service?.nodes) ? service.nodes : []
  const matchedNode = nodes.find((node) => String(node?.agent_id || '').trim() === id)
  const nodeName = String(matchedNode?.name || '').trim()
  if (nodeName && !RAW_UUID_RE.test(nodeName)) return nodeName
  const matchedAgent = lastMatchedAgents.value.find((agent) => String(agent?.id || '').trim() === id)
  const agentName = String(matchedAgent?.name || '').trim()
  if (agentName && !RAW_UUID_RE.test(agentName)) return agentName
  if (RAW_UUID_RE.test(id)) return ''
  return id
}

function resolveAgentLabel(agentName, agentId) {
  const explicitName = String(agentName || '').trim()
  if (explicitName && !RAW_UUID_RE.test(explicitName)) return explicitName
  return resolveNodeDisplayName(null, agentId)
}

function serviceNodeLabel(item) {
  if (item._type !== 'service') return ''
  const entryName = resolveNodeDisplayName(item, item.entry_agent_id)
  const serviceName = item.service_agent_id && item.service_agent_id !== item.entry_agent_id
    ? resolveNodeDisplayName(item, item.service_agent_id)
    : ''
  if (entryName && serviceName && entryName !== serviceName) {
    return `${entryName} → ${serviceName}`
  }
  return entryName || serviceName
}

function searchAccess(service, agents) {
  const access = serviceListAccess(service, agents)
  const display = service.kind === 'port'
    ? [formatServiceProtocol(service.entry?.protocol), access.display].filter(Boolean).join(' ')
    : safeChangeText(access.display)
  return { ...access, display }
}

function formatServiceBackend(service) {
  const labels = serviceBackendLabels(service, t)
  if (labels.length < 2) return labels[0] || ''
  return labels[0] + ' +' + (labels.length - 1)
}

function formatAgentSecondary(item) {
  const explicitHost = String(item?.host || '').trim()
  if (explicitHost) return { display: explicitHost, full: explicitHost }
  const domains = splitDdnsDomains(item?.ddns_domain)
  if (domains.length === 0) {
    const label = getAgentEndpointLabel(item)
    return { display: label, full: label }
  }
  const full = domains.join(', ')
  if (domains.length <= 2) return { display: full, full }
  const tokens = highlightTokens.value.map((token) => token.toLowerCase())
  const matchedDomain = tokens.length
    ? domains.find((domain) => tokens.some((token) => domain.toLowerCase().includes(token)))
    : null
  const primary = matchedDomain || domains[0]
  return { display: `${primary} +${domains.length - 1}`, full }
}

// Tones and labels follow the lists: a node that failed to sync is a warning,
// an offline one an error, an undelivered change needs planning.
function namedStatus(id) {
  return { tone: statusTone(id), label: isKnownStatus(id) ? t(`ui.status.${id}`) : id }
}

function itemStatus(item) {
  const status = String(item.status || '').trim().toLowerCase()
  if (item._type === 'service') return serviceHeadline(item, t, locale.value)
  if (item._type === 'agent') return status ? namedStatus(nodeStatusId(status)) : null
  if (item._type === 'cert') {
    if (!status) return null
    const presented = presentCertificate({ enabled: true, ...item }, t)
    return { tone: statusTone(presented.status), label: presented.label }
  }
  if (item._type === 'alert-rule') {
    if (item.enabled === false) return { tone: statusTone('disabled'), label: t('globalSearch.alertRuleStatus.disabled') }
    if (Number(item.firing_count) > 0) return { tone: statusTone('danger'), label: t('globalSearch.alertRuleStatus.firing') }
    return { tone: statusTone('active'), label: t('globalSearch.alertRuleStatus.active') }
  }
  return null
}

function itemPrimaryText(item) {
  if (item._type === 'quick-nav') return item.label
  if (item._type === 'agent') return item.name || item.id
  if (item._type === 'service') return item.name || item._access.display || `#${item.id}`
  if (item._type === 'alert-rule') return item.name || item.id
  if (item._type === 'plugin') return item.name || item.manifest?.name || item.plugin_id || item.id
  if (item._type === 'plugin-app') return item.label || item.id
  return item.domain || item.name || `#${item.id}`
}

function itemSecondaryText(item) {
  if (item._type === 'quick-nav') return item.description
  if (item._type === 'plugin-app') return item.href || ''
  if (item._type === 'agent') return formatAgentSecondary(item).display
  if (item._type === 'alert-rule') {
    const cond = formatRuleConditionSummary(item, t)
    const sevKey = `settings.alerts.severity.${item.severity || 'warning'}`
    const sevLabel = t(sevKey)
    const sev = sevLabel !== sevKey ? sevLabel : (item.severity || '')
    return [cond, sev].filter(Boolean).join(' · ')
  }
  if (item._type === 'service') {
    const entry = item._access.display
    const backend = formatServiceBackend(item)
    const primary = itemPrimaryText(item).trim().toLowerCase()
    if (item.kind === 'web') {
      const entryHost = extractUrlHost(entry)
      const isDuplicateTitle = Boolean(entry) && (primary === entryHost || primary === entry.toLowerCase())
      if (isDuplicateTitle) {
        if (backend) {
          const scheme = extractUrlSchemeLabel(entry)
          return scheme ? `${scheme} → ${backend}` : `→ ${backend}`
        }
        return entry
      }
    } else if (entry && primary === entry.toLowerCase() && backend) {
      return `→ ${backend}`
    }
    if (entry && backend) return `${entry} → ${backend}`
    return entry || backend || `#${item.id}`
  }
  if (item._type === 'plugin') {
    const pluginId = String(item.plugin_id || item.id || '').trim()
    const version = String(item.version || item.active_version || '').trim()
    const parts = [pluginId, version ? `v${version}` : ''].filter(Boolean)
    return parts.join(' · ') || item.description || ''
  }
  if (item._type === 'cert') {
    return resolveAgentLabel(item.agent_name, item.agent_id)
  }
  if (item._type === 'relay') {
    const endpoint = `${item.host || item.public_host || item.bind_hosts?.[0] || ''}:${item.port || item.public_port || item.listen_port || ''}`
    const node = resolveAgentLabel(item.agent_name, item.agent_id)
    return node ? `${endpoint} · ${node}` : endpoint
  }
  return ''
}

async function handleCopyService({ item, copy: address }) {
  if (!address) return
  resetCopyFeedback()
  const request = copyRequest
  const result = await copyText(address)
  if (!props.open || request !== copyRequest) return
  if (result?.ok) {
    copiedServiceId.value = item.id
    copiedResetTimer = setTimeout(() => {
      copiedResetTimer = null
      copiedServiceId.value = null
    }, 1500)
  } else {
    manualCopy.value = address
    await nextTick()
    manualCopyRef.value?.focus()
  }
}

async function loadPluginApps({ force = false } = {}) {
  const version = accessVersion
  if (!canRead.value || typeof api.fetchPluginUIRoutes !== 'function') {
    pluginAppItems.value = []
    return []
  }
  try {
    const routes = queryClient
      ? await queryClient.fetchQuery({
        queryKey: ['plugin-ui-routes'],
        queryFn: api.fetchPluginUIRoutes,
        staleTime: force ? 0 : CACHE_TTL_MS,
        retry: false
      })
      : await api.fetchPluginUIRoutes()
    if (version !== accessVersion) return []
    const normalized = normalizePluginAppItems(routes)
    const prevKey = pluginAppItems.value.map((item) => `${item.key}:${item.label}:${item.href}`).join('|')
    const nextKey = normalized.map((item) => `${item.key}:${item.label}:${item.href}`).join('|')
    if (prevKey !== nextKey) {
      pluginAppItems.value = normalized
    }
    return normalized
  } catch (err) {
    if (version === accessVersion && serviceReadBlocked(err)) pluginAppItems.value = []
    return pluginAppItems.value
  }
}

// A change in resource groups can narrow results without changing the role.
// Discard pending results and local caches before showing the new scope.
watch([canRead, searchScope], ([allowed, scope], [, previousScope]) => {
  accessVersion++
  searchId.value++
  clearTimeout(searchDebounceTimer.value)
  invalidateCache()
  resetCopyFeedback()
  pluginAppItems.value = []
  results.value = []
  lastMatchedAgents.value = []
  failedResources.value = []
  if (previousScope && (previousScope !== scope || !allowed)) {
    query.value = ''
    writeRecentSearches([])
  }
  recentSearches.value = allowed ? readRecentSearches() : []
  activeScope.value = 'all'
  isLoading.value = false
  if (!props.open || !canRead.value) return
  void loadPluginApps({ force: true })
  if (hasQuery.value && !commandsOnly.value) void doSearch(query.value, { force: true })
})

watch(() => props.open, (isOpen) => {
  if (isOpen) {
    register()
    previousActiveElement = document.activeElement
    recentSearches.value = canRead.value ? readRecentSearches() : []
    activeIndex.value = flatEntries.value.length ? 0 : -1
    void loadPluginApps()
    nextTick(() => {
      if (props.open && isTopModal()) inputRef.value?.focus({ preventScroll: true })
    })
  } else {
    searchId.value += 1
    resetCopyFeedback()
    query.value = ''
    clearTimeout(searchDebounceTimer.value)
    unregister()
    restoreDialogOpener(previousActiveElement)
    previousActiveElement = null
  }
}, { immediate: true })

watch(query, (val) => {
  clearTimeout(searchDebounceTimer.value)
  // Drop the previous query immediately so Enter cannot choose a stale result
  // while the next request is debounced or in flight.
  searchId.value += 1
  results.value = []
  resetCopyFeedback()
  failedResources.value = []
  if (bodyRef.value) bodyRef.value.scrollTop = 0
  lastMatchedAgents.value = []
  activeScope.value = 'all'
  // A local action can be selected immediately. Never preselect it while
  // waiting for resource results, which have priority for an unmodified Enter.
  isLoading.value = canRead.value && Boolean(val?.trim()) && !commandsOnly.value
  activeIndex.value = !isLoading.value && flatEntries.value.length ? 0 : -1
  if (!isLoading.value) return
  searchDebounceTimer.value = setTimeout(() => {
    doSearch(val)
  }, 250)
})

function clearQuery() {
  query.value = ''
  inputRef.value?.focus()
}

function refreshSearch() {
  invalidateCache()
  resetCopyFeedback()
  activeScope.value = 'all'
  activeIndex.value = 0
  inputRef.value?.focus({ preventScroll: true })
  if (query.value?.trim()) {
    doSearch(query.value, { force: true })
  }
}

// Installed plugins are a short list: one request, kept for 30s.
async function loadPlugins({ force = false } = {}) {
  const now = Date.now()
  if (!force && searchCache && (now - searchCache.fetchedAt) < CACHE_TTL_MS) return searchCache.plugins
  const version = accessVersion
  const plugins = await fetchPlugins()
  if (version !== accessVersion) return []
  searchCache = { fetchedAt: Date.now(), plugins: Array.isArray(plugins) ? plugins : [] }
  return searchCache.plugins
}

// Alert rules are a short list: one request, kept for 30s and mirrored into the
// shared Vue Query cache so passive shell telemetry (e.g. Sidebar) can react.
async function loadAlertRules({ force = false } = {}) {
  if (typeof fetchAlertRules !== 'function') return []
  const now = Date.now()
  if (!force && alertRulesCache && (now - alertRulesCache.fetchedAt) < CACHE_TTL_MS) {
    if (queryClient?.getQueryData?.(['alert-rules']) === undefined) {
      queryClient?.setQueryData?.(['alert-rules'], alertRulesCache.rules)
    }
    return alertRulesCache.rules
  }
  const version = accessVersion
  const rules = await fetchAlertRules()
  if (version !== accessVersion) return []
  const list = Array.isArray(rules) ? rules : []
  alertRulesCache = { fetchedAt: Date.now(), rules: list }
  queryClient?.setQueryData?.(['alert-rules'], list)
  return alertRulesCache.rules
}

function itemsOf(page) {
  return Array.isArray(page?.items) ? page.items : (Array.isArray(page) ? page : [])
}

async function fetchServiceMatches(term, idQuery) {
  if (idQuery) {
    try {
      const service = await api.fetchService(idQuery.id)
      return service ? [service] : []
    } catch (error) {
      if (error?.response?.status === 404 || error?.status === 404) return []
      throw error
    }
  }
  return itemsOf(await api.fetchServicesPage({ q: term, page: 1, pageSize: SEARCH_LIMIT }))
}

function matchesPlugin(plugin, q, idQuery) {
  if (idQuery) return String(plugin.plugin_id || plugin.id) === idQuery.id
  return String(plugin.plugin_id || plugin.id || '').toLowerCase().includes(q)
    || String(plugin.name || plugin.manifest?.name || '').toLowerCase().includes(q)
    || String(plugin.description || '').toLowerCase().includes(q)
}

function matchesAlertRule(rule, q, idQuery) {
  if (idQuery) return String(rule.id || '') === idQuery.id
  const cond = formatRuleConditionSummary(rule, t)
  const tags = Array.isArray(rule.scope?.tags) ? rule.scope.tags.join(' ') : ''
  return String(rule.id || '').toLowerCase().includes(q)
    || String(rule.name || '').toLowerCase().includes(q)
    || String(rule.description || '').toLowerCase().includes(q)
    || String(rule.trigger_type || '').toLowerCase().includes(q)
    || String(rule.severity || '').toLowerCase().includes(q)
    || String(cond || '').toLowerCase().includes(q)
    || tags.toLowerCase().includes(q)
}

// One request per resource type, all server-side searched (q, 5 rows each):
// no per-node requests and no full lists.
async function doSearch(val, { force = false } = {}) {
  const trimmed = String(val || '').trim()
  if (!trimmed || !canRead.value || commandsOnly.value) {
    results.value = []
    lastMatchedAgents.value = []
    failedResources.value = []
    isLoading.value = false
    return
  }

  const currentSearchId = ++searchId.value
  isLoading.value = true
  failedResources.value = []
  const idQuery = parseIdQuery(trimmed)
  const q = trimmed.toLowerCase()

  try {
    const settled = await Promise.allSettled([
      fetchServiceMatches(trimmed, idQuery),
      api.fetchAgentOptions({ q: trimmed, page: 1, pageSize: SEARCH_LIMIT }).then(itemsOf),
      loadPlugins({ force }),
      api.fetchCertificatesPage({ q: trimmed, page: 1, pageSize: SEARCH_LIMIT }).then(itemsOf),
      api.fetchRelayListenerOptions({ q: trimmed, page: 1, pageSize: SEARCH_LIMIT }).then(itemsOf),
      loadAlertRules({ force })
    ])
    if (currentSearchId !== searchId.value) return
    const groups = ['services', 'agents', 'plugins', 'certs', 'relays', 'alertRules']
    failedResources.value = groups.filter((_, index) => settled[index].status === 'rejected')
    const [services, agents, plugins, certs, relays, alertRules] = settled.map((entry) => (
      entry.status === 'fulfilled' && Array.isArray(entry.value) ? entry.value : []
    ))
    lastMatchedAgents.value = agents

    const groupResults = []
    if (services.length) {
      groupResults.push(makeResult('service', '__services', t('globalSearch.groups.services'),
        services.map((service) => ({ ...service, _type: 'service', _access: searchAccess(service, agents) }))))
    }
    if (agents.length) {
      groupResults.push(makeResult('agent', '__agents', t('globalSearch.groups.agents'),
        agents.map((agent) => ({ ...agent, _type: 'agent' }))))
    }
    const matchedAlertRules = alertRules.filter((rule) => matchesAlertRule(rule, q, idQuery)).slice(0, SEARCH_LIMIT)
    if (matchedAlertRules.length) {
      groupResults.push(makeResult('alert-rule', '__alert_rules', t('globalSearch.groups.alertRules'),
        matchedAlertRules.map((rule) => ({ ...rule, _type: 'alert-rule' }))))
    }
    const matchedPlugins = plugins.filter((plugin) => matchesPlugin(plugin, q, idQuery)).slice(0, SEARCH_LIMIT)
    if (matchedPlugins.length) {
      groupResults.push(makeResult('plugin', '__plugins', t('globalSearch.groups.plugins'),
        matchedPlugins.map((plugin) => ({ ...plugin, id: plugin.plugin_id || plugin.id, _type: 'plugin' }))))
    }
    const matchedPluginApps = pluginAppItems.value
      .filter((app) => !idQuery && (
        app.label.toLowerCase().includes(q)
        || app.id.toLowerCase().includes(q)
        || app.href.toLowerCase().includes(q)
      ))
      .slice(0, SEARCH_LIMIT)
    if (matchedPluginApps.length) {
      groupResults.push(makeResult('plugin-app', '__plugin_apps', t('shell.nav.pluginApps'),
        matchedPluginApps.map((app) => ({ ...app, id: app.id || app.href, _type: 'plugin-app' }))))
    }
    if (certs.length) {
      groupResults.push(makeResult('cert', '__certs', t('globalSearch.groups.certs'),
        certs.map((cert) => ({ ...cert, _type: 'cert' }))))
    }
    if (relays.length) {
      groupResults.push(makeResult('relay', '__relays', t('globalSearch.groups.relays'),
        relays.map((listener) => ({ ...listener, _type: 'relay' }))))
    }
    const selected = flatEntries.value[activeIndex.value]?.item
    results.value = [...groupResults, ...matchingActions.value]
    const selectedIndex = selected
      ? flatEntries.value.findIndex(({ item }) => item._type === selected._type && item.id === selected.id)
      : -1
    activeIndex.value = selectedIndex >= 0 ? selectedIndex : (flatEntries.value.length ? 0 : -1)
    if (selectedIndex >= 0) nextTick(scrollToActiveItem)
  } finally {
    if (currentSearchId === searchId.value) isLoading.value = false
  }
}

function close() {
  emit('update:open', false)
  query.value = ''
}

function openBeginnerGuide() {
  close()
  // Let the palette release focus before the help drawer takes it.
  nextTick(() => emit('open-help'))
}

function runQuickAction(action) {
  if (!availableCommand(action)) return
  if (action.action === 'help') {
    openBeginnerGuide()
    return
  }
  if (action.action === 'toggle-theme') {
    toggleThemeMode()
    close()
    return
  }
  if (action.action === 'set-accent' && action.accent) {
    applyThemePreset(action.accent)
    close()
    return
  }
  if (action.action === 'toggle-locale') {
    toggleLocale()
    close()
    return
  }
  close()
  if (action.create) {
    emit('create-resource', action.create)
  } else if (action.to) {
    router.push(action.to)
  }
}

function navigateToQuickNav(nav) {
  runQuickAction(nav)
}

function navigateToPluginApp(app) {
  close()
  if (app?.href && typeof window !== 'undefined') {
    window.location.assign(app.href)
  }
}

function navigateToResult(group) {
  if (group.type === 'agent') {
    router.push('/agents')
  } else if (group.type === 'service') {
    router.push('/services')
  } else if (group.type === 'alert-rule') {
    router.push({ path: '/notifications', query: { view: 'rules' } })
  } else if (group.type === 'plugin' || group.type === 'plugin-app') {
    router.push('/plugins')
  } else if (group.type === 'cert') {
    router.push('/certs')
  } else if (group.type === 'relay') {
    router.push('/relay-listeners')
  }
  close()
}

function filterInServicesPage() {
  const q = String(query.value || '').trim()
  if (q) recordRecentSearch(q)
  router.push(q ? { path: '/services', query: { q } } : '/services')
  close()
}

function navigateToItem(item) {
  if (item._type === 'quick-nav') return navigateToQuickNav(item)
  if (hasQuery.value) recordRecentSearch(query.value)
  close()
  if (item._type === 'agent') {
    router.push(`/agents/${encodeURIComponent(item.id)}`)
  } else if (item._type === 'service') {
    router.push(`/services/${encodeURIComponent(item.id)}`)
  } else if (item._type === 'alert-rule') {
    router.push({ path: '/notifications', query: { view: 'rules', rule_id: item.id } })
  } else if (item._type === 'plugin') {
    const pluginId = String(item.plugin_id || item.id || '').trim()
    if (pluginId) router.push(`/plugins/${encodeURIComponent(pluginId)}`)
  } else if (item._type === 'plugin-app') {
    if (item.href && typeof window !== 'undefined') window.location.assign(item.href)
  } else if (item._type === 'cert') {
    router.push({ path: '/certs', query: { agentId: item.agent_id || '__all__', search: `#id=${item.id}` } })
  } else if (item._type === 'relay') {
    router.push({ path: '/relay-listeners', query: { agentId: item.agent_id || '__all__', search: `#id=${item.id}` } })
  }
}

function typeLabel(item) {
  if (item._type === 'service') {
    if (item.kind === 'web') return t('globalSearch.types.webService')
    if (item.kind === 'port') return t('globalSearch.types.portService')
    return t('globalSearch.types.service')
  }
  if (item._type === 'alert-rule') return t('globalSearch.types.alertRule')
  if (item._type === 'cert') return t('globalSearch.types.cert')
  if (item._type === 'relay') return t('globalSearch.types.relay')
  if (item._type === 'plugin' || item._type === 'plugin-app') return t('globalSearch.types.plugin')
  return t('globalSearch.types.agent')
}

function isEditableTarget(el) {
  return el?.isContentEditable || !!el?.closest?.('input, textarea, select, [contenteditable="true"], [role="textbox"], [role="combobox"]')
}

function handleKeydown(e) {
  if (e.isComposing || e.keyCode === 229 || e.defaultPrevented) return
  if ((e.metaKey || e.ctrlKey) && e.key?.toLowerCase() === 'k' && !e.repeat) {
    if (props.open) {
      if (!isTopModal()) return
      e.preventDefault()
      close()
      return
    }
    if (hasOpenModal() || isEditableTarget(e.target)) return
    e.preventDefault()
    emit('update:open', true)
    return
  }
  if (!props.open && e.key === '/' && !e.defaultPrevented && !e.metaKey && !e.ctrlKey && !e.altKey && !isEditableTarget(e.target)) {
    if (hasOpenModal()) return
    e.preventDefault()
    emit('update:open', true)
    return
  }
  if (props.open && isTopModal()) {
    if (e.key === 'Escape' && !e.defaultPrevented) {
      e.preventDefault()
      close()
    } else if (e.key === 'Tab' && !e.defaultPrevented) {
      trapTab(e, panelRef.value)
    }
  }
}

onMounted(() => document.addEventListener('keydown', handleKeydown))
onUnmounted(() => {
  searchId.value += 1
  resetCopyFeedback()
  clearTimeout(searchDebounceTimer.value)
  unregister()
  document.removeEventListener('keydown', handleKeydown)
})
</script>

<style scoped>
.global-search-overlay,
.global-search-overlay * { box-sizing: border-box; }

.global-search-overlay {
  position: fixed;
  inset: var(--overlay-top, 0) 0 auto;
  height: var(--overlay-height, 100dvh);
  background: var(--color-overlay);
  backdrop-filter: blur(4px);
  -webkit-backdrop-filter: blur(4px);
  z-index: calc(var(--z-modal) + 20);
  display: flex;
  justify-content: center;
  padding-top: min(10vh, 6rem);
  animation: fadeIn var(--duration-fast) var(--ease-default);
}

.global-search-panel {
  width: min(720px, 94vw);
  height: min(44rem, 100% - 2rem);
  display: flex;
  flex-direction: column;
  overflow: hidden;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-2xl);
  background: var(--color-bg-surface-raised);
  box-shadow: var(--shadow-modal-deep);
  animation: fadeInDown var(--duration-normal) var(--ease-default);
}

.global-search-panel button {
  padding: 0;
  border: 0;
  background: transparent;
  font-size: inherit;
  color: inherit;
  border-radius: var(--radius-md);
  cursor: pointer;
  transition: color var(--duration-fast), background-color var(--duration-fast);
}

.global-search-input-wrap {
  display: flex;
  flex-shrink: 0;
  align-items: center;
  gap: var(--space-3);
  min-height: 3.875rem;
  padding: var(--space-2) var(--space-5);
  border-bottom: 1px solid var(--color-border-subtle);
}

.global-search-input-wrap > svg {
  flex-shrink: 0;
  width: 1.25rem;
  height: 1.25rem;
  color: var(--color-text-tertiary);
}

.global-search-input-wrap:focus-within > svg { color: var(--color-primary); }

.global-search-input {
  min-width: 0;
  flex: 1;
  border: 0;
  outline: none;
  background: none;
  padding: var(--space-2) 0;
  color: var(--color-text-primary);
  font-size: var(--text-md);
  text-overflow: ellipsis;
}

.global-search-input-wrap .clear-btn {
  position: static;
  opacity: 1;
  pointer-events: auto;
  width: var(--control-height-sm);
  height: var(--control-height-sm);
  color: var(--color-text-secondary);
  border-radius: var(--radius-full);
  background: var(--color-bg-subtle);
}

.global-search-input-wrap .gs-close,
.global-search-state .gs-reset,
.result-group .result-group__filter-btn {
  padding: var(--space-1-5) var(--space-2);
  flex-shrink: 0;
  color: var(--color-primary);
  font-weight: var(--font-medium);
}

.gs-scopes {
  display: flex;
  flex-shrink: 0;
  gap: var(--space-1);
  padding: var(--space-2) var(--space-3);
  border-bottom: 1px solid var(--color-border-subtle);
  font-size: var(--text-sm);
  overflow-x: auto;
  scrollbar-width: thin;
  overscroll-behavior-inline: contain;
}

.gs-scopes .gs-scope-pill {
  scroll-margin-inline: var(--space-2);
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  padding: var(--space-1-5) var(--space-2-5);
  color: var(--color-text-secondary);
  font-weight: var(--font-medium);
}

.gs-scope-pill__count,
.result-group__count {
  color: var(--color-text-tertiary);
  font-variant-numeric: tabular-nums;
  font-size: var(--text-xs);
}

.gs-scopes .gs-scope-pill--active {
  background: var(--color-primary-subtle);
  color: var(--color-primary);
  font-weight: var(--font-semibold);
}

.gs-scope-pill--active .gs-scope-pill__count { color: inherit; }

.gs-manual-copy,
.global-search-partial {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: var(--space-3);
  padding: var(--space-2-5) var(--space-4);
  background: var(--color-warning-soft);
  color: var(--color-warning);
  font-size: var(--text-sm);
}

.gs-manual-copy input {
  min-width: 0;
  flex: 1;
  padding: var(--space-1) var(--space-2);
  border: 1px solid var(--color-warning-border);
  border-radius: var(--radius-sm);
  background: var(--color-bg-surface);
  font: var(--text-sm)/1.5 var(--font-mono);
  color: var(--color-text-primary);
}

.global-search-body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overscroll-behavior: contain;
  padding: var(--space-2-5);
  scroll-padding-block: var(--space-2-5);
}

.global-search-partial {
  padding: var(--space-3);
  border-radius: var(--radius-md);
  color: var(--color-warning-text);
}

.global-search-partial__text {
  flex: 1;
  display: grid;
  gap: var(--space-1);
  overflow-wrap: anywhere;
}

.global-search-partial--empty {
  flex-direction: column;
  justify-content: center;
  text-align: center;
  min-height: min(14rem, 80%);
}

.global-search-partial--empty .global-search-partial__text { flex: 0; }

.global-search-partial > [class^="i-ph"] {
  flex-shrink: 0;
  font-size: var(--text-lg);
}

.global-search-partial .global-search-partial__retry {
  flex-shrink: 0;
  padding: var(--space-2) var(--space-3);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-warning-border);
}

.gs-loading {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-3);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}

.gs-mode {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  background: var(--color-primary-subtle);
  padding: var(--space-1) var(--space-4);
  color: var(--color-primary);
  font-size: var(--text-sm);
}

.gs-mode > span { font-size: var(--text-lg); }
.gs-mode button, .gs-quick-actions__title .gs-command-hint {
  margin-inline-start: auto;
  padding: var(--space-1-5) var(--space-2);
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  color: var(--color-primary);
  font-weight: var(--font-medium);
}

.global-search-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: var(--space-2);
  min-height: 90%;
  padding: var(--space-5);
  color: var(--color-text-tertiary);
  text-align: center;
}

.global-search-state p { margin: 0; }
.global-search-state__title { font-weight: var(--font-semibold); color: var(--color-text-primary); }
.global-search-state__hint { max-width: 28rem; font-size: var(--text-sm); }

.gs-recent,
.gs-quick-actions {
  padding: var(--space-1) var(--space-2-5) var(--space-3);
}

.gs-quick-actions__title,
.gs-recent__head,
.result-group__title,
.result-group__header-row {
  display: flex;
  align-items: center;
  min-height: var(--control-height-sm);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-tertiary);
}

.gs-quick-actions__title {
  margin-block: calc(-1 * var(--space-1)) var(--space-1-5);
}

.gs-recent__head {
  justify-content: space-between;
  margin-bottom: var(--space-1);
}

.gs-recent__head .gs-recent__clear {
  color: var(--color-text-secondary);
  font-weight: var(--font-medium);
  padding: var(--space-1) var(--space-2);
}

.gs-recent__list { display: flex; flex-wrap: wrap; gap: var(--space-1-5); }

.gs-recent__list .gs-recent__chip {
  max-width: min(15rem, 100%);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  padding: var(--space-1-5) var(--space-2-5);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}

.gs-quick-actions__grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-2);
}

.gs-quick-actions__grid .gs-quick-action {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2-5);
  padding: var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-xs);
  text-align: start;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.gs-quick-actions__grid .gs-quick-action--accent {
  background: var(--color-primary-subtle);
  border-color: var(--color-primary-200);
}

.gs-quick-action__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: 2rem;
  height: 2rem;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: 1.0625rem;
}

.gs-quick-action--accent .gs-quick-action__icon {
  border-color: transparent;
  background: var(--color-button-bg);
  color: var(--color-button-ink);
}

.gs-item-tray {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: 1.875rem;
  height: 1.875rem;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  transition:
    border-color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.gs-item-tray :deep(.nav-icon-glyph) {
  width: 1rem;
  height: 1rem;
}

.gs-item-tray--theme {
  border-color: var(--color-border-default);
  background: var(--color-bg-surface);
}

.gs-accent-swatch {
  display: block;
  width: 1.0625rem;
  height: 1.0625rem;
  border-radius: var(--radius-full);
  background: var(--color-button-bg);
  box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.28);
}

.gs-accent-swatch--active {
  box-shadow:
    inset 0 1px 0 rgb(255 255 255 / 0.35),
    0 0 0 2px var(--color-bg-surface),
    0 0 0 3.5px var(--color-primary);
}

.gs-quick-action__text { display: grid; gap: var(--space-1); min-width: 0; }
.gs-quick-action__label { font-size: var(--text-sm); line-height: 1.45; font-weight: var(--font-semibold); }
.gs-quick-action__desc { font-size: var(--text-xs); color: var(--color-text-tertiary); }
.gs-quick-action--accent .gs-quick-action__label { color: var(--color-primary); }

.result-group + .result-group { margin-top: var(--space-2-5); }
.result-group__title { padding-inline: var(--space-2-5); }
.result-group__header-row { justify-content: space-between; gap: var(--space-1-5); }
.result-group__header .i-ph-caret-right { color: var(--color-text-tertiary); font-size: 0.75rem; }

.result-group .result-group__header {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
  min-height: var(--control-height-sm);
  padding-inline: var(--space-2-5);
  text-align: start;
  font-weight: var(--font-semibold);
}

.result-item__status {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  gap: 0.3125rem;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
}

.result-item__status .status-mark { --status-mark-size: 0.5625rem; }
.result-item__status--info { color: var(--color-info-text); }
.result-item__status--warning { color: var(--color-warning-text); }
.result-item__status--danger { color: var(--color-danger-text); }

.result-item {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  min-height: 3.75rem;
  padding: var(--space-2) var(--space-2-5);
  border-radius: var(--radius-md);
  cursor: pointer;
}

.result-item--active {
  background: var(--color-primary-subtle);
  box-shadow: inset 0 0 0 1px var(--color-primary-200);
}

.result-item__info { flex: 1; min-width: 0; }
.result-item__top { display: flex; align-items: center; gap: var(--space-2-5); min-width: 0; }

.result-item__url,
.result-item__backend,
.result-item__node,
.result-group__name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.result-item__url {
  color: var(--color-text-primary);
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
}

.result-item__node {
  flex-shrink: 0;
  margin-inline-start: auto;
  max-width: 38%;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.result-item__backend {
  margin-top: 2px;
  color: var(--color-text-secondary);
  font: var(--text-xs)/1.5 var(--font-mono);
}

.result-item--quick-nav,
.result-item--command {
  min-height: 2.75rem;
  color: var(--color-text-secondary);
}

:is(.result-item--quick-nav, .result-item--command) .result-item__info {
  display: grid;
  grid-template-columns: minmax(9rem, 38%) 1fr;
  align-items: center;
  gap: var(--space-3);
}

:is(.result-item--quick-nav, .result-item--command) .result-item__backend {
  margin: 0;
  font: var(--text-sm)/1.5 var(--font-sans);
}

.result-item__enter {
  flex-shrink: 0;
  visibility: hidden;
  color: var(--color-primary);
  font-size: 1rem;
}

.result-item--active .result-item__enter { visibility: visible; }
.result-item--active .gs-item-tray {
  border-color: var(--color-primary-200);
  background: var(--color-bg-surface);
  color: var(--color-primary);
}

.result-item__actions {
  display: flex;
  flex-shrink: 0;
  align-items: center;
  gap: var(--space-1);
}

.result-item__actions .result-item__action {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: var(--control-height-sm);
  height: var(--control-height-sm);
  color: var(--color-text-secondary);
  border-radius: var(--radius-md);
}

.result-item__action svg { width: 1rem; height: 1rem; }
.result-item__actions .result-item__action--copied { color: var(--color-success); }
/* The tint keeps matches visible in Graphite, where primary is close to the text colour. */
.gs-mark { border-radius: 2px; color: var(--color-primary); background: var(--color-primary-100); font-weight: var(--font-semibold); }
.result-item__ext { flex-shrink: 0; color: var(--color-text-tertiary); }

.global-search-footer {
  flex-shrink: 0;
  background: var(--color-bg-subtle);
  display: flex;
  align-items: center;
  gap: var(--space-3);
  padding: var(--space-2) var(--space-4);
  min-height: 3rem;
  border-top: 1px solid var(--color-border-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.gs-hint { white-space: nowrap; display: inline-flex; align-items: center; gap: var(--space-1); }
.gs-hint kbd, .gs-command-hint kbd {
  min-width: var(--space-5);
  padding: 1px var(--space-1);
  text-align: center;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xs);
  color: var(--color-text-secondary);
  background: var(--color-bg-subtle);
  font-family: var(--font-mono);
  font-size: 0.6875rem;
  line-height: 1.35;
}

.gs-group-hint {
  margin-inline-start: auto;
  padding: var(--space-1) var(--space-2);
}

@media (hover: hover) {
  .global-search-panel button:hover { background: var(--color-bg-hover); color: var(--color-text-primary); }
  .gs-quick-actions__grid .gs-quick-action:hover {
    border-color: color-mix(in srgb, var(--color-primary) 44%, var(--color-border-default));
    background: var(--color-primary-subtle);
  }
  .result-item__actions .result-item__action:hover {
    background: var(--color-bg-surface-raised);
    color: var(--color-primary);
    box-shadow: var(--shadow-sm);
  }
}

@media (min-width: 641px) and (height > 480px) and (pointer: fine) {
  .global-search-panel { max-height: 80vh; max-height: 80dvh; }
}

@media (max-width: 740px) {
  .gs-quick-actions__grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .gs-copy-hint + .gs-group-hint { display: none; }
}

@media (max-width: 640px), (pointer: coarse), (max-height: 480px) {
  .global-search-overlay { padding: 0; align-items: center; }
  .global-search-input-wrap { padding: var(--space-1) var(--space-3); min-height: 3.5rem; gap: var(--space-2); }
  .global-search-input-wrap .clear-btn { width: 2.375rem; height: 2.375rem; }
  .global-search-input-wrap .gs-close,
  .result-group .result-group__filter-btn,
  .result-group .result-group__header,
  .gs-recent__head .gs-recent__clear,
  .global-search-state .gs-reset { min-height: 2.5rem; }
  .result-item__enter { display: none; }
  .gs-scopes { gap: var(--space-0-5); padding: var(--space-1) var(--space-2); }
  .gs-scopes .gs-scope-pill { min-height: 2.375rem; padding-inline: var(--space-2); gap: var(--space-1); }
  .result-item__actions .result-item__action { width: 2.5rem; height: 2.5rem; }
  .result-item__action svg { width: 1.125rem; height: 1.125rem; }
  .gs-manual-copy input { font-size: var(--text-md); }
}

@media (max-width: 640px) {
  .global-search-panel {
    width: 100%;
    height: 100%;
    border-radius: 0;
    padding: env(safe-area-inset-top, 0px) env(safe-area-inset-right, 0px) env(safe-area-inset-bottom, 0px) env(safe-area-inset-left, 0px);
  }

  .global-search-body { padding: var(--space-2); }
  .gs-quick-actions, .gs-recent { padding-inline: var(--space-1-5); }
  .gs-quick-actions__grid .gs-quick-action { padding: var(--space-2-5); gap: var(--space-2); align-items: center; min-height: 3.5rem; }
  .gs-quick-action__icon { font-size: 1.125rem; }
  .gs-quick-action__desc { display: none; }
  .gs-quick-action__label { overflow-wrap: anywhere; }
  .result-item { gap: var(--space-2); padding: var(--space-2-5) var(--space-2); }
  .result-item--service {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    row-gap: 2px;
    padding-block: var(--space-1-5) var(--space-2-5);
  }
  .result-item--service .gs-item-tray { grid-area: 1 / 1; }
  .result-item--service .result-item__info { display: contents; }
  .result-item--service .result-item__top { grid-area: 1 / 2; }
  .result-item--service .result-item__actions { grid-area: 1 / 3; }
  .result-item--service .result-item__backend { grid-column: 1 / -1; }
  .result-item__actions { gap: 0; }
  .result-item__top { flex-wrap: wrap; row-gap: 2px; }
  .result-item__url { max-width: 100%; }
  .result-item__node { max-width: 100%; margin: 0; color: var(--color-text-tertiary); }
  .result-item--service .result-item__url { width: 100%; }
  .result-item--service .result-item__node { flex: 1 1 0; }
  .result-item--service + .result-item--service:not(.result-item--active) { border-top: 1px solid var(--color-border-subtle); }
  .result-item--service .result-item__backend { margin-top: var(--space-1); -webkit-line-clamp: 3; }
  .gs-mode button, .gs-quick-actions__title .gs-command-hint { min-height: 2.5rem; }
  .result-item__backend { white-space: normal; overflow-wrap: anywhere; display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; }
  :is(.result-item--quick-nav, .result-item--command) .result-item__info {
    grid-template-columns: minmax(0, 1fr);
    gap: 1px;
  }
  .gs-manual-copy { flex-wrap: wrap; gap: var(--space-1); }
  .gs-manual-copy input { min-width: 11rem; }
}

@media (max-height: 480px) {
  .global-search-panel {
    height: 100%;
    border-radius: 0;
    padding: env(safe-area-inset-top) env(safe-area-inset-right) env(safe-area-inset-bottom) env(safe-area-inset-left);
  }
  .global-search-input-wrap { min-height: 3rem; padding-block: var(--space-1); }
  .gs-scopes { padding-block: var(--space-0-5); }
  .gs-quick-actions__grid { grid-template-columns: repeat(3, minmax(0, 1fr)); }
  .gs-quick-action__desc { display: none; }
  .gs-quick-actions__grid .gs-quick-action { min-height: 3rem; align-items: center; }
}

@media (max-width: 567px) and (max-height: 480px) {
  .gs-quick-actions__grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}

.spinner {
  width: 16px;
  height: 16px;
  border: 2px solid var(--color-border-default);
  border-top-color: var(--color-primary);
  border-radius: 50%;
  animation: spin 1s linear infinite;
}
@keyframes spin { to { transform: rotate(360deg); } }
</style>
