<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import BaseBadge from '../../components/base/BaseBadge.vue'
import BaseButton from '../../components/base/BaseButton.vue'
import BaseCallout from '../../components/base/BaseCallout.vue'
import PluginMarketplaceConfirmModal from '../../components/plugins/PluginMarketplaceConfirmModal.vue'
import EmptyState from '../../components/base/EmptyState.vue'
import ErrorState from '../../components/base/ErrorState.vue'
import PageHeader from '../../components/base/PageHeader.vue'
import SectionCard from '../../components/base/SectionCard.vue'
import SkeletonList from '../../components/base/SkeletonList.vue'
import PluginPackageSummary from '../../components/plugins/PluginPackageSummary.vue'
import PluginRiskNotices from '../../components/plugins/PluginRiskNotices.vue'
import {
  resolveMarketplacePackage,
  useMarketplaceCatalog,
} from '../../composables/useMarketplaceCatalog'
import { describePluginPermission } from '../../utils/pluginPermissions'
import { pluginCategoryLabel, pluginVisual } from '../../utils/pluginPresentation.js'
import { copyText } from '../../utils/clipboard.js'
import { messageStore } from '../../stores/messages'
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
  preparePackageDetail,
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
const detailVisual = computed(() => pluginVisual(selected.value))
const detailCategory = computed(() => (selected.value ? pluginCategoryLabel(selected.value, t) : ''))
const digestCopied = ref(false)
let digestCopyTimer = 0

onBeforeUnmount(() => {
  if (digestCopyTimer) window.clearTimeout(digestCopyTimer)
})

async function copyDigest() {
  if (!detailDigest.value) return
  const result = await copyText(detailDigest.value)
  if (result.ok) {
    digestCopied.value = true
    if (digestCopyTimer) window.clearTimeout(digestCopyTimer)
    digestCopyTimer = window.setTimeout(() => { digestCopied.value = false }, 2000)
    messageStore.success(t('plugins.marketplace.detail.digestCopied'))
  } else {
    messageStore.error(result.error || t('plugins.common.copyFailed'))
  }
}

