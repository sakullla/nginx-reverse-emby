<template>
  <ResourceList class="cert-list" :aria-label="t('infra.certs.listAria')" data-testid="cert-list">
    <template v-if="selectable" #header>
      <label class="cert-list__select-all">
        <input
          type="checkbox"
          class="cert-list__checkbox"
          :aria-label="t('infra.common.selectAllPage')"
          :checked="allSelected"
          :indeterminate.prop="indeterminate"
          :disabled="!certificates.length"
          data-testid="cert-table-select-all"
          @change="$emit('select-all')"
        />
        <span>{{ t('infra.common.selectAllPage') }}</span>
      </label>
    </template>

    <ResourceRow
      v-for="cert in certificates"
      :key="itemKey(cert)"
      :title="cert.domain || `#${cert.id}`"
      :selectable="selectable"
      :selected="selectable && isSelected(cert)"
      :select-label="t('infra.certs.selectCertAria', { id: cert.id })"
      :muted="!cert.enabled"
      clickable
      data-testid="cert-row"
      @update:selected="$emit('select', cert)"
      @open="onRowOpen(cert)"
    >
      <template #leading>
        <span class="i-ph-certificate cert-list__icon"></span>
      </template>

      <template #title>
        <span class="cert-list__title" :title="cert.domain">{{ cert.domain || `#${cert.id}` }}</span>
      </template>

      <template #badges>
        <BaseBadge v-if="isSystemRelayCA(cert)" tone="primary" size="sm">{{ t('infra.certs.systemRelayCaBadge') }}</BaseBadge>
        <BaseBadge v-if="cert.self_signed" tone="warning" size="sm">{{ t('infra.certs.selfSignedBadge') }}</BaseBadge>
        <BaseBadge
          v-for="tag in visibleTags(cert).slice(0, 2)"
          :key="tag"
          tone="neutral"
          subtone="secondary"
          size="sm"
          class="cert-list__tag"
        >{{ tag }}</BaseBadge>
        <span
          v-if="visibleTags(cert).length > 2"
          class="cert-list__more"
          :title="visibleTags(cert).slice(2).join(', ')"
        >+{{ visibleTags(cert).length - 2 }}</span>
      </template>

      <template #subtitle>
        <span class="cert-list__sub">
          <span class="cert-list__id">#{{ cert.id }}</span>
          <span>{{ usageLabel(cert.usage) }}</span>
          <span>{{ sourceLabel(cert.certificate_type) }}</span>
          <span v-if="showAgentColumn" class="cert-list__agent"><AgentBadge :item="cert" :agent="agent" /></span>
        </span>
        <span
          v-if="cert.last_error || nextRetryLabel(cert)"
          class="cert-list__problem"
          data-testid="cert-row-problem"
          :title="[cert.last_error, nextRetryLabel(cert)].filter(Boolean).join(' · ')"
        >
          <span v-if="cert.last_error" class="cert-list__error">{{ cert.last_error }}</span>
          <span v-if="nextRetryLabel(cert)" class="cert-list__retry">{{ nextRetryLabel(cert) }}</span>
        </span>
      </template>

      <template #meta>
        <div class="cert-list__services" @click.stop>
          <ServiceRefLinks
            v-if="servicesFor(cert).length"
            :services="servicesFor(cert)"
            :max-visible="2"
            compact
          />
          <span v-else class="cert-list__muted">{{ t('infra.certs.noLinkedServices') }}</span>
        </div>
        <span
          v-if="issuedLabel(cert) || expiryInfoFor(cert)"
          class="cert-list__dates"
          data-testid="cert-row-dates"
        >
          <span v-if="issuedLabel(cert)" :title="t('infra.certs.issuedAtTitle', { time: issuedLabel(cert) })">{{ t('infra.certs.issuedAtLabel', { time: issuedLabel(cert) }) }}</span>
          <span v-if="expiryInfoFor(cert)" :title="t('infra.certs.expiresAtTitle', { time: expiryInfoFor(cert).dateLabel })">{{ t('infra.certs.expiresAtLabel', { time: expiryInfoFor(cert).dateLabel }) }}</span>
        </span>
        <span v-if="expiryInfoFor(cert)" class="cert-list__expiry" :title="t('infra.certs.expiresAtTitle', { time: expiryInfoFor(cert).dateLabel })">
          <BaseBadge :tone="expiryInfoFor(cert).tone" size="sm">{{ expiryInfoFor(cert).remainingLabel }}</BaseBadge>
        </span>
      </template>

      <template #status>
        <StatusPill :status="statusOf(cert).status" :label="statusOf(cert).label" size="sm" />
      </template>

      <template #actions>
        <BaseActionMenu
          class="cert-list__menu"
          :items="menuItems(cert)"
          data-testid="cert-row-menu"
          @select="onMenuSelect(cert, $event)"
        />
        <BaseIconButton
          v-if="cert.status === 'pending' || cert.status === 'error'"
          class="cert-list__wide-action"
          tone="success"
          :title="t('infra.certs.actionIssue')"
          :disabled="selectable"
          data-testid="cert-row-issue"
          @click="$emit('issue', cert)"
        >
          <span class="i-ph-seal-check" aria-hidden="true"></span>
        </BaseIconButton>
        <BaseIconButton
          class="cert-list__wide-action"
          :title="t('infra.common.edit')"
          :disabled="selectable"
          data-testid="cert-row-edit"
          @click="$emit('edit', cert)"
        >
          <span class="i-ph-pencil-simple" aria-hidden="true"></span>
        </BaseIconButton>
        <BaseIconButton
          v-if="!isSystemRelayCA(cert)"
          class="cert-list__wide-action"
          tone="danger"
          :title="t('infra.common.delete')"
          :disabled="selectable"
          data-testid="cert-row-delete"
          @click="$emit('delete', cert)"
        >
          <span class="i-ph-trash" aria-hidden="true"></span>
        </BaseIconButton>
      </template>
    </ResourceRow>

    <li v-if="!certificates.length" class="cert-list__empty">{{ t('infra.common.noData') }}</li>
  </ResourceList>
