<script setup>
import { computed, watch } from 'vue'
import { useRoute } from 'vue-router'
import BaseBadge from '../../components/base/BaseBadge.vue'
import BaseButton from '../../components/base/BaseButton.vue'
import BaseCallout from '../../components/base/BaseCallout.vue'
import PluginMarketplaceConfirmModal from '../../components/plugins/PluginMarketplaceConfirmModal.vue'
import EmptyState from '../../components/base/EmptyState.vue'
import ErrorState from '../../components/base/ErrorState.vue'
import SkeletonList from '../../components/base/SkeletonList.vue'
import PluginPackageSummary from '../../components/plugins/PluginPackageSummary.vue'
import PluginRiskNotices from '../../components/plugins/PluginRiskNotices.vue'
import {
  resolveMarketplacePackage,
  useMarketplaceCatalog,
} from '../../composables/useMarketplaceCatalog'
import { describePluginPermission } from '../../utils/pluginPermissions'
import { useI18n } from '../../i18n/index.js'

const { t } = useI18n()
const route = useRoute()
const catalog = useMarketplaceCatalog()
const {
  loading,
  error,
  actionBusy,
  detailLoading,
  catalogRefreshing,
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
  showCatalogItem,
  startCardAction,
  installedStatus,
  hasUpgradeVersionDiff,
  versionComparisonLabel,
  statusTone,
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

// Manual entry to refresh the install status shown in the header without
// leaving the page; load({ silent: true }) silently reloads the catalog
// snapshot, which also re-reads the installed summaries behind the status.
function refreshStatus() {
  if (loading.value || catalogRefreshing.value || detailLoading.value || actionBusy.value) return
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
          <RouterLink class="btn btn--secondary btn--sm" to="/plugins/marketplace">{{ t('plugins.marketplace.backToMarketplaceBtn') }}</RouterLink>
        </div>
      </template>
    </ErrorState>

    <EmptyState
      v-else-if="missing"
      :title="t('plugins.marketplace.detail.notFoundTitle')"
      :description="t('plugins.marketplace.detail.notFoundDesc')"
    >
      <template #action>
        <div class="plugin-marketplace-detail-empty-actions">
          <BaseButton variant="secondary" size="sm" @click="load">{{ t('plugins.common.retry') }}</BaseButton>
          <RouterLink class="btn btn--secondary btn--sm" to="/plugins/marketplace">{{ t('plugins.marketplace.backToMarketplaceBtn') }}</RouterLink>
        </div>
      </template>
    </EmptyState>

    <template v-else-if="selected && detail">
      <nav class="marketplace-detail-nav">
        <RouterLink to="/plugins/marketplace" class="back-link">{{ t('plugins.marketplace.backToMarketplace') }}</RouterLink>
      </nav>

      <header class="marketplace-hero-card">
        <div class="marketplace-hero__identity">
          <span class="marketplace-hero__icon" aria-hidden="true">
            <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7">
              <rect x="4" y="4" width="16" height="16" rx="5" />
              <path d="M9 8v8M15 8v8M8 12h8" />
            </svg>
          </span>
          <div class="marketplace-hero__heading">
            <div class="marketplace-hero__title-row">
              <h1 class="page-title">{{ pluginTitle(selected) }}</h1>
              <BaseBadge :tone="statusTone(selected)" dot>{{ installedStatus(selected) }}</BaseBadge>
            </div>
            <div class="marketplace-hero__meta">
              <span
                class="marketplace-hero__version"
                :class="{ 'page-subtitle__version-diff': detailHasVersionDiff }"
                :data-test="detailHasVersionDiff ? 'marketplace-detail-version-diff' : undefined"
              >{{ detailVersionLabel || selected.plugin.version }}</span>
              <BaseBadge :tone="source.kind === 'official' ? 'success' : 'warning'" size="sm">
                {{ sourceKindLabel(source.kind) }}
              </BaseBadge>
              <span
                v-if="detailSourceName"
                class="marketplace-primary__source-name"
                data-test="marketplace-detail-source-name"
              >{{ detailSourceName }}</span>
              <span
                v-if="detailPackageSize"
                class="marketplace-hero__size"
                data-test="marketplace-detail-size"
              >{{ detailPackageSize }}</span>
            </div>
          </div>
        </div>
        <div class="marketplace-hero__actions">
          <BaseButton
            variant="secondary"
            data-test="marketplace-detail-refresh"
            :loading="catalogRefreshing"
            :disabled="loading || catalogRefreshing || detailLoading || actionBusy"
            @click="refreshStatus"
          >
            {{ catalogRefreshing ? t('plugins.common.refreshing') : t('plugins.common.refreshStatus') }}
          </BaseButton>
          <BaseButton
            variant="primary"
            data-test="marketplace-detail-action"
            :loading="detailLoading"
            :disabled="actionBusy || detailLoading"
            @click="startCardAction(selected)"
          >
            {{ detailLoading ? t('plugins.common.downloading') : cardActionLabel(selected) }}
          </BaseButton>
        </div>
      </header>

      <div class="marketplace-detail-grid">
        <div class="plugin-marketplace-detail">
          <section class="marketplace-card-section marketplace-primary">
            <header class="marketplace-card-section__head">
              <h2>{{ t('plugins.marketplace.detail.overviewTitle') }}</h2>
            </header>
            <p class="marketplace-primary__purpose">{{ pluginPurpose }}</p>
            <BaseCallout
              tone="info"
              :title="t('plugins.marketplace.detail.nextStepTitle')"
            >
              <p class="marketplace-primary__next" data-test="marketplace-next-step">{{ nextStepHint }}</p>
            </BaseCallout>
            <BaseCallout v-if="isUpgrade" tone="warning" compact class="upgrade-notice">
              {{ t('plugins.marketplace.detail.upgradeNotice') }}
            </BaseCallout>
          </section>

          <section class="marketplace-card-section permission-review">
            <header class="marketplace-card-section__head">
              <h3>{{ t('plugins.marketplace.detail.permissionsTitle') }}</h3>
              <BaseBadge
                v-if="detailPrepared"
                :tone="requiredPermissions.length ? 'warning' : 'success'"
                size="sm"
              >
                {{ requiredPermissions.length
                  ? t('plugins.marketplace.detail.permissionsCount', { count: requiredPermissions.length })
                  : t('plugins.marketplace.detail.permissionsNone') }}
              </BaseBadge>
            </header>
            <BaseCallout v-if="!detailPrepared" tone="neutral" compact>
              {{ t('plugins.marketplace.detail.permissionsUnprepared') }}
            </BaseCallout>
            <BaseCallout v-else-if="!requiredPermissions.length" tone="success" compact>
              {{ t('plugins.marketplace.detail.permissionsNone') }}
            </BaseCallout>
            <ul v-else class="permission-list">
              <li v-for="permission in requiredPermissions" :key="permission" class="permission-list__item">
                <div class="permission-list__item-main">
                  <span class="permission-list__dot" aria-hidden="true" />
                  <strong>{{ describePluginPermission(permission) }}</strong>
                </div>
                <code>{{ permission }}</code>
              </li>
            </ul>
          </section>

          <section class="marketplace-card-section marketplace-technical-card">
            <details class="marketplace-technical">
              <summary class="marketplace-technical__summary">
                <span>{{ t('plugins.marketplace.detail.technicalSummary') }}</span>
                <svg class="marketplace-technical__chevron" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                  <polyline points="6 9 12 15 18 9" />
                </svg>
              </summary>
              <div class="marketplace-technical__body">
                <PluginRiskNotices :package-detail="detail" :source="source" />
                <PluginPackageSummary :detail="detail" :source="source" :show-identity="false" :collapsible="false" />
              </div>
            </details>
          </section>
        </div>

        <aside class="marketplace-detail-aside">
          <section class="marketplace-card-section marketplace-facts-card">
            <header class="marketplace-card-section__head">
              <h2>{{ t('plugins.marketplace.detail.factsTitle') }}</h2>
            </header>
            <dl class="marketplace-facts">
              <div class="marketplace-facts__row">
                <dt>{{ t('plugins.marketplace.detail.factPluginId') }}</dt>
                <dd class="marketplace-facts__mono">{{ selected.plugin.id }}</dd>
              </div>
              <div class="marketplace-facts__row">
                <dt>{{ t('plugins.marketplace.detail.factVersion') }}</dt>
                <dd class="marketplace-facts__mono" :class="{ 'page-subtitle__version-diff': detailHasVersionDiff }">
                  {{ detailVersionLabel || selected.plugin.version }}
                </dd>
              </div>
              <div class="marketplace-facts__row">
                <dt>{{ t('plugins.marketplace.detail.factStatus') }}</dt>
                <dd>
                  <BaseBadge :tone="statusTone(selected)" size="sm" dot>{{ installedStatus(selected) }}</BaseBadge>
                </dd>
              </div>
              <div class="marketplace-facts__row">
                <dt>{{ t('plugins.marketplace.detail.factSource') }}</dt>
                <dd class="marketplace-facts__source">
                  <BaseBadge :tone="source.kind === 'official' ? 'success' : 'warning'" size="sm">
                    {{ sourceKindLabel(source.kind) }}
                  </BaseBadge>
                  <span v-if="detailSourceName">{{ detailSourceName }}</span>
                </dd>
              </div>
              <div v-if="detailRuntimeLabel" class="marketplace-facts__row">
                <dt>{{ t('plugins.marketplace.detail.factRuntime') }}</dt>
                <dd class="marketplace-facts__mono">{{ detailRuntimeLabel }}</dd>
              </div>
              <div v-if="detailPackageSize" class="marketplace-facts__row">
                <dt>{{ t('plugins.marketplace.detail.factSize') }}</dt>
                <dd class="marketplace-facts__mono">{{ detailPackageSize }}</dd>
              </div>
              <div v-if="detailDigestShort" class="marketplace-facts__row">
                <dt>{{ t('plugins.marketplace.detail.factDigest') }}</dt>
                <dd class="marketplace-facts__mono" :title="detailDigest">{{ detailDigestShort }}</dd>
              </div>
            </dl>
          </section>
        </aside>
      </div>
    </template>

    <PluginMarketplaceConfirmModal :catalog="catalog" />
  </div>
</template>

<style scoped>
.plugin-marketplace-detail-page {
  max-width: var(--page-max-width);
  margin: 0 auto;
  display: grid;
  gap: var(--space-4);
}

.plugin-marketplace-detail-empty-actions {
  display: flex;
  justify-content: center;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.marketplace-detail-nav {
  display: flex;
  align-items: center;
}

.back-link {
  display: inline-flex;
  align-items: center;
  gap: 0.3rem;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  text-decoration: none;
  transition: color var(--duration-fast) var(--ease-default);
}

.back-link:hover {
  color: var(--color-primary);
}

.marketplace-hero-card {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-4);
  padding: var(--space-5);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-2xl);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-xs);
}

