<template>
  <BaseDrawer
    :model-value="modelValue"
    :title="t('help.drawerTitle')"
    :subtitle="t('help.drawerSubtitle')"
    size="md"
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
          @click="activeTab = tab.id"
        >
          <span :class="tab.icon" class="help-tab__icon" aria-hidden="true"></span>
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
        <section class="help-section help-section--hero" data-testid="help-context">
          <div class="help-section__head">
            <span class="help-section__icon" aria-hidden="true"><span class="i-ph-compass"></span></span>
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

        <!-- Onboarding section -->
        <section class="help-section help-section--onboarding" data-testid="help-onboarding-section">
          <div class="help-section__head">
            <span class="help-section__icon" aria-hidden="true"><span class="i-ph-rocket-launch"></span></span>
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
          @click="activeTab = 'glossary'"
        >
          <span class="help-glossary-teaser__icon i-ph-book-bookmark" aria-hidden="true"></span>
          <span class="help-glossary-teaser__body">
            <strong class="help-glossary-teaser__title">{{ t('help.glossaryJumpAction') }}</strong>
            <span class="help-glossary-teaser__desc">{{ t('help.glossaryJumpHint') }}</span>
          </span>
          <span class="i-ph-arrow-right help-glossary-teaser__arrow" aria-hidden="true"></span>
        </button>

        <!-- Quick links & docs -->
        <section class="help-section" data-testid="help-docs-section">
          <div class="help-section__head">
            <span class="help-section__icon" aria-hidden="true"><span class="i-ph-book-open"></span></span>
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
              <span class="help-link-card__icon i-ph-globe" aria-hidden="true"></span>
              <span class="help-link-card__text">
                <strong class="help-link-card__title">{{ t('help.linkWebTitle') }}</strong>
                <span class="help-link-card__desc">{{ t('help.linkWebDesc') }}</span>
              </span>
            </RouterLink>
            <RouterLink
              :to="{ path: '/services/new', query: { kind: 'port' } }"
              class="help-link-card"
              @click="closeDrawer"
            >
              <span class="help-link-card__icon i-ph-arrows-left-right" aria-hidden="true"></span>
              <span class="help-link-card__text">
                <strong class="help-link-card__title">{{ t('help.linkPortTitle') }}</strong>
                <span class="help-link-card__desc">{{ t('help.linkPortDesc') }}</span>
              </span>
            </RouterLink>
            <a
              :href="docsUrl"
              target="_blank"
              rel="noopener noreferrer"
              class="help-link-card"
              data-testid="help-docs-link"
            >
              <span class="help-link-card__icon i-ph-book-open" aria-hidden="true"></span>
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
            <span class="help-section__icon" aria-hidden="true"><span class="i-ph-book-bookmark"></span></span>
            <div class="help-section__heading">
              <h3 class="help-section__title">{{ t('help.glossaryTitle') }}</h3>
              <p class="help-section__desc">{{ t('help.glossaryDesc') }}</p>
            </div>
          </div>

          <div class="glossary-list">
            <article
              v-for="card in glossaryCards"
              :key="card.id"
              class="glossary-card"
              :data-testid="`help-glossary-${card.id}`"
            >
              <div class="glossary-card__head">
                <span class="glossary-card__icon" aria-hidden="true">
                  <span :class="card.icon"></span>
                </span>
                <div class="glossary-card__title-wrap">
                  <h4 class="glossary-card__title">{{ t(`help.glossary.${card.id}.title`) }}</h4>
                  <span class="glossary-card__tag">{{ t(`help.glossary.${card.id}.tag`) }}</span>
                </div>
              </div>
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
            </article>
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
            <span class="help-section__icon" aria-hidden="true"><span class="i-ph-first-aid-kit"></span></span>
            <div class="help-section__heading">
              <h3 class="help-section__title">{{ t('help.troubleshootingTitle') }}</h3>
              <p class="help-section__desc">{{ t('help.troubleshootingDesc') }}</p>
            </div>
          </div>

          <div class="help-guides">
            <details
              v-for="(guide, idx) in guides"
              :key="guide.id"
              class="help-guide"
              :open="idx === 0 && Boolean(topic.issue)"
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
import { computed, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import BaseDrawer from '../base/BaseDrawer.vue'
import BaseButton from '../base/BaseButton.vue'
import StatusPill from '../base/StatusPill.vue'
import { getTroubleshootingGuide, listCommonTroubleshootingGuides } from '../../utils/troubleshooting'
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
  { id: 'glossary', icon: 'i-ph-book-bookmark' },
  { id: 'troubleshooting', icon: 'i-ph-first-aid-kit' }
]
const activeTab = ref('quickstart')

