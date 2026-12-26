<script setup>
import { computed, watch } from 'vue'
import { useRoute } from 'vue-router'
import BaseButton from '../../components/base/BaseButton.vue'
import BaseCallout from '../../components/base/BaseCallout.vue'
import PluginMarketplaceConfirmModal from '../../components/plugins/PluginMarketplaceConfirmModal.vue'
import EmptyState from '../../components/base/EmptyState.vue'
import ErrorState from '../../components/base/ErrorState.vue'
import PageHeader from '../../components/base/PageHeader.vue'
import SectionCard from '../../components/base/SectionCard.vue'
import SkeletonList from '../../components/base/SkeletonList.vue'
import PluginPermissionReview from '../../components/plugins/PluginPermissionReview.vue'
import ManualCopy from '../../components/common/ManualCopy.vue'
import {
  resolveMarketplacePackage,
  useMarketplaceCatalog,
} from '../../composables/useMarketplaceCatalog'
import { useCopyFeedback } from '../../composables/useCopyFeedback.js'
import { useI18n } from '../../i18n/index.js'

const { t } = useI18n()
const route = useRoute()
const catalog = useMarketplaceCatalog()
const {
  loading,
  error,
  actionBusy,
  detailLoading,
  catalogLoading,
  confirmVisible,
  actionError,
  packages,
  selected,
  detail,
  detailPrepared,
  source,
  isUpgrade,
  requiredPermissions,
  pluginPurpose,
  nextStepHint,
  load,
  preparePackageDetail,
  showCatalogItem,
  startCardAction,
  installedStatus,
  hasUpgradeVersionDiff,
  versionComparisonLabel,
  cardActionLabel,
  pluginTitle,
  sourceKindLabel,
  sourceName,
  packageSizeLabel,
} = catalog

const missing = computed(() => !loading.value && !selected.value)
const detailSourceName = computed(() => sourceName(source.value))
const detailPackageSize = computed(() => packageSizeLabel(selected.value))
const detailVersionLabel = computed(() => (
  selected.value ? versionComparisonLabel(selected.value) : ''
))
const detailHasVersionDiff = computed(() => (
  selected.value ? hasUpgradeVersionDiff(selected.value) : false
))
const detailRuntimeLabel = computed(() => {
  const runtime = detail.value?.runtime || selected.value?.plugin?.runtime || {}
  const parts = [runtime.kind, runtime.host_scope].map((value) => String(value || '').trim()).filter(Boolean)
  return parts.join(' · ')
})
const detailDigest = computed(() => String(detail.value?.digest || selected.value?.plugin?.sha256 || '').trim())
const detailDigestShort = computed(() => {
  const value = detailDigest.value
  if (!value) return ''
  return value.length > 20 ? `${value.slice(0, 12)}…${value.slice(-6)}` : value
})
const { state: digestState, copy: copyDigest } = useCopyFeedback(detailDigest)

function inspectPermissions() {
  if (!selected.value || detailLoading.value || actionBusy.value) return
  void preparePackageDetail(selected.value)
}

function refreshStatus() {
  if (catalogLoading.value || detailLoading.value || actionBusy.value) return
  load({ silent: true })
}

watch(
  () => [packages.value, String(route.params.pluginId || ''), route.query.source],
  () => {
    showCatalogItem(resolveMarketplacePackage(packages.value, route.params.pluginId, route.query.source))
  },
  { immediate: true }
)
</script>

