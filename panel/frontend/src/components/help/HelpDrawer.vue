<template>
  <BaseDrawer
    :model-value="modelValue"
    :title="t('help.drawerTitle')"
    size="md"
    flush
    data-testid="help-drawer"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <div class="help-drawer">
      <div
        class="help-tabs"
        role="tablist"
        :aria-label="t('help.tabsAria')"
        data-testid="help-tabs"
        @keydown="onTabsKeydown"
      >
        <button
          v-for="tab in tabs"
          :id="`help-tab-${tab.id}`"
          :key="tab.id"
          type="button"
          role="tab"
          class="help-tab"
          :class="{ 'help-tab--active': activeTab === tab.id }"
          :aria-selected="activeTab === tab.id ? 'true' : 'false'"
          :aria-controls="`help-panel-${tab.id}`"
          :tabindex="activeTab === tab.id ? 0 : -1"
          :data-testid="`help-tab-${tab.id}`"
          @click="selectTab(tab.id)"
        >
          <span class="help-tab__icon" :class="tab.icon" aria-hidden="true"></span>
          <span class="help-tab__label">{{ t(`help.tabs.${tab.id}`) }}</span>
        </button>
      </div>

      <!-- Tab 1: Current Page & Quick Start -->
      <div
        v-show="activeTab === 'quickstart'"
        id="help-panel-quickstart"
        class="help-panel"
        role="tabpanel"
        aria-labelledby="help-tab-quickstart"
        data-testid="help-panel-quickstart"
      >
        <section class="help-section help-section--context" data-testid="help-context">
          <div class="help-section__head">
            <span class="help-context-icon" aria-hidden="true"><span class="i-ph-lightbulb-filament"></span></span>
            <div class="help-section__heading">
              <h3 class="help-section__title">{{ t(`help.topics.${topic.key}.title`) }}</h3>
              <p class="help-section__desc">{{ t(`help.topics.${topic.key}.hint`) }}</p>
            </div>
          </div>
          <div class="help-section__actions">
            <BaseButton
              :href="docsUrl + topic.path"
              size="sm"
              target="_blank"
              rel="noopener noreferrer"
              data-testid="help-context-guide"
            >
              {{ t('help.openGuide') }}
              <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
            </BaseButton>
            <BaseButton variant="ghost" size="sm" data-testid="help-return" @click="closeDrawer">
              {{ t('help.continueHere') }}
            </BaseButton>
          </div>
        </section>

        <!-- What page titles used to explain behind an icon -->
        <section v-if="pageNotes.length" class="help-section" data-testid="help-page-notes">
          <h3 class="help-section__title">{{ t('help.pageNotesTitle') }}</h3>
          <dl class="help-notes">
            <div v-for="note in pageNotes" :key="note.id" :data-testid="`help-page-note-${note.id}`">
              <dt class="help-notes__title">{{ noteTitle(note) }}</dt>
              <dd class="help-notes__body">{{ noteBody(note) }}</dd>
            </div>
          </dl>
        </section>

        <!-- Onboarding section -->
        <section class="help-section help-section--onboarding" data-testid="help-onboarding-section">
          <div class="help-section__head">
            <div class="help-section__heading">
              <h3 class="help-section__title">{{ t('help.onboardingTitle') }}</h3>
              <p class="help-section__desc">{{ t('help.onboardingDesc') }}</p>
            </div>
            <StatusPill
              v-if="onboardingProgressText"
              :status="completedSteps >= 3 ? 'active' : 'pending'"
              :label="onboardingProgressText"
              size="sm"
            />
          </div>
          <div class="help-section__actions">
            <BaseButton
              variant="secondary"
              size="sm"
              data-testid="help-reopen-onboarding"
              @click="handleReopenOnboarding"
            >
              {{ t('help.reopenOnboarding') }}
            </BaseButton>
            <BaseButton
              v-if="route.path !== '/services/new'"
              to="/services/new"
              variant="secondary"
              size="sm"
              data-testid="help-publish-service"
              @click="closeDrawer"
            >
              {{ t('help.publishService') }}
            </BaseButton>
          </div>
        </section>

        <!-- Quick jump to Beginner Glossary -->
        <button
          type="button"
          class="help-glossary-teaser"
          data-testid="help-jump-glossary"
          @click="selectTab('glossary')"
        >
          <span class="help-link-icon" aria-hidden="true"><span class="i-ph-books"></span></span>
          <span class="help-glossary-teaser__body">
            <strong class="help-glossary-teaser__title">{{ t('help.glossaryJumpAction') }}</strong>
            <span class="help-glossary-teaser__desc">{{ t('help.glossaryJumpHint') }}</span>
          </span>
          <span class="i-ph-arrow-right help-glossary-teaser__arrow" aria-hidden="true"></span>
        </button>

        <!-- Quick links & docs -->
        <section class="help-section" data-testid="help-docs-section">
          <div class="help-section__head">
            <div class="help-section__heading">
              <h3 class="help-section__title">{{ t('help.quickLinksTitle') }}</h3>
            </div>
          </div>
          <div class="help-links">
            <RouterLink
              :to="{ path: '/services/new', query: { kind: 'web' } }"
              class="help-link-card"
              @click="closeDrawer"
            >
              <span class="help-link-icon" aria-hidden="true"><span class="i-ph-globe"></span></span>
              <span class="help-link-card__text">
                <strong class="help-link-card__title">{{ t('help.linkWebTitle') }}</strong>
                <span class="help-link-card__desc">{{ t('help.linkWebDesc') }}</span>
              </span>
              <span class="help-link-card__external i-ph-arrow-right" aria-hidden="true"></span>
            </RouterLink>
            <RouterLink
              :to="{ path: '/services/new', query: { kind: 'port' } }"
              class="help-link-card"
              @click="closeDrawer"
            >
              <span class="help-link-icon" aria-hidden="true"><span class="i-ph-arrows-left-right"></span></span>
              <span class="help-link-card__text">
                <strong class="help-link-card__title">{{ t('help.linkPortTitle') }}</strong>
                <span class="help-link-card__desc">{{ t('help.linkPortDesc') }}</span>
              </span>
              <span class="help-link-card__external i-ph-arrow-right" aria-hidden="true"></span>
            </RouterLink>
            <a
              :href="docsUrl"
              target="_blank"
              rel="noopener noreferrer"
              class="help-link-card"
              data-testid="help-docs-link"
            >
              <span class="help-link-icon" aria-hidden="true"><span class="i-ph-book-open-text"></span></span>
              <span class="help-link-card__text">
                <strong class="help-link-card__title">{{ t('help.linkDocsTitle') }}</strong>
                <span class="help-link-card__desc">{{ t('help.linkDocsDesc') }}</span>
              </span>
              <span class="help-link-card__external i-ph-arrow-square-out" aria-hidden="true"></span>
            </a>
          </div>
        </section>
      </div>

      <!-- Tab 2: Beginner Glossary -->
      <div
        v-show="activeTab === 'glossary'"
        id="help-panel-glossary"
        class="help-panel"
        role="tabpanel"
        aria-labelledby="help-tab-glossary"
        data-testid="help-glossary-section"
      >
        <section class="help-section">
          <div class="help-section__head">
            <div class="help-section__heading">
              <h3 class="help-section__title">{{ t('help.glossaryTitle') }}</h3>
              <p class="help-section__desc">{{ t('help.glossaryDesc') }}</p>
            </div>
          </div>

          <HelpSearch
            v-model="glossaryQuery"
            test-id="help-glossary-search"
            :label="t('help.glossaryPlaceholder')"
            :empty="!glossaryCount"
            :status="glossaryCount ? t('help.glossaryCount', { count: glossaryCount }, glossaryCount) : t('help.glossaryEmpty')"
          />
          <div v-if="glossaryCards.length" class="glossary-list">
            <details
              v-for="(card, index) in glossaryCards"
              :key="card.id"
              :open="index === 0"
              class="glossary-card"
              :data-testid="`help-glossary-${card.id}`"
            >
              <summary class="glossary-card__head">
                <span class="glossary-card__title-wrap">
                  <strong class="glossary-card__title">{{ t(`help.glossary.${card.id}.title`) }}</strong>
                  <span class="glossary-card__tag">{{ t(`help.glossary.${card.id}.tag`) }}</span>
                </span>
                <span class="help-guide__chevron i-ph-caret-down" aria-hidden="true"></span>
              </summary>
              <p class="glossary-card__summary">{{ t(`help.glossary.${card.id}.summary`) }}</p>
              <div class="glossary-card__example">
                <code>{{ t(`help.glossary.${card.id}.example`) }}</code>
              </div>
              <RouterLink
                :to="card.to"
                class="glossary-card__cta"
                :data-testid="`help-glossary-cta-${card.id}`"
                @click="closeDrawer"
              >
                <span>{{ t(`help.glossary.${card.id}.cta`) }}</span>
                <span class="i-ph-arrow-right" aria-hidden="true"></span>
              </RouterLink>
            </details>
          </div>
        </section>

        <!-- Every feature note, reachable from any page -->
        <section v-if="matchingNotes.length" class="help-section" data-testid="help-notes">
          <h3 class="help-section__title">{{ t('help.notesTitle') }}</h3>
          <div class="glossary-list">
            <details
              v-for="(note, index) in matchingNotes"
              :key="note.id"
              class="help-guide"
              :open="Boolean(glossaryQuery.trim()) && !glossaryCards.length && index === 0"
              :data-testid="`help-note-${note.id}`"
            >
              <summary class="help-guide__summary">
                <span class="help-guide__title">{{ noteTitle(note) }}</span>
                <span class="help-guide__chevron i-ph-caret-down" aria-hidden="true"></span>
              </summary>
              <div class="help-guide__body">
                <p class="help-guide__desc help-guide__desc--last">{{ noteBody(note) }}</p>
              </div>
            </details>
          </div>
        </section>
      </div>

      <!-- Tab 3: Troubleshooting -->
      <div
        v-show="activeTab === 'troubleshooting'"
        id="help-panel-troubleshooting"
        class="help-panel"
        role="tabpanel"
        aria-labelledby="help-tab-troubleshooting"
        data-testid="help-troubleshooting-section"
      >
        <section class="help-section">
          <div class="help-section__head">
            <div class="help-section__heading">
              <h3 class="help-section__title">{{ t('help.troubleshootingTitle') }}</h3>
              <p class="help-section__desc">{{ t('help.troubleshootingDesc') }}</p>
            </div>
          </div>

          <HelpSearch
            v-model="query"
            test-id="help-search"
            :label="t('help.searchPlaceholder')"
            :hint="t('help.searchHint')"
            :empty="!guides.length"
            :status="guides.length ? t('help.searchCount', { count: guides.length }, guides.length) : t('help.noResults')"
          />
          <div class="help-guides">
            <details
              v-for="(guide, idx) in guides"
              :key="guide.id"
              class="help-guide"
              :open="idx === 0 && Boolean(topic.issue || query.trim())"
              :data-testid="`help-guide-${guide.id}`"
            >
              <summary class="help-guide__summary">
                <span class="help-guide__title">{{ guide.title }}</span>
                <span class="help-guide__chevron i-ph-caret-down" aria-hidden="true"></span>
              </summary>
              <div class="help-guide__body">
                <p class="help-guide__desc">{{ guide.summary }}</p>
                <ol class="help-guide__steps">
                  <li v-for="(step, sIdx) in guide.steps" :key="sIdx">{{ step }}</li>
                </ol>
                <div class="help-guide__footer">
                  <RouterLink
                    v-if="guide.action"
                    :to="guide.action.to"
                    class="help-guide__link"
                    @click="closeDrawer"
                  >
                    {{ guide.action.label }}
                    <span class="i-ph-arrow-right" aria-hidden="true"></span>
                  </RouterLink>
                  <a
                    :href="guide.docUrl"
                    target="_blank"
                    rel="noopener noreferrer"
                    class="help-guide__link help-guide__link--muted"
                  >
                    {{ t('ui.field.learnMore') }}
                    <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
                  </a>
                </div>
              </div>
            </details>
          </div>
        </section>
      </div>
    </div>
  </BaseDrawer>
