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
      <!-- Onboarding section -->
      <section class="help-section help-section--hero" data-testid="help-onboarding-section">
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
            variant="primary"
            size="sm"
            data-testid="help-reopen-onboarding"
            @click="handleReopenOnboarding"
          >
            {{ t('help.reopenOnboarding') }}
          </BaseButton>
          <BaseButton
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

      <!-- Common troubleshooting guides -->
      <section class="help-section" data-testid="help-troubleshooting-section">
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
            :open="idx === 0"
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
                  rel="noopener"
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
            rel="noopener"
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
  </BaseDrawer>
</template>

<script setup>
import { computed } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import BaseDrawer from '../base/BaseDrawer.vue'
import BaseButton from '../base/BaseButton.vue'
import StatusPill from '../base/StatusPill.vue'
import { listCommonTroubleshootingGuides } from '../../utils/troubleshooting'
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

const guides = computed(() => listCommonTroubleshootingGuides({ t, locale: locale.value }))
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
  gap: var(--space-6);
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

.help-guides {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.help-guide {
  border-radius: var(--radius-container);
  background: transparent;
  transition: background var(--duration-fast) var(--ease-default);
}

.help-guide[open] {
  background: var(--color-bg-subtle);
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
  gap: 2px;
}

.help-link-card {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  padding: var(--space-3);
  border-radius: var(--radius-container);
  text-decoration: none;
  transition: background var(--duration-fast) var(--ease-default);
}

.help-link-card:hover {
  background: var(--color-bg-subtle);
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
}
</style>
