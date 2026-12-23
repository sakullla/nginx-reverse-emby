<template>
  <div class="settings-panel settings-about">
    <SectionCard :aria-label="t('settings.about.title')" data-testid="about-system">
      <div class="about-identity">
        <span class="about-identity__mark" aria-hidden="true"><BrandMark /></span>
        <div class="about-identity__copy">
          <div class="about-identity__title-row">
            <h2 class="about-identity__name">{{ BRAND_NAME }}</h2>
            <BaseBadge tone="primary" mono size="md">{{ info?.app_version || 'dev' }}</BaseBadge>
          </div>
          <p class="about-identity__tagline">{{ t('brand.tagline') }}</p>
        </div>
      </div>

      <div v-if="isError" data-testid="about-error">
        <ErrorState
          compact
          :title="t('settings.about.errorTitle')"
          :message="systemErrorMessage"
          :retrying="isFetching"
          @retry="refetch"
        />
      </div>

      <div v-else class="about-facts">
        <section class="about-facts__group" :aria-labelledby="versionHeadingId">
          <h3 :id="versionHeadingId" class="about-facts__title">{{ t('settings.about.versionSectionTitle') }}</h3>
          <dl class="info-list">
            <div class="info-row">
              <dt class="info-label">{{ t('settings.about.currentVersion') }}</dt>
              <dd class="info-value info-value--highlight">{{ info?.app_version || 'dev' }}</dd>
            </div>
            <div class="info-row">
              <dt class="info-label">{{ t('settings.about.buildTime') }}</dt>
              <dd class="info-value info-value--mono">{{ info?.build_time || '—' }}</dd>
            </div>
            <div class="info-row">
              <dt class="info-label">{{ t('settings.about.architecture') }}</dt>
              <dd class="info-value info-value--mono">{{ info?.local_apply_runtime || '—' }}</dd>
            </div>
            <div class="info-row">
              <dt class="info-label">{{ t('settings.about.goVersion') }}</dt>
              <dd class="info-value info-value--mono">{{ info?.go_version || '—' }}</dd>
            </div>
          </dl>
        </section>

        <section class="about-facts__group" :aria-labelledby="runtimeHeadingId">
          <h3 :id="runtimeHeadingId" class="about-facts__title">{{ t('settings.about.runtimeSectionTitle') }}</h3>
          <p v-if="isLoading" class="settings-placeholder">{{ t('common.loading') }}</p>
          <p v-else-if="!info" class="settings-placeholder">{{ t('settings.about.unavailable') }}</p>
          <dl v-else class="info-list">
            <div class="info-row">
              <dt class="info-label">{{ t('settings.about.role') }}</dt>
              <dd class="info-value">{{ info.role || '—' }}</dd>
            </div>
            <div class="info-row">
              <dt class="info-label">{{ t('settings.about.localAgent') }}</dt>
              <dd class="info-value">
                <StatusPill
                  :status="info.local_agent_enabled ? 'active' : 'disabled'"
                  :label="info.local_agent_enabled ? t('common.active') : t('common.inactive')"
                  size="sm"
                />
              </dd>
            </div>
            <div class="info-row">
              <dt class="info-label">{{ t('settings.about.onlineAgents') }}</dt>
              <dd class="info-value info-value--mono">{{ info.online_agents ?? '—' }} / {{ info.total_agents ?? '—' }}</dd>
            </div>
            <div class="info-row">
              <dt class="info-label">{{ t('settings.about.uptime') }}</dt>
              <dd class="info-value">{{ formatUptime(info.started_at) }}</dd>
            </div>
            <div class="info-row">
              <dt class="info-label">{{ t('settings.about.dataDir') }}</dt>
              <dd class="info-value">
                <CopyField
                  v-if="info.data_dir"
                  :value="info.data_dir"
                  :label="t('settings.about.dataDir')"
                  inline
                  mono
                />
                <span v-else class="info-value--mono">—</span>
              </dd>
            </div>
          </dl>
        </section>
      </div>

      <nav class="project-links" :aria-label="t('settings.about.projectLinksTitle')">
        <a :href="docsSiteUrl" target="_blank" rel="noopener" class="project-link" data-testid="about-docs-link">
          <span class="project-link__icon" aria-hidden="true"><span class="i-ph-book-open-text"></span></span>
          <span class="project-link__text">{{ t('settings.about.docsLink') }}</span>
          <span class="project-link__arrow i-ph-arrow-up-right" aria-hidden="true"></span>
        </a>
        <a :href="BRAND_URLS.repo" target="_blank" rel="noopener" class="project-link">
          <span class="project-link__icon" aria-hidden="true"><span class="i-ph-github-logo"></span></span>
          <span class="project-link__text">{{ t('settings.about.githubLink') }}</span>
          <span class="project-link__arrow i-ph-arrow-up-right" aria-hidden="true"></span>
        </a>
        <a :href="BRAND_URLS.issues" target="_blank" rel="noopener" class="project-link">
          <span class="project-link__icon" aria-hidden="true"><span class="i-ph-bug"></span></span>
          <span class="project-link__text">{{ t('settings.about.issuesLink') }}</span>
          <span class="project-link__arrow i-ph-arrow-up-right" aria-hidden="true"></span>
        </a>
      </nav>
    </SectionCard>

    <SectionCard
      :title="t('settings.about.onboardingTitle')"
      :description="t('settings.about.onboardingDesc')"
      data-testid="about-onboarding"
    >
      <template #actions>
        <BaseButton
          variant="secondary"
          data-testid="reopen-onboarding"
          @click="reopenOnboarding"
        >
          <span class="i-ph-rocket-launch" aria-hidden="true"></span>
          {{ t('settings.about.reopenOnboarding') }}
        </BaseButton>
      </template>
    </SectionCard>
  </div>