</template>

<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import HelpSearch from './HelpSearch.vue'
import BaseDrawer from '../base/BaseDrawer.vue'
import BaseButton from '../base/BaseButton.vue'
import StatusPill from '../base/StatusPill.vue'
import { TROUBLESHOOTING_CATEGORIES, classifyTroubleshootingCategories, getTroubleshootingGuide } from '../../utils/troubleshooting'
import { reopenOnboardingChecklist, useOnboardingPreference } from '../dashboard/onboardingState'
import { getBrandDocsUrl } from '../../constants/brand'
import { useI18n } from '../../i18n'

const props = defineProps({
  modelValue: { type: Boolean, default: false },
  completedSteps: { type: Number, default: null }
})

const emit = defineEmits(['update:modelValue', 'reopen-onboarding'])

const router = useRouter()
const route = useRoute()
const { locale, t } = useI18n()
const onboardingPref = useOnboardingPreference()

const tabs = [
  { id: 'quickstart', icon: 'i-ph-compass' },
  { id: 'glossary', icon: 'i-ph-books' },
  { id: 'troubleshooting', icon: 'i-ph-wrench' }
]
const activeTab = ref('quickstart')
const query = ref('')
const glossaryQuery = ref('')

watch(() => props.modelValue, (open) => {
  if (open) {
    activeTab.value = 'quickstart'
  } else {
    query.value = ''
    glossaryQuery.value = ''
  }
})

