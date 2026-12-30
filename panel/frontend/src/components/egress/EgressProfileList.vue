<template>
  <ResourceList class="egress-list" :aria-label="t('infra.egress.listAria')" data-testid="egress-list">
    <template #header>
      <div class="egress-list__head" aria-hidden="true">
        <span>{{ t('infra.egressForm.nameLabel') }}</span>
        <span>{{ t('infra.egress.route') }}</span>
        <span>{{ t('infra.egress.usedByLabel') }}</span>
        <span>{{ t('infra.relay.colStatus') }}</span>
      </div>
    </template>
    <ResourceRow
      v-for="row in rows"
      :key="row.profile.id"
      :title="row.name"
      :muted="row.disabled"
      data-testid="egress-card"
      clickable
      @open="$emit('edit', row.profile)"
    >
      <template #subtitle>
        <span class="egress-list__id">#{{ row.profile.id }}</span>
        <span v-if="row.description" class="egress-list__description" :title="row.description">{{ row.description }}</span>
      </template>
      <template #meta>
        <div class="egress-list__route">
          <span class="egress-list__badge" :data-egress-type="row.type" data-testid="egress-type-badge">
            <span :class="icons[row.type]" aria-hidden="true"></span>
            {{ row.label }}
          </span>
          <span v-if="row.authenticated" class="egress-list__auth" :title="t('infra.egress.authenticated')">
            <span class="i-ph-key" aria-hidden="true"></span>
            <span class="visually-hidden">{{ t('infra.egress.authenticated') }}</span>
          </span>
          <div v-if="row.address" class="egress-list__address">
            <code>{{ row.address }}</code>
            <CopyButton
              :value="row.address"
              :label="t('infra.egress.copyEndpoint')"
              :success-message="t('infra.egress.copied')"
              data-testid="egress-copy"
            />
          </div>
          <span v-else-if="row.type !== 'direct'" class="egress-list__invalid">{{ t('infra.egress.noAddress') }}</span>
          <span v-else class="egress-list__direct">{{ t('infra.egress.noProxy') }}</span>
        </div>
        <button
          type="button"
          class="egress-list__toggle"
          :aria-expanded="openId === row.profile.id"
          :aria-controls="openId === row.profile.id ? uid + '-services' : undefined"
          data-testid="egress-toggle-services"
          @click="toggleServices(row.profile.id)"
        >
          <span :class="openId === row.profile.id ? 'i-ph-caret-up' : 'i-ph-link-simple'" aria-hidden="true"></span>
          {{ t(openId === row.profile.id ? 'infra.egress.usedByLabel' : 'infra.common.viewServices') }}
        </button>
        <div
          v-if="openId === row.profile.id"
          :id="uid + '-services'"
          class="egress-list__services"
          data-testid="egress-service-refs"
          @click.stop
          @keydown.esc.stop="hideServices"
        >
          <span>{{ t('infra.egress.usedByLabel') }}</span>
          <ServiceRefLinks v-if="row.services.length" :services="row.services" :max-visible="6" compact />
          <LazyServiceRefsBody v-else :egress-profile-id="row.profile.id" :max-visible="6" />
          <button v-if="fromMenu" type="button" class="settings-egress__hide" @click="hideServices">{{ t('infra.common.hideReferences') }}</button>
        </div>
      </template>
      <template #status>
        <StatusPill
          :status="row.disabled ? 'disabled' : 'active'"
          :label="row.disabled ? t('infra.common.disabled') : t('infra.common.enabled')"
          size="sm"
        />
      </template>
      <template #actions>
        <BaseActionMenu
          :items="menuItems"
          :label="t('common.moreActions') + ' · ' + row.name"
          @select="onAction(row, $event.id)"
        />
      </template>
    </ResourceRow>
  </ResourceList>
</template>

<script setup>
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from '../../i18n'
import BaseActionMenu from '../base/BaseActionMenu.vue'
import ResourceList from '../base/ResourceList.vue'
import ResourceRow from '../base/ResourceRow.vue'
import StatusPill from '../base/StatusPill.vue'
import CopyButton from '../common/CopyButton.vue'
import ServiceRefLinks from '../certs/ServiceRefLinks.vue'
import LazyServiceRefsBody from '../certs/LazyServiceRefsBody.vue'

const props = defineProps({ rows: { type: Array, required: true } })
const emit = defineEmits(['edit', 'delete'])
const { t } = useI18n()
const uid = useId()
const openId = ref(null)
const fromMenu = ref(false)
const icons = {
  direct: 'i-ph-arrow-up-right-bold',
  http: 'i-ph-globe',
  socks: 'i-ph-plugs-connected',
  unknown: 'i-ph-question'
}
const menuItems = computed(() => [
  { id: 'edit', label: t('infra.common.edit'), icon: 'i-ph-pencil-simple' },
  { id: 'services', label: t('infra.common.viewServices'), icon: 'i-ph-stack' },
  { id: 'delete', label: t('infra.common.delete'), icon: 'i-ph-trash', tone: 'danger' }
])