<template>
  <div class="plugin-marketplace-detail-page">
    <SkeletonList
      v-if="loading"
      variant="rows"
      :count="4"
      :label="t('plugins.marketplace.loadingDirectory')"
    />

    <ErrorState
      v-else-if="missing && error"
      :title="t('plugins.common.loadFailed')"
      :message="error"
      @retry="load"
    >
      <template #action>
        <div class="plugin-marketplace-detail-empty-actions">
          <BaseButton variant="secondary" size="sm" @click="load">{{ t('plugins.common.retry') }}</BaseButton>
          <BaseButton variant="secondary" size="sm" to="/plugins/marketplace">{{ t('plugins.marketplace.backToMarketplaceBtn') }}</BaseButton>
        </div>
      </template>
    </ErrorState>

    <EmptyState
      v-else-if="missing"
      illustration="plugins"
      :title="t('plugins.marketplace.detail.notFoundTitle')"
      :description="t('plugins.marketplace.detail.notFoundDesc')"
    >
      <template #action>
        <div class="plugin-marketplace-detail-empty-actions">
          <BaseButton variant="secondary" size="sm" @click="load">{{ t('plugins.common.retry') }}</BaseButton>
          <BaseButton variant="secondary" size="sm" to="/plugins/marketplace">{{ t('plugins.marketplace.backToMarketplaceBtn') }}</BaseButton>
        </div>
      </template>
    </EmptyState>

    <template v-else-if="selected && detail">
      <PageHeader class="marketplace-detail-header" :title="pluginTitle(selected)">
        <template #eyebrow>
          <RouterLink to="/plugins/marketplace" class="back-link">{{ t('plugins.marketplace.backToMarketplace') }}</RouterLink>
        </template>
        <template #meta>
          <div class="marketplace-meta">
            <span
              :class="{ 'is-warning': detailHasVersionDiff }"
              :data-test="detailHasVersionDiff ? 'marketplace-detail-version-diff' : undefined"
            >{{ detailVersionLabel || selected.plugin.version }}</span>
            <span>{{ installedStatus(selected) }}</span>
            <span v-if="detailSourceName" data-test="marketplace-detail-source-name">{{ detailSourceName }}</span>
            <span :class="{ 'is-warning': source.kind !== 'official' }">{{ sourceKindLabel(source.kind) }}</span>
            <span v-if="detailPackageSize" data-test="marketplace-detail-size">{{ detailPackageSize }}</span>
          </div>
        </template>
        <template #actions>
          <BaseButton
            variant="secondary"
            class="marketplace-refresh"
            data-test="marketplace-detail-refresh"
            :title="t('plugins.common.refreshStatus')"
            :aria-label="t('plugins.common.refreshStatus')"
            :loading="catalogLoading"
            :disabled="detailLoading || actionBusy || catalogLoading"
            @click="refreshStatus"
          >
            <span class="i-ph-arrow-clockwise" aria-hidden="true"></span>
          </BaseButton>
          <BaseButton
            variant="primary"
            data-test="marketplace-detail-action"
            :disabled="actionBusy || detailLoading || catalogLoading"
            @click="startCardAction(selected)"
          >
            {{ cardActionLabel(selected) }}
          </BaseButton>
        </template>
      </PageHeader>

      <BaseCallout v-if="error" tone="warning" compact role="alert">{{ error }}</BaseCallout>
      <SectionCard>
        <div class="marketplace-detail-grid">
          <PluginPermissionReview
            :key="selected.plugin.id + selected.source.id"
            :detail="detail"
            :source="source"
            :prepared="detailPrepared"
            :is-upgrade="isUpgrade"
            :permissions="requiredPermissions"
            :purpose="pluginPurpose"
            :next-step="nextStepHint"
            :disabled="actionBusy || catalogLoading"
            :loading="detailLoading && !confirmVisible"
            :error="confirmVisible ? '' : actionError"
            @inspect="inspectPermissions"
          />
          <aside class="marketplace-facts">
            <h2>{{ t('plugins.marketplace.detail.factsTitle') }}</h2>
            <dl>
              <div>
                <dt>{{ t('plugins.marketplace.detail.factPluginId') }}</dt>
                <dd>{{ selected.plugin.id }}</dd>
              </div>
              <div v-if="detailRuntimeLabel">
                <dt>{{ t('plugins.marketplace.detail.factRuntime') }}</dt>
                <dd>{{ detailRuntimeLabel }}</dd>
              </div>
              <div v-if="detailDigestShort">
                <dt>{{ t('plugins.marketplace.detail.factDigest') }}</dt>
                <dd>
                  <button
                    type="button"
                    class="marketplace-facts__copy"
                    :title="detailDigest"
                    :aria-label="digestState === 'copied' ? t('plugins.marketplace.detail.digestCopied') : t('plugins.marketplace.detail.copyDigest')"
                    data-test="marketplace-detail-copy-digest"
                    @click="copyDigest"
                  >
                    {{ detailDigestShort }}
                    <span :class="digestState === 'copied' ? 'i-ph-check' : 'i-ph-copy'" aria-hidden="true"></span>
                  </button>
                </dd>
              </div>
            </dl>
            <ManualCopy v-if="digestState === 'error'" :text="detailDigest" />
          </aside>
        </div>
      </SectionCard>
    </template>

    <PluginMarketplaceConfirmModal :catalog="catalog" />
  </div>