async function selectTab(id) {
  activeTab.value = id
  await nextTick()
  document.getElementById(`help-tab-${id}`)?.focus({ preventScroll: true })
}

function onTabsKeydown(event) {
  if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return
  event.preventDefault()
  const idx = tabs.findIndex((item) => item.id === activeTab.value)
  let nextIdx = idx
  if (event.key === 'Home') nextIdx = 0
  else if (event.key === 'End') nextIdx = tabs.length - 1
  else nextIdx = (idx + (event.key === 'ArrowRight' ? 1 : -1) + tabs.length) % tabs.length
  selectTab(tabs[nextIdx].id)
}

const concepts = [
  {
    id: 'reverseProxy',
    to: { path: '/services/new', query: { kind: 'web' } }
  },
  {
    id: 'webVsPort',
    to: '/services/new'
  },
  {
    id: 'autoHttps',
    to: '/certs'
  },
  {
    id: 'localVsRemote',
    to: '/agents'
  },
  {
    id: 'relayChain',
    to: '/relay-listeners'
  }
]

// Only local topic identifiers enter the URL. Never forward panel paths, IDs or query strings.
const topics = {
  dashboard: { path: 'getting-started/quickstart' },
  services: { path: 'guides/services', issue: 'conflict' },
  web: { path: 'guides/services-web', issue: 'dns' },
  media: { path: 'guides/emby-jellyfin', issue: 'dns' },
  port: { path: 'guides/services-port', issue: 'port' },
  agents: { path: 'guides/agents', issue: 'offline' },
  certs: { path: 'guides/certificates', issue: 'certificate' },
  logs: { path: 'guides/observability' },
  notifications: { path: 'guides/alerts' },
  plugins: { path: 'guides/plugins' },
  'relay-listeners': { path: 'guides/relay', issue: 'port' },
  'egress-profiles': { path: 'guides/egress-profiles' },
  pki: { path: 'operations/internal-pki' },
  settings: { path: 'operations/backup-restore' }
}

