<template>
  <div class="svc-health" data-testid="service-health-panel">
    <!-- Node apply progress (with config revisions) -->
    <SectionCard
      :title="t('serviceCenter.overview.nodesTitle')"
      heading-tag="h3"
      data-testid="overview-nodes-card"
    >
      <template #actions>
        <span class="svc-health__muted">{{ t('serviceCenter.overview.revisionLabel', { rev: service.revision || 1 }) }}</span>
      </template>
      <ul v-if="nodes.length" class="svc-health__list">
        <li
          v-for="node in nodes"
          :key="node.agent_id"
          class="svc-health__row"
          :data-testid="`overview-node-${node.agent_id}`"
        >
          <div class="svc-health__row-main">
            <div class="svc-health__row-title">
              <RouterLink class="svc-health__link" :to="`/agents/${encodeURIComponent(node.agent_id)}`">
                {{ node.name || findAgentName(node.agent_id, agents) }}
              </RouterLink>
              <BaseBadge v-for="role in node.roles" :key="role" tone="neutral" size="sm">
                {{ roleLabel(role) }}
              </BaseBadge>
            </div>
            <span v-if="node.message" class="svc-health__error">{{ node.message }}</span>
          </div>
          <div class="svc-health__row-side">
            <span class="svc-health__mono svc-health__muted">
              r{{ node.applied_revision ?? 0 }} / r{{ node.required_revision ?? 0 }}
            </span>
            <StatusPill :status="nodePillStatus(node)" :label="nodeStateLabel(node)" size="sm" />
          </div>
        </li>
      </ul>
      <p v-else class="svc-health__muted">{{ t('serviceCenter.overview.noNodes') }}</p>
    </SectionCard>

    <!-- System checks -->
    <SectionCard
      :title="t('serviceCenter.checks.title')"
      heading-tag="h3"
      data-testid="overview-checks-card"
    >
      <ul v-if="checks.length" class="svc-health__list">
        <li
          v-for="(check, index) in checks"
          :key="`${check.kind}-${check.agent_id || ''}-${index}`"
          class="svc-health__row"
          :class="{ 'svc-health__row--stale': check.stale }"
          :data-testid="`overview-check-${check.kind}`"
        >
          <div class="svc-health__row-main">
            <div class="svc-health__row-title">
              <strong class="svc-health__check-kind">{{ checkKindLabel(check.kind) }}</strong>
              <BaseBadge v-if="check.stale" tone="warning" size="sm" data-testid="check-stale-badge">
                {{ t('serviceCenter.checks.stale') }}
              </BaseBadge>
            </div>
            <div class="svc-health__meta">
              <span v-if="check.agent_id">{{ t('serviceCenter.checks.location') }}: {{ findAgentName(check.agent_id, agents) }}</span>
              <code v-if="check.target" class="svc-health__mono">{{ check.target }}</code>
              <span v-if="check.checked_at">{{ formatServiceTimestamp(check.checked_at, locale) }}</span>
            </div>
            <p v-if="check.message" class="svc-health__message">{{ check.message }}</p>
          </div>
          <div class="svc-health__row-side">
            <BaseBadge :tone="serviceCheckTone(check)" size="sm">{{ checkStatusLabel(check) }}</BaseBadge>
          </div>
        </li>
      </ul>
      <p v-else class="svc-health__muted">{{ t('serviceCenter.checks.empty') }}</p>
    </SectionCard>

    <!-- Client access confirmation (kept apart from node-side probes) -->
    <SectionCard
      :title="t('serviceCenter.clientCheck.title')"
      :description="t('serviceCenter.clientCheck.description')"
      heading-tag="h3"
      data-testid="overview-client-check-card"
    >
      <template #actions>
        <BaseBadge :tone="clientCheckTone" size="sm" data-testid="client-check-badge">
          {{ clientCheckStatusLabel }}
        </BaseBadge>
      </template>

      <div class="svc-health__client">
        <div v-if="clientCheck?.confirmed_at" class="svc-health__meta">
          <span>{{ t('serviceCenter.clientCheck.checkedAt') }}:</span>
          <span class="svc-health__mono">{{ formatServiceTimestamp(clientCheck.confirmed_at, locale) }}</span>
          <BaseBadge v-if="clientCheck.stale" tone="warning" size="sm" data-testid="client-check-stale">
            {{ t('serviceCenter.checks.stale') }}
          </BaseBadge>
        </div>

        <BaseButton
          v-if="!clientCheck?.confirmed || clientCheck?.stale"
          variant="secondary"
          size="sm"
          :loading="patchingClientCheck"
          data-testid="client-check-confirm-btn"
          @click="$emit('update-client-check', { confirmed: true })"
        >
          {{ t('serviceCenter.clientCheck.markConfirmed') }}
        </BaseButton>
        <BaseButton
          v-else
          variant="ghost"
          size="sm"
          :loading="patchingClientCheck"
          data-testid="client-check-reset-btn"
          @click="$emit('update-client-check', { confirmed: false })"
        >
          {{ t('serviceCenter.clientCheck.markUnconfirmed') }}
        </BaseButton>
      </div>
    </SectionCard>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { BaseBadge, BaseButton, SectionCard, StatusPill } from '../../base'
