<script setup>
import { computed } from 'vue'
import { packagePermissionChanges } from '../../utils/pluginPermissions.js'
import PluginPackageOrigin from './PluginPackageOrigin.vue'
import CopyField from '../base/CopyField.vue'
import PluginPermissionList from './PluginPermissionList.vue'
import { useI18n } from '../../i18n'

const { t } = useI18n()

const props = defineProps({
  detail: { type: Object, required: true },
  source: { type: Object, default: () => ({}) }
})

const changes = computed(() => packagePermissionChanges(props.detail))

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

    <section class="package-summary__section">
      <h3>{{ t('plugins.packageSummary.signatureTitle') }}</h3>
      <PluginPackageOrigin :source="source" :detail="detail" />
    </section>

    <div class="package-summary__section">
      <h3>{{ t('plugins.packageSummary.artifactsTitle') }}</h3>
      <p v-if="!(detail.artifacts || []).length" class="package-summary__empty">{{ t('plugins.packageSummary.artifactsEmpty') }}</p>
      <div v-for="artifact in detail.artifacts || []" :key="artifact.path || artifact.sha256" class="artifact-row">
        <div class="artifact-row__meta">
          <span>{{ artifactLabel(artifact) }}<template v-if="artifact.mode"> · {{ artifact.mode }}</template></span>
          <small><template v-if="artifact.path">{{ artifact.path }} · </template>{{ bytes(artifact.size) }}</small>
        </div>
        <CopyField v-if="artifact.sha256" wrap inline :value="artifact.sha256" :label="artifactLabel(artifact) + ' SHA-256'" />
      </div>
    </div>

    <section class="package-summary__section package-summary__changes" tabindex="-1" :aria-label="t('plugins.packageSummary.permissionDiffTitle')">
      <h3>{{ t('plugins.packageSummary.permissionDiffTitle') }}</h3>
      <p v-if="detail.catalog_only">{{ t('plugins.packageSummary.permissionDiffPending') }}</p>
      <p v-else-if="!changes">{{ t('plugins.packageSummary.permissionDiffUnavailable') }}</p>
      <p v-else-if="!changes.added.length && !changes.removed.length">{{ t('plugins.packageSummary.permissionDiffNone') }}</p>
      <div v-else class="package-summary__permissions">
        <PluginPermissionList v-if="changes.added.length" :permissions="changes.added" change="added" />
        <PluginPermissionList v-if="changes.removed.length" :permissions="changes.removed" change="removed" />
      </div>
    </section>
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

.package-summary h3 {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.package-summary h3 + dl { margin-top: var(--space-2); }
.package-summary p, .package-summary dd { margin: 0; }
.package-summary dd { color: var(--color-text-primary); }
.package-summary__section { padding-top: var(--space-4); border-top: 1px solid var(--color-border-subtle); }
.package-summary__changes { scroll-margin-block: 6rem; }
.package-summary__changes:focus-visible { outline: 2px solid var(--color-focus-ring); outline-offset: 4px; border-radius: var(--radius-md); }
.package-summary__group { background: var(--color-bg-subtle); border-radius: var(--radius-md); padding: var(--space-3); }
.artifact-row + .artifact-row { border-top: 1px dashed var(--color-border-subtle); padding-top: var(--space-2); }
.artifact-row { gap: var(--space-1); }
.artifact-row__meta { display: flex; flex-wrap: wrap; gap: var(--space-1) var(--space-3); align-items: baseline; }
.artifact-row__meta small { font-size: var(--text-xs); }
.package-summary__section, .package-summary__group { min-width: 0; }
</style>
