<template>
  <div class="plugin-repositories-page">
    <nav class="repositories-nav">
      <RouterLink to="/plugins/marketplace" class="back-link">{{ t('plugins.marketplace.backToMarketplace') }}</RouterLink>
    </nav>

    <header class="page-header repositories-header">
      <div class="page-header__left">
        <p class="repository-advanced-label">{{ t('plugins.repositories.advancedLabel') }}</p>
        <h1 class="page-title">{{ t('plugins.repositories.title') }}</h1>
        <p class="page-subtitle">{{ t('plugins.repositories.subtitle') }}</p>
      </div>
      <div class="page-header__right">
        <RouterLink class="btn btn--secondary" to="/plugins/marketplace">{{ t('plugins.repositories.goMarketplaceInstall') }}</RouterLink>
        <BaseButton variant="primary" @click="openCreate">{{ t('plugins.repositories.addSource') }}</BaseButton>
      </div>
    </header>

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
import BaseButton from '../../components/base/BaseButton.vue'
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
}

.repositories-nav {
  display: flex;
  align-items: center;
}

.repositories-header {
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

.repository-advanced-label {
  display: inline-flex;
  align-items: center;
  width: fit-content;
  margin: 0 0 var(--space-1-5);
  padding: 0.16rem 0.55rem;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-full);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

@media (min-width: 1920px) {
  .plugin-repositories-page {
    max-width: 1600px;
  }
}
</style>
