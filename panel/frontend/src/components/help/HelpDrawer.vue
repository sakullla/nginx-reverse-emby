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
      <section class="help-section" data-testid="help-onboarding-section">
        <div class="help-section__head">
          <div>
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
          <RouterLink
            to="/services/new"
            class="btn btn--secondary btn--sm"
            data-testid="help-publish-service"
            @click="closeDrawer"
          >
            {{ t('help.publishService') }}
          </RouterLink>
        </div>
      </section>

      <!-- Common troubleshooting guides -->
      <section class="help-section" data-testid="help-troubleshooting-section">
        <div class="help-section__head">
          <div>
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
              <svg class="help-guide__chevron" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                <polyline points="6 9 12 15 18 9" />
              </svg>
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
                  {{ guide.action.label }} →
                </RouterLink>
                <a
                  :href="guide.docUrl"
                  target="_blank"
                  rel="noopener"
                  class="help-guide__link help-guide__link--muted"
                >
                  {{ t('ui.field.learnMore') }} ↗
                </a>
              </div>
            </div>
          </details>
        </div>
      </section>

      <!-- Quick links & docs -->
      <section class="help-section" data-testid="help-docs-section">
        <div class="help-section__head">
          <div>
            <h3 class="help-section__title">{{ t('help.quickLinksTitle') }}</h3>
          </div>
        </div>
        <div class="help-links">
          <RouterLink
            :to="{ path: '/services/new', query: { kind: 'web' } }"
            class="help-link-card"
            @click="closeDrawer"
          >
            <strong class="help-link-card__title">{{ t('help.linkWebTitle') }}</strong>
            <span class="help-link-card__desc">{{ t('help.linkWebDesc') }}</span>
          </RouterLink>
          <RouterLink
            :to="{ path: '/services/new', query: { kind: 'port' } }"
            class="help-link-card"
            @click="closeDrawer"
          >
            <strong class="help-link-card__title">{{ t('help.linkPortTitle') }}</strong>
            <span class="help-link-card__desc">{{ t('help.linkPortDesc') }}</span>
          </RouterLink>
          <a
            :href="docsUrl"
            target="_blank"
            rel="noopener"
            class="help-link-card"
            data-testid="help-docs-link"
          >
            <strong class="help-link-card__title">{{ t('help.linkDocsTitle') }} ↗</strong>
            <span class="help-link-card__desc">{{ t('help.linkDocsDesc') }}</span>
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
  gap: var(--space-5);
}

.help-section {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  padding-bottom: var(--space-4);
  border-bottom: 1px solid var(--color-border-subtle);
}

.help-section:last-child {
  padding-bottom: 0;
  border-bottom: none;
}

.help-section__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
}

.help-section__title {
  margin: 0 0 0.2rem;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.help-section__desc {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.5;
}

.help-section__actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.help-guides {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.help-guide {
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  overflow: hidden;
}

.help-guide[open] {
  background: var(--color-bg-surface);
  border-color: var(--color-border-strong);
}

.help-guide__summary {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: var(--space-2-5) var(--space-3);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-primary);
  cursor: pointer;
  list-style: none;
}

.help-guide__summary::-webkit-details-marker {
  display: none;
}

.help-guide__chevron {
  flex-shrink: 0;
  color: var(--color-text-muted);
  transition: transform var(--duration-fast) var(--ease-default);
}

.help-guide[open] .help-guide__chevron {
  transform: rotate(180deg);
}

.help-guide__body {
  padding: 0 var(--space-3) var(--space-3);
  border-top: 1px solid var(--color-border-subtle);
}

.help-guide__desc {
  margin: var(--space-2-5) 0 var(--space-2);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  line-height: 1.5;
}

.help-guide__steps {
  margin: 0;
  padding-left: 1.15rem;
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  line-height: 1.5;
}

.help-guide__footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-3);
  margin-top: var(--space-2-5);
}

.help-guide__link {
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-primary);
  text-decoration: none;
}

.help-guide__link:hover {
  text-decoration: underline;
}

.help-guide__link--muted {
  color: var(--color-text-tertiary);
}

.help-links {
  display: grid;
  gap: var(--space-2);
}

.help-link-card {
  display: flex;
  flex-direction: column;
  gap: 0.15rem;
  padding: var(--space-2-5) var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  text-decoration: none;
  transition: border-color var(--duration-fast) var(--ease-default),
    background var(--duration-fast) var(--ease-default);
}

.help-link-card:hover {
  border-color: var(--color-primary);
  background: var(--color-bg-surface);
}

.help-link-card__title {
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-primary);
}

.help-link-card__desc {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}
</style>
