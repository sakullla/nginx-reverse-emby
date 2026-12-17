<script setup>
import BaseBadge from '../base/BaseBadge.vue'
import { describePluginPermission } from '../../utils/pluginPermissions'
import { useI18n } from '../../i18n'

const { t } = useI18n()

defineProps({
  detail: { type: Object, required: true },
  source: { type: Object, default: () => ({}) },
  showIdentity: { type: Boolean, default: true },
  collapsible: { type: Boolean, default: true }
})

function bytes(value) {
  const size = Number(value) || 0
  if (size >= 1024 ** 3) return `${(size / 1024 ** 3).toFixed(1)} GiB`
  if (size >= 1024 ** 2) return `${(size / 1024 ** 2).toFixed(1)} MiB`
  if (size >= 1024) return `${(size / 1024).toFixed(1)} KiB`
  return `${size} B`
}

function artifactLabel(artifact) {
  if (artifact.goos && artifact.goarch) return `${artifact.goos}/${artifact.goarch}`
  return t('plugins.packageSummary.artifactUniversal')
}
</script>

<template>
  <section class="package-summary" :aria-label="t('plugins.packageSummary.aria')">
    <div v-if="showIdentity" class="package-summary__identity">
      <div>
        <BaseBadge :tone="source.kind === 'official' ? 'success' : 'warning'" class="package-summary__source" :class="{ official: source.kind === 'official' }">
          {{ source.kind === 'official' ? t('plugins.common.officialSource') : t('plugins.common.unofficialSource') }}
        </BaseBadge>
        <h2>{{ detail.manifest?.name || detail.manifest?.id || t('plugins.packageSummary.fallbackName') }}</h2>
        <p>{{ detail.version }}</p>
      </div>
    </div>

    <component :is="collapsible ? 'details' : 'div'" :class="collapsible ? 'package-summary__technical' : 'package-summary__facts-block'">
      <summary v-if="collapsible">{{ t('plugins.packageSummary.technicalDetails') }}</summary>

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
            <div><dt>{{ t('plugins.packageSummary.sourceRisk') }}</dt><dd>{{ source.risk_label || t('plugins.common.riskUnlabeled') }}</dd></div>
            <div><dt>{{ t('plugins.packageSummary.signatureAlgo') }}</dt><dd>{{ detail.signature?.algorithm || '—' }}</dd></div>
            <div><dt>{{ t('plugins.packageSummary.signatureKeyId') }}</dt><dd>{{ detail.signature?.key_id || '—' }}</dd></div>
            <div><dt>{{ t('plugins.packageSummary.signerFingerprint') }}</dt><dd>{{ source.signer_fingerprint || t('plugins.packageSummary.verifiedByControlPlane') }}</dd></div>
          </dl>
        </section>

        <section v-if="!detail.catalog_only" class="package-summary__group">
          <h3>{{ t('plugins.packageSummary.budgetTitle') }}</h3>
          <dl class="package-summary__facts">
            <div><dt>{{ t('plugins.packageSummary.timeoutBudget') }}</dt><dd>{{ detail.resource_budget?.timeout_ms || 0 }} ms</dd></div>
            <div><dt>{{ t('plugins.packageSummary.memoryBudget') }}</dt><dd>{{ bytes(detail.resource_budget?.memory_bytes) }}</dd></div>
            <div><dt>{{ t('plugins.packageSummary.concurrencyBudget') }}</dt><dd>{{ detail.resource_budget?.concurrency || 0 }}</dd></div>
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
          <div
            v-for="permission in detail.permission_diff?.added || []"
            :key="`add-${permission}`"
            class="permission-added"
          >
            <span class="permission-diff__sign" aria-hidden="true">+</span>
            <span class="permission-diff__text">
              <strong>{{ describePluginPermission(permission) }}</strong>
              <code>{{ permission }}</code>
            </span>
          </div>
          <div
            v-for="permission in detail.permission_diff?.removed || []"
            :key="`remove-${permission}`"
            class="permission-removed"
          >
            <span class="permission-diff__sign" aria-hidden="true">−</span>
            <span class="permission-diff__text">
              <strong>{{ describePluginPermission(permission) }}</strong>
              <code>{{ permission }}</code>
            </span>
          </div>
        </div>
      </div>
    </component>
  </section>
