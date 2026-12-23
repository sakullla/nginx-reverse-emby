<script setup>
import { computed, proxyRefs } from 'vue'
import BaseButton from '../base/BaseButton.vue'
import BaseModal from '../base/BaseModal.vue'
import { describePluginPermission } from '../../utils/pluginPermissions'
import { useI18n } from '../../i18n'

const { t } = useI18n()

const props = defineProps({ catalog: { type: Object, required: true } })
const state = proxyRefs(props.catalog)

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
    size="sm"
    fit-content-on-mobile
    :close-on-click-modal="!state.actionBusy"
    show-footer
    data-test="marketplace-confirm-modal"
    @update:model-value="state.onConfirmVisible"
  >
    <div class="confirmation">
      <section v-if="state.hasPendingDetailLink" class="confirmation__status" role="status" data-test="marketplace-pending-status">
        <span class="confirmation__eyebrow">{{ t('plugins.marketplace.confirm.pendingEyebrow') }}</span>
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
      <div v-if="state.actionError" class="confirmation__error" role="alert" data-test="marketplace-action-error">
        <p>{{ state.actionError }}</p>
        <BaseButton
          v-if="!state.hasPendingDetailLink"
          variant="secondary"
          size="sm"
          data-test="marketplace-error-refresh"
          :loading="state.statusRefreshing"
          :disabled="state.statusRefreshing || state.actionBusy || state.detailLoading"
          @click="state.refreshOperationStatus"
        >
          {{ state.statusRefreshing ? t('plugins.common.refreshing') : t('plugins.common.refreshStatus') }}
        </BaseButton>
      </div>
      <div v-if="state.detailLoading" class="package-download-progress" data-test="marketplace-detail-loading" role="status">
        <strong>{{ state.downloadPhaseLabel }}</strong>
        <p>{{ state.downloadHint }}</p>
        <div class="package-download-progress__track" role="progressbar" :aria-valuetext="state.downloadPhaseLabel"><span /></div>
        <ol class="package-download-progress__steps" data-test="marketplace-download-steps">
          <li
            v-for="step in state.downloadStepStates"
            :key="step.id"
            :data-step="step.id"
            :data-step-status="step.status"
            :aria-current="step.status === 'current' ? 'step' : undefined"
            :class="{
              'is-done': step.status === 'done',
              'is-current': step.status === 'current'
            }"
          >
            {{ step.label }}
          </li>
        </ol>
        <small>{{ t('plugins.marketplace.confirm.waitedSec', { sec: state.downloadElapsedSec }) }}</small>
      </div>
      <template v-else-if="!state.hasPendingDetailLink">
        <div class="confirmation__identity">
          <strong>{{ state.pluginTitle(state.selected) }}</strong>
          <div class="confirmation__meta">
            <span
              :class="{ 'confirmation__version-diff': hasUpgradeVersionDiff }"
              :data-test="hasUpgradeVersionDiff ? 'marketplace-confirm-version-diff' : undefined"
            >{{ versionMetaLabel }}</span>
            <span>{{ sourceMetaLabel }}</span>
            <span v-if="sizeMetaLabel" class="confirmation__size">{{ sizeMetaLabel }}</span>
          </div>
        </div>
        <section
          v-if="state.isUpgrade && state.detailPrepared"
          class="confirmation__diff"
          data-test="marketplace-confirm-permission-diff"
        >
          <h4>{{ t('plugins.marketplace.confirm.permissionDiffTitle') }}</h4>
          <p v-if="!addedPermissions.length && !removedPermissions.length" class="confirmation__diff-unchanged">
            {{ t('plugins.marketplace.confirm.permissionDiffUnchanged') }}
          </p>
          <ul v-else class="permission-diff-list">
            <li
              v-for="permission in addedPermissions"
              :key="`added-${permission}`"
              class="permission-diff__item permission-diff__item--added"
              data-test="marketplace-permission-added"
            >
              <span class="permission-diff__tag">{{ t('plugins.marketplace.confirm.permissionAddedTag') }}</span>
              <div class="permission-diff__body">
                <strong>{{ describePluginPermission(permission) }}</strong>
                <code>{{ permission }}</code>
              </div>
            </li>
            <li
              v-for="permission in removedPermissions"
              :key="`removed-${permission}`"
              class="permission-diff__item permission-diff__item--removed"
              data-test="marketplace-permission-removed"
            >
              <span class="permission-diff__tag">{{ t('plugins.marketplace.confirm.permissionRemovedTag') }}</span>
              <div class="permission-diff__body">
                <strong>{{ describePluginPermission(permission) }}</strong>
                <code>{{ permission }}</code>
              </div>
            </li>
          </ul>
        </section>
        <section v-if="state.detailPrepared" class="confirmation__permissions">
          <h4>{{ state.requiredPermissions.length ? t('plugins.marketplace.confirm.requiredPermissionsTitle') : t('plugins.marketplace.confirm.noExtraPermissionsTitle') }}</h4>
          <ul v-if="state.requiredPermissions.length" class="permission-list">
            <li v-for="permission in state.requiredPermissions" :key="permission">
              <strong>{{ describePluginPermission(permission) }}</strong>
              <code>{{ permission }}</code>
            </li>
          </ul>
        </section>
        <p v-if="!state.actionError" data-test="marketplace-confirm-next">{{ state.nextStepHint }}</p>
        <p v-if="state.source.kind !== 'official'" class="confirmation__risk">{{ t('plugins.marketplace.confirm.unofficialRisk') }}</p>
      </template>
    </div>
    <template #footer>
      <div class="confirmation__actions">
        <BaseButton
          variant="secondary"
          :disabled="state.actionBusy"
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
          :disabled="state.actionBusy || state.detailLoading || state.statusRefreshing"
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
  gap: 1rem;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.6;
}