</template>

<style scoped>
.plugin-marketplace-detail-page {
  max-width: min(1080px, var(--page-max-width));
  grid-template-columns: minmax(0, 1fr);
  container: package-page / inline-size;
  margin: 0 auto;
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.plugin-marketplace-detail-page :deep(.page-header) {
  margin-bottom: 0;
}

.plugin-marketplace-detail-empty-actions {
  display: flex;
  justify-content: center;
  flex-wrap: wrap;
  gap: var(--space-2);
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

.back-link:hover { color: var(--color-primary); }

.marketplace-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-3);
  font-size: var(--text-sm);
  line-height: 1.55;
  color: var(--color-text-secondary);
  overflow-wrap: anywhere;
}

.is-warning { color: var(--color-warning); }
.marketplace-refresh { min-width: var(--control-height-md); padding-inline: var(--space-2); font-size: 1.125rem; }

.marketplace-detail-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(17rem, 31%);
  align-items: start;
  gap: clamp(1.5rem, 5cqi, 4rem);
}

.marketplace-facts {
  min-width: 0;
  font-size: var(--text-sm);
  overflow-wrap: anywhere;
}

.marketplace-facts h2 {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.marketplace-facts dl {
  display: grid;
  margin: var(--space-3) 0 0;
  gap: var(--space-3);
}

.marketplace-facts dl > div {
  display: grid;
  grid-template-columns: 4.8rem minmax(0, 1fr);
  gap: var(--space-2);
  align-items: baseline;
}

.marketplace-facts dt { color: var(--color-text-secondary); }
.marketplace-facts dd { margin: 0; font-family: var(--font-mono); font-size: var(--text-xs); }
.marketplace-facts__copy {
  display: inline-flex;
  gap: var(--space-1-5);
  align-items: center;
  min-height: 2.25rem;
  max-width: 100%;
  margin-block: -0.4rem;
  padding: 0;
  background: none;
  border: 0;
  font: inherit;
  color: var(--color-primary);
  cursor: pointer;
  text-align: start;
}

.marketplace-facts__copy:hover { text-decoration: underline; text-underline-offset: 3px; }
.marketplace-facts__copy span { flex: none; font-size: 1rem; }

@container package-page (max-width: 780px) {
  .marketplace-detail-grid { grid-template-columns: minmax(0, 1fr); }
  .marketplace-facts dl > div { grid-template-columns: 5rem minmax(0, 1fr); }
}

@container package-page (max-width: 530px) {
  .marketplace-detail-header { display: grid; grid-template-columns: minmax(0, 1fr) auto; }
  .marketplace-detail-header :deep(.page-header__main) { display: contents; }
  .marketplace-detail-header :deep(.page-header__meta) { grid-column: 1 / -1; margin: 0; }
  .marketplace-detail-header :deep(.page-header__eyebrow) { grid-column: 1 / -1; }
  .marketplace-detail-header :deep(.page-header__actions) { grid-area: 2 / 2; }
}
</style>