</template>

<script setup>
import { computed } from 'vue'
import { isSystemRelayCA } from '../../utils/certificateTemplates'
import { certExpiryInfo } from '../../utils/certExpiry.js'
import { useI18n } from '../../i18n'
import BaseActionMenu from '../base/BaseActionMenu.vue'
import BaseBadge from '../base/BaseBadge.vue'
import BaseIconButton from '../base/BaseIconButton.vue'
import ResourceList from '../base/ResourceList.vue'
import ResourceRow from '../base/ResourceRow.vue'
import StatusPill from '../base/StatusPill.vue'
import AgentBadge from '../common/AgentBadge.vue'
import ServiceRefLinks from './ServiceRefLinks.vue'
import { resolveCertificateServiceLinks } from '../relay/serviceReferences.js'

// Default compact certificate list: one row per certificate with domain,
// usage/source, linked services, expiry, status and row actions.
const props = defineProps({
  certificates: { type: Array, default: () => [] },
  agent: { type: Object, default: null },
  selectable: { type: Boolean, default: false },
  selectedKeys: { type: [Object, Array], default: () => new Set() },
  allSelected: { type: Boolean, default: false },
  indeterminate: { type: Boolean, default: false },
})
const emit = defineEmits(['edit', 'delete', 'issue', 'select', 'select-all'])
const { locale, t } = useI18n()

const showAgentColumn = computed(() => !props.agent)

function itemKey(cert) {
  return `${cert?.agent_id ?? ''}:${cert?.id ?? ''}`
}

function isSelected(cert) {
  const key = itemKey(cert)
  if (props.selectedKeys instanceof Set) return props.selectedKeys.has(key)
  if (Array.isArray(props.selectedKeys)) return props.selectedKeys.includes(key)
  return false
}

// Phone widths fold the row actions into one menu.
function menuItems(cert) {
  if (props.selectable) return []
  const items = []
  if (cert.status === 'pending' || cert.status === 'error') items.push({ id: 'issue', label: t('infra.certs.actionIssue') })
  items.push({ id: 'edit', label: t('infra.common.edit') })
  if (!isSystemRelayCA(cert)) items.push({ id: 'delete', label: t('infra.common.delete'), tone: 'danger' })
  return items
}

function onMenuSelect(cert, item) {
  if (item?.id === 'issue') emit('issue', cert)
  else if (item?.id === 'edit') emit('edit', cert)
  else if (item?.id === 'delete') emit('delete', cert)
}

function onRowOpen(cert) {
  if (props.selectable) emit('select', cert)
  else emit('edit', cert)
}

const STATUS = {
  active: 'active',
  pending: 'pending',
  issuing: 'pending',
  error: 'failed',
}

function statusOf(cert) {
  if (!cert.enabled) return { status: 'disabled', label: t('infra.certs.statusDisabled') }
  const labels = {
    active: t('infra.certs.statusActive'),
    pending: t('infra.certs.statusPending'),
    issuing: t('infra.certs.statusIssuing'),
    error: t('infra.certs.statusError'),
  }
  return {
    status: STATUS[cert.status] || 'unknown',
    label: labels[cert.status] || t('infra.common.unknown'),
  }
}

