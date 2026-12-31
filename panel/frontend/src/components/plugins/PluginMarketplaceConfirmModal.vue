<script setup>
import { computed, proxyRefs, ref } from 'vue'
import { packagePermissionChanges } from '../../utils/pluginPermissions.js'
import BaseCallout from '../base/BaseCallout.vue'
import PluginMark from './PluginMark.vue'
import PluginImpact from './PluginImpact.vue'
import PluginRequirements from './PluginRequirements.vue'
import PluginPackageOrigin from './PluginPackageOrigin.vue'
import BaseButton from '../base/BaseButton.vue'
import BaseModal from '../base/BaseModal.vue'
import PluginPermissionList from './PluginPermissionList.vue'
import { useI18n } from '../../i18n'

const { t } = useI18n()

const props = defineProps({ catalog: { type: Object, required: true } })
const state = proxyRefs(props.catalog)
const impactReview = ref(null)

const hasUpgradeVersionDiff = computed(() => (
  state.isUpgrade
  && Boolean(state.selectedInstalledVersion)
  && Boolean(state.selected?.plugin?.version)
  && state.selectedInstalledVersion !== state.selected?.plugin?.version
))

const versionMetaLabel = computed(() => {
  const target = state.formatVersionTag(state.selected?.plugin?.version)
  if (hasUpgradeVersionDiff.value) {
    return `${state.formatVersionTag(state.selectedInstalledVersion)} → ${target}`
  }
  return target
})

const sourceMetaLabel = computed(() => {
  const kindLabel = state.sourceKindLabel(state.source.kind)
  const name = state.sourceName(state.source)
  return name ? `${name} · ${kindLabel}` : kindLabel
})

const sizeMetaLabel = computed(() => state.packageSizeLabel(state.selected))

const addedPermissions = computed(() => state.permissionDiff?.added || [])
const removedPermissions = computed(() => state.permissionDiff?.removed || [])

const hasPermissionComparison = computed(() => state.isUpgrade && state.detailPrepared
  && Boolean(packagePermissionChanges(state.detail)))

const otherPermissions = computed(() => hasPermissionComparison.value
  ? state.requiredPermissions.filter(permission => !addedPermissions.value.includes(permission))
  : state.requiredPermissions
)

const submissionStatus = computed(() => {
  if (state.submissionPhase === 'checking') return t('plugins.marketplace.confirm.checkingStatus')
  if (state.submissionPhase === 'verifying') return t('plugins.marketplace.confirm.checkingResult')
  if (state.submissionPhase === 'submitting') return t('plugins.common.submitting')
  return ''
})

const modalTitle = computed(() => {
  if (state.hasPendingDetailLink) return t('plugins.marketplace.confirm.titlePending')
  if (state.alreadyInstalled) return t('plugins.marketplace.confirm.titleInstalled')
  return state.isUpgrade ? t('plugins.marketplace.confirm.titleUpgrade') : t('plugins.marketplace.confirm.titleInstall')
})

const modalSubtitle = computed(() => (
  state.hasPendingDetailLink ? state.pluginTitle(state.selected) : ''
))

const submitLabel = computed(() => {
  if (state.actionBusy) return t('plugins.common.submitting')
  if (state.detailLoading) return t('plugins.common.downloading')
  if (state.statusRefreshing) return t('plugins.common.refreshing')
  if (state.alreadyInstalled) return t('plugins.marketplace.confirm.openPlugin')
  if (!state.detailPrepared) return t('plugins.marketplace.confirm.retryDownload')
  if (state.actionError) {
    return state.isUpgrade ? t('plugins.marketplace.confirm.retryUpgrade') : t('plugins.marketplace.confirm.retryInstall')
  }
  return state.isUpgrade ? t('plugins.marketplace.confirm.confirmUpgrade') : t('plugins.marketplace.confirm.confirmInstall')
})
</script>

