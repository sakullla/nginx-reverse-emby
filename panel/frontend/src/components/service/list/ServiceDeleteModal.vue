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
      <section data-testid="service-delete-stopped">
        <h4 class="svc-delete__title">{{ t('serviceCenter.delete.stoppedTitle') }}</h4>
        <ul class="svc-delete__list">
          <li v-for="(entry, index) in impact.stopped" :key="`${entry.serviceId}-${entry.agentId}-${index}`">
            <strong>{{ entry.serviceName }}</strong>
            <span class="svc-delete__detail">
              <template v-if="entry.entry && entry.entry !== entry.serviceName"><code>{{ entry.entry }}</code> · </template>{{ entry.agentName }}
            </span>
          </li>
        </ul>
      </section>

      <section v-if="impact.cleaned.length" data-testid="service-delete-cleaned">
        <h4 class="svc-delete__title">{{ t('serviceCenter.delete.cleanedTitle') }}</h4>
        <ul class="svc-delete__list">
          <li v-for="(item, index) in impact.cleaned" :key="`${item.kind}-${item.id}-${index}`">
            <span>{{ kindLabel(item.kind) }} <code>{{ item.label }}</code></span>
            <span class="svc-delete__detail">{{ item.reason }}</span>
          </li>
        </ul>
      </section>

      <section data-testid="service-delete-retained">
        <h4 class="svc-delete__title">{{ t('serviceCenter.delete.retainedTitle') }}</h4>
        <ul class="svc-delete__list">
          <li v-for="(item, index) in impact.retained" :key="`${item.kind}-${index}`">
            <span>{{ item.label || kindLabel(item.kind) }}<template v-if="item.id">{{ ' ' }}<code>{{ item.id }}</code></template></span>
            <span class="svc-delete__detail">{{ item.reason }}</span>
          </li>
        </ul>
        <p v-if="sharingIncomplete" class="svc-delete__note svc-delete__note--warning" role="status" data-testid="service-delete-sharing-incomplete">
          {{ t('serviceCenter.delete.sharingIncomplete') }}
        </p>
      </section>

      <p class="svc-delete__note" data-testid="service-delete-offline-note">
        {{ t('serviceCenter.delete.offlineWarning') }}
      </p>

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
import { BaseButton, BaseCallout, BaseModal } from '../../base'
import { useI18n } from '../../../i18n'
import { computeDeleteImpact } from './servicePresenter.js'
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
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-5);
}

.svc-delete__title {
  margin: 0 0 var(--space-1);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.svc-delete__list {
  margin: 0;
  padding: 0;
  list-style: none;
}

.svc-delete__list > li {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-0-5);
  padding: var(--space-2) 0;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  line-height: 1.5;
  overflow-wrap: break-word;
  word-break: normal;
}

.svc-delete__list > li + li { border-top: 1px solid var(--color-border-subtle); }
.svc-delete__list strong { font-weight: var(--font-medium); }
.svc-delete__list code { font-family: var(--font-mono); font-size: 0.95em; }
.svc-delete__detail { color: var(--color-text-secondary); font-size: var(--text-xs); }

.svc-delete__note {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.5;
}

.svc-delete__note--warning { color: var(--color-warning-text); }

.svc-delete__footer {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: var(--space-2);
  width: 100%;
}
</style>
