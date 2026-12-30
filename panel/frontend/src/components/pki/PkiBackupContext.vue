<template>
  <aside class="backup-context">
    <div class="backup-context__heading">
      <span class="i-ph-shield-check-duotone" aria-hidden="true"></span>
      <h2>{{ t('infra.pki.currentTrust') }}</h2>
    </div>
    <dl>
      <div class="backup-context__domain">
        <dt>{{ t('infra.pki.domainId') }}</dt>
        <dd>
          <code>{{ overview.pki_domain_id || t('infra.pki.statTrustNotInit') }}</code>
          <CopyButton v-if="overview.pki_domain_id" :value="overview.pki_domain_id" :label="t('infra.pki.copyDomain')" />
        </dd>
      </div>
      <div>
        <dt>{{ t('infra.pki.statVersionLabel') }}</dt>
        <dd>{{ overview.security_revision ?? overview.pki_epoch ?? '—' }}</dd>
      </div>
      <div>
        <dt>{{ t('infra.pki.identityCount') }}</dt>
        <dd>{{ overview.identity_count ?? identities }}</dd>
      </div>
    </dl>
    <p>{{ t('infra.pki.backupScopeShort') }} {{ t('infra.pki.backupTip') }}</p>
    <BaseButton variant="ghost" size="sm" data-test="backup-view-trust" @click="$emit('trust')">
      {{ t('infra.pki.backupGoTrust') }}
      <span class="i-ph-arrow-right" aria-hidden="true"></span>
    </BaseButton>
  </aside>
</template>

<script setup>
import { useI18n } from '../../i18n'
import CopyButton from '../common/CopyButton.vue'
import BaseButton from '../base/BaseButton.vue'

defineProps({
  overview: { type: Object, required: true },
  identities: { type: Number, required: true }
})
defineEmits(['trust'])
const { t } = useI18n()
</script>

<style scoped>
.backup-context {
  display: grid;
  align-content: start;
  gap: var(--space-4);
  padding: var(--space-5);
  border-radius: var(--radius-xl);
  border: 1px solid var(--color-border-subtle);
  background: linear-gradient(125deg, var(--color-primary-subtle), var(--color-bg-surface) 75%);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.55;
  min-width: 0;
  overflow-wrap: anywhere;
}
.backup-context__heading,
.backup-context dd { display: flex; align-items: center; gap: var(--space-2); }
.backup-context__heading span { flex: none; font-size: 1.5rem; color: var(--color-primary); }
.backup-context h2 { margin: 0; font-size: var(--text-base); color: var(--color-text-primary); }
.backup-context dl { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--space-3); margin: 0; }
.backup-context dt { font-size: var(--text-xs); }
.backup-context dd { font-weight: var(--font-semibold); color: var(--color-text-primary); margin: 2px 0 0; }
.backup-context__domain { grid-column: 1 / -1; }
.backup-context code { min-width: 0; font-size: var(--text-sm); }
.backup-context p { border-top: 1px solid var(--color-border-subtle); padding-top: var(--space-3); margin: 0; }
.backup-context :deep(.btn) { justify-self: start; color: var(--color-primary); margin-left: calc(-1 * var(--space-2)); }
</style>