function inspectPermissions() {
  if (!selected.value || detailLoading.value || actionBusy.value) return
  void preparePackageDetail(selected.value)
}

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
        <template #leading>
          <span
            class="marketplace-hero__icon"
            :class="`marketplace-hero__icon--${detailVisual.tone}`"
            aria-hidden="true"
          >
            <span :class="detailVisual.icon"></span>
          </span>
        </template>
        <template #badge>
          <BaseBadge :tone="statusTone(selected)" dot>{{ installedStatus(selected) }}</BaseBadge>
          <BaseBadge v-if="detailCategory" tone="neutral" size="sm">{{ detailCategory }}</BaseBadge>
        </template>
        <template #meta>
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
        </template>
        <template #actions>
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
        </template>
      </PageHeader>

      <div class="marketplace-detail-grid">
        <div class="plugin-marketplace-detail">
          <SectionCard class="marketplace-primary" :title="t('plugins.marketplace.detail.overviewTitle')">
            <p class="marketplace-primary__purpose">{{ pluginPurpose }}</p>
            <div class="marketplace-next">
              <span class="marketplace-next__icon i-ph-arrow-circle-right" aria-hidden="true"></span>
              <div class="marketplace-next__body">
                <strong class="marketplace-next__title">{{ t('plugins.marketplace.detail.nextStepTitle') }}</strong>
                <p class="marketplace-primary__next" data-test="marketplace-next-step">{{ nextStepHint }}</p>
              </div>
            </div>
            <BaseCallout v-if="isUpgrade" tone="warning" compact class="upgrade-notice">
              {{ t('plugins.marketplace.detail.upgradeNotice') }}
            </BaseCallout>
          </SectionCard>

          <SectionCard class="permission-review" :title="t('plugins.marketplace.detail.permissionsTitle')">
            <template #actions>
              <BaseBadge
                v-if="detailPrepared"
                :tone="requiredPermissions.length ? 'warning' : 'success'"
                size="sm"
              >
                {{ requiredPermissions.length
                  ? t('plugins.marketplace.detail.permissionsCount', { count: requiredPermissions.length })
                  : t('plugins.marketplace.detail.permissionsNone') }}
              </BaseBadge>
              <BaseButton
                v-else
                variant="secondary"
                size="sm"
                data-test="marketplace-detail-inspect-permissions"
                :loading="detailLoading"
                :disabled="actionBusy || detailLoading"
                @click="inspectPermissions"
              >
                {{ detailLoading ? t('plugins.marketplace.detail.permissionsInspecting') : t('plugins.marketplace.detail.permissionsInspectBtn') }}
              </BaseButton>
            </template>
            <p v-if="!detailPrepared" class="marketplace-muted">
              {{ t('plugins.marketplace.detail.permissionsUnprepared') }}
            </p>
            <p v-else-if="!requiredPermissions.length" class="marketplace-muted">
              {{ t('plugins.marketplace.detail.permissionsNone') }}
            </p>
            <ul v-else class="permission-list">
              <li v-for="permission in requiredPermissions" :key="permission" class="permission-list__item">
                <div class="permission-list__item-main">
                  <span class="permission-list__dot" aria-hidden="true" />
                  <strong>{{ describePluginPermission(permission) }}</strong>
                </div>
                <code>{{ permission }}</code>
              </li>
            </ul>
          </SectionCard>

          <SectionCard class="marketplace-technical-card" padding="none">
            <details class="marketplace-technical">
              <summary class="marketplace-technical__summary">
                <span>{{ t('plugins.marketplace.detail.technicalSummary') }}</span>
                <span class="marketplace-technical__chevron i-ph-caret-down" aria-hidden="true"></span>
              </summary>
              <div class="marketplace-technical__body">
                <PluginRiskNotices :package-detail="detail" :source="source" />
                <PluginPackageSummary :detail="detail" :source="source" :show-identity="false" :collapsible="false" />
              </div>
            </details>
          </SectionCard>
        </div>

        <aside class="marketplace-detail-aside">
          <SectionCard class="marketplace-facts-card" :title="t('plugins.marketplace.detail.factsTitle')">
            <dl class="marketplace-facts">
              <div class="marketplace-facts__row">
                <dt>{{ t('plugins.marketplace.detail.factPluginId') }}</dt>
                <dd class="marketplace-facts__mono">{{ selected.plugin.id }}</dd>
              </div>
              <div class="marketplace-facts__row">
                <dt>{{ t('plugins.marketplace.detail.factVersion') }}</dt>
                <dd class="marketplace-facts__mono" :class="{ 'marketplace-facts__diff': detailHasVersionDiff }">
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
                <dd class="marketplace-facts__digest">
                  <span class="marketplace-facts__mono" :title="detailDigest">{{ detailDigestShort }}</span>
                  <button
                    type="button"
                    class="marketplace-facts__copy"
                    :title="t('plugins.marketplace.detail.copyDigest')"
                    :aria-label="t('plugins.marketplace.detail.copyDigest')"
                    data-test="marketplace-detail-copy-digest"
                    @click="copyDigest"
                  >
                    <span :class="digestCopied ? 'i-ph-check' : 'i-ph-copy'" aria-hidden="true"></span>
                  </button>
                </dd>
              </div>
            </dl>
          </SectionCard>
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

.back-link:hover {
  color: var(--color-primary);
}

.back-link:focus-visible {
  outline: none;
  border-radius: var(--radius-sm);
  box-shadow: var(--shadow-focus);
}

.marketplace-hero__icon {
  display: grid;
  place-items: center;
  width: 2.5rem;
  height: 2.5rem;
  flex-shrink: 0;
  border-radius: var(--radius-md);
  background: var(--gradient-accent-soft, var(--color-primary-50));
  color: var(--color-primary);
  font-size: 1.375rem;
}

.marketplace-hero__icon--warning {
  background: var(--color-warning-50, var(--color-warning-subtle));
  color: var(--color-warning-text, var(--color-warning));
}

.marketplace-hero__icon--success {
  background: var(--color-success-50, var(--color-success-subtle));
  color: var(--color-success-text, var(--color-success));
}