.marketplace-hero__identity {
  display: flex;
  align-items: flex-start;
  gap: var(--space-3-5, 0.875rem);
  flex: 1 1 20rem;
  min-width: 0;
}

.marketplace-hero__icon {
  display: grid;
  place-items: center;
  width: 52px;
  height: 52px;
  flex-shrink: 0;
  border-radius: var(--radius-xl);
  border: 1px solid color-mix(in srgb, var(--color-primary) 22%, transparent);
  background: var(--color-primary-subtle);
  color: var(--color-primary);
}

.marketplace-hero__heading {
  display: grid;
  gap: 0.45rem;
  min-width: 0;
}

.marketplace-hero__title-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.55rem;
}

.marketplace-hero__title-row .page-title {
  margin: 0;
  line-height: 1.25;
}

.marketplace-hero__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.4rem 0.6rem;
  min-width: 0;
}

.marketplace-hero__version {
  display: inline-flex;
  align-items: center;
  padding: 0.14rem 0.5rem;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.page-subtitle__version-diff {
  border-color: color-mix(in srgb, var(--color-warning) 35%, transparent);
  background: var(--color-warning-50, var(--color-warning-subtle));
  color: var(--color-warning);
  font-family: var(--font-mono);
  font-weight: 600;
}

.marketplace-primary__source-name {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.marketplace-hero__size {
  padding: 0.14rem 0.5rem;
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  color: var(--color-text-muted);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}

.marketplace-hero__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  flex-shrink: 0;
}

.marketplace-detail-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.55fr) minmax(18rem, 1fr);
  gap: var(--space-5);
  align-items: start;
}

