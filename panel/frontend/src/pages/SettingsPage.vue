<template>
  <div class="settings-page">
    <PageHeader :title="t('settings.pageTitle')" :description="t('settings.pageDesc')" />
    <div class="settings-layout">
      <SettingsNav :active-tab="activeTab" :tabs="tabs" @update:active-tab="selectTab" />
      <div class="settings-content" :data-settings-tab="activeTab">
        <SettingsGeneral v-if="activeTab === 'preferences'" />
        <SettingsDataMgmt v-else-if="activeTab === 'backup'" />
        <SettingsNetworkEgress v-else-if="activeTab === 'egress'" />
        <SettingsAlerts v-else-if="activeTab === 'alerts'" />
        <SettingsTelegram v-else-if="activeTab === 'telegram'" />
        <SettingsMCP v-else-if="activeTab === 'mcp'" />
        <SettingsAbout v-else-if="activeTab === 'about'" />
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { PageHeader } from '../components/base'
import SettingsMCP from '../components/settings/SettingsMCP.vue'
import SettingsTelegram from '../components/settings/SettingsTelegram.vue'
import SettingsNav from '../components/settings/SettingsNav.vue'
import SettingsGeneral from '../components/settings/SettingsGeneral.vue'
import SettingsDataMgmt from '../components/settings/SettingsDataMgmt.vue'
import SettingsNetworkEgress from '../components/settings/SettingsNetworkEgress.vue'
import SettingsAlerts from '../components/settings/SettingsAlerts.vue'
import SettingsAbout from '../components/settings/SettingsAbout.vue'
import { useI18n } from '../i18n'
import '../components/settings/design-language.css'

const { t } = useI18n()

const TAB_SPECS = Object.freeze([
  { id: 'preferences', icon: 'i-ph-sliders-horizontal', group: 'appearance' },
  { id: 'about', icon: 'i-ph-info', group: 'appearance' },
  { id: 'backup', icon: 'i-ph-database', group: 'operations' },
  { id: 'egress', icon: 'i-ph-arrow-square-out', group: 'operations' },
  { id: 'alerts', icon: 'i-ph-bell', group: 'integrations' },
  { id: 'telegram', icon: 'i-ph-paper-plane-tilt', group: 'integrations' },
  { id: 'mcp', icon: 'i-ph-plugs-connected', group: 'integrations' }
])
const TAB_IDS = TAB_SPECS.map((item) => item.id)
const tabs = computed(() => TAB_SPECS.map((spec) => ({
  id: spec.id,
  icon: spec.icon,
  group: spec.group,
  groupLabel: t(`settings.navGroups.${spec.group}`),
  label: t(`settings.tabs.${spec.id}`)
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
  max-width: min(var(--page-max-width), 1120px);
  margin: 0 auto;
}

/* Section navigation on the left, one column of SectionCards on the right.
   No outer frame: the cards sit directly on the page background. */
.settings-layout {
  display: grid;
  grid-template-columns: 224px minmax(0, 1fr);
  align-items: start;
  gap: var(--space-8);
}

.settings-content {
  min-width: 0;
}

/* Embedded panels that bring their own page header (network egress,
   notifications) are shown as a section heading inside the settings page. */
.settings-content :deep(.page-header) {
  margin-bottom: var(--space-4);
}

.settings-content :deep(.page-header__title) {
  font-size: var(--text-lg);
}

@media (max-width: 1023px) {
  .settings-layout {
    grid-template-columns: 196px minmax(0, 1fr);
    gap: var(--space-5);
  }
}

@media (max-width: 767px) {
  .settings-page {
    max-width: 100%;
  }

  .settings-layout {
    grid-template-columns: minmax(0, 1fr);
    gap: var(--space-4);
  }
}
</style>
