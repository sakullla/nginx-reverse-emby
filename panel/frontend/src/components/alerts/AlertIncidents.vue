<template>
  <section class="incidents" :aria-label="t('settings.alerts.incidents.title')" data-testid="alert-incidents">
    <p v-if="error" class="incidents-note incidents-note--error" role="alert">
      {{ error }}
      <span v-if="updatedAt">{{ t('settings.alerts.incidents.stale', { time: formatDateTime(updatedAt, locale) }) }}</span>
      <BaseButton size="sm" variant="secondary" :loading="loading" @click="emit('retry')">{{ t('common.retry') }}</BaseButton>
    </p>
    <p v-else-if="!rows.length && rules.length && !loading" class="incidents-note" role="status">
      <span class="i-ph-bell" aria-hidden="true"></span>
      {{ t(known ? 'settings.alerts.incidents.none' : 'settings.alerts.incidents.unknown') }}
    </p>
    <ul v-if="rows.length" :aria-busy="loading" role="list">
      <li v-for="row in shown" :key="row.key" class="incident" :data-severity="row.rule.severity" data-testid="alert-incident">
        <div class="incident-main">
          <div class="incident-heading">
            <span class="i-ph-warning-circle" aria-hidden="true"></span>
            <strong>{{ eventLabel(row.rule.trigger_type, t) || row.rule.name }}</strong>
            <span v-if="row.targetName" class="incident-target">{{ row.targetName }}</span>
          </div>
          <span v-if="!row.targetName">{{ t('settings.alerts.incidents.unresolved', { count: row.count }) }}</span>
          <div v-else-if="row.item.affected_services?.length" class="incident-refs">
            <span>{{ t('settings.alerts.incidents.related', { count: row.item.affected_services.length }) }}</span>
            <component
              :is="link"
              v-for="service in row.item.affected_services.slice(0, 2)"
              :key="service.id"
              v-bind="destination(incidentServiceLink(service, row.item, incidentTime))"
              data-testid="incident-service"
            >{{ service.name || '#' + service.id }}</component>
            <details v-if="row.item.affected_services.length > 2">
              <summary>{{ t('settings.alerts.affectedServicesMore', { count: row.item.affected_services.length - 2 }) }}</summary>
              <component
                :is="link"
                v-for="service in row.item.affected_services.slice(2)"
                :key="service.id"
                v-bind="destination(incidentServiceLink(service, row.item, incidentTime))"
              >{{ service.name || '#' + service.id }}</component>
            </details>
          </div>
          <span v-else>{{ t(row.item.affected_services ? 'settings.alerts.incidents.noneRelated' : 'settings.alerts.incidents.impactUnknown') }}</span>
        </div>
        <div class="incident-time">
          <time v-if="row.item.fired_at" :datetime="row.item.fired_at" :title="formatDateTime(row.item.fired_at, locale)">
            {{ t('settings.alerts.incidents.started', { time: formatDeliveryTime(row.item.fired_at, locale) }) }}
          </time>
          <span v-else>{{ t('settings.alerts.incidents.timeUnknown') }}</span>
          <time v-if="row.item.last_evaluated_at" :datetime="row.item.last_evaluated_at" :title="formatDateTime(row.item.last_evaluated_at, locale)">
            {{ t('settings.alerts.incidents.checked', { time: formatDeliveryTime(row.item.last_evaluated_at, locale) }) }}
          </time>
        </div>
        <div class="incident-actions">
          <component v-if="row.logs" :is="link" v-bind="destination(row.logs)" data-testid="incident-node-logs">
            {{ t('settings.alerts.incidents.nodeLogs') }} <span class="i-ph-arrow-right" aria-hidden="true"></span>
          </component>
          <component v-if="row.certificate" :is="link" v-bind="destination(row.certificate)" data-testid="incident-certificate">
            {{ t('settings.alerts.incidents.certificate') }} <span class="i-ph-arrow-right" aria-hidden="true"></span>
          </component>
          <button type="button" data-testid="incident-history" :title="row.rule.name" @click="emit('history', row.rule)">
            {{ t('settings.alerts.incidents.history') }}
          </button>
        </div>
      </li>
    </ul>
    <button
      v-if="rows.length > previewLimit"
      type="button"
      class="incidents-more"
      :aria-expanded="expanded"
      @click="expanded = !expanded"
    >{{ t(expanded ? 'settings.alerts.incidents.collapse' : 'settings.alerts.incidents.expand', { count: rows.length }) }}</button>
    <div v-if="recentService" class="recent-event" data-testid="alert-recent-service">
      <span>{{ t('settings.alerts.incidents.recent') }}</span>
      <button type="button" @click="emit('inspect', recentService)">{{ eventLabel(recentService.event_type, t) }}</button>
      <time :datetime="recentTime" :title="formatDateTime(recentTime, locale)">{{ formatDeliveryTime(recentTime, locale) }}</time>
      <component :is="link" v-bind="destination(incidentServiceLink(recentService.affected_services[0], recentService, incidentTime))">
        {{ recentService.affected_services[0].name || '#' + recentService.affected_services[0].id }}
      </component>
      <component
        v-if="recentLog"
        :is="link"
        v-bind="destination(recentLog)"
        data-testid="incident-service-logs"
      >{{ t(incidentBackendNode(recentService) === '' ? 'settings.alerts.incidents.chooseNode' : 'settings.alerts.incidents.accessLogs') }} <span class="i-ph-arrow-right" aria-hidden="true"></span></component>
    </div>
  </section>
</template>

