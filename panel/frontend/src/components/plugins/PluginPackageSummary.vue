<script setup>
import { repositoryRowRiskLabel } from '../../utils/pluginPresentation.js'
import PluginPermissionList from './PluginPermissionList.vue'
import { useI18n } from '../../i18n'

const { t } = useI18n()

defineProps({
  detail: { type: Object, required: true },
  source: { type: Object, default: () => ({}) }
})

function bytes(value) {
  if (value == null || !Number.isFinite(Number(value))) return '—'
  const size = Number(value)
  if (size >= 1024 ** 3) return `${(size / 1024 ** 3).toFixed(1)} GiB`
  if (size >= 1024 ** 2) return `${(size / 1024 ** 2).toFixed(1)} MiB`
  if (size >= 1024) return `${(size / 1024).toFixed(1)} KiB`
  return `${size} B`
}

function artifactLabel(artifact) {
  const os = artifact.goos || artifact.os
  const arch = artifact.goarch || artifact.arch
  if (os && arch) return `${os}/${arch}`
  return t('plugins.packageSummary.artifactUniversal')
}
</script>

<template>
  <section class="package-summary" :aria-label="t('plugins.packageSummary.aria')">
    <div class="package-summary__digest">
      <span>{{ t('plugins.packageSummary.sha256') }}</span>
      <code>{{ detail.digest || '—' }}</code>
    </div>

    <div class="package-summary__groups">
      <section class="package-summary__group">
        <h3>{{ t('plugins.packageSummary.runtimeTitle') }}</h3>
        <dl class="package-summary__facts">
          <div><dt>{{ t('plugins.packageSummary.runtime') }}</dt><dd>{{ detail.runtime?.kind || '—' }}</dd></div>
          <div><dt>{{ t('plugins.packageSummary.abi') }}</dt><dd>{{ detail.runtime?.abi || '—' }}</dd></div>
          <div><dt>{{ t('plugins.packageSummary.hostScope') }}</dt><dd>{{ detail.runtime?.host_scope || '—' }}</dd></div>
          <div><dt>{{ t('plugins.packageSummary.compatibility') }}</dt><dd>host {{ detail.manifest?.compatibility?.host || '—' }} / agent {{ detail.manifest?.compatibility?.agent || '—' }}</dd></div>
        </dl>
      </section>

      <section class="package-summary__group">
        <h3>{{ t('plugins.packageSummary.signatureTitle') }}</h3>
        <dl class="package-summary__facts">
          <div><dt>{{ t('plugins.packageSummary.sourceRisk') }}</dt><dd>{{ repositoryRowRiskLabel(source, t) || t('plugins.common.officialSource') }}</dd></div>
          <div><dt>{{ t('plugins.packageSummary.signatureAlgo') }}</dt><dd>{{ detail.signature?.algorithm || '—' }}</dd></div>
          <div><dt>{{ t('plugins.packageSummary.signatureKeyId') }}</dt><dd>{{ detail.signature?.key_id || '—' }}</dd></div>
          <div v-if="source.signer_fingerprint"><dt>{{ t('plugins.packageSummary.signerFingerprint') }}</dt><dd>{{ source.signer_fingerprint }}</dd></div>
        </dl>
      </section>

      <section v-if="!detail.catalog_only && (detail.resource_budget || detail.failure_policy)" class="package-summary__group">
        <h3>{{ t('plugins.packageSummary.budgetTitle') }}</h3>
        <dl class="package-summary__facts">
          <div><dt>{{ t('plugins.packageSummary.timeoutBudget') }}</dt><dd>{{ detail.resource_budget?.timeout_ms != null ? `${detail.resource_budget.timeout_ms} ms` : '—' }}</dd></div>
          <div><dt>{{ t('plugins.packageSummary.memoryBudget') }}</dt><dd>{{ bytes(detail.resource_budget?.memory_bytes) }}</dd></div>
          <div><dt>{{ t('plugins.packageSummary.concurrencyBudget') }}</dt><dd>{{ detail.resource_budget?.concurrency ?? '—' }}</dd></div>
          <div><dt>{{ t('plugins.packageSummary.failurePolicy') }}</dt><dd>{{ detail.failure_policy?.on_error || '—' }} / {{ detail.failure_policy?.core_fallback || '—' }}</dd></div>
        </dl>
      </section>
    </div>

    <div class="package-summary__section">
      <h3>{{ t('plugins.packageSummary.artifactsTitle') }}</h3>
      <p v-if="!(detail.artifacts || []).length" class="package-summary__empty">{{ t('plugins.packageSummary.artifactsEmpty') }}</p>
      <div v-for="artifact in detail.artifacts || []" :key="artifact.path || artifact.sha256" class="artifact-row">
        <div class="artifact-row__meta">
          <span>{{ artifactLabel(artifact) }}<template v-if="artifact.mode"> · {{ artifact.mode }}</template></span>
          <small><template v-if="artifact.path">{{ artifact.path }} · </template>{{ bytes(artifact.size) }}</small>
        </div>
        <code>{{ artifact.sha256 }}</code>
      </div>
    </div>

    <div class="package-summary__section">
      <h3>{{ t('plugins.packageSummary.permissionDiffTitle') }}</h3>
      <p v-if="detail.catalog_only">{{ t('plugins.packageSummary.permissionDiffPending') }}</p>
      <p v-else-if="!(detail.permission_diff?.added || []).length && !(detail.permission_diff?.removed || []).length">{{ t('plugins.packageSummary.permissionDiffNone') }}</p>
      <div v-else class="package-summary__permissions">
        <PluginPermissionList v-if="detail.permission_diff?.added?.length" :permissions="detail.permission_diff.added" change="added" />
        <PluginPermissionList v-if="detail.permission_diff?.removed?.length" :permissions="detail.permission_diff.removed" change="removed" />
      </div>
    </div>
  </section>
</template>

<style scoped>
.package-summary {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-5);
}

.package-summary__groups {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 14rem), 1fr));
  gap: var(--space-4);
  align-items: start;
}

.package-summary__digest,
.package-summary__section,
.artifact-row,
.package-summary__permissions,
.package-summary__facts {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-2);
  margin: 0;
}

.package-summary__facts > div {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  justify-content: space-between;
  gap: 0 var(--space-2);
}

.package-summary h3,
.package-summary__digest span {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.package-summary h3 + dl { margin-top: var(--space-2); }
.package-summary p, .package-summary dd { margin: 0; }
.package-summary dd { color: var(--color-text-primary); }
.package-summary code { font-family: var(--font-mono); font-size: var(--text-xs); user-select: all; }
.artifact-row { gap: var(--space-1); }
.artifact-row__meta { display: flex; flex-wrap: wrap; gap: var(--space-1) var(--space-3); align-items: baseline; }
.artifact-row__meta small { font-size: var(--text-xs); }
.package-summary__section, .package-summary__group { min-width: 0; }
</style>
