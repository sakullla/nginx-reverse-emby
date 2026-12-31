<template>
  <SectionCard class="settings-about" :aria-label="t('settings.about.title')" data-testid="about-system">
    <div class="about-identity">
      <span class="about-mark" aria-hidden="true"><BrandMark /></span>
      <div class="about-copy">
        <h2>
          {{ BRAND_NAME }}
          <span v-if="info?.app_version" class="about-version" :aria-label="t('settings.about.currentVersion')">
            {{ info.app_version }}
          </span>
        </h2>
        <p>{{ t('brand.tagline') }}</p>
      </div>
      <BaseButton
        v-if="copyable && !isError"
        variant="secondary"
        size="sm"
        :title="t('settings.about.copyScope')"
        data-testid="about-copy-summary"
        @click="copy"
      >
        <span :class="state === 'copied' ? 'i-ph-check' : 'i-ph-copy'" aria-hidden="true" />
        <span aria-live="polite">{{ state === 'copied' ? t('ui.copy.copied') : t('settings.about.copySummary') }}</span>
      </BaseButton>
    </div>
    <ManualCopy v-if="!isError && state === 'error'" :text="summary" />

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
        <dd>
          <StatusPill v-if="item.status" :status="item.status" :label="item.value" />
          <template v-else>{{ item.value }}</template>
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
      <span data-testid="about-onboarding">
        <button type="button" class="project-link" data-testid="reopen-onboarding" @click="reopenOnboarding">
          <span class="project-link__icon" aria-hidden="true"><span class="i-ph-rocket-launch"></span></span>
          {{ t('settings.about.reopenOnboarding') }}
        </button>
      </span>
    </nav>
  </SectionCard>
</template>

<script setup>
import { computed, ref } from 'vue'
import { useIntervalFn } from '@vueuse/core'
import { useRouter } from 'vue-router'
import { BaseButton, CopyField, ErrorState, SectionCard, StatusPill } from '../base'
import { useCopyFeedback } from '../../composables/useCopyFeedback'
import { formatPanelDateTime } from '../../utils/panelDateTime'
import { redactText } from '../../utils/redactText'
import ManualCopy from '../common/ManualCopy.vue'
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
  () => redactText(infoError.value?.response?.data?.message || infoError.value?.message || t('settings.about.errorFallback'))
)

function feature(key, flag, available = false) {
  const enabled = available ? 'settings.about.available' : 'common.active'
  const disabled = available ? 'settings.about.unavailableRuntime' : 'common.inactive'
  return { key, status: flag ? 'active' : 'disabled', value: typeof flag === 'boolean' ? t(flag ? enabled : disabled) : '' }
}

// This allowlist also defines the clipboard payload. /info can contain a
// registration token, local directories and migration details for admins.
const facts = computed(() => {
  const data = info.value || {}
  const hasCounts = data.online_agents != null && data.total_agents != null
  return [
    { key: 'onlineAgents', value: hasCounts ? data.online_agents + ' / ' + data.total_agents : '' },
    { key: 'uptime', value: uptime(data.started_at) },
    { key: 'timezone', value: data.timezone },
    { key: 'platform', value: data.platform },
    { key: 'architecture', value: data.local_apply_runtime },
    { key: 'role', value: data.role },
    { key: 'goVersion', value: data.go_version },
    { key: 'buildTime', value: formatPanelDateTime(data.build_time, '') },
    feature('sandbox', data.process_plugin_sandbox_available, true),
    feature('localAgent', data.local_agent_enabled),
    feature('traffic', data.traffic_stats_enabled)
  ].filter(item => item.value)
})

const summary = computed(() => {
  if (!info.value || (!info.value.app_version && !facts.value.length)) return ''
  const version = [BRAND_NAME, info.value.app_version].filter(Boolean).join(' ')
  return [
    version,
    ...facts.value.map(item => t('settings.about.' + item.key) + '  ' + item.value)
  ].map(line => redactText(line.replace(/[\r\n]+/g, ' '))).join('\n')
})
const { state, copyable, copy } = useCopyFeedback(summary)

function reopenOnboarding() {
  reopenOnboardingChecklist()
  router.push('/')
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

.about-identity { flex-wrap: wrap; }
.about-copy { flex: 1 1 14rem; min-width: 0; }
.about-identity .about-version {
  padding: var(--space-0-5) var(--space-2);
  border-radius: var(--radius-sm);
  color: var(--color-text-secondary);
  background: var(--color-bg-sunken);
  font: var(--font-medium) var(--text-xs) / 1.5 var(--font-mono);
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
  min-width: 0;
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
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-5) var(--space-6);
  margin: var(--space-2) 0;
  padding-top: var(--space-4);
  border-top: 1px solid var(--color-border-subtle);
  font-variant-numeric: tabular-nums;
}

.about-facts > div { min-width: 0; }
.about-facts dt { font-size: var(--text-xs); color: var(--color-text-muted); }
.about-facts dd { margin: var(--space-1) 0 0; overflow-wrap: break-word; word-break: normal; font-weight: var(--font-medium); }
.about-directory { grid-column: 1 / -1; }
.about-directory :deep(.copy-field__value) { white-space: normal; overflow-wrap: break-word; word-break: normal; }

.project-links {
  display: flex;
  gap: var(--space-1) var(--space-4);
  flex-wrap: wrap;
  padding-top: var(--space-3);
  border-top: 1px solid var(--color-border-subtle);
}

.project-link {
  min-width: 0;
  max-width: 100%;
  gap: var(--space-1-5);
  min-height: 2.5rem;
  padding: 0;
  border: 0;
  background: none;
  font: inherit;
  cursor: pointer;
  color: var(--color-primary);
  font-size: var(--text-sm);
  text-decoration: none;
}

.project-link:hover { text-decoration: underline; }
.project-link__icon { display: flex; font-size: 1.125rem; }
.project-link:focus-visible { outline: 2px solid var(--color-focus-ring); outline-offset: 3px; border-radius: var(--radius-sm); }
.project-links > span { margin-left: auto; }

@container about (max-width: 41rem) {
  .about-facts { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .project-links > span { margin-left: 0; }
}

@container about (max-width: 460px) {
  .project-links { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); column-gap: var(--space-2); }
  .project-link { text-align: left; overflow-wrap: anywhere; }
  .about-identity :deep(.btn) { width: 100%; justify-content: center; }
  .about-copy { flex-basis: 9rem; }
  .about-facts { gap: var(--space-4) var(--space-3); }
  .about-identity { align-items: flex-start; }
}
</style>
