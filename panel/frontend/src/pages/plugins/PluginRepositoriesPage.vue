<template>
  <div class="plugin-repositories-page">
    <PageHeader :title="t('plugins.repositories.title')" compact inline-actions>
      <template #leading>
        <ListBackLink
          to="/plugins/marketplace"
          :label="t('plugins.marketplace.backToMarketplaceBtn')"
          data-test="repositories-go-marketplace"
        />
      </template>
      <template #actions>
        <BaseButton
          class="repository-add"
          variant="primary"
          data-test="repositories-add-source"
          :aria-label="t('plugins.repositories.addSource')"
          :title="t('plugins.repositories.addSource')"
          @click="openCreate"
        >
          <span class="i-ph-plus-bold" aria-hidden="true"></span>
          <span class="repository-add__text">{{ t('plugins.repositories.addSource') }}</span>
        </BaseButton>
      </template>
    </PageHeader>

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
import PageHeader from '../../components/base/PageHeader.vue'
import ListBackLink from '../../components/common/ListBackLink.vue'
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
  max-width: min(1200px, var(--page-max-width));
  grid-template-columns: minmax(0, 1fr);
  margin: 0 auto;
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.plugin-repositories-page :deep(.page-header) {
  margin-bottom: 0;
}

@media (max-width: 475px) {
  .plugin-repositories-page .repository-add { padding-inline: var(--space-2-5); min-width: 2.5rem; }
  .plugin-repositories-page:lang(en) .repository-add__text { display: none; }
}

@media (max-width: 365px) {
  .plugin-repositories-page .repository-add__text { display: none; }
}
</style>
