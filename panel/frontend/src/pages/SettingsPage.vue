<template>
  <div ref="page" class="settings-page">
    <div class="settings-sections">
      <PageHeader :title="t('settings.pageTitle')" />
      <SettingsNav :active-tab="activeTab" :tabs="tabs" @update:active-tab="selectTab" />
    </div>
    <div v-if="!isLegacyRedirect" class="settings-content" :data-settings-tab="activeTab">
      <SettingsGeneral v-if="activeTab === 'preferences'" />
      <SettingsDataMgmt v-else-if="activeTab === 'backup'" />
      <SettingsTelegram v-else-if="activeTab === 'telegram'" />
      <SettingsMCP v-else-if="activeTab === 'mcp'" />
      <SettingsAbout v-else-if="activeTab === 'about'" />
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
import SettingsAbout from '../components/settings/SettingsAbout.vue'
import { useI18n } from '../i18n'

const { t } = useI18n()

const TAB_SPECS = Object.freeze([
  { id: 'preferences', group: 'appearance', icon: 'i-ph-palette' },
  { id: 'backup', group: 'operations', icon: 'i-ph-cloud-arrow-up' },
  { id: 'telegram', group: 'integrations', icon: 'i-ph-paper-plane-tilt' },
  { id: 'mcp', group: 'integrations', icon: 'i-ph-cpu' },
  { id: 'about', group: 'system', icon: 'i-ph-info' }
])
const TAB_IDS = TAB_SPECS.map((item) => item.id)
const tabs = computed(() => TAB_SPECS.map((spec) => ({
  id: spec.id,
  group: spec.group,
  icon: spec.icon,
  groupLabel: t(`settings.navGroups.${spec.group}`),
  label: t(`settings.tabs.${spec.id}`)
})))

const DEFAULT_TAB = 'preferences'
const VALID_TABS = new Set(TAB_IDS)

function normalizeTab(raw) {
  const value = Array.isArray(raw) ? raw[0] : raw
  return VALID_TABS.has(value) ? value : DEFAULT_TAB
}

function legacyTabRedirect(query) {
  const raw = Array.isArray(query?.tab) ? query.tab[0] : query?.tab
  if (raw === 'alerts') {
    const { tab: _tab, ...rest } = query || {}
    return { path: '/notifications', query: { ...rest, view: rest.view || 'channels' } }
  }
  if (raw === 'egress') {
    const { tab: _tab, ...rest } = query || {}
    return { path: '/egress-profiles', query: rest }
  }
  return null
}

const route = useRoute()
const router = useRouter()
const page = ref(null)
const isLegacyRedirect = computed(() => Boolean(legacyTabRedirect(route.query)))
const activeTab = computed(() => normalizeTab(route.query.tab))

// Smoothly forward legacy /settings?tab=alerts and /settings?tab=egress links
// even when triggered by an in-page query update.
watch(() => route.query, (query) => {
  const target = legacyTabRedirect(query)
  if (target) router.replace(target).catch(() => {})
}, { immediate: true })

// A navigation guard can keep the current section open. Do not unmount
// forms or drop their drafts until the router confirms the switch.
function selectTab(tabId) {
  const tab = normalizeTab(tabId)
  if (tab !== activeTab.value) router.replace({ query: { ...route.query, tab } })
}

watch(activeTab, () => {
  const content = page.value?.closest('.content')
  if (content) content.scrollTop = 0
}, { flush: 'post' })
</script>

<style scoped>
.settings-page {
  display: grid;
  grid-template-columns: clamp(10.75rem, 15vw, 12rem) minmax(0, 1fr);
  align-items: start;
  gap: clamp(var(--space-5), 3vw, var(--space-10));
  max-width: min(var(--page-max-width), 1180px);
  margin: 0 auto;
}

.settings-sections {
  position: sticky;
  /* The scroll container's own padding already keeps the distance. */
  top: 0;
  min-width: 0;
}

.settings-sections :deep(.settings-nav__item) {
  position: relative;
}

.settings-sections :deep(.settings-nav__item.active) {
  background: color-mix(in srgb, var(--color-bg-surface) 88%, var(--color-primary-subtle));
  color: var(--color-sidebar-active-text, var(--color-primary));
  box-shadow: var(--shadow-sidebar-active);
}

.settings-sections :deep(.settings-nav__item.active::before) {
  content: '';
  position: absolute;
  left: 0;
  top: 0.4375rem;
  bottom: 0.4375rem;
  width: 3px;
  border-radius: 0 var(--radius-full) var(--radius-full) 0;
  background: var(--gradient-brand);
}

.settings-content { min-width: 0; }
.settings-content :deep(.page-header) { margin-bottom: var(--space-4); }
.settings-content :deep(.page-header__title) { font-size: var(--text-xl); }

@media (max-width: 839px) {
  .settings-page {
    grid-template-columns: minmax(0, 1fr);
    gap: var(--space-4);
  }
  .settings-sections {
    position: static;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-2);
  }
  .settings-sections .page-header { margin: 0; }
}

@media (max-height: 520px) {
  .settings-sections { position: static; }
}
</style>