watch(() => props.rows, rows => {
  if (!rows.some(row => row.profile.id === openId.value)) openId.value = null
})

function toggleServices(id) {
  fromMenu.value = false
  openId.value = openId.value === id ? null : id
}

function hideServices(event) {
  const selector = fromMenu.value ? '.base-action-menu__trigger' : '.egress-list__toggle'
  event.currentTarget.closest('[data-testid="egress-card"]')?.querySelector(selector)?.focus()
  openId.value = null
}

function onAction(row, id) {
  if (id === 'edit') emit('edit', row.profile)
  else if (id === 'delete') emit('delete', row)
  else if (id === 'services') {
    fromMenu.value = true
    openId.value = row.profile.id
  }
}
</script>

<style scoped>
.egress-list {
  container: egress / inline-size;
  --cols: minmax(9rem, 1.25fr) minmax(13rem, 1.75fr) minmax(7.5rem, 0.85fr) 5.5rem 2.25rem;
}
.egress-list__head,
.egress-list :deep(.resource-row) {
  display: grid;
  grid-template-columns: var(--cols);
  align-items: center;
  gap: 0 var(--space-4);
}
.egress-list__head { width: 100%; }
.egress-list :deep(.resource-row) {
  grid-template-areas:
    'main address toggle status actions'
    'services services services services services';
  min-height: 4rem;
  padding-block: var(--space-2-5);
}
.egress-list :deep(.resource-row__main) { grid-area: main; gap: var(--space-1); }
.egress-list :deep(.resource-row__title) { white-space: normal; overflow-wrap: anywhere; }
.egress-list :deep(.resource-row__subtitle) {
  display: flex;
  gap: var(--space-2);
  align-items: baseline;
  white-space: normal;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}
.egress-list__id { flex-shrink: 0; white-space: nowrap; font: var(--text-xs)/1.5 var(--font-mono); color: var(--color-text-tertiary); }
.egress-list__description { min-width: 0; overflow-wrap: anywhere; }
.egress-list :deep(.resource-row__meta) { display: contents; }
.egress-list :deep(.resource-row__actions) { grid-area: actions; }
.egress-list :deep(.resource-row__status) { grid-area: status; justify-content: flex-start; }
.egress-list__services {
  grid-area: services;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-3);
  min-width: 0;
  padding: var(--space-2) var(--space-3);
  margin-top: var(--space-3);
  background: var(--color-bg-subtle);
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  cursor: auto;
}
.settings-egress__hide, .egress-list__toggle {
  display: inline-flex;
  align-items: center;
  justify-self: start;
  gap: var(--space-1);
  min-height: 2rem;
  padding: 0;
  border: 0;
  background: none;
  color: var(--color-primary);
  font: inherit;
  font-size: var(--text-xs);
  text-align: start;
  cursor: pointer;
}
.egress-list__toggle { grid-area: toggle; }
.egress-list__toggle > span { flex-shrink: 0; font-size: 1rem; }
.settings-egress__hide { margin-left: auto; color: var(--color-text-secondary); }
.settings-egress__hide:hover, .egress-list__toggle:hover { text-decoration: underline; }
.settings-egress__hide:focus-visible, .egress-list__toggle:focus-visible {
  outline: none;
  border-radius: var(--radius-xs);
  box-shadow: var(--shadow-focus);
}
.egress-list__route {
  grid-area: address;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-1-5);
  min-width: 0;
}
.egress-list__badge {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  min-height: 1.375rem;
  padding-inline: var(--space-1-5);
  border-radius: var(--radius-sm);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  white-space: nowrap;
}
.egress-list__badge > span { font-size: 0.9375rem; }
.egress-list__badge[data-egress-type="socks"] { color: var(--color-info-text); background: var(--color-info-subtle); }
.egress-list__badge[data-egress-type="http"] { color: var(--color-primary); background: var(--color-primary-subtle); }
.egress-list__auth { display: flex; color: var(--color-text-secondary); font-size: 0.9375rem; }
.egress-list__address {
  display: flex;
  align-items: center;
  gap: var(--space-1);
  min-width: 0;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
}
.egress-list__address code { font-family: var(--font-mono); overflow-wrap: anywhere; }
.egress-list__invalid, .egress-list__direct { color: var(--color-text-secondary); font-size: var(--text-xs); }
.egress-list__invalid { color: var(--color-warning-text); }
@container egress (max-width: 45rem) {
  .egress-list :deep(.resource-list__header) { display: none; }
  .egress-list :deep(.resource-list__header + .resource-list__rows) { --resource-list-top-radius: calc(var(--radius-xl) - 1px); }
  .egress-list :deep(.resource-row) {
    grid-template-areas:
      'main status actions'
      'address address address'
      'toggle toggle toggle'
      'services services services';
    grid-template-columns: minmax(0, 1fr) auto auto;
    gap: var(--space-1) var(--space-2);
    align-items: start;
  }
  .egress-list :deep(.resource-row__status) { padding-top: 2px; }
  .egress-list :deep(.resource-row__actions) { margin-top: -4px; }
  .egress-list__services { margin-top: 0; }
}
</style>