const topic = computed(() => {
  const area = route.path?.split('/')[1]
  let key = Object.hasOwn(topics, area) ? area : 'dashboard'
  if (area === 'services') {
    if (route.query?.kind === 'port') key = 'port'
    else if (route.query?.template === 'webEmby') key = 'media'
    else if (route.query?.kind === 'web') key = 'web'
  }
  return { key, ...topics[key] }
})
// Feature notes and the pages they belong to (topic keys).
const notes = [
  { id: 'agentUpgradeGate', topic: 'agents' },
  { id: 'alertMute', topic: 'notifications' },
  { id: 'logTypes', topic: 'logs' },
  { id: 'logLimit', topic: 'logs' },
  { id: 'certRenewal', topic: 'certs' },
  { id: 'certUpload', topic: 'certs' },
  { id: 'relayAuto', topic: 'relay-listeners' },
  { id: 'relayManual', topic: 'relay-listeners' },
  { id: 'egress', topic: 'egress-profiles' },
  { id: 'pkiRotation', topic: 'pki' },
  { id: 'pkiArchive', topic: 'pki' },
  { id: 'pluginPublish', topic: 'plugins' },
  { id: 'pluginAttention', topic: 'plugins' },
  { id: 'pluginRepositories', topic: 'plugins' }
]
// Same value as LOG_WINDOW_LIMIT in components/logs/logHelpers.js (checked by
// HelpDrawer.test.js); importing it would pull the log code into the shell.
const LOG_WINDOW = 200
const pageNotes = computed(() => notes.filter((note) => note.topic === topic.value.key))
const noteTitle = (note) => t(`help.notes.${note.id}.title`)
const noteBody = (note) => t(`help.notes.${note.id}.body`, { count: LOG_WINDOW })