.marketplace-hero__icon--info {
  background: color-mix(in srgb, var(--color-info, var(--color-primary)) 12%, transparent);
  color: var(--color-info, var(--color-primary));
}

.marketplace-hero__version,
.marketplace-hero__size {
  display: inline-flex;
  align-items: center;
  padding: 0.125rem var(--space-2);
  border-radius: var(--radius-pill);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}

.page-subtitle__version-diff {
  background: var(--color-warning-50, var(--color-warning-subtle));
  color: var(--color-warning-text, var(--color-warning));
  font-weight: var(--font-semibold);
}

.marketplace-primary__source-name {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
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

.marketplace-primary__purpose {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.7;
}

.marketplace-next {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2-5);
  padding: var(--space-3) var(--space-3-5, 0.875rem);
  border-radius: var(--radius-lg);
  background: var(--color-primary-50);
}

.marketplace-next__icon {
  flex-shrink: 0;
  width: 1.25rem;
  height: 1.25rem;
  margin-top: 1px;
  color: var(--color-primary);
}

.marketplace-next__body {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.marketplace-next__title {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
}

.marketplace-primary__next {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.6;
}

.marketplace-muted {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}

.permission-list {
  display: grid;
  margin: 0;
  padding: 0;
  list-style: none;
}

.permission-list__item {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-1-5) var(--space-3);
  padding: var(--space-2-5) 0;
}

.permission-list__item + .permission-list__item {
  border-top: 1px solid var(--color-border-subtle);
}

.permission-list__item-main {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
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
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

.permission-list code {
  padding: 0.125rem var(--space-1-5);
  border-radius: var(--radius-sm);
  background: var(--color-bg-subtle);
  color: var(--color-text-tertiary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  overflow-wrap: anywhere;
}

.marketplace-technical-card {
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
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  list-style: none;
  cursor: pointer;
  user-select: none;
}

.marketplace-technical__summary::-webkit-details-marker {
  display: none;
}

.marketplace-technical__summary:hover {
  background: var(--color-bg-hover);
}

.marketplace-technical__summary:focus-visible {
  outline: none;
  box-shadow: inset var(--shadow-focus);
}

.marketplace-technical__chevron {
  flex-shrink: 0;
  width: 1rem;
  height: 1rem;
  color: var(--color-text-tertiary);
  transition: transform var(--duration-fast) var(--ease-default);
}

.marketplace-technical[open] .marketplace-technical__chevron {
  transform: rotate(180deg);
}

.marketplace-technical__body {
  display: grid;
  gap: var(--space-4);
  padding: var(--space-4) var(--space-5) var(--space-5);
  border-top: 1px solid var(--color-border-subtle);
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
  padding: var(--space-2-5) 0;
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
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  line-height: 1.6;
}

.marketplace-facts dd {
  margin: 0;
  min-width: 0;
  color: var(--color-text-primary);
  font-size: var(--text-xs);
  line-height: 1.6;
  text-align: right;
  overflow-wrap: anywhere;
}

.marketplace-facts__mono {
  font-family: var(--font-mono);
}

.marketplace-facts__diff {
  color: var(--color-warning-text, var(--color-warning));
  font-weight: var(--font-semibold);
}

.marketplace-facts__source {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  align-items: center;
  gap: var(--space-1-5);
}

.marketplace-facts__digest {
  display: inline-flex;
  align-items: center;
  justify-content: flex-end;
  gap: var(--space-1-5);
}

.marketplace-facts__copy {
  display: inline-grid;
  place-items: center;
  width: 1.5rem;
  height: 1.5rem;
  padding: 0;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-sm);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: 0.8rem;
  cursor: pointer;
  transition: color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    background var(--duration-fast) var(--ease-default);
}

.marketplace-facts__copy:hover {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
  color: var(--color-primary);
}

.marketplace-facts__copy:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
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
  .plugin-marketplace-detail-page :deep(.page-header__actions .btn) {
    flex: 1 1 auto;
  }

  .marketplace-technical__summary {
    padding: var(--space-3-5, 0.875rem) var(--space-4);
  }

  .marketplace-technical__body {
    padding: var(--space-3-5, 0.875rem) var(--space-4) var(--space-4);
  }
}
</style>
