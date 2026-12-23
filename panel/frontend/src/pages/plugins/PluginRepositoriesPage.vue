<template>
  <div class="plugin-repositories-page">
    <PageHeader :title="t('plugins.repositories.title')" :description="t('plugins.repositories.subtitle')">
      <template #eyebrow>
        <RouterLink to="/plugins/marketplace" class="back-link">{{ t('plugins.marketplace.backToMarketplace') }}</RouterLink>
      </template>
      <template #badge>
        <BaseBadge tone="neutral" size="sm" class="repository-advanced-label">{{ t('plugins.repositories.advancedLabel') }}</BaseBadge>
      </template>
      <template #actions>
        <BaseButton variant="secondary" to="/plugins/marketplace" data-test="repositories-go-marketplace">
          {{ t('plugins.repositories.goMarketplaceInstall') }}
        </BaseButton>
        <BaseButton variant="primary" data-test="repositories-add-source" @click="openCreate">
          <span class="i-ph-plus-bold" aria-hidden="true"></span>
          <span>{{ t('plugins.repositories.addSource') }}</span>
        </BaseButton>
      </template>
    </PageHeader>

    <BeginnerTip
      :title="t('plugins.repositories.beginnerTip.title')"
      :description="t('plugins.repositories.beginnerTip.desc')"
      :badge="true"
      icon="i-ph-git-branch"
      tone="neutral"
      compact
      dismissible
      storage-key="nre:tip:plugin-repos"
    />

    <PluginRepositoriesBrowser
      ref="browserRef"
      mode="page"
      :allow-preview="isMockPreview"
    />
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import BaseBadge from '../../components/base/BaseBadge.vue'
import BaseButton from '../../components/base/BaseButton.vue'
import BeginnerTip from '../../components/base/BeginnerTip.vue'
import PageHeader from '../../components/base/PageHeader.vue'
import PluginRepositoriesBrowser from '../../components/plugins/PluginRepositoriesBrowser.vue'
import { useI18n } from '../../i18n/index.js'

const { t } = useI18n()
const route = useRoute()
const browserRef = ref(null)
// Preview demo sources are only populated through the explicit ?preview=1 entry;
// a real read failure surfaces an error block with retry instead of fake data.
const isMockPreview = computed(() => route?.query?.preview === '1')

function openCreate() {
  browserRef.value?.openCreate()
}
</script>

<style scoped>
.plugin-repositories-page {
  max-width: var(--page-max-width);
  margin: 0 auto;
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.plugin-repositories-page :deep(.page-header) {
  margin-bottom: 0;
}

.back-link {
  display: inline-flex;
  align-items: center;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  text-decoration: none;
  transition: color var(--duration-fast) var(--ease-default);
}

.back-link:hover {
  color: var(--color-primary);
}

.back-link:focus-visible {
  outline: none;
  border-radius: var(--radius-sm);
  box-shadow: var(--shadow-focus);
}

.repository-advanced-label {
  flex-shrink: 0;
}
</style>