const glossaryWords = computed(() => glossaryQuery.value.toLowerCase().split(/\s+/).filter(Boolean))
function matchesGlossary(...terms) {
  const content = terms.join(' ').toLowerCase()
  return glossaryWords.value.every(word => content.includes(word))
}

const matchingNotes = computed(() => !glossaryWords.value.length ? notes : notes.filter(note =>
  matchesGlossary(note.topic, noteTitle(note), noteBody(note))
))
const glossaryCount = computed(() => glossaryCards.value.length + matchingNotes.value.length)

const glossaryCards = computed(() => {
  const first = ({
    agents: 'localVsRemote',
    certs: 'autoHttps',
    port: 'webVsPort',
    'relay-listeners': 'relayChain'
  })[topic.value.key]
  const cards = first ? [...concepts].sort((a, b) => Number(b.id === first) - Number(a.id === first)) : concepts
  if (!glossaryWords.value.length) return cards
  return cards.filter(card => matchesGlossary(
    ...['title', 'tag', 'summary', 'example'].map(key => t('help.glossary.' + card.id + '.' + key))
  ))
})

// The search stays in memory. Nothing from pasted errors is included in
// documentation URLs, router queries or stored preferences.
const guides = computed(() => {
  const options = { t, locale: locale.value }
  const text = query.value.trim().toLowerCase()
  const matches = classifyTroubleshootingCategories(text)
  const ids = new Set([...matches, topic.value.issue, ...TROUBLESHOOTING_CATEGORIES])
  const result = [...ids].filter(Boolean).map(id => getTroubleshootingGuide(id, options))
  if (!text) return result
  const keywords = text.split(/\s+/)
  return result.filter(guide => {
    if (matches.includes(guide.id)) return true
    const content = [guide.id, guide.title, guide.summary, ...guide.steps].join(' ').toLowerCase()
    return keywords.every(keyword => content.includes(keyword))
  })
})
const docsUrl = computed(() => getBrandDocsUrl(locale.value))

const onboardingProgressText = computed(() => {
  if (props.completedSteps == null) return ''
  return t('help.onboardingProgress', { done: Math.min(3, Math.max(0, props.completedSteps)), total: 3 })
})

function closeDrawer() {
  emit('update:modelValue', false)
}

function handleReopenOnboarding() {
  reopenOnboardingChecklist(onboardingPref)
  emit('reopen-onboarding')
  closeDrawer()
  if (route?.path && route.path !== '/') {
    router.push('/')
  }
}
</script>

<style scoped>
.help-drawer {
  --help-pad: var(--space-5);
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  flex: 1 1 auto;
  background: var(--color-bg-surface-raised);
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}

.help-tabs {
  flex-shrink: 0;
  display: flex;
  padding-inline: var(--help-pad);
  gap: var(--space-3);
  border-bottom: 1px solid var(--color-border-subtle);
}

.help-tab {
  position: relative;
  display: inline-flex;
  flex: 1 1 auto;
  min-width: 0;
  align-items: center;
  justify-content: center;
  gap: var(--space-1-5);
  border: 0;
  background: none;
  color: var(--color-text-secondary);
  min-height: 2.875rem;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  cursor: pointer;
  transition: color var(--duration-fast);
}

.help-tab__icon { font-size: 1rem; flex-shrink: 0; }
.help-tab:focus-visible { outline-offset: -3px; }
.help-tab:hover, .help-tab--active { color: var(--color-primary); }
.help-tab--active { font-weight: var(--font-semibold); }
.help-tab--active::after {
  content: '';
  position: absolute;
  bottom: -1px;
  inset-inline: 0;
  height: 3px;
  border-radius: var(--radius-full);
  background: currentColor;
}
.help-panel {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: var(--space-5);
  flex: 1 1 auto;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
  overflow-anchor: none;
  overscroll-behavior-y: contain;
  padding: var(--help-pad);
  padding-bottom: max(var(--help-pad), env(safe-area-inset-bottom, 0px));
  scroll-padding-block: var(--space-4);
  scrollbar-gutter: stable;
}

