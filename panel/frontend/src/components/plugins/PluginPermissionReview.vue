<script setup>
import { useI18n } from '../../i18n'
import BaseButton from '../base/BaseButton.vue'
import PluginPackageSummary from './PluginPackageSummary.vue'
import PluginPermissionList from './PluginPermissionList.vue'
import PluginRiskNotices from './PluginRiskNotices.vue'

const { t } = useI18n()
defineProps({
  detail: { type: Object, required: true },
  source: { type: Object, required: true },
  prepared: { type: Boolean, default: false },
  permissions: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false },
  disabled: { type: Boolean, default: false },
  error: { type: String, default: '' },
  purpose: { type: String, default: '' },
  nextStep: { type: String, default: '' },
  isUpgrade: { type: Boolean, default: false },
  inModal: { type: Boolean, default: false }
})
defineEmits(['inspect'])
</script>

<template>
  <div class="package-review">
    <div v-if="purpose || nextStep || isUpgrade" class="package-review__intro">
      <p v-if="purpose" class="package-review__description">{{ purpose }}</p>
      <p :data-test="inModal ? 'marketplace-inspect-next' : 'marketplace-next-step'">
        {{ nextStep }}
        <span v-if="isUpgrade">{{ t('plugins.marketplace.detail.upgradeNotice') }}</span>
      </p>
    </div>
    <section class="permission-review" :aria-busy="loading">
      <div class="permission-review__head">
        <h3>{{ t('plugins.marketplace.detail.permissionsTitle') }}</h3>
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
      <p v-if="error" role="alert">{{ error }}</p>
      <p v-else-if="!prepared">{{ t('plugins.marketplace.detail.permissionsUnprepared') }}</p>
      <p v-else-if="!permissions.length">{{ t('plugins.marketplace.detail.permissionsNone') }}</p>
      <PluginPermissionList v-else :permissions="permissions" />
    </section>
    <details class="marketplace-technical">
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
  overflow-wrap: anywhere;
}

.package-review__description {
  color: var(--color-text-primary);
  white-space: pre-line;
  font-size: var(--text-base);
}

.package-review p,
.package-review h3 {
  margin: 0;
}

.package-review [role="alert"] { color: var(--color-danger); }

.permission-review__head,
.marketplace-technical summary {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  color: var(--color-text-primary);
}

.permission-review__head { flex-wrap: wrap; }
.permission-review__head h3 { font-weight: var(--font-semibold); font-size: var(--text-sm); }

.marketplace-technical {
  border-top: 1px solid var(--color-border-subtle);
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