<template>
  <BaseModal
    :model-value="state.confirmVisible"
    :title="modalTitle"
    :subtitle="modalSubtitle"
    size="md"
    fit-content-on-mobile
    :prevent-close="state.submissionLocked"
    show-footer
    data-test="marketplace-confirm-modal"
    @update:model-value="state.onConfirmVisible"
  >
    <div class="confirmation">
      <section v-if="state.hasPendingDetailLink" class="confirmation__status" role="status" data-test="marketplace-pending-status">
        <h4>{{ t('plugins.marketplace.confirm.pendingHeading', { label: state.pendingOperationLabel }) }}</h4>
        <p>{{ t('plugins.marketplace.confirm.pendingDesc') }}</p>
        <BaseButton
          variant="secondary"
          data-test="marketplace-pending-refresh"
          :loading="state.statusRefreshing"
          :disabled="state.statusRefreshing || state.actionBusy"
          @click="state.refreshOperationStatus"
        >
          {{ state.statusRefreshing ? t('plugins.common.refreshing') : t('plugins.common.refreshStatus') }}
        </BaseButton>
      </section>
      <BaseCallout v-if="state.actionError" tone="danger" live data-test="marketplace-action-error">
        <p>{{ state.actionError }}</p>
        <template v-if="!state.hasPendingDetailLink" #actions>
          <BaseButton
            variant="secondary"
            size="sm"
            data-test="marketplace-error-refresh"
            :loading="state.statusRefreshing"
            :disabled="state.statusRefreshing || state.actionBusy || state.detailLoading"
            @click="state.refreshOperationStatus"
          >
            {{ state.statusRefreshing ? t('plugins.common.refreshing') : t('plugins.common.refreshStatus') }}
          </BaseButton>
        </template>
      </BaseCallout>
      <div v-if="state.detailLoading" class="confirmation__progress" data-test="marketplace-detail-loading">
        <div class="confirmation__meta">
          <strong role="status">{{ state.downloadLabel }}</strong>
          <small>{{ t('plugins.marketplace.confirm.waitedSec', { sec: state.downloadElapsedSec }) }}</small>
        </div>
        <div class="confirmation__track" role="progressbar" :aria-label="state.downloadLabel" />
        <p>{{ t('plugins.marketplace.catalog.hintCustom') }}</p>
      </div>
      <template v-else-if="!state.hasPendingDetailLink">
        <div class="confirmation__identity">
          <PluginMark :item="state.selected" />
          <div>
            <strong>{{ state.pluginTitle(state.selected) }}</strong>
            <div class="confirmation__meta">
              <span
                class="confirmation__version"
                :class="{ 'confirmation__version-diff': hasUpgradeVersionDiff }"
                :data-test="hasUpgradeVersionDiff ? 'marketplace-confirm-version-diff' : undefined"
              >{{ versionMetaLabel }}</span>
              <span>{{ sourceMetaLabel }}</span>
              <span v-if="sizeMetaLabel" class="confirmation__size">{{ sizeMetaLabel }}</span>
            </div>
          </div>
        </div>
        <PluginRequirements v-if="state.detail" :detail="state.detail" />
        <PluginImpact
          v-if="state.confirmVisible && state.isUpgrade && state.selected?.plugin?.id"
          :plugin-id="state.selected.plugin.id"
          ref="impactReview"
        />
        <details v-if="state.detailPrepared" class="confirmation__origin" data-test="marketplace-confirm-origin">
          <summary>{{ t('plugins.packageSummary.verificationDetails') }}</summary>
          <PluginPackageOrigin :detail="state.detail" :source="state.source" :plugin-id="state.selected.plugin.id" />
        </details>
        <section
          v-if="hasPermissionComparison"
          class="confirmation__diff"
          :aria-label="t('plugins.marketplace.confirm.permissionDiffTitle')"
          data-test="marketplace-confirm-permission-diff"
        >
          <p v-if="!addedPermissions.length && !removedPermissions.length" class="confirmation__diff-unchanged">
            {{ t('plugins.marketplace.confirm.permissionDiffUnchanged') }}
          </p>
          <PluginPermissionList v-if="addedPermissions.length" :permissions="addedPermissions" change="added" />
          <PluginPermissionList v-if="removedPermissions.length" :permissions="removedPermissions" change="removed" />
        </section>
        <details
          v-if="hasPermissionComparison && otherPermissions.length"
          class="confirmation__retained"
          data-test="marketplace-retained-permissions"
        >
          <summary>{{ t('plugins.marketplace.confirm.retainedPermissions', { count: otherPermissions.length }) }}</summary>
          <PluginPermissionList :permissions="otherPermissions" />
        </details>
        <section v-else-if="state.detailPrepared && !hasPermissionComparison" class="confirmation__permissions">
          <p v-if="state.isUpgrade">{{ t('plugins.packageSummary.permissionDiffUnavailable') }}</p>
          <h4>{{ otherPermissions.length ? t('plugins.marketplace.confirm.requiredPermissionsTitle') : t('plugins.marketplace.confirm.noExtraPermissionsTitle') }}</h4>
          <PluginPermissionList v-if="otherPermissions.length" :permissions="otherPermissions" />
        </section>
        <BaseCallout v-if="state.detailPrepared && state.source.kind !== 'official'" tone="warning" compact>
          {{ t('plugins.marketplace.confirm.unofficialRisk') }}
        </BaseCallout>
        <p v-if="submissionStatus" role="status" data-test="marketplace-submission-status">{{ submissionStatus }}</p>
        <BaseCallout v-else-if="state.reviewChanged && !state.actionError" tone="warning" live>
          {{ t('plugins.marketplace.confirm.reviewChanged') }}
        </BaseCallout>
        <p v-else-if="!state.actionError && (state.detailPrepared || state.alreadyInstalled)" data-test="marketplace-confirm-next">{{ state.nextStepHint }}</p>
      </template>
    </div>
    <template #footer>
      <div class="confirmation__actions">
        <BaseButton
          variant="secondary"
          :disabled="state.submissionLocked"
          @click="state.cancelConfirm"
        >
          {{ state.hasPendingDetailLink ? t('plugins.common.close') : t('plugins.common.cancel') }}
        </BaseButton>
        <RouterLink
          v-if="state.hasPendingDetailLink"
          class="btn btn--primary"
          :to="state.selectedDetailPath"
          data-test="marketplace-pending-detail"
        >
          {{ t('plugins.marketplace.confirm.viewProgress') }}
        </RouterLink>
        <BaseButton
          v-else
          variant="primary"
          data-test="marketplace-confirm-submit"
          :loading="state.actionBusy || state.detailLoading || state.statusRefreshing"
          :disabled="impactReview?.loading || state.actionBusy || state.detailLoading || state.statusRefreshing"
          @click="state.applyPackage"
        >
          {{ submitLabel }}
        </BaseButton>
      </div>
    </template>
  </BaseModal>
