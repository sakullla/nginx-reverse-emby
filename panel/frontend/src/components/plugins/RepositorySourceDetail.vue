<script setup>
import { computed, onMounted, ref } from 'vue'
import { sanitizePluginText } from '../../api/pluginSecurity'
import { useCopyFeedback } from '../../composables/useCopyFeedback'
import { useI18n } from '../../i18n'
import { formatPanelDateTime } from '../../utils/panelDateTime.js'
import { repositoryRowRiskLabel } from '../../utils/pluginPresentation.js'
import BaseBadge from '../base/BaseBadge.vue'
import BaseCallout from '../base/BaseCallout.vue'
import CopyField from '../base/CopyField.vue'
import { repositoryDisplayURL } from './repositorySourceForm'
import { repositoryStatusBadgeTone, repositorySourceStatus } from '../../utils/pluginSourceStatus'
import BaseButton from '../base/BaseButton.vue'
import ManualCopy from '../common/ManualCopy.vue'

const props = defineProps({
  source: { type: Object, required: true },
  refreshing: { type: Boolean, default: false },
  inModal: { type: Boolean, default: false }
})
const { t } = useI18n()
const root = ref(null)
const url = computed(() => repositoryDisplayURL(props.source.url))
const { state: copyState, copy, copyable } = useCopyFeedback(url)
const status = computed(() => repositorySourceStatus(props.source, { refreshing: props.refreshing }))
const riskLabel = computed(() => repositoryRowRiskLabel(props.source, t))

function intervalLabel(value) {
  const ns = Number(value) || 0
  if (ns <= 0) return t('plugins.repositories.manualOnly')
  const minutes = ns / 60_000_000_000
  if (Number.isInteger(minutes / 60)) return t('plugins.repositories.hoursUnit', { count: minutes / 60 })
  if (Number.isInteger(minutes)) return t('plugins.repositories.minutesUnit', { count: minutes })
  return `${ns / 1_000_000_000} s`
}

const facts = computed(() => {
  const source = props.source
  return [
    [t('plugins.repositories.purpose'), source.purpose === 'plugin' ? t('plugins.repositories.purposePlugin') : t('plugins.repositories.purposeMarket')],
    [t('plugins.repositories.configRef'), [source.ref_kind === 'tag' ? t('plugins.repositories.refTag') : t('plugins.repositories.refBranch'), source.ref_name].filter(Boolean).join(' / ')],
    [t('plugins.repositories.lastCompleted'), formatPanelDateTime(source.last_completed_at, '—')],
    [t('plugins.repositories.refreshInterval'), intervalLabel(source.refresh_interval_ns)],
    [t('plugins.repositories.gitCredential'), source.credential_configured ? t('plugins.repositories.configured') : t('plugins.repositories.notConfigured')]
  ]
})

const technicalFacts = computed(() => {
  const source = props.source
  return [
    [t('plugins.repositories.form.idLabel'), source.id],
    [t('plugins.repositories.configRevision'), source.config_revision],
    [t('plugins.repositories.resolvedOid'), source.current_resolved_oid || t('plugins.repositories.notResolved')],
    [t('plugins.repositories.currentSnapshot'), source.current_snapshot],
    [t('plugins.repositories.signerIdentity'), source.signer_key_id],
    [t('plugins.repositories.signerFingerprint'), source.signer_fingerprint]
  ].filter(([, value]) => value != null && value !== '')
})

// The repository picker replaces its list in place without mounting a new dialog.
onMounted(() => {
  if (props.inModal) root.value?.focus()
})
</script>

<template>
  <div
    ref="root"
    class="repository-detail"
    data-test="repository-source-inspect"
    tabindex="-1"
    role="group"
    :aria-label="source.name || source.id"
  >
    <div class="repository-detail__status">
      <BaseBadge :tone="repositoryStatusBadgeTone(status)" role="status" dot>{{ status.label }}</BaseBadge>
      <span :class="{ 'custom-source': source.kind !== 'official' }">
        {{ source.kind === 'official' ? t('plugins.common.officialSource') : t('plugins.common.customSource') }}<template v-if="riskLabel"> · {{ riskLabel }}</template>
      </span>
    </div>
    <div v-if="url" class="repository-detail__url">
      <span>{{ url }}</span>
      <BaseButton
        v-if="copyable"
        variant="ghost"
        size="sm"
        data-test="repository-copy-url"
        :title="t('plugins.repositories.copyUrl')"
        :aria-label="copyState === 'copied' ? t('plugins.common.copied') : t('plugins.repositories.copyUrl')"
        @click="copy"
      >
        <span :class="copyState === 'copied' ? 'i-ph-check' : 'i-ph-copy'" aria-hidden="true"></span>
      </BaseButton>
      <ManualCopy v-if="copyState === 'error'" :text="url" />
    </div>
    <BaseCallout v-else tone="warning" compact>{{ t('plugins.repositories.addressHidden') }}</BaseCallout>
    <BaseCallout v-if="source.last_error" tone="danger" compact>
      {{ t('plugins.repositories.lastRefreshFailedPrefix', { error: sanitizePluginText(source.last_error) }) }}
    </BaseCallout>
    <dl>
      <div v-for="[label, value] in facts" :key="label">
        <dt>{{ label }}</dt>
        <dd>{{ value }}</dd>
      </div>
    </dl>
    <details class="repository-technical">
      <summary>
        {{ t('plugins.repositories.technicalDetails') }}
        <span class="i-ph-caret-down" aria-hidden="true"></span>
      </summary>
      <dl>
        <div v-for="[label, value] in technicalFacts" :key="label">
          <dt>{{ label }}</dt>
          <dd>
            <code v-if="value === t('plugins.repositories.notResolved') || typeof value === 'number'">{{ value }}</code>
            <CopyField v-else :value="value" inline wrap :label="label" />
          </dd>
        </div>
      </dl>
    </details>
  </div>
</template>

<style scoped>
.repository-detail {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  overflow-wrap: break-word; word-break: normal;
  outline: none;
  line-height: 1.55;
}

.repository-detail__status, .repository-detail__url {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1) var(--space-3);
}

.repository-detail__status { color: var(--color-text-secondary); }
.custom-source { color: var(--color-warning-text); }
.repository-detail__url {
  gap: var(--space-1);
  background: var(--color-bg-subtle);
  border-radius: var(--radius-md);
  padding: var(--space-1) var(--space-2) var(--space-1) var(--space-3);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}
.repository-detail__url > span { flex: 1 1 0; min-width: 0; user-select: all; }
.repository-detail__url .btn { padding-inline: var(--space-2); font-size: 1rem; }

.repository-detail dl { display: grid; grid-template-columns: minmax(0, 1fr); min-width: 0; gap: var(--space-3); margin: 0; }
.repository-detail dl > div {
  display: grid;
  grid-template-columns: minmax(5rem, 29%) minmax(0, 1fr);
  gap: var(--space-3);
}
.repository-detail dt { color: var(--color-text-secondary); }
.repository-detail dd { min-width: 0; margin: 0; }
.repository-detail code { font: var(--text-xs) var(--font-mono); user-select: all; }

.repository-technical summary {
  display: flex;
  justify-content: space-between;
  align-items: center;
  border-top: 1px solid var(--color-border-subtle);
  min-height: 2.75rem;
  padding-top: var(--space-1);
  cursor: pointer;
  list-style: none;
}

.repository-technical summary:hover { color: var(--color-primary); }
.repository-technical summary::-webkit-details-marker { display: none; }
.repository-technical[open] summary span { transform: rotate(180deg); }
.repository-technical dl { margin-top: var(--space-2); }
</style>