.plugin-marketplace-detail {
  min-width: 0;
  display: grid;
  align-content: start;
  gap: var(--space-4);
}

.marketplace-detail-aside {
  min-width: 0;
  position: sticky;
  top: var(--space-4);
}

.marketplace-card-section {
  display: grid;
  gap: var(--space-3);
  padding: var(--space-5);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-2xl);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-xs);
}

.marketplace-card-section__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.marketplace-card-section__head h2,
.marketplace-card-section__head h3 {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  letter-spacing: -0.01em;
}

.marketplace-primary__purpose {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.7;
}

.marketplace-primary__next {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  line-height: 1.6;
}

.permission-list {
  display: grid;
  gap: var(--space-2);
  margin: 0;
  padding: 0;
  list-style: none;
}

.permission-list__item {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.45rem 0.75rem;
  padding: 0.7rem 0.85rem;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.permission-list__item-main {
  display: inline-flex;
  align-items: center;
  gap: 0.5rem;
  min-width: 0;
}

.permission-list__dot {
  width: 7px;
  height: 7px;
  border-radius: var(--radius-full);
  background: var(--color-warning);
  flex-shrink: 0;
}

.permission-list__item strong {
  font-weight: var(--font-medium);
  font-size: var(--text-sm);
  color: var(--color-text-primary);
}

.permission-list code {
  padding: 0.14rem 0.45rem;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-sm);
  background: var(--color-bg-surface);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  color: var(--color-text-muted);
  overflow-wrap: anywhere;
}