.confirmation p, .confirmation h4 {
  margin: 0;
}

.confirmation h4 {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
}

.confirmation__identity {
  display: grid;
  gap: 0.25rem;
  padding-bottom: 1rem;
  border-bottom: 1px solid var(--color-border-subtle);
}

.confirmation__identity strong {
  color: var(--color-text-primary);
  font-size: var(--text-base);
  overflow-wrap: anywhere;
}

.confirmation__identity span, .confirmation__eyebrow {
  color: var(--color-text-muted);
  font-size: var(--text-xs);
}

.confirmation__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.35rem 0.6rem;
}

.confirmation__version-diff {
  color: var(--color-warning) !important;
  font-family: var(--font-mono);
  font-weight: 600;
}

.confirmation__size {
  font-family: var(--font-mono);
}

.confirmation__diff {
  display: grid;
  gap: 0.55rem;
}

.confirmation__diff-unchanged {
  color: var(--color-text-muted);
  font-size: var(--text-xs);
}

.permission-diff-list {
  margin: 0;
  padding: 0;
  list-style: none;
  display: grid;
  gap: 0.45rem;
}

.permission-diff__item {
  display: flex;
  align-items: flex-start;
  gap: 0.5rem;
  padding: 0.55rem 0.7rem;
  border-radius: var(--radius-md);
  border: 1px solid transparent;
}

.permission-diff__item--added {
  background: color-mix(in srgb, var(--color-warning) 10%, var(--color-bg-subtle));
  border-color: color-mix(in srgb, var(--color-warning) 28%, transparent);
}

.permission-diff__item--removed {
  background: color-mix(in srgb, var(--color-success) 10%, var(--color-bg-subtle));
  border-color: color-mix(in srgb, var(--color-success) 26%, transparent);
}

.permission-diff__tag {
  flex-shrink: 0;
  padding: 0.1rem 0.4rem;
  border-radius: var(--radius-sm);
  font-size: 0.7rem;
  font-weight: 700;
  line-height: 1.5;
}

.permission-diff__item--added .permission-diff__tag {
  color: var(--color-warning);
  background: color-mix(in srgb, var(--color-warning) 16%, transparent);
}

.permission-diff__item--removed .permission-diff__tag {
  color: var(--color-success);
  background: color-mix(in srgb, var(--color-success) 16%, transparent);
}

.permission-diff__body {
  display: grid;
  gap: 0.1rem;
  min-width: 0;
}

.permission-diff__body strong {
  font-weight: 500;
  color: var(--color-text-primary);
}

.permission-diff__body code {
  font-size: var(--text-xs);
  color: var(--color-text-muted);
  overflow-wrap: anywhere;
}

.confirmation__status {
  display: grid;
  gap: 0.6rem;
  padding: 1rem;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  background: var(--color-primary-subtle);
}

.confirmation__status .btn {
  justify-self: start;
}

.confirmation__error {
  display: grid;
  gap: 0.6rem;
  padding: 0.8rem 1rem;
  color: var(--color-danger);
  background: var(--color-danger-subtle);
  border: 1px solid color-mix(in srgb, var(--color-danger) 28%, transparent);
  border-radius: var(--radius-lg);
  overflow-wrap: anywhere;
}

.confirmation__error .btn {
  justify-self: start;
  min-height: 44px;
}

.confirmation__permissions {
  display: grid;
  gap: 0.6rem;
}

.permission-list {
  margin: 0;
  padding: 0;
  list-style: none;
  display: grid;
  gap: 0.5rem;
}

.permission-list li {
  display: grid;
  gap: 0.1rem;
  padding: 0.65rem 0.8rem;
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
}

.permission-list strong {
  font-weight: 500;
  color: var(--color-text-primary);
}

.permission-list code {
  font-size: var(--text-xs);
  color: var(--color-text-muted);
  overflow-wrap: anywhere;
}

.confirmation__risk {
  color: var(--color-warning);
  font-size: var(--text-xs);
}

.confirmation__actions {
  width: 100%;
  display: flex;
  justify-content: flex-end;
  gap: 0.6rem;
}

.confirmation__actions .btn {
  min-height: 44px;
}

.package-download-progress {
  display: grid;
  gap: 0.6rem;
}

.package-download-progress strong {
  color: var(--color-text-primary);
}

.package-download-progress small {
  color: var(--color-text-muted);
}

.package-download-progress__track {
  height: 5px;
  overflow: hidden;
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
}

.package-download-progress__track span {
  display: block;
  width: 36%;
  height: 100%;
  background: var(--color-primary);
  animation: download 1.35s ease-in-out infinite;
}

.package-download-progress ol {
  display: flex;
  flex-wrap: wrap;
  gap: 0.4rem 1.5rem;
  margin: 0;
  padding-left: 1.25rem;
  color: var(--color-text-muted);
  font-size: var(--text-xs);
}

.package-download-progress .is-done {
  color: var(--color-success);
}

.package-download-progress .is-current {
  color: var(--color-primary);
  font-weight: 600;
}

@keyframes download { from { transform: translateX(-110%); } to { transform: translateX(290%); } }
@media (prefers-reduced-motion: reduce) { .package-download-progress__track span { animation: none; } }
@media (max-width: 640px) { .confirmation__actions .btn { flex: 1; } }
</style>
