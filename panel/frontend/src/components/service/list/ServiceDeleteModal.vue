<template>
  <BaseModal
    :model-value="open"
    :title="modalTitle"
    :subtitle="t('serviceCenter.delete.subtitle')"
    size="md"
    role="alertdialog"
    show-footer
    fit-content-on-mobile
    :prevent-close="submitting"
    :close-on-click-modal="!submitting"
    @update:model-value="handleModalUpdate"
  >
    <div v-if="targetList.length" class="svc-delete" data-testid="service-delete-content">
      <div class="svc-delete__targets">
        <BaseBadge
          v-for="item in targetList.slice(0, 6)"
          :key="item.id"
          tone="danger"
          size="sm"
        >
          {{ serviceDisplayName(item, t) }}
        </BaseBadge>
        <BaseBadge v-if="targetList.length > 6" tone="neutral" size="sm">
          +{{ targetList.length - 6 }}
        </BaseBadge>
      </div>

      <div class="svc-delete__columns">
        <section class="svc-delete__panel svc-delete__panel--stopped" data-testid="service-delete-stopped">
          <h4 class="svc-delete__panel-title">
            <span class="svc-delete__panel-icon svc-delete__panel-icon--danger i-ph-stop-circle" aria-hidden="true"></span>
            {{ t('serviceCenter.delete.stoppedTitle') }}
          </h4>
          <ul class="svc-delete__list">
            <li
              v-for="(entry, index) in impact.stopped"
              :key="`${entry.serviceId}-${entry.agentId}-${index}`"
              class="svc-delete__item"
            >
              <code class="svc-delete__mono">{{ entry.entry }}</code>
              <span class="svc-delete__sep"> · </span>
              <span>{{ entry.agentName }}</span>
            </li>
          </ul>
        </section>

        <section class="svc-delete__panel" data-testid="service-delete-retained">
          <h4 class="svc-delete__panel-title">
            <span class="svc-delete__panel-icon svc-delete__panel-icon--safe i-ph-shield-check" aria-hidden="true"></span>
            {{ t('serviceCenter.delete.retainedTitle') }}
          </h4>
          <ul class="svc-delete__list">
            <li
              v-for="(item, index) in impact.retained"
              :key="`${item.kind}-${index}`"
              class="svc-delete__item"
            >
              <BaseBadge tone="neutral" size="sm">{{ kindLabel(item.kind) }}</BaseBadge>
              <code v-if="item.id" class="svc-delete__mono"> {{ item.id }}</code>
              <span> — {{ item.reason }}</span>
            </li>
          </ul>
        </section>
      </div>

      <section
        v-if="impact.cleaned.length"
        class="svc-delete__panel"
        data-testid="service-delete-cleaned"
      >
        <h4 class="svc-delete__panel-title">
          <span class="svc-delete__panel-icon svc-delete__panel-icon--warn i-ph-broom" aria-hidden="true"></span>
          {{ t('serviceCenter.delete.cleanedTitle') }}
        </h4>
        <ul class="svc-delete__list">
          <li
            v-for="(item, index) in impact.cleaned"
            :key="`${item.kind}-${item.id}-${index}`"
            class="svc-delete__item"
          >
            <BaseBadge tone="warning" size="sm">{{ kindLabel(item.kind) }}</BaseBadge>
            <code class="svc-delete__mono"> {{ item.label }}</code>
            <span> — {{ item.reason }}</span>
          </li>
        </ul>
      </section>

      <BaseCallout v-if="sharingIncomplete" tone="info" compact data-testid="service-delete-sharing-incomplete">
        {{ t('serviceCenter.delete.sharingIncomplete') }}
      </BaseCallout>

      <BaseCallout tone="warning" compact data-testid="service-delete-offline-note">
        {{ t('serviceCenter.delete.offlineWarning') }}
      </BaseCallout>

      <BaseCallout v-if="error" tone="danger" live compact data-testid="service-delete-error">
        {{ error }}
      </BaseCallout>
    </div>

    <template #footer>
      <div class="svc-delete__footer">
        <BaseButton
          variant="secondary"
          :disabled="submitting"
          data-testid="service-delete-cancel"
          @click="$emit('cancel')"
        >
          {{ t('common.cancel') }}
        </BaseButton>
        <BaseButton
          variant="danger"
          :loading="submitting"
          :disabled="submitting"
          data-testid="service-delete-confirm"
          @click="$emit('confirm')"
        >
          {{ submitting ? t('serviceCenter.delete.submitting') : t('serviceCenter.delete.confirm') }}
        </BaseButton>
      </div>
    </template>
  </BaseModal>
