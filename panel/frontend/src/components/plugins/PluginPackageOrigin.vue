<script setup>
import { useI18n } from '../../i18n'
import CopyField from '../base/CopyField.vue'
import { repositoryRowRiskLabel } from '../../utils/pluginPresentation.js'

defineProps({
  detail: { type: Object, required: true },
  source: { type: Object, required: true },
  pluginId: { type: String, default: '' }
})
const { t } = useI18n()
</script>

<template>
  <div class="package-origin">
    <dl>
      <div v-if="pluginId">
        <dt>{{ t('plugins.packageSummary.packageId') }}</dt>
        <dd>{{ pluginId }}</dd>
      </div>
      <div v-if="source.id">
        <dt>{{ t('plugins.packageSummary.verifySourceId') }}</dt>
        <dd>{{ source.id }}</dd>
      </div>
      <div>
        <dt>{{ t('plugins.packageSummary.sourceRisk') }}</dt>
        <dd>{{ repositoryRowRiskLabel(source, t) || t('plugins.common.officialSource') }}</dd>
      </div>
      <template v-if="detail.signature?.algorithm || detail.signature?.key_id">
        <div v-if="detail.signature.algorithm">
          <dt>{{ t('plugins.packageSummary.signatureAlgo') }}</dt>
          <dd>{{ detail.signature.algorithm }}</dd>
        </div>
        <div v-if="detail.signature.key_id">
          <dt>{{ t('plugins.packageSummary.signatureKeyId') }}</dt>
          <dd>{{ detail.signature.key_id }}</dd>
        </div>
      </template>
      <div v-else>
        <dt>{{ t('plugins.packageSummary.signatureAlgo') }}</dt>
        <dd>{{ t('plugins.packageSummary.signatureUnavailable') }}</dd>
      </div>
    </dl>
    <div v-if="source.signer_fingerprint">
      <strong>{{ t('plugins.packageSummary.signerFingerprint') }}</strong>
      <CopyField wrap :value="source.signer_fingerprint" :label="t('plugins.packageSummary.signerFingerprint')" />
    </div>
    <div v-if="detail.digest" data-test="package-origin-digest">
      <strong>{{ t('plugins.packageSummary.sha256') }}</strong>
      <CopyField wrap :value="detail.digest" :label="t('plugins.packageSummary.sha256')" />
    </div>
  </div>
</template>

<style scoped>
.package-origin,
.package-origin dl,
.package-origin > div {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-2);
  margin: 0;
}
.package-origin {
  gap: var(--space-3);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  overflow-wrap: break-word; word-break: normal;
}
.package-origin dl > div {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: var(--space-1) var(--space-3);
  justify-content: space-between;
}
.package-origin dt,
.package-origin dd { min-width: 0; max-width: 100%; }
.package-origin dd { margin: 0; color: var(--color-text-primary); }
.package-origin strong { color: var(--color-text-primary); font-weight: var(--font-medium); }
.package-origin :deep(.copy-field) { padding-block: var(--space-1-5); }
</style>
