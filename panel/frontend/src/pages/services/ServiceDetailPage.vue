<template>
  <div class="service-detail-page" data-testid="service-detail-page">
    <PageHeader :title="t('serviceShell.detail.title', { id: serviceId })">
      <template #eyebrow>
        <RouterLink class="service-detail-page__back" :to="{ name: 'services' }">← {{ t('serviceShell.backToList') }}</RouterLink>
      </template>
    </PageHeader>

    <BaseTabs v-model="activeTab" :tabs="tabs" :aria-label="t('serviceShell.detail.tabsAria')" />
    <div :id="`tab-panel-${activeTab}`" role="tabpanel" class="service-detail-page__panel">
      <EmptyState
        compact
        :title="t('serviceShell.detail.pendingTitle')"
        :description="t('serviceShell.detail.pendingBody')"
      />
    </div>
  </div>
</template>

<script setup>
// Placeholder owned by the shell task; the service detail replaces this file.
import { computed, ref } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import PageHeader from '../../components/base/PageHeader.vue'
import BaseTabs from '../../components/base/BaseTabs.vue'
import EmptyState from '../../components/base/EmptyState.vue'
import { useI18n } from '../../i18n'

const { t } = useI18n()
const route = useRoute()

const serviceId = computed(() => String(route.params.id || ''))
const activeTab = ref('overview')
const tabs = computed(() => ['overview', 'settings', 'traffic', 'logs', 'diagnostics', 'resources'].map((id) => ({
  id,
  label: t(`serviceShell.detail.tabs.${id}`),
})))
</script>

<style scoped>
.service-detail-page__back {
  color: var(--color-text-tertiary);
  text-decoration: none;
}

.service-detail-page__back:hover {
  color: var(--color-text-primary);
}

.service-detail-page__panel {
  margin-top: var(--space-4);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
}
</style>