</template>

<script setup>
import { computed } from 'vue'
import { BaseBadge, BaseButton, BaseCallout, BaseModal } from '../../base'
import { useI18n } from '../../../i18n'
import { computeDeleteImpact, serviceDisplayName } from './servicePresenter.js'
import { agentsFromServices, mergeAgentLists } from '../serviceAgents.js'
import { useServiceRelayFacts } from '../serviceRelayFacts.js'

const props = defineProps({
  /** Single service or array of services to delete. */
  services: { type: [Object, Array], default: null },
  agents: { type: Array, default: () => [] },
  relayListeners: { type: Array, default: () => [] },
  allServices: { type: Array, default: () => [] },
  submitting: { type: Boolean, default: false },
  error: { type: String, default: '' }
})

const emit = defineEmits(['cancel', 'confirm'])

const { t } = useI18n()

const targetList = computed(() => {
  if (!props.services) return []
  return Array.isArray(props.services) ? props.services.filter(Boolean) : [props.services]
})

const open = computed(() => targetList.value.length > 0)

const modalTitle = computed(() => (
  targetList.value.length > 1
    ? t('serviceCenter.delete.batchTitle', { count: targetList.value.length })
    : t('serviceCenter.delete.title')
))

// Listener names and the services sharing them load only while the modal
// is open (no /services?all or per-node listener lists).
const relayFacts = useServiceRelayFacts(targetList, { enabled: open })
const impactAgents = computed(() => mergeAgentLists(props.agents, agentsFromServices(targetList.value)))
const impactListeners = computed(() => (props.relayListeners.length ? props.relayListeners : relayFacts.relayListeners.value))
const impactServices = computed(() => {
  const byId = new Map()
  for (const item of [...props.allServices, ...relayFacts.referencingServices.value]) {
    if (item?.id != null && !byId.has(item.id)) byId.set(item.id, item)
  }
  return [...byId.values()]
})

// The bounded sharing lookup could not read every sharing service.
const sharingIncomplete = computed(() => !props.allServices.length && !relayFacts.loading.value && !relayFacts.sharingComplete.value)

const impact = computed(() => computeDeleteImpact(targetList.value, {
  agents: impactAgents.value,
  relayListeners: impactListeners.value,
  allServices: impactServices.value,
  t
}))

function kindLabel(kind) {
  const key = `serviceCenter.resourceKinds.${kind}`
  const translated = t(key)
  return translated === key ? t('serviceCenter.resourceKinds.resource') : translated
}

function handleModalUpdate(nextOpen) {
  if (!nextOpen && !props.submitting) {
    emit('cancel')
  }
}
</script>

<style scoped>
.svc-delete {
  display: grid;
  gap: var(--space-3);
  min-width: 0;
}

.svc-delete__targets {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  border: 1px solid color-mix(in srgb, var(--color-danger) 24%, var(--color-border-default));
  background: var(--color-danger-50);
}

.svc-delete__columns {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
}

.svc-delete__panel {
  display: grid;
  gap: var(--space-2);
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
  min-width: 0;
}

.svc-delete__panel-title {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  margin: 0;
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-secondary);
}

.svc-delete__panel-icon {
  flex-shrink: 0;
  width: 0.9375rem;
  height: 0.9375rem;
}

.svc-delete__panel-icon--danger { color: var(--color-danger-text); }
.svc-delete__panel-icon--safe { color: var(--color-success-text); }
.svc-delete__panel-icon--warn { color: var(--color-warning-text); }

.svc-delete__list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: grid;
  gap: var(--space-1-5);
}

.svc-delete__item {
  font-size: var(--text-xs);
  color: var(--color-text-primary);
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.svc-delete__mono {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  overflow-wrap: anywhere;
}

.svc-delete__sep {
  color: var(--color-text-muted);
}

.svc-delete__footer {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: var(--space-2);
  width: 100%;
}

@media (max-width: 640px) {
  .svc-delete__columns {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
