<template>
  <div class="settings-about">
    <header class="task-header">
      <div>
        <h2 class="task-header__title">{{ t('settings.about.title') }}</h2>
        <p class="task-header__desc">{{ t('settings.about.desc') }}</p>
      </div>
    </header>

    <section class="settings-section about-identity-card">
      <div class="about-identity">
        <h3 class="about-identity__name">{{ BRAND_NAME }}</h3>
        <div class="about-identity__divider"></div>
        <p class="about-identity__tagline">{{ t('brand.tagline') }}</p>
        <p class="about-identity__version">
          {{ t('settings.about.versionPrefix') }}
          <strong>{{ info?.app_version || 'dev' }}</strong>
        </p>
      </div>
    </section>

    <section v-if="isError" class="settings-section" data-testid="about-error">
      <ErrorState
        compact
        :title="t('settings.about.errorTitle')"
        :message="systemErrorMessage"
        :retrying="isFetching"
        @retry="refetch"
      />
    </section>

    <div v-else class="about-grid">
      <section class="settings-section">
        <div class="settings-section__header">
          <h3 class="settings-section__title">{{ t('settings.about.versionSectionTitle') }}</h3>
          <p class="settings-section__desc">{{ t('settings.about.versionSectionDesc') }}</p>
        </div>
        <div class="settings-section__body">
          <div class="info-row">
            <span class="info-label">{{ t('settings.about.currentVersion') }}</span>
            <span class="info-value info-value--highlight">{{ info?.app_version || 'dev' }}</span>
          </div>
          <div class="info-row">
            <span class="info-label">{{ t('settings.about.buildTime') }}</span>
            <span class="info-value">{{ info?.build_time || '—' }}</span>
          </div>
          <div class="info-row">
            <span class="info-label">{{ t('settings.about.architecture') }}</span>
            <span class="info-value">{{ info?.local_apply_runtime || '—' }}</span>
          </div>
          <div class="info-row">
            <span class="info-label">{{ t('settings.about.goVersion') }}</span>
            <span class="info-value info-value--highlight">{{ info?.go_version || '—' }}</span>
          </div>
        </div>
      </section>

      <section class="settings-section">
        <div class="settings-section__header">
          <h3 class="settings-section__title">{{ t('settings.about.runtimeSectionTitle') }}</h3>
          <p class="settings-section__desc">{{ t('settings.about.runtimeSectionDesc') }}</p>
        </div>
        <div class="settings-section__body">
          <div v-if="isLoading" class="settings-placeholder">{{ t('common.loading') }}</div>
          <div v-else-if="!info" class="settings-placeholder">{{ t('settings.about.unavailable') }}</div>
          <template v-else>
            <div class="info-row">
              <span class="info-label">{{ t('settings.about.role') }}</span>
              <span class="info-value">{{ info.role || '—' }}</span>
            </div>
            <div class="info-row">
              <span class="info-label">{{ t('settings.about.localAgent') }}</span>
              <span class="info-value" :class="info.local_agent_enabled ? 'status-ok' : ''">
                <span v-if="info.local_agent_enabled" class="status-dot"></span>
                {{ info.local_agent_enabled ? t('common.active') : t('common.inactive') }}
              </span>
            </div>
            <div class="info-row">
              <span class="info-label">{{ t('settings.about.onlineAgents') }}</span>
              <span class="info-value">{{ info.online_agents ?? '—' }} / {{ info.total_agents ?? '—' }}</span>
            </div>
            <div class="info-row">
              <span class="info-label">{{ t('settings.about.uptime') }}</span>
              <span class="info-value">{{ formatUptime(info.started_at) }}</span>
            </div>
            <div class="info-row">
              <span class="info-label">{{ t('settings.about.dataDir') }}</span>
              <span class="info-value info-value--mono">{{ info.data_dir || '—' }}</span>
            </div>
          </template>
        </div>
      </section>
    </div>

    <section class="settings-section">
      <div class="settings-section__header">
        <h3 class="settings-section__title">{{ t('settings.about.onboardingTitle') }}</h3>
        <p class="settings-section__desc">{{ t('settings.about.onboardingDesc') }}</p>
      </div>
      <div class="settings-section__body">
        <button
          type="button"
          class="btn btn--secondary"
          data-testid="reopen-onboarding"
          @click="reopenOnboarding"
        >
          {{ t('settings.about.reopenOnboarding') }}
        </button>
      </div>
    </section>

    <section class="settings-section">
      <div class="settings-section__header">
        <h3 class="settings-section__title">{{ t('settings.about.projectLinksTitle') }}</h3>
        <p class="settings-section__desc">{{ t('settings.about.projectLinksDesc') }}</p>
      </div>
      <div class="settings-section__body">
        <div class="project-links">
          <a :href="docsSiteUrl" target="_blank" rel="noopener" class="project-link" data-testid="about-docs-link">
            <span class="project-link__icon">
              <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M4 19.5A2.5 2.5 0 0 1 6.5 17H20"/><path d="M6.5 2H20v20H6.5A2.5 2.5 0 0 1 4 19.5v-15A2.5 2.5 0 0 1 6.5 2z"/></svg>
            </span>
            <span class="project-link__text">{{ t('settings.about.docsLink') }}</span>
            <span class="project-link__arrow">↗</span>
          </a>
          <a :href="BRAND_URLS.repo" target="_blank" rel="noopener" class="project-link">
            <span class="project-link__icon">
              <svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor"><path d="M12 0c-6.626 0-12 5.373-12 12 0 5.302 3.438 9.8 8.207 11.387.599.111.793-.261.793-.577v-2.234c-3.338.726-4.033-1.416-4.033-1.416-.546-1.387-1.333-1.756-1.333-1.756-1.089-.745.083-.729.083-.729 1.205.084 1.839 1.237 1.839 1.237 1.07 1.834 2.807 1.304 3.492.997.107-.775.418-1.305.762-1.604-2.665-.305-5.467-1.334-5.467-5.931 0-1.311.469-2.381 1.236-3.221-.124-.303-.535-1.524.117-3.176 0 0 1.008-.322 3.301 1.23.957-.266 1.983-.399 3.003-.404 1.02.005 2.047.138 3.006.404 2.291-1.552 3.297-1.23 3.297-1.23.653 1.653.242 2.874.118 3.176.77.84 1.235 1.911 1.235 3.221 0 4.609-2.807 5.624-5.479 5.921.43.372.823 1.102.823 2.222v3.293c0 .319.192.694.801.576 4.765-1.589 8.199-6.086 8.199-11.386 0-6.627-5.373-12-12-12z"/></svg>
            </span>
            <span class="project-link__text">{{ t('settings.about.githubLink') }}</span>
            <span class="project-link__arrow">↗</span>
          </a>
          <a :href="BRAND_URLS.issues" target="_blank" rel="noopener" class="project-link">
            <span class="project-link__icon">
              <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M8 2l1.5 2.5"/><path d="M16 2l-1.5 2.5"/><rect x="6" y="6" width="12" height="6" rx="3"/><path d="M18 10v1a6 6 0 0 1-12 0v-1"/><path d="M12 17v3"/><circle cx="9" cy="9" r="0.5" fill="currentColor"/><circle cx="15" cy="9" r="0.5" fill="currentColor"/><path d="M9 13.5c.9.7 2.1.7 3 0"/></svg>
            </span>
            <span class="project-link__text">{{ t('settings.about.issuesLink') }}</span>
            <span class="project-link__arrow">↗</span>
          </a>
        </div>
      </div>
    </section>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import ErrorState from '../base/ErrorState.vue'