.help-section { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-3); }
.help-panel > .help-section:not(.help-section--context) + .help-section,
.help-glossary-teaser + .help-section { padding-top: var(--space-4); border-top: 1px solid var(--color-border-subtle); }

.help-section--context {
  background: var(--color-primary-subtle);
  border-radius: var(--radius-lg);
  padding: var(--space-4);
  border: 1px solid var(--color-primary-200);
}
.help-context-icon {
  color: var(--color-primary);
  font-size: 1.25rem;
  display: grid;
  height: 1.5rem;
  align-items: center;
  flex-shrink: 0;
}
.help-section--context .help-section__actions { padding-inline-start: calc(1.25rem + var(--space-2-5)); }
.help-section__head { display: flex; align-items: flex-start; gap: var(--space-2-5); }
.help-section__heading { flex: 1; min-width: 0; }
.help-section__title {
  margin: 0;
  font-size: var(--text-md);
  font-weight: var(--font-semibold);
  line-height: 1.5;
}
.help-section__desc {
  margin: var(--space-1) 0 0;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  line-height: 1.6;
}
.help-section__actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.help-link-card,
.help-glossary-teaser {
  display: flex;
  box-sizing: border-box;
  align-items: center;
  gap: var(--space-3);
  width: 100%;
  padding: var(--space-2) 0;
  border: 0;
  background: none;
  color: inherit;
  text-align: left;
  text-decoration: none;
  cursor: pointer;
  transition: color var(--duration-fast);
}
.help-link-icon {
  width: 2.25rem;
  height: 2.25rem;
  display: grid;
  place-items: center;
  border-radius: var(--radius-md);
  background: var(--color-primary-subtle);
  color: var(--color-primary);
  font-size: 1.125rem;
  flex-shrink: 0;
}
.help-glossary-teaser {
  background: var(--color-bg-subtle);
  border-radius: var(--radius-lg);
  padding: var(--space-3);
}
.help-glossary-teaser .help-link-icon { background: var(--color-bg-surface); }
.help-links { display: grid; gap: var(--space-1-5); }
.help-link-card:nth-child(2) .help-link-icon { background: var(--color-info-subtle); color: var(--color-info-text); }
.help-link-card:nth-child(3) .help-link-icon { background: var(--color-bg-subtle); color: var(--color-text-secondary); }
.help-link-card:focus-visible, .help-glossary-teaser:focus-visible { outline-offset: 2px; }
.help-link-card:hover, .help-glossary-teaser:hover { color: var(--color-primary); }
.help-link-card__text, .help-glossary-teaser__body {
  display: grid;
  gap: 2px;
  flex: 1;
  min-width: 0;
}
.help-link-card__title, .help-glossary-teaser__title { font-size: var(--text-sm); font-weight: var(--font-semibold); }
.help-link-card__desc, .help-glossary-teaser__desc { font-size: var(--text-xs); color: var(--color-text-tertiary); line-height: 1.5; }
.help-link-card__external, .help-glossary-teaser__arrow { color: var(--color-text-tertiary); flex-shrink: 0; font-size: 1rem; }

.help-notes { display: grid; gap: var(--space-4); margin: 0; }
.help-notes__title { font-size: var(--text-sm); font-weight: var(--font-medium); line-height: 1.5; }
.help-notes__body {
  margin: var(--space-0-5) 0 0;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  line-height: 1.65;
}
.help-guide__desc--last { padding-bottom: var(--space-2); }

.glossary-list, .help-guides {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-2);
}
.glossary-card, .help-guide {
  padding-inline: var(--space-3-5);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
}
.glossary-card[open], .help-guide[open] {
  background: color-mix(in srgb, var(--color-primary-subtle) 48%, transparent);
  border-color: var(--color-primary-200);
}
details[open] > summary { color: var(--color-primary); font-weight: var(--font-semibold); }
summary:focus-visible { outline-offset: 2px; }
.glossary-card__head, .help-guide__summary {
  box-sizing: border-box;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2-5);
  padding: var(--space-3) 0;
  min-height: 3rem;
  cursor: pointer;
  list-style: none;
  font-size: var(--text-base);
  font-weight: var(--font-medium);
  line-height: 1.5;
}
summary::-webkit-details-marker { display: none; }
summary:hover { color: var(--color-primary); }
.glossary-card__title-wrap {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 2px var(--space-2);
  min-width: 0;
  flex: 1;
}
.glossary-card__title { font-weight: inherit; }
.glossary-card__tag { font-size: var(--text-xs); color: var(--color-text-tertiary); font-weight: var(--font-normal); }
.glossary-card__summary, .help-guide__desc {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  line-height: 1.65;
}
.glossary-card__example {
  margin-block: var(--space-2) var(--space-1);
  padding: var(--space-2) var(--space-2-5);
  background: var(--color-bg-surface);
  border-radius: var(--radius-sm);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}
