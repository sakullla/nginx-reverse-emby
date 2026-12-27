<template>
  <SectionCard class="settings-about" :aria-label="t('settings.about.title')" data-testid="about-system">
    <div class="about-identity">
      <span class="about-mark" aria-hidden="true"><BrandMark /></span>
      <div>
        <h2>
          {{ BRAND_NAME }}
          <span v-if="info?.app_version" class="about-version" :aria-label="t('settings.about.currentVersion')">
            {{ info.app_version }}
          </span>
        </h2>
        <p>{{ t('brand.tagline') }}</p>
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
    <p v-else-if="isLoading || !info" role="status" class="about-placeholder">
      {{ t(isLoading ? 'common.loading' : 'settings.about.unavailable') }}
    </p>
    <dl v-else class="about-facts">
      <div v-for="item in facts" :key="item.key">
        <dt>{{ t('settings.about.' + item.key) }}</dt>
        <dd>{{ item.value }}</dd>
      </div>
      <div v-if="typeof info.local_agent_enabled === 'boolean'">
        <dt>{{ t('settings.about.localAgent') }}</dt>
        <dd>
          <StatusPill
            :status="info.local_agent_enabled ? 'active' : 'disabled'"
            :label="info.local_agent_enabled ? t('common.active') : t('common.inactive')"
          />
        </dd>
      </div>
      <div v-if="info.data_dir" class="about-directory">
        <dt>{{ t('settings.about.dataDir') }}</dt>
        <dd>
          <CopyField :value="info.data_dir" :label="t('settings.about.dataDir')" inline mono />
        </dd>
      </div>
    </dl>

    <nav class="project-links" :aria-label="t('settings.about.projectLinksTitle')">
      <a
        v-for="link in links"
        :key="link.key"
        :href="link.url"
        target="_blank"
        rel="noopener noreferrer"
        class="project-link"
        :data-testid="'about-' + link.key + '-link'"
      >
        <span class="project-link__icon" aria-hidden="true"><span :class="link.icon"></span></span>
        {{ t('settings.about.' + link.key + 'Link') }}
      </a>
    </nav>

    <template #footer>
      <div class="about-onboarding" data-testid="about-onboarding">
        <BaseButton variant="ghost" data-testid="reopen-onboarding" @click="reopenOnboarding">
          <span class="i-ph-rocket-launch" aria-hidden="true"></span>
          {{ t('settings.about.reopenOnboarding') }}
        </BaseButton>
      </div>
    </template>
  </SectionCard>
</template>

<script setup>
import { computed, ref } from 'vue'
import { useIntervalFn } from '@vueuse/core'
import { useRouter } from 'vue-router'
import { BaseButton, CopyField, ErrorState, SectionCard, StatusPill } from '../base'
import BrandMark from '../base/BrandMark.vue'
import { useSystemInfo } from '../../hooks/useSystemInfo'
import { reopenOnboardingChecklist } from '../dashboard/onboardingState'
import { BRAND_NAME, BRAND_URLS, getBrandDocsUrl } from '../../constants/brand'
import { useI18n } from '../../i18n'

const { locale, t } = useI18n()
const now = ref(Date.now())
useIntervalFn(() => { now.value = Date.now() }, 60000)
const links = computed(() => [
  { key: 'docs', icon: 'i-ph-book-open-text', url: getBrandDocsUrl(locale.value) },
  { key: 'github', icon: 'i-ph-github-logo', url: BRAND_URLS.repo },
  { key: 'issues', icon: 'i-ph-bug', url: BRAND_URLS.issues }
])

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

const facts = computed(() => {
  const data = info.value || {}
  const hasCounts = data.online_agents != null && data.total_agents != null
  return [
    { key: 'onlineAgents', value: hasCounts ? data.online_agents + ' / ' + data.total_agents : '' },
    { key: 'uptime', value: uptime(data.started_at) },
    { key: 'platform', value: data.platform },
    { key: 'architecture', value: data.local_apply_runtime },
    { key: 'goVersion', value: data.go_version },
    { key: 'buildTime', value: buildDate(data.build_time) },
    { key: 'role', value: data.role }
  ].filter(item => item.value)
})

function reopenOnboarding() {
  reopenOnboardingChecklist()
  router.push('/')
}

function buildDate(raw) {
  if (!raw) return ''
  const value = new Date(raw)
  return Number.isNaN(value.getTime()) ? raw : value.toLocaleString(locale.value)
}

function uptime(startedAt) {
  if (!startedAt) return ''
  const diff = now.value - new Date(startedAt).getTime()
  if (!Number.isFinite(diff) || diff < 0) return ''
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
.settings-about { container: about / inline-size; }
.about-identity, .project-link {
  display: flex;
  align-items: center;
  gap: var(--space-3-5);
  min-width: 0;
}

.about-mark {
  display: flex;
  width: 2.75rem;
  height: 2.75rem;
  border-radius: var(--radius-xl);
  background: var(--color-brand-bg);
  color: var(--color-brand-ink);
  flex: none;
}

.about-identity h2 {
  display: flex;
  align-items: baseline;
  gap: var(--space-2-5);
  flex-wrap: wrap;
  margin: 0;
  font-size: var(--text-xl);
  overflow-wrap: anywhere;
}

.about-identity p, .about-version, .about-placeholder {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-normal);
}

.about-facts {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-5) var(--space-6);
  margin: var(--space-2) 0;
  padding-top: var(--space-4);
  border-top: 1px solid var(--color-border-subtle);
  font-variant-numeric: tabular-nums;
}

.about-facts > div { min-width: 0; }
.about-facts dt { font-size: var(--text-xs); color: var(--color-text-muted); }
.about-facts dd { margin: var(--space-1) 0 0; overflow-wrap: anywhere; font-weight: var(--font-medium); }
.about-directory { grid-column: 1 / -1; }
.about-directory :deep(.copy-field__value) { white-space: normal; overflow-wrap: anywhere; }

.project-links {
  display: flex;
  gap: 0 var(--space-5);
  flex-wrap: wrap;
  padding-top: var(--space-3);
  border-top: 1px solid var(--color-border-subtle);
}

.project-link {
  gap: var(--space-1-5);
  min-height: 2.5rem;
  color: var(--color-primary);
  font-size: var(--text-sm);
  text-decoration: none;
}

.project-link:hover { text-decoration: underline; }
.project-link__icon { display: flex; font-size: 1rem; }
.about-onboarding { margin-inline-end: auto; margin-inline-start: calc(-1 * var(--space-2)); }

@container about (max-width: 460px) {
  .project-links { column-gap: var(--space-3); }
  .about-facts { gap: var(--space-4) var(--space-3); }
  .about-identity { align-items: flex-start; }
}
</style>