</template>

<style scoped>
.package-summary {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.package-summary__technical,
.package-summary__facts-block {
  display: grid;
  gap: var(--space-3-5, 0.875rem);
  min-width: 0;
}

.package-summary__technical summary {
  cursor: pointer;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}

.package-summary__identity {
  display: flex;
  justify-content: space-between;
  gap: var(--space-5);
}

h2 {
  margin: var(--space-2) 0 var(--space-1);
}

p {
  margin: 0;
  color: var(--color-text-muted);
  font-size: var(--text-sm);
}

.package-summary__digest {
  display: grid;
  gap: 0.35rem;
  min-width: 0;
  padding: var(--space-3) var(--space-3-5, 0.875rem);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.package-summary__digest span {
  color: var(--color-text-tertiary);
  font-size: 0.7rem;
  font-weight: var(--font-semibold);
  letter-spacing: 0.04em;
  text-transform: uppercase;
}

.package-summary__digest code,
.artifact-row code {
  min-width: 0;
  overflow-wrap: anywhere;
  font-family: var(--font-mono);
  font-size: 0.75rem;
  color: var(--color-text-primary);
}

.package-summary__groups {
  display: grid;
  gap: var(--space-3);
}

.package-summary__group,
.package-summary__section {
  min-width: 0;
  padding: var(--space-3-5, 0.875rem) var(--space-4);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
}

.package-summary__group h3,
.package-summary__section h3 {
  margin: 0 0 var(--space-2-5);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  letter-spacing: 0.03em;
}

.package-summary__facts {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(9.5rem, 1fr));
  gap: var(--space-3) var(--space-4);
  margin: 0;
}

dt {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

dd {
  margin: 0.2rem 0 0;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  overflow-wrap: anywhere;
}

.package-summary__empty {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.artifact-row {
  display: grid;
  gap: 0.35rem;
  min-width: 0;
  padding: var(--space-2-5) 0;
  border-top: 1px solid var(--color-border-subtle);
}

.artifact-row:first-of-type {
  padding-top: 0;
  border-top: 0;
}

.artifact-row__meta {
  display: grid;
  gap: 0.15rem;
  min-width: 0;
  font-size: var(--text-sm);
  color: var(--color-text-primary);
}

.artifact-row small {
  color: var(--color-text-tertiary);
  overflow-wrap: anywhere;
}

.package-summary__permissions {
  display: grid;
  gap: var(--space-2);
}

.permission-added,
.permission-removed {
  display: flex;
  align-items: flex-start;
  gap: 0.45rem;
  margin: 0;
  padding: 0.5rem 0.65rem;
  border-radius: var(--radius-md);
  font-size: var(--text-xs);
  overflow-wrap: anywhere;
}

.permission-diff__sign {
  flex-shrink: 0;
  font-family: var(--font-mono);
  font-weight: 700;
  line-height: 1.5;
}

.permission-diff__text {
  display: grid;
  gap: 0.1rem;
  min-width: 0;
}

.permission-diff__text strong {
  font-weight: 600;
  line-height: 1.45;
}

.permission-diff__text code {
  font-family: var(--font-mono);
  font-size: 0.72rem;
  opacity: 0.85;
  overflow-wrap: anywhere;
}

.permission-added {
  color: var(--color-danger);
  border: 1px solid color-mix(in srgb, var(--color-danger) 24%, transparent);
  background: color-mix(in srgb, var(--color-danger) 8%, var(--color-bg-subtle));
}

.permission-removed {
  color: var(--color-success);
  border: 1px solid color-mix(in srgb, var(--color-success) 24%, transparent);
  background: color-mix(in srgb, var(--color-success) 8%, var(--color-bg-subtle));
}

@media (max-width: 760px) {
  .package-summary__identity {
    display: grid;
  }

  .package-summary__facts {
    grid-template-columns: 1fr 1fr;
  }
}
</style>
