<script setup>
import { computed, nextTick, ref, useId } from 'vue'
import { packagePermissionChanges } from '../../utils/pluginPermissions.js'
import BaseCallout from '../base/BaseCallout.vue'
import { useI18n } from '../../i18n'
import BaseButton from '../base/BaseButton.vue'
import PluginRequirements from './PluginRequirements.vue'
import PluginPackageSummary from './PluginPackageSummary.vue'
import PluginPermissionList from './PluginPermissionList.vue'
import PluginRiskNotices from './PluginRiskNotices.vue'

const { t } = useI18n()
const props = defineProps({
  detail: { type: Object, required: true },
  source: { type: Object, required: true },
  prepared: { type: Boolean, default: false },
  permissions: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false },
  disabled: { type: Boolean, default: false },
  error: { type: String, default: '' },
  purpose: { type: String, default: '' },
  isUpgrade: { type: Boolean, default: false },
  inModal: { type: Boolean, default: false }
})
defineEmits(['inspect'])

const technical = ref(null)
const technicalId = useId()
const changes = computed(() => props.isUpgrade && props.prepared ? packagePermissionChanges(props.detail) : null)

async function reviewChanges() {
  if (!technical.value) return
  technical.value.open = true
  await nextTick()
  const target = technical.value?.querySelector('.package-summary__changes')
  target?.focus({ preventScroll: true })
  target?.scrollIntoView?.({ block: 'center' })
}
</script>

<template>
  <div class="package-review" :class="{ 'package-review--page': !inModal }">
    <div v-if="purpose || isUpgrade" class="package-review__intro">
      <p v-if="purpose" class="package-review__description">{{ purpose }}</p>
      <p v-if="isUpgrade" class="package-review__update" data-test="marketplace-upgrade-notice">
        <span class="i-ph-arrow-circle-up" aria-hidden="true"></span>
        {{ t('plugins.marketplace.detail.upgradeNotice') }}
      </p>
    </div>
    <PluginRequirements :detail="detail" />
    <section class="permission-review" :aria-busy="loading">
      <div class="permission-review__head">
        <component :is="inModal ? 'h3' : 'h2'" class="permission-review__title">
          <span class="i-ph-shield-check" aria-hidden="true"></span>
          {{ prepared && permissions.length
            ? t('plugins.packageSummary.permissionCount', { count: permissions.length })
            : t('plugins.marketplace.detail.permissionsTitle') }}
        </component>
        <BaseButton
          v-if="!prepared"
          variant="secondary"
          size="sm"
          :data-test="inModal ? 'marketplace-inspect-permissions' : 'marketplace-detail-inspect-permissions'"
          :loading="loading"
          :disabled="disabled || loading"
          @click="$emit('inspect')"
        >
          {{ loading ? t('plugins.marketplace.detail.permissionsInspecting') : t('plugins.marketplace.detail.permissionsInspectBtn') }}
        </BaseButton>
      </div>
      <BaseCallout v-if="error" tone="danger" live compact>{{ error }}</BaseCallout>
      <p v-else-if="!prepared">{{ t('plugins.marketplace.detail.permissionsUnprepared') }}</p>
      <p v-else-if="!permissions.length">{{ t('plugins.marketplace.detail.permissionsNone') }}</p>
      <PluginPermissionList v-else :permissions="permissions" />
      <div v-if="isUpgrade && prepared && !error" class="permission-review__comparison">
        <p v-if="!changes">{{ t('plugins.packageSummary.permissionDiffUnavailable') }}</p>
        <p v-else-if="!changes.added.length && !changes.removed.length">{{ t('plugins.marketplace.confirm.permissionDiffUnchanged') }}</p>
        <button
          v-else
          type="button"
          :aria-controls="technicalId"
          data-test="marketplace-permission-compare"
          @click="reviewChanges"
        >
          {{ t('plugins.packageSummary.compareChanges', { added: changes.added.length, removed: changes.removed.length }) }}
          <span class="i-ph-arrow-down" aria-hidden="true"></span>
        </button>
      </div>
    </section>
    <details :id="technicalId" ref="technical" class="marketplace-technical">
      <summary>
        {{ t('plugins.marketplace.detail.technicalSummary') }}
        <span class="i-ph-caret-down" aria-hidden="true"></span>
      </summary>
      <div class="marketplace-technical__body">
        <PluginRiskNotices :package-detail="detail" :source="source" />
        <PluginPackageSummary :detail="detail" :source="source" />
      </div>
    </details>
  </div>
</template>

<style scoped>
.package-review,
.permission-review,
.package-review__intro,
.marketplace-technical__body {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  align-content: start;
  min-width: 0;
  gap: var(--space-2);
}

.package-review {
  gap: var(--space-5);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.6;
  overflow-wrap: break-word; word-break: normal;
}

.package-review__description {
  color: var(--color-text-primary);
  white-space: pre-line;
  font-size: var(--text-base);
}

.package-review p,
.package-review .permission-review__title {
  margin: 0;
}

.package-review--page {
  background: var(--color-bg-surface);
  padding: clamp(var(--space-4), 2.25cqi, var(--space-6));
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  box-shadow: none;
}

.package-review__update {
  display: flex;
  min-width: 0;
  gap: var(--space-1-5);
  color: var(--color-primary);
  overflow-wrap: anywhere;
}
.package-review__update span { flex: none; margin-top: 0.25em; }
.permission-review {
  background: var(--color-bg-subtle);
  border-radius: var(--radius-md);
  padding: var(--space-3);
}
.permission-review__comparison {
  padding-top: var(--space-2);
  border-top: 1px solid var(--color-border-subtle);
}
.permission-review__comparison button {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  background: none;
  border: none;
  padding: var(--space-1) 0;
  min-height: 2rem;
  color: var(--color-primary);
  cursor: pointer;
  font: inherit;
  font-weight: var(--font-medium);
  text-align: start;
}
.permission-review__comparison button:hover { text-decoration: underline; }
.permission-review__comparison button span { flex: none; }

.permission-review__head,
.marketplace-technical summary {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  color: var(--color-text-primary);
}

.permission-review__head { flex-wrap: wrap; }
.permission-review__head .permission-review__title {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  font-weight: var(--font-semibold);
  font-size: var(--text-sm);
}
.permission-review__head .permission-review__title span { font-size: 1.125rem; color: var(--color-primary); }

.marketplace-technical {
  border-top: 1px solid var(--color-border-subtle);
  scroll-margin-block: 6rem;
}

.marketplace-technical summary {
  padding: var(--space-3) 0;
  margin-bottom: calc(-1 * var(--space-2));
  font-weight: var(--font-medium);
  cursor: pointer;
  list-style: none;
}

.marketplace-technical summary::-webkit-details-marker { display: none; }
.marketplace-technical summary:hover { color: var(--color-primary); }
.marketplace-technical[open] summary span { transform: rotate(180deg); }
.marketplace-technical__body { gap: var(--space-5); padding-top: var(--space-4); }
</style>