import { useSystemInfo } from '../../hooks/useSystemInfo'
import { usePreference } from '../../hooks/usePreference'
import { BRAND_NAME, BRAND_URLS, getBrandDocsUrl } from '../../constants/brand'
import { useI18n } from '../../i18n'

const { locale, t } = useI18n()
const docsSiteUrl = computed(() => getBrandDocsUrl(locale.value))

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

// Keep the key and shape in sync with OnboardingChecklist.vue
// (`onboarding.checklist.v1`); reopening restarts the checklist so it stays
// visible even after a completed run was auto-hidden.
const onboardingChecklist = usePreference('onboarding.checklist.v1', {
  started: false,
  dismissed: false,
  verifyDone: false,
  httpsDone: false
})

function reopenOnboarding() {
  onboardingChecklist.value = {
    started: true,
    dismissed: false,
    verifyDone: false,
    httpsDone: false
  }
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
.settings-about {
  display: flex;
  flex-direction: column;
  gap: var(--space-5);
}

.task-header__title {
  margin: 0 0 0.25rem;
  font-size: var(--text-lg);
  font-weight: 700;
  color: var(--color-text-primary);
}

.task-header__desc {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
}

.about-identity {
  text-align: center;
  padding: var(--space-4) 0;
}
.about-identity__name {
  font-size: var(--text-2xl);
  font-weight: var(--font-bold);
  margin: 0 0 var(--space-2);
  color: var(--color-text-primary);
}
.about-identity__divider {
  width: 72px;
  height: 3px;
  margin: 0 auto var(--space-2);
  border-radius: var(--radius-full);
  background: linear-gradient(90deg, transparent, var(--color-primary), transparent);
}
.about-identity__tagline {
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  margin: 0 0 var(--space-2);
}
.about-identity__version {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
}
.about-identity__version strong {
  margin-left: 0.35rem;
  font-family: var(--font-mono);
  color: var(--color-primary);
}

.about-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-4);
}

.info-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-2-5) 0;
  border-bottom: 1px solid var(--color-border-subtle);
}
.info-row:last-child { border-bottom: none; }
.info-label {
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}
.info-value {
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  font-weight: var(--font-medium);
  text-align: right;
}
.info-value--highlight { font-family: var(--font-mono); color: var(--color-primary); }
.info-value--mono {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  word-break: break-all;
}

.status-ok {
  color: var(--color-success);
  display: inline-flex;
  align-items: center;
}
.status-dot {
  display: inline-block;
  width: 7px;
  height: 7px;
  border-radius: var(--radius-full);
  background: var(--color-success);
  margin-right: var(--space-1-5);
  animation: system-info-pulse 2s ease-in-out infinite;
}
@keyframes system-info-pulse {
  0%, 100% { opacity: 1; }
  50% { opacity: 0.5; }
}

.settings-placeholder {
  margin: 0;
  padding: var(--space-4);
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
  text-align: center;
  border: 1px dashed var(--color-border-default);
  border-radius: var(--radius-md);
}

.project-links { display: flex; flex-direction: column; gap: var(--space-2); }
.project-link {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  padding: var(--space-3) var(--space-4);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  color: var(--color-text-primary);
  text-decoration: none;
  transition: border-color var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default),
              transform var(--duration-fast) var(--ease-default);
}
.project-link:hover {
  border-color: var(--color-primary);
  box-shadow: 0 2px 8px color-mix(in srgb, var(--color-primary) 10%, transparent);
  transform: translateY(-1px);
}
.project-link__icon { display: flex; align-items: center; color: var(--color-primary); }
.project-link__text { flex: 1; font-size: var(--text-sm); font-weight: var(--font-medium); }
.project-link__arrow { font-size: var(--text-xs); color: var(--color-text-tertiary); }

@media (max-width: 720px) {
  .about-grid {
    grid-template-columns: 1fr;
  }
}
</style>