.glossary-card__example code { font-family: var(--font-mono); overflow-wrap: anywhere; }
.help-guide__chevron {
  flex-shrink: 0;
  color: var(--color-text-tertiary);
  font-size: 1rem;
  transition: transform var(--duration-fast);
}
details[open] .help-guide__chevron { transform: rotate(180deg); }
.help-guide__body { padding-bottom: var(--space-2); }
.help-guide__steps {
  padding-left: 1.2rem;
  display: grid;
  gap: var(--space-1-5);
  margin-block: var(--space-3);
  font-size: var(--text-sm);
  line-height: 1.6;
}
.help-guide__steps > li::marker { color: var(--color-primary); font-weight: var(--font-semibold); }
.help-guide__footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}
.help-guide__link, .glossary-card__cta {
  display: inline-flex;
  min-height: 2rem;
  align-items: center;
  gap: var(--space-1);
  font-size: var(--text-sm);
  color: var(--color-primary);
  font-weight: var(--font-medium);
  text-decoration: none;
}
.glossary-card__cta { margin-bottom: var(--space-2); }
.help-guide__link:hover, .glossary-card__cta:hover { text-decoration: underline; text-underline-offset: 3px; }
.help-guide__link--muted { color: var(--color-text-secondary); }

.help-search {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  padding: 0 var(--space-1) 0 var(--space-3);
  border: 1px solid var(--color-border-control);
  border-radius: var(--radius-control);
  color: var(--color-text-tertiary);
  background: var(--color-bg-surface);
  font-size: 1.125rem;
}
.help-search:focus-within { box-shadow: var(--shadow-focus); border-color: var(--color-border-focus); }
.help-search input {
  min-width: 0;
  flex: 1;
  min-height: 2.5rem;
  outline: none;
  border: 0;
  background: none;
  padding: 0;
  font-size: var(--text-base);
  color: var(--color-text-primary);
}
.help-search input::-webkit-search-cancel-button { display: none; }
.help-search button {
  display: grid;
  place-items: center;
  width: 2rem;
  height: 2rem;
  border: 0;
  border-radius: var(--radius-md);
  background: none;
  color: inherit;
  font-size: 0.9375rem;
  cursor: pointer;
}
.help-search button:hover { background: var(--color-bg-hover); color: var(--color-text-primary); }
.help-search__hint { margin: calc(-1 * var(--space-1)) 0 0; font-size: var(--text-xs); color: var(--color-text-tertiary); }
.help-search__empty { padding-block: var(--space-5); text-align: center; font-size: var(--text-sm); color: var(--color-text-secondary); }

@media (max-width: 640px) {
  .help-drawer { --help-pad: var(--space-4); height: calc(var(--overlay-height, 100dvh) - 7rem); }
  .help-tabs { gap: var(--space-1); padding-inline: var(--space-2); }
  .help-tab { font-size: var(--text-sm); padding: 0 var(--space-1); }
  .help-section--context { padding: var(--space-3); }
  .help-section--context .help-section__actions { padding-inline-start: 0; }
  .help-panel { scrollbar-gutter: auto; }
  .help-section__actions .btn { white-space: normal; min-height: 2.5rem; padding: var(--space-2); }
  .help-guide__link, .glossary-card__cta { min-height: 2.5rem; }
}
@media (max-width: 480px) {
  .help-tab__icon { display: none; }
}
@media (max-width: 360px) {
  .help-tab { font-size: var(--text-xs); }
}
@media (max-height: 480px) {
  .help-tab { min-height: 2.375rem; }
  .help-panel { padding-block: var(--space-3); }
}
</style>