</template>

<script setup>
import { computed, ref, useId } from 'vue'
import { useRouter } from 'vue-router'
import { BaseBadge, BaseButton, CopyField, ErrorState, SectionCard, StatusPill } from '../base'
import BrandMark from '../base/BrandMark.vue'
import { useSystemInfo } from '../../hooks/useSystemInfo'
import { reopenOnboardingChecklist } from '../dashboard/onboardingState'
import { BRAND_NAME, BRAND_URLS, getBrandDocsUrl } from '../../constants/brand'
import { useI18n } from '../../i18n'

const { locale, t } = useI18n()
const docsSiteUrl = computed(() => getBrandDocsUrl(locale.value))
const versionHeadingId = `about-version-${useId()}`
const runtimeHeadingId = `about-runtime-${useId()}`

const router = useRouter()
const {
  data: info,
  isLoading,
  isError = ref(false),
  error: infoError = ref(null),
  isFetching = ref(false),
  refetch = () => {}
} = useSystemInfo()

const systemErrorMessage = computed(
  () => infoError.value?.response?.data?.message || infoError.value?.message || t('settings.about.errorFallback')
)

function reopenOnboarding() {
  reopenOnboardingChecklist()
  router.push('/')
}

function formatUptime(startedAt) {
  if (!startedAt) return '—'
  const start = new Date(startedAt)
  if (Number.isNaN(start.getTime())) return '—'
  const diff = Date.now() - start.getTime()
  if (diff < 0) return '—'
  const seconds = Math.floor(diff / 1000)
  const days = Math.floor(seconds / 86400)
  const hours = Math.floor((seconds % 86400) / 3600)
  const minutes = Math.floor((seconds % 3600) / 60)
  if (days > 0) return t('settings.about.uptimeDaysHours', { days, hours })
  if (hours > 0) return t('settings.about.uptimeHoursMinutes', { hours, minutes })
  return t('settings.about.uptimeMinutes', { minutes })
}
</script>

<style scoped>
.about-identity {
  display: flex;
  align-items: center;
  gap: var(--space-4);
  min-width: 0;
}

.about-identity__mark {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 48px;
  height: 48px;
  border-radius: var(--radius-xl);
  background: var(--color-brand-bg);
  color: var(--color-brand-ink);
  flex-shrink: 0;
  box-shadow: var(--shadow-sm);
}

.about-identity__copy {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  min-width: 0;
}

.about-identity__title-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-2-5);
}

.about-identity__name {
  margin: 0;
  font-size: var(--text-xl);
  font-weight: var(--font-semibold);
  letter-spacing: -0.02em;
  color: var(--color-text-primary);
}

.about-identity__tagline {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  line-height: 1.5;
}

.about-facts {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-4) var(--space-8);
  padding-top: var(--space-4);
  border-top: 1px solid var(--color-border-subtle);
}

.about-facts__group {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  min-width: 0;
}

.about-facts__title {
  margin: 0;
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-tertiary);
}

.info-list {
  display: flex;
  flex-direction: column;
  margin: 0;
}

.info-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  min-height: 2.25rem;
  padding: var(--space-1-5) 0;
  border-bottom: 1px solid var(--color-border-subtle);
}

.info-row:last-child {
  border-bottom: none;
}

.info-label {
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  flex-shrink: 0;
}

.info-value {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  font-weight: var(--font-medium);
  text-align: right;
  min-width: 0;
}

.info-value--highlight {
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
  color: var(--color-primary);
}

.info-value--mono {
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
  font-size: var(--text-xs);
  word-break: break-all;
}

.settings-placeholder {
  margin: 0;
  padding: var(--space-4);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
  text-align: center;
}

.project-links {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  padding-top: var(--space-4);
  border-top: 1px solid var(--color-border-subtle);
}

.project-link {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  min-height: var(--control-height-md);
  padding: 0 var(--space-3-5);
  border-radius: var(--radius-full);
  background: var(--color-bg-subtle);
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  text-decoration: none;
  transition: background-color var(--duration-fast) var(--ease-default),
              color var(--duration-fast) var(--ease-default);
}

.project-link:hover {
  background: var(--color-primary-subtle);
  color: var(--color-primary);
}

.project-link:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.project-link__icon {
  display: inline-flex;
  align-items: center;
  color: var(--color-primary);
  font-size: 1rem;
  flex-shrink: 0;
}

.project-link__arrow {
  font-size: 0.75rem;
  color: var(--color-text-tertiary);
}

@media (max-width: 720px) {
  .about-facts {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 480px) {
  .about-identity {
    align-items: flex-start;
  }

  .project-link {
    flex: 1 1 auto;
    justify-content: center;
  }
}
</style>