function usageLabel(usage) {
  if (usage === 'https') return t('infra.certs.usageHttps')
  if (usage === 'relay_tunnel') return t('infra.certs.usageRelay')
  if (usage === 'relay_ca') return t('infra.certs.usageRelayCa')
  if (usage === 'mixed') return t('infra.certs.usageMixed')
  return usage || '—'
}

function sourceLabel(type) {
  if (type === 'acme') return t('infra.certs.issuerAcme')
  if (type === 'uploaded') return t('infra.certs.issuerUpload')
  if (type === 'internal_ca') return t('infra.certs.issuerInternal')
  return type || '—'
}

function servicesFor(cert) {
  return resolveCertificateServiceLinks(cert)
}

function visibleTags(cert) {
  const tags = Array.isArray(cert?.tags) ? cert.tags : []
  return tags.filter((tag) => !String(tag || '').startsWith('system:'))
}

function expiryInfoFor(cert) {
  return certExpiryInfo(cert?.not_after)
}

function issuedLabel(cert) {
  const value = cert?.last_issue_at
  if (!value) return ''
  const ts = Date.parse(value)
  if (Number.isNaN(ts)) return ''
  try {
    return new Date(ts).toLocaleString(locale.value, {
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
    })
  } catch {
    return ''
  }
}

function nextRetryLabel(cert) {
  const ts = Number(cert?.next_retry_at_unix)
  if (!ts || ts <= 0) return ''
  let formatted
  try {
    formatted = new Date(ts * 1000).toLocaleString(locale.value, {
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
    })
  } catch {
    return ''
  }
  const retryCount = Number(cert?.retry_count) || 0
  return retryCount > 0
    ? t('infra.certs.nextRetryCount', { time: formatted, count: retryCount })
    : t('infra.certs.nextRetry', { time: formatted })
}
</script>

<style scoped>
.cert-list__select-all {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  cursor: pointer;
}

.cert-list__checkbox {
  width: 1rem;
  height: 1rem;
  margin: 0;
  accent-color: var(--color-primary);
  cursor: pointer;
}

.cert-list__icon {
  width: 1.125rem;
  height: 1.125rem;
}

.cert-list__title {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-primary);
  font-family: var(--font-mono);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
}

.cert-list__more {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.cert-list__sub {
  display: inline;
  min-width: 0;
}

.cert-list__sub > span + span::before {
  content: '·';
  margin: 0 var(--space-1-5);
  color: var(--color-text-tertiary);
}

.cert-list__id {
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
}

.cert-list__agent {
  display: inline-flex;
  align-items: center;
  vertical-align: middle;
}

.cert-list__problem {
  display: block;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.cert-list__problem > span + span::before {
  content: '·';
  margin: 0 var(--space-1-5);
  color: var(--color-text-tertiary);
}

.cert-list__error {
  color: var(--color-danger-text, var(--color-danger));
}

.cert-list__retry {
  color: var(--color-text-tertiary);
}

.cert-list__dates {
  display: none;
  flex-shrink: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.cert-list__dates > span + span::before {
  content: '·';
  margin: 0 var(--space-1-5);
}

/* Wide screens have room for the issued and expiry dates inline. */
@media (min-width: 1280px) {
  .cert-list__dates {
    display: inline;
  }
}

.cert-list__services {
  display: flex;
  align-items: center;
  min-width: 0;
  max-width: 22rem;
}

.cert-list__muted {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.cert-list__expiry {
  display: inline-flex;
  flex-shrink: 0;
}

.cert-list .cert-list__menu {
  display: none;
}

.cert-list__empty {
  padding: var(--space-8) var(--space-4);
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
  text-align: center;
}

@media (max-width: 640px) {
  .cert-list :deep(.resource-row__badges) {
    flex: 1 1 100%;
  }

  .cert-list .cert-list__menu {
    display: inline-flex;
  }

  .cert-list .cert-list__wide-action {
    display: none;
  }

  /* Phone widths: nothing in the secondary text is clipped. The failure
     reason and retry time get their own wrapping line, and the dates move
     into the metadata line. */
  .cert-list :deep(.resource-row__subtitle) {
    display: grid;
    gap: 2px;
    overflow: visible;
    -webkit-line-clamp: unset;
  }

  .cert-list__title {
    white-space: normal;
    overflow-wrap: anywhere;
  }

  .cert-list__problem {
    white-space: normal;
    overflow-wrap: anywhere;
  }

  .cert-list__dates {
    display: inline;
    white-space: normal;
  }

  .cert-list__services {
    max-width: 100%;
  }
}
</style>