</template>

<style scoped>
.confirmation {
  display: grid;
  gap: var(--space-4);
  grid-template-columns: minmax(0, 1fr);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.55;
  overflow-wrap: break-word; word-break: normal;
}

.confirmation p,
.confirmation h4 {
  margin: 0;
}

.confirmation section,
.confirmation__progress {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  min-width: 0;
  gap: 0.55rem;
}

.confirmation__meta,
.confirmation__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  min-width: 0;
  gap: 0.4rem 0.8rem;
}
.confirmation__meta > * { min-width: 0; max-width: 100%; }

.confirmation__actions {
  justify-content: flex-end;
}

.confirmation__identity {
  display: grid;
  grid-template-columns: 2.75rem minmax(0, 1fr);
  align-items: center;
  gap: var(--space-3);
}
.confirmation__identity .plugin-mark { height: 2.75rem; }
.confirmation__origin {
  border-block: 1px solid var(--color-border-subtle);
}
.confirmation__origin[open] { padding-bottom: var(--space-3); }
.confirmation__origin summary,
.confirmation__retained summary {
  color: var(--color-text-primary);
  cursor: pointer;
  padding-block: var(--space-2);
}

.confirmation__origin summary:hover,
.confirmation__retained summary:hover {
  color: var(--color-primary);
}

.confirmation__origin[open] summary,
.confirmation__retained[open] summary {
  margin-bottom: var(--space-2);
}

.confirmation__meta {
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
}

.confirmation strong,
.confirmation h4 {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
}

.confirmation__identity strong {
  display: block;
  margin-bottom: 0.25rem;
  font-size: var(--text-base);
}

.confirmation__version { font-family: var(--font-mono); font-weight: var(--font-medium); }
.confirmation__version-diff { color: var(--color-warning-text); }
.confirmation__status {
  padding: var(--space-4);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
}

.confirmation .btn {
  justify-self: start;
}

.confirmation__progress small {
  margin-inline-start: auto;
  font-size: var(--text-xs);
}

.confirmation__track {
  height: 4px;
  background: var(--color-border-subtle);
  overflow: hidden;
  border-radius: 2px;
}

.confirmation__track::before {
  content: '';
  display: block;
  height: 100%;
  width: 36%;
  background: var(--color-primary);
  border-radius: inherit;
  animation: progress 1.6s ease-in-out infinite alternate;
}

@keyframes progress {
  to { transform: translateX(178%); }
}

@media (prefers-reduced-motion: reduce) {
  .confirmation__track::before {
    width: 100%;
    opacity: 0.55;
    animation: none;
  }
}
</style>