import { useI18n } from '../../../i18n'
import {
  findAgentName,
  formatServiceTimestamp,
  serviceCheckTone
} from '../list/servicePresenter.js'
import { checkKindLabel as kindLabel, checkStatusLabel as statusLabel, clientCheckState, nodePillStatus as pillStatus, nodeStateLabel as stateLabel, roleLabel as nodeRoleLabel } from './serviceHealth.js'

const props = defineProps({
  service: { type: Object, required: true },
  agents: { type: Array, default: () => [] },
  patchingClientCheck: { type: Boolean, default: false }
})

defineEmits(['update-client-check'])

const { locale, t } = useI18n()

const nodes = computed(() => (Array.isArray(props.service?.nodes) ? props.service.nodes : []))
const checks = computed(() => (Array.isArray(props.service?.checks) ? props.service.checks : []))

const clientCheck = computed(() => props.service?.client_check || props.service?.state?.client_check || null)
const clientCheckView = computed(() => clientCheckState(clientCheck.value, t))
const clientCheckTone = computed(() => clientCheckView.value.tone)
const clientCheckStatusLabel = computed(() => clientCheckView.value.label)

const roleLabel = (role) => nodeRoleLabel(role, t)
const nodePillStatus = (node) => pillStatus(node)
const nodeStateLabel = (node) => stateLabel(node, t)
const checkKindLabel = (kind) => kindLabel(kind, t)
const checkStatusLabel = (check) => statusLabel(check, t)
</script>

<style scoped>
.svc-health {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.svc-health__list {
  display: grid;
  margin: 0;
  padding: 0;
  list-style: none;
}

.svc-health__row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
  min-width: 0;
  padding: var(--space-2-5) 0;
}

.svc-health__row + .svc-health__row {
  border-top: 1px solid var(--color-border-subtle);
}

.svc-health__row--stale .svc-health__check-kind {
  color: var(--color-text-secondary);
}

.svc-health__row-main {
  display: grid;
  flex: 1 1 auto;
  gap: 4px;
  min-width: 0;
}

.svc-health__row-title,
.svc-health__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
}

.svc-health__row-side {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-shrink: 0;
}

.svc-health__link {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  text-decoration: none;
}

.svc-health__link:hover {
  color: var(--color-primary);
  text-decoration: underline;
}

.svc-health__check-kind {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
}

.svc-health__meta {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.svc-health__message {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  overflow-wrap: anywhere;
}

.svc-health__error {
  color: var(--color-danger-text);
  font-size: var(--text-xs);
  overflow-wrap: anywhere;
}

.svc-health__muted {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.svc-health__mono {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  overflow-wrap: anywhere;
}

.svc-health__client {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

@media (max-width: 520px) {
  .svc-health__row {
    flex-direction: column;
  }

  .svc-health__row-side {
    width: 100%;
    justify-content: space-between;
  }
}
</style>
