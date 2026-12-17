<template>
  <div class="settings-page">
    <PageHeader :title="t('settings.pageTitle')" :description="t('settings.pageDesc')" />
    <div class="settings-layout">
      <SettingsNav :active-tab="activeTab" :tabs="tabs" @update:active-tab="selectTab">
        <template #tab-icon="{ tab }">
          <svg v-if="tab.id === 'preferences'" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true">
            <circle cx="12" cy="12" r="3" />
            <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09a1.65 1.65 0 0 0-1-1.51 1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09a1.65 1.65 0 0 0 1.51-1 1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33h0a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51h0a1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82v0a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z" />
          </svg>
          <svg v-else-if="tab.id === 'backup'" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true">
            <ellipse cx="12" cy="5" rx="8" ry="3" />
            <path d="M4 5v14c0 1.66 3.58 3 8 3s8-1.34 8-3V5" />
            <path d="M4 12c0 1.66 3.58 3 8 3s8-1.34 8-3" />
          </svg>
          <svg v-else-if="tab.id === 'egress'" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true">
            <path d="M7 17L17 7" />
            <path d="M8 7h9v9" />
          </svg>
          <svg v-else-if="tab.id === 'alerts'" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true">
            <path d="M18 8a6 6 0 0 0-12 0c0 7-3 9-3 9h18s-3-2-3-9" />
            <path d="M13.73 21a2 2 0 0 1-3.46 0" />
          </svg>
          <svg v-else width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true">
            <circle cx="12" cy="12" r="9" />
            <line x1="12" y1="11" x2="12" y2="16" />
            <line x1="12" y1="8" x2="12.01" y2="8" />
          </svg>
        </template>
      </SettingsNav>
      <div class="settings-content">
        <SettingsGeneral v-if="activeTab === 'preferences'" />
        <SettingsDataMgmt v-else-if="activeTab === 'backup'" />
        <SettingsNetworkEgress v-else-if="activeTab === 'egress'" />
        <SettingsAlerts v-else-if="activeTab === 'alerts'" />
        <SettingsAbout v-else-if="activeTab === 'about'" />
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { PageHeader } from '../components/base'
import SettingsNav from '../components/settings/SettingsNav.vue'
import SettingsGeneral from '../components/settings/SettingsGeneral.vue'
import SettingsDataMgmt from '../components/settings/SettingsDataMgmt.vue'
import SettingsNetworkEgress from '../components/settings/SettingsNetworkEgress.vue'
import SettingsAlerts from '../components/settings/SettingsAlerts.vue'
import SettingsAbout from '../components/settings/SettingsAbout.vue'
import { useI18n } from '../i18n'
import '../components/settings/design-language.css'

const { t } = useI18n()

const TAB_IDS = ['preferences', 'backup', 'egress', 'alerts', 'about']
const tabs = computed(() => TAB_IDS.map((id) => ({
  id,
  label: t(`settings.tabs.${id}`)
})))

const DEFAULT_TAB = 'preferences'
const VALID_TABS = new Set(TAB_IDS)

function normalizeTab(raw) {
  const value = Array.isArray(raw) ? raw[0] : raw
  return VALID_TABS.has(value) ? value : DEFAULT_TAB
}

const route = useRoute()
const router = useRouter()
const activeTab = ref(normalizeTab(route.query.tab))

watch(
  () => route.query.tab,
  (nextTab) => {
    const normalized = normalizeTab(nextTab)
    if (activeTab.value !== normalized) {
      activeTab.value = normalized
    }
  }
)

function selectTab(tabId) {
  const normalized = normalizeTab(tabId)
  if (activeTab.value !== normalized) {
    activeTab.value = normalized
  }
  const currentQueryTab = Array.isArray(route.query.tab) ? route.query.tab[0] : route.query.tab
  if (currentQueryTab !== normalized) {
    router.replace({ query: { ...route.query, tab: normalized } })
  }
}
</script>

<style scoped>
.settings-page {
  max-width: min(var(--page-max-width), 1180px);
  margin: 0 auto;
}

.settings-layout {
  display: flex;
  align-items: stretch;
  gap: 0;
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-2xl);
  box-shadow: var(--shadow-xs);
  overflow: hidden;
  min-height: 30rem;
}

.settings-content {
  flex: 1;
  min-width: 0;
  padding: var(--space-6) var(--space-8) var(--space-8);
  background: var(--color-bg-canvas);
  border-left: 1px solid var(--color-border-subtle);
}

@media (max-width: 767px) {
  .settings-page {
    max-width: 100%;
  }

  .settings-layout {
    flex-direction: column;
    min-height: 0;
    border-radius: var(--radius-xl);
  }

  .settings-content {
    padding: var(--space-4);
    border-left: none;
  }
}
</style>