watch(() => props.modelValue, (open) => {
  if (open) activeTab.value = 'quickstart'
})

function onTabsKeydown(event) {
  if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return
  event.preventDefault()
  const idx = tabs.findIndex((item) => item.id === activeTab.value)
  let nextIdx = idx
  if (event.key === 'Home') nextIdx = 0
  else if (event.key === 'End') nextIdx = tabs.length - 1
  else nextIdx = (idx + (event.key === 'ArrowRight' ? 1 : -1) + tabs.length) % tabs.length
  activeTab.value = tabs[nextIdx].id
  document.getElementById(`help-tab-${tabs[nextIdx].id}`)?.focus()
}

const glossaryCards = [
  {
    id: 'reverseProxy',
    icon: 'i-ph-arrows-merge',
    to: { path: '/services/new', query: { kind: 'web' } }
  },
  {
    id: 'webVsPort',
    icon: 'i-ph-signpost',
    to: '/services/new'
  },
  {
    id: 'autoHttps',
    icon: 'i-ph-shield-check',
    to: '/certs'
  },
  {
    id: 'localVsRemote',
    icon: 'i-ph-hard-drives',
    to: '/agents'
  },
  {
    id: 'relayChain',
    icon: 'i-ph-graph',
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
const guides = computed(() => {
  const options = { t, locale: locale.value }
  const common = listCommonTroubleshootingGuides(options)
  const primary = topic.value.issue && getTroubleshootingGuide(topic.value.issue, options)
  return primary ? [primary, ...common.filter((guide) => guide.id !== primary.id)] : common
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
  display: flex;
  flex-direction: column;
  gap: var(--space-5);
}

/* Segmented navigation tabs */
.help-tabs {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 3px;
  padding: 3px;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.help-tab {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: var(--space-1-5);
  min-width: 0;
  min-height: 2.125rem;
  padding: var(--space-1) var(--space-2);
  border: 1px solid transparent;
  border-radius: calc(var(--radius-lg) - 3px);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.help-tab:hover {
  color: var(--color-text-primary);
}

.help-tab--active {
  background: var(--color-bg-surface);
  border-color: var(--color-border-subtle);
  color: var(--color-primary);
  font-weight: var(--font-semibold);
  box-shadow: var(--shadow-xs);
}

.help-tab:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.help-tab__icon {
  font-size: 0.95rem;
  flex-shrink: 0;
}

.help-tab__label {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.help-panel {
  display: flex;
  flex-direction: column;
  gap: var(--space-5);
}

.help-section {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}

.help-section--hero {
  padding: var(--space-4);
  border-radius: var(--radius-container);
  background: linear-gradient(135deg, var(--color-primary-subtle), var(--color-bg-subtle));
  border: 1px solid color-mix(in srgb, var(--color-primary) 22%, var(--color-border-subtle));
}

.help-section--hero .help-section__desc {
  margin-top: var(--space-2);
  line-height: 1.65;
  color: var(--color-text-secondary);
}

.help-section--onboarding {
  padding-bottom: var(--space-5);
  border-bottom: 1px solid var(--color-border-subtle);
}

.help-section__head {
  display: flex;
  align-items: flex-start;
  gap: var(--space-3);
}

.help-section__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2rem;
  height: 2rem;
  flex-shrink: 0;
  border-radius: var(--radius-control);
  background: var(--color-primary-subtle);
  color: var(--color-primary);
}

.help-section--hero .help-section__icon {
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
}

.help-section__icon > span {
  width: 1.125rem;
  height: 1.125rem;
}

.help-section__heading {
  flex: 1;
  min-width: 0;
}

.help-section__title {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.help-section__desc {
  margin: 2px 0 0;
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
  line-height: 1.5;
}

.help-section__actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  padding-left: calc(2rem + var(--space-3));
}

/* Glossary teaser banner inside Quick Start tab */
.help-glossary-teaser {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  width: 100%;
  padding: var(--space-3) var(--space-3-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-container);
  background: var(--color-bg-subtle);
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default);
}

.help-glossary-teaser:hover {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
}

.help-glossary-teaser:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.help-glossary-teaser__icon {
  font-size: 1.25rem;
  color: var(--color-primary);
  flex-shrink: 0;
}

.help-glossary-teaser__body {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  flex: 1;
}

.help-glossary-teaser__title {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.help-glossary-teaser__desc {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.45;
}

.help-glossary-teaser__arrow {
  color: var(--color-primary);
  flex-shrink: 0;
}

/* Beginner Glossary cards */
.glossary-list {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}

.glossary-card {
  display: flex;
  flex-direction: column;
  gap: var(--space-2-5);
  padding: var(--space-3-5) var(--space-4);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-container);
  background: var(--color-bg-subtle);
  transition: border-color var(--duration-fast) var(--ease-default);
}

.glossary-card:hover {
  border-color: var(--color-border-strong);
}

.glossary-card__head {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2-5);
}

.glossary-card__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2rem;
  height: 2rem;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-surface);
  color: var(--color-primary);
  font-size: 1.05rem;
  flex-shrink: 0;
}

.glossary-card__title-wrap {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
  flex: 1;
}

.glossary-card__title {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  line-height: 1.4;
}

.glossary-card__tag {
  display: inline-flex;
  align-items: center;
  height: 1.2rem;
  padding: 0 var(--space-2);
  border-radius: var(--radius-full);
  background: var(--color-primary-50);
  border: 1px solid color-mix(in srgb, var(--color-primary) 24%, var(--color-border-subtle));
  color: var(--color-primary);
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
  white-space: nowrap;
}

.glossary-card__summary {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  line-height: 1.6;
}

.glossary-card__example {
  padding: var(--space-1-5) var(--space-2-5);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  overflow-x: auto;
}

.glossary-card__example code {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  color: var(--color-text-primary);
  word-break: break-word;
}

.glossary-card__cta {
  display: inline-flex;
  align-items: center;
  align-self: flex-start;
  gap: var(--space-1);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-primary);
  text-decoration: none;
}