<script setup>
import { computed, inject, ref } from 'vue'
import { RouterLink, routerKey } from 'vue-router'
import BaseButton from '../base/BaseButton.vue'
import { useI18n } from '../../i18n'
import { eventLabel, formatDateTime, formatDeliveryTime } from './alertModel.js'
import { incidentBackendNode, incidentCertificateLink, incidentLogLink, incidentServiceLink, incidentTimestamp } from './incidentLinks.js'

const props = defineProps({
  rules: { type: Array, required: true },
  recentService: { type: Object, default: null },
  incidentTime: { type: Object, default: () => ({}) },
  loading: Boolean,
  known: Boolean,
  error: String,
  updatedAt: String
})
const emit = defineEmits(['history', 'inspect', 'retry'])
const { t, locale } = useI18n()
const link = inject(routerKey, null)?.resolve ? RouterLink : 'a'
const destination = url => link === 'a' ? { href: url } : { to: url }
const expanded = ref(false)
const previewLimit = 3
const priority = { critical: 0, warning: 1, info: 2 }
const recentTime = computed(() => incidentTimestamp(props.recentService))
const recentLog = computed(() => props.recentService &&
  incidentLogLink(props.recentService, props.recentService.affected_services[0], props.incidentTime))

// Firing counts can survive an upgrade from a version without per-target
// details. Never infer a live target, start or recovery from a delivery.
const rows = computed(() => {
  const results = []
  for (const rule of props.rules) {
    if (!rule.enabled || !(rule.firing_count > 0)) continue
    const targets = rule.firing_targets || []
    for (const target of targets) {
      const item = { ...target, event_type: rule.trigger_type }
      results.push({
        key: rule.id + ':' + target.target_id,
        rule, item,
        targetName: target.agent_name || target.certificate_domain || '#' + target.target_id,
        logs: incidentLogLink(item, null, props.incidentTime),
        certificate: incidentCertificateLink(item, props.incidentTime)
      })
    }
    if (rule.firing_count > targets.length) {
      results.push({ key: rule.id, rule, item: {}, count: rule.firing_count - targets.length })
    }
  }
  return results.sort((a, b) => (priority[a.rule.severity] ?? 1) - (priority[b.rule.severity] ?? 1) ||
    (Date.parse(b.item.fired_at) || 0) - (Date.parse(a.item.fired_at) || 0))
})
const shown = computed(() => expanded.value ? rows.value : rows.value.slice(0, previewLimit))
</script>

<style scoped>
.incidents {
  container: incidents / inline-size;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  min-width: 0;
  overflow-wrap: anywhere;
  font-variant-numeric: tabular-nums;
}
.incidents :is(ul, p) { margin: 0; list-style: none; padding: 0; }
.incidents :is(a, button:not(.base-button), summary) {
  display: inline-flex;
  align-items: center;
  min-width: 0;
  min-height: 2rem;
  max-width: 100%;
  gap: var(--space-1);
  background: transparent;
  color: var(--color-primary);
  cursor: pointer;
  font: inherit;
  font-weight: var(--font-medium);
  text-decoration: none;
  border: 0;
  padding: 0;
  text-align: start;
}
.incidents :is(a, button, summary):hover { text-decoration: underline; text-underline-offset: 3px; }
.incidents :is(a, button, summary):focus-visible { outline: 2px solid var(--color-focus-ring); outline-offset: 2px; }
.incident {
  display: grid;
  grid-template-columns: minmax(0, 1.6fr) minmax(12rem, .85fr) auto;
  align-items: center;
  gap: var(--space-4);
  padding-block: var(--space-3);
  border-bottom: 1px solid var(--color-border-default);
}
.incidents-note, .incident-heading, .incident-actions, .incident-refs, .recent-event {
  display: flex;
  gap: var(--space-1) var(--space-3);
  align-items: center;
  flex-wrap: wrap;
}
.incident-heading { color: var(--color-danger-text); gap: var(--space-2); font-size: var(--text-base); }
.incident[data-severity="warning"] .incident-heading { color: var(--color-warning-text); }
.incident[data-severity="info"] .incident-heading { color: var(--color-text-primary); }
.incident-heading strong { font-weight: var(--font-semibold); }
.incident-target { color: var(--color-text-primary); font-weight: var(--font-semibold); }
.incident-refs, .incident-time { font-size: var(--text-xs); }
.incident-refs details[open] { display: flex; flex-wrap: wrap; gap: var(--space-3); }
.incident-time, .incident-main { display: grid; gap: var(--space-1); min-width: 0; }
.incident-time > :first-child { color: var(--color-text-primary); font-size: var(--text-sm); }
.incidents-note--error { color: var(--color-warning-text); }
.incident-actions { justify-content: flex-end; gap: var(--space-4); }
.incidents .incident-actions button:last-child { color: var(--color-text-secondary); }
.recent-event { padding-top: var(--space-2); font-size: var(--text-sm); }
.recent-event button:first-of-type { color: var(--color-text-primary); }
.recent-event a + a { margin-inline-start: auto; }
@container incidents (max-width: 46rem) {
  .incident { grid-template-columns: minmax(0, 1fr); gap: var(--space-1); padding-block: var(--space-2); }
  .incident-time { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-1) var(--space-3); }
  .incident-actions { justify-content: flex-start; gap: var(--space-5); }
  .incidents .incident-actions :is(a, button), .incidents .recent-event :is(a, button), .incidents .incidents-more { min-height: 2.75rem; }
  .recent-event { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 0 var(--space-2); }
  .recent-event > span { grid-column: 1; }
  .recent-event button { grid-column: 1; grid-row: 2; }
  .recent-event time { grid-column: 2; grid-row: 1; }
  .recent-event a:first-of-type { grid-column: 1; grid-row: 3; }
  .recent-event a + a { grid-column: 2; grid-row: 3; }
  .recent-event time { font-size: var(--text-xs); }
}
</style>