.marketplace-technical-card {
  padding: 0;
  overflow: hidden;
}

.marketplace-technical {
  margin: 0;
}

.marketplace-technical__summary {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-4) var(--space-5);
  cursor: pointer;
  list-style: none;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  user-select: none;
}

.marketplace-technical__summary::-webkit-details-marker {
  display: none;
}

.marketplace-technical__summary:hover {
  background: var(--color-bg-hover);
}

.marketplace-technical__chevron {
  flex-shrink: 0;
  color: var(--color-text-muted);
  transition: transform var(--duration-fast) var(--ease-default);
}

.marketplace-technical[open] .marketplace-technical__chevron {
  transform: rotate(180deg);
}

.marketplace-technical__body {
  display: grid;
  gap: var(--space-4);
  padding: 0 var(--space-5) var(--space-5);
  border-top: 1px solid var(--color-border-subtle);
  padding-top: var(--space-4);
}

.marketplace-facts {
  display: grid;
  margin: 0;
}

.marketplace-facts__row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
  padding: 0.65rem 0;
  border-bottom: 1px solid var(--color-border-subtle);
}

.marketplace-facts__row:first-child {
  padding-top: 0;
}

.marketplace-facts__row:last-child {
  padding-bottom: 0;
  border-bottom: none;
}

.marketplace-facts dt {
  flex-shrink: 0;
  color: var(--color-text-muted);
  font-size: var(--text-xs);
  line-height: 1.6;
}

.marketplace-facts dd {
  margin: 0;
  min-width: 0;
  text-align: right;
  color: var(--color-text-primary);
  font-size: var(--text-xs);
  line-height: 1.6;
  overflow-wrap: anywhere;
}

.marketplace-facts__mono {
  font-family: var(--font-mono);
}

.marketplace-facts__source {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  align-items: center;
  gap: 0.35rem;
}

@media (max-width: 900px) {
  .marketplace-detail-grid {
    grid-template-columns: 1fr;
  }

  .marketplace-detail-aside {
    position: static;
  }
}

@media (max-width: 640px) {
  .marketplace-hero-card {
    padding: var(--space-4);
  }

  .marketplace-hero__actions {
    width: 100%;
  }

  .marketplace-hero__actions :deep(.btn) {
    flex: 1 1 auto;
    min-height: 44px;
  }

  .marketplace-card-section {
    padding: var(--space-4);
  }

  .marketplace-technical-card {
    padding: 0;
  }

  .marketplace-technical__summary {
    padding: var(--space-3-5, 0.875rem) var(--space-4);
  }

  .marketplace-technical__body {
    padding: var(--space-3-5, 0.875rem) var(--space-4) var(--space-4);
  }
}
</style>