.glossary-card__cta:hover {
  text-decoration: underline;
}

.help-guides {
  display: flex;
  flex-direction: column;
  gap: var(--space-1-5);
}

.help-guide {
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-container);
  background: var(--color-bg-surface);
  transition: background var(--duration-fast) var(--ease-default), border-color var(--duration-fast) var(--ease-default);
}

.help-guide[open] {
  background: var(--color-bg-subtle);
  border-color: var(--color-border-default);
}

.help-guide__summary {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  min-height: 2.75rem;
  padding: 0 var(--space-3);
  border-radius: var(--radius-container);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-primary);
  cursor: pointer;
  list-style: none;
}

.help-guide__summary:hover {
  background: var(--color-bg-hover);
}

.help-guide__summary::-webkit-details-marker {
  display: none;
}

.help-guide__chevron {
  width: 1rem;
  height: 1rem;
  flex-shrink: 0;
  color: var(--color-text-muted);
  transition: transform var(--duration-fast) var(--ease-default);
}

.help-guide[open] .help-guide__chevron {
  transform: rotate(180deg);
}

.help-guide__body {
  padding: 0 var(--space-3) var(--space-3);
}

.help-guide__desc {
  margin: 0 0 var(--space-2);
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  line-height: 1.55;
}

.help-guide__steps {
  margin: 0;
  padding-left: 1.15rem;
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  line-height: 1.55;
}

.help-guide__footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-4);
  margin-top: var(--space-3);
}

.help-guide__link {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-primary);
  text-decoration: none;
}

.help-guide__link > span {
  width: 0.875rem;
  height: 0.875rem;
}

.help-guide__link:hover {
  text-decoration: underline;
}

.help-guide__link--muted {
  color: var(--color-text-tertiary);
}

.help-links {
  display: grid;
  gap: var(--space-1-5);
}

.help-link-card {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  padding: var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-container);
  background: var(--color-bg-surface);
  text-decoration: none;
  transition: background var(--duration-fast) var(--ease-default), border-color var(--duration-fast) var(--ease-default);
}

.help-link-card:hover {
  background: var(--color-bg-subtle);
  border-color: var(--color-border-default);
}

.help-link-card__icon {
  width: 1.25rem;
  height: 1.25rem;
  flex-shrink: 0;
  color: var(--color-primary);
}

.help-link-card__text {
  display: flex;
  flex-direction: column;
  gap: 2px;
  flex: 1;
  min-width: 0;
}

.help-link-card__title {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.help-link-card__desc {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.help-link-card__external {
  width: 1rem;
  height: 1rem;
  flex-shrink: 0;
  color: var(--color-text-muted);
}

@media (max-width: 640px) {
  .help-section__actions {
    padding-left: 0;
  }

  .help-tab__icon {
    display: none;
  }
}
</style>
