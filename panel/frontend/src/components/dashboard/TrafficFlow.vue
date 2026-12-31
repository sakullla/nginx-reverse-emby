<template>
  <section class="traffic-flow" :class="{ 'traffic-flow--closed': !open }" data-testid="traffic-flow" :aria-labelledby="headingId">
    <header class="traffic-flow__header">
      <div class="traffic-flow__heading">
        <h2 :id="headingId">
          <button
            v-if="expandable" type="button" data-testid="dashboard-toggle-flow"
            class="traffic-flow__toggle" :aria-expanded="open" :aria-controls="open ? `${headingId}-content` : undefined"
            @click="toggle"
          >
            <span :class="open ? 'i-ph-caret-down' : 'i-ph-caret-right'" aria-hidden="true"></span>
            {{ t('overview.flow.title') }}
          </button>
          <template v-else>{{ t('overview.flow.title') }}</template>
        </h2>
        <p v-if="ready || !open" class="traffic-flow__subtitle">{{ t('overview.flow.subtitle') }}</p>
      </div>
      <TrafficTableToggle v-if="open && ready" v-model="showTable" data-testid="traffic-flow-toggle" />
    </header>

    <div v-if="open" :id="`${headingId}-content`" class="traffic-flow__content">
      <p v-if="stale" class="traffic-flow__stale" role="status">
        <StatusMark tone="warning" />{{ updated ? t('overview.stale', { time: updated }) : t('overview.flow.stale') }}
        <BaseButton variant="secondary" size="sm" :loading="retrying" data-testid="traffic-flow-retry" @click="emit('retry')">{{ t('common.retry') }}</BaseButton>
      </p>
      <SkeletonList v-if="status === 'loading'" class="traffic-flow__loading" variant="rows" :count="4" :label="t('overview.flow.loading')" />

      <ErrorState
        v-else-if="status === 'error'"
        compact
        data-testid="traffic-flow-error"
        :title="t('overview.flow.errorTitle')"
        :message="error"
        :retry-label="t('common.retry')"
        :retrying="retrying"
        @retry="emit('retry')"
      />

      <p v-else-if="!ready" class="traffic-flow__message" :data-testid="`traffic-flow-${message}`">
        <strong>{{ t(`overview.flow.${message}Title`) }}</strong>
        <span>{{ t(`overview.flow.${message}Desc`) }}</span>
      </p>

      <template v-else>
        <div v-if="showTable" class="traffic-flow__table-wrap">
          <table class="traffic-flow__table" data-testid="traffic-flow-table">
            <caption class="visually-hidden">{{ t('overview.flow.subtitle') }}</caption>
            <thead>
              <tr>
                <th scope="col">{{ t('overview.flow.node') }}</th>
                <th scope="col">{{ t('overview.flow.service') }}</th>
                <th scope="col" class="traffic-flow__number">{{ t('overview.flow.traffic') }}</th>
                <th scope="col" class="traffic-flow__number">{{ t('overview.flow.share') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in tableRows" :key="row.key">
                <td>
                  <component :is="row.node.to ? RouterLink : 'span'" :to="row.node.to || undefined" class="traffic-flow__name">{{ row.node.label }}</component>
                  <span v-if="row.node.offlineLabel" class="traffic-flow__offline"><StatusMark tone="danger" />{{ row.node.offlineLabel }}</span>
                </td>
                <td>
                  <RouterLink :to="row.service.to" class="traffic-flow__name">{{ row.service.label }}<span v-if="row.service.detail" class="traffic-flow__detail"> · {{ row.service.detail }}</span></RouterLink>
                  <span v-if="row.service.diagnoseTo" class="traffic-flow__state">
                    <StatusMark :tone="row.service.tone" />{{ row.service.conclusion }}
                    <RouterLink :to="row.service.diagnoseTo" class="traffic-flow__diagnose" :aria-label="t('overview.flow.diagnoseAria', { name: row.service.fullLabel })">{{ t('overview.flow.diagnose') }}</RouterLink>
                  </span>
                </td>
                <td class="traffic-flow__number">{{ formatBytes(row.bytes) }}</td>
                <td class="traffic-flow__number">{{ formatPercentage(row.bytes / flow.total * 100) }}</td>
              </tr>
            </tbody>
          </table>
        </div>

        <div
          v-else
          class="traffic-flow__chart"
          :class="{ 'traffic-flow__chart--active': active }"
          :style="{ height: `${layout.height}px` }"
          data-testid="traffic-flow-chart"
        >
          <ul class="traffic-flow__side traffic-flow__side--nodes" :aria-label="t('overview.flow.nodesAria')">
            <li
              v-for="node in nodes"
              :key="node.key"
              class="traffic-flow__item"
              :style="itemStyle(node)"
              data-testid="traffic-flow-node"
              v-on="highlight(node.key)"
            >
              <component :is="node.to ? RouterLink : 'span'" :to="node.to || undefined" class="traffic-flow__name" :title="node.label">{{ node.label }}</component>
              <span class="traffic-flow__meta tabular-nums">
                <span v-if="node.offlineLabel" class="traffic-flow__offline"><StatusMark tone="danger" />{{ node.offlineLabel }}</span>
                <span>{{ formatBytes(node.bytes) }}</span>
              </span>
              <span class="traffic-flow__bar" :class="{ 'traffic-flow__bar--danger': node.offline }" :style="barStyle(node)" aria-hidden="true"></span>
            </li>
          </ul>

          <svg
            class="traffic-flow__ribbons"
            :viewBox="`0 0 100 ${layout.height}`"
            preserveAspectRatio="none"
            aria-hidden="true"
            focusable="false"
          >
            <path
              v-for="ribbon in layout.ribbons"
              :key="ribbon.key"
              :d="ribbon.path"
              class="traffic-flow__ribbon"
              :class="{
                'traffic-flow__ribbon--danger': ribbon.offline,
                'is-active': active === ribbon.key || active === ribbon.node || active === ribbon.service
              }"
              vector-effect="non-scaling-stroke"
              data-testid="traffic-flow-ribbon"
              @mouseenter="active = ribbon.key"
              @mouseleave="active = ''"
            >
              <title>{{ ribbonTitle(ribbon) }}</title>
            </path>
          </svg>

          <ul class="traffic-flow__side traffic-flow__side--services" :aria-label="t('overview.flow.servicesAria')">
            <li
              v-for="service in services"
              :key="service.key"
              class="traffic-flow__item"
              :style="itemStyle(service)"
              data-testid="traffic-flow-service"
              v-on="highlight(service.key)"
            >
              <RouterLink :to="service.to" class="traffic-flow__name traffic-flow__name--split" :title="service.fullLabel">
                <span>{{ service.label }}</span><span v-if="service.detail" class="traffic-flow__detail"> · {{ service.detail }}</span>
              </RouterLink>
              <span class="traffic-flow__meta tabular-nums">
                <span>{{ formatBytes(service.bytes) }}</span>
                <span v-if="service.diagnoseTo" class="traffic-flow__state" :title="service.conclusion">
                  <StatusMark :tone="service.tone" />
                  <span class="visually-hidden">{{ service.conclusion }}</span>
                  <RouterLink
                    :to="service.diagnoseTo"
                    class="traffic-flow__diagnose"
                    :aria-label="t('overview.flow.diagnoseAria', { name: service.fullLabel })"
                    data-testid="traffic-flow-diagnose"
                  >{{ t('overview.flow.diagnose') }}</RouterLink>
                </span>
              </span>
              <span class="traffic-flow__bar" :class="`traffic-flow__bar--${service.tone}`" :style="barStyle(service)" aria-hidden="true"></span>
            </li>
          </ul>
        </div>

        <footer class="traffic-flow__notes" data-testid="traffic-flow-notes">
          <p>{{ t('overview.flow.notes.scope', { total: formatBytes(flow.total) }) }}</p>
          <p v-for="note in flow.notes" :key="note.key" :data-note="note.key">{{ t(`overview.flow.notes.${note.key}`, note, note.count) }}</p>
        </footer>
      </template>
    </div>
  </section>
</template>

<script setup>
import { computed, nextTick, ref, useId } from 'vue'
import { RouterLink } from 'vue-router'
import BaseButton from '../base/BaseButton.vue'
import ErrorState from '../base/ErrorState.vue'
import SkeletonList from '../base/SkeletonList.vue'
import StatusMark from '../base/StatusMark.vue'
import TrafficTableToggle from '../traffic/TrafficTableToggle.vue'
import { serviceEntryLabel } from '../../api/serviceModel'
import { serviceDisplayName, serviceHeadline } from '../service/list/servicePresenter'
import { formatBytes, formatPercentage } from '../../utils/trafficStats'
import { useI18n } from '../../i18n'
import { layoutTrafficFlow } from './flowModel'

const props = defineProps({
  // loading | error | off (statistics disabled) | ready
  status: { type: String, default: 'loading' },
  // buildTrafficFlow() result; required when ready.
  flow: { type: Object, default: null },
  error: { type: String, default: '' },
  retrying: { type: Boolean, default: false },
  // The last refresh failed; `flow` still holds the previous numbers.
  stale: Boolean,
  updated: { type: String, default: '' },
  expandable: Boolean,
  expanded: Boolean
})
const emit = defineEmits(['retry', 'toggle'])
const { t, locale } = useI18n()
const open = computed(() => !props.expandable || props.expanded)
async function toggle(event) {
  const trigger = event.currentTarget
  emit('toggle')
  await nextTick()
  const viewport = trigger.closest('main')
  if (open.value && viewport && viewport.getBoundingClientRect().bottom - trigger.getBoundingClientRect().bottom < 280) {
    trigger.closest('section').scrollIntoView?.({ block: 'start' })
  }
}
const headingId = `traffic-flow-${useId()}`
const showTable = ref(false)
// Key of the node, service or ribbon under the pointer or keyboard focus.
const active = ref('')

const ready = computed(() => props.status === 'ready' && props.flow?.state === 'ready')
const message = computed(() => (props.status === 'off' ? 'off' : props.flow?.state || 'none'))
const layout = computed(() => layoutTrafficFlow(props.flow))

function presentNode(node) {
  if (node.other) {
    return {
      ...node,
      label: t('overview.flow.otherNodes', { count: node.count }),
      to: '/agents',
      offlineLabel: node.offlineCount ? t('overview.flow.offlineCount', { count: node.offlineCount }) : ''
    }
  }
  return {
    ...node,
    label: node.name || t('overview.flow.unknownNode'),
    to: node.unnamed ? '' : `/agents/${encodeURIComponent(node.id)}`,
    offlineLabel: node.offline ? t('ui.status.offline') : ''
  }
}

// Services sharing a name are told apart by the first of these that differs
// for each of them.
const DISTINCTIONS = [
  (row) => row.nodeName,
  (row) => serviceEntryLabel(row.service).replace(/^https?:\/\//i, ''),
  (row) => `#${row.id}`
]
const serviceDetails = computed(() => {
  const byName = new Map()
  for (const row of layout.value.services) {
    if (row.other) continue
    const name = serviceDisplayName(row.service, t)
    byName.set(name, [...(byName.get(name) || []), row])
  }
  const details = new Map()
  for (const rows of byName.values()) {
    if (rows.length < 2) continue
    const distinct = DISTINCTIONS.find((read) => {
      const values = rows.map(read)
      return values.every(Boolean) && new Set(values).size === rows.length
    })
    for (const row of rows) details.set(row.key, distinct(row))
  }
  return details
})

function presentService(row) {
  if (row.other) {
    const label = t('overview.flow.otherServices', { count: row.count })
    return { ...row, label, fullLabel: label, to: '/services?sort=-traffic', tone: 'meter' }
  }
  const to = `/services/${encodeURIComponent(row.id)}`
  const label = serviceDisplayName(row.service, t)
  const detail = serviceDetails.value.get(row.key) || ''
  const headline = row.attention ? serviceHeadline(row.service, t, locale.value) : null
  return {
    ...row,
    label,
    detail,
    fullLabel: detail ? `${label} · ${detail}` : label,
    to,
    diagnoseTo: row.attention ? `${to}?tab=diagnostics` : '',
    conclusion: headline?.label,
    tone: headline?.tone || 'meter'
  }
}

const nodes = computed(() => layout.value.nodes.map(presentNode))
const services = computed(() => layout.value.services.map(presentService))
const labels = computed(() => new Map([
  ...nodes.value.map((node) => [`node/${node.key}`, node]),
  ...services.value.map((service) => [`service/${service.key}`, service])
]))
const tableRows = computed(() => props.flow.links.map((link) => ({
  ...link,
  node: labels.value.get(`node/${link.node}`),
  service: labels.value.get(`service/${link.service}`)
})))

function ribbonTitle(ribbon) {
  return t('overview.flow.ribbon', {
    node: labels.value.get(`node/${ribbon.node}`).label,
    service: labels.value.get(`service/${ribbon.service}`).fullLabel,
    traffic: formatBytes(ribbon.bytes)
  })
}

function highlight(key) {
  const on = () => { active.value = key }
  const off = () => { active.value = '' }
  return { mouseenter: on, mouseleave: off, focusin: on, focusout: off }
}

const itemStyle = (row) => ({ top: `${row.top}px`, height: `${row.slot}px` })
const barStyle = (row) => ({ top: `${row.barTop}px`, height: `${Math.max(2, row.size)}px` })
</script>

<style scoped>
.traffic-flow {
  display: grid;
  gap: var(--space-3-5);
  min-width: 0;
  padding: var(--space-5);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-xl);
  box-sizing: border-box;
  container-type: inline-size;
}

.traffic-flow__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
}

.traffic-flow__content { display: grid; gap: var(--space-4); min-width: 0; }
.traffic-flow--closed { padding-block: var(--space-1); }
.traffic-flow__toggle {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  min-height: 2.75rem;
  padding: 0;
  border: 0;
  font: inherit;
  color: inherit;
  background: transparent;
  cursor: pointer;
}
.traffic-flow__toggle:hover { color: var(--color-primary); }
.traffic-flow__toggle:focus-visible { outline-offset: 2px; }

.traffic-flow__heading {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: var(--space-1) var(--space-2-5);
  min-width: 0;
}

.traffic-flow h2 {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-md);
  font-weight: var(--font-semibold);
  letter-spacing: var(--tracking-tight);
  line-height: var(--leading-tight);
}

.traffic-flow p { margin: 0; }

.traffic-flow__subtitle {
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
}

.traffic-flow__message {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1) var(--space-2-5);
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
}

.traffic-flow__message strong { color: var(--color-text-secondary); font-weight: var(--font-medium); }
.traffic-flow__message span { min-width: 0; overflow-wrap: anywhere; }

.traffic-flow__loading { min-height: 24rem; align-content: start; }

.traffic-flow__chart {
  --flow-bar: 5px;
  display: grid;
  grid-template-columns: minmax(5.25rem, 11rem) minmax(3rem, 1fr) minmax(8rem, 13rem);
  /* A definite row, so the SVG cannot fall back to its own aspect ratio. */
  grid-template-rows: 100%;
}

.traffic-flow__side {
  position: relative;
  min-width: 0;
  margin: 0;
  padding: 0;
  list-style: none;
}

.traffic-flow__item {
  position: absolute;
  inset-inline: 0;
  display: flex;
  flex-direction: column;
  justify-content: center;
  min-width: 0;
  box-sizing: border-box;
  line-height: 1.3;
}

.traffic-flow__side--nodes .traffic-flow__item {
  align-items: flex-end;
  padding-inline-end: calc(var(--flow-bar) + var(--space-2-5));
  text-align: end;
}

.traffic-flow__side--services .traffic-flow__item {
  align-items: flex-start;
  padding-inline-start: calc(var(--flow-bar) + var(--space-2-5));
}

.traffic-flow__name {
  max-width: 100%;
  /* Room between the text and the focus outline. */
  margin-inline: -2px;
  padding-inline: 2px;
  box-sizing: border-box;
  overflow: hidden;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  text-decoration: none;
  text-overflow: ellipsis;
  white-space: nowrap;
}

a.traffic-flow__name:hover { color: var(--color-primary); text-decoration: underline; text-underline-offset: 3px; }
.traffic-flow__name:focus-visible { outline-offset: 0; border-radius: var(--radius-xs); }

/* Both the name and what tells it apart stay visible when space is short. */
.traffic-flow__name--split { display: flex; }
.traffic-flow__name--split > span { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: pre; }
.traffic-flow__detail { color: var(--color-text-tertiary); font-weight: var(--font-normal); }

.traffic-flow__meta {
  display: flex;
  flex-wrap: wrap;
  gap: 0 var(--space-2);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.traffic-flow__side--nodes .traffic-flow__meta { justify-content: flex-end; }

.traffic-flow__offline,
.traffic-flow__state {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  white-space: nowrap;
}

.traffic-flow__offline { color: var(--color-danger-text); font-weight: var(--font-medium); }
.traffic-flow .status-mark { --status-mark-size: 0.5625rem; }

.traffic-flow__diagnose {
  color: var(--color-primary);
  font-weight: var(--font-medium);
  text-decoration: underline;
  text-underline-offset: 2px;
}

.traffic-flow__bar {
  position: absolute;
  width: var(--flow-bar);
  border-radius: 1.5px;
  background: var(--color-meter);
}

.traffic-flow__side--nodes .traffic-flow__bar { inset-inline-end: 0; }
.traffic-flow__side--services .traffic-flow__bar { inset-inline-start: 0; }
.traffic-flow__bar--danger { background: var(--color-danger-mark); }
.traffic-flow__bar--warning { background: var(--color-warning-mark); }

.traffic-flow__ribbons {
  display: block;
  width: 100%;
  height: 100%;
  overflow: visible;
}

.traffic-flow__ribbon {
  fill: var(--color-meter);
  stroke: var(--color-meter);
  stroke-width: 0.75;
  opacity: 0.24;
  transition: opacity var(--duration-normal) var(--ease-default);
}

.traffic-flow__ribbon--danger { fill: var(--color-danger-mark); stroke: var(--color-danger-mark); }
.traffic-flow__chart--active .traffic-flow__ribbon { opacity: 0.08; }
.traffic-flow__chart--active .traffic-flow__ribbon.is-active { opacity: 0.56; }

/* The inset keeps focus outlines of the first column from being clipped. */
.traffic-flow__table-wrap { min-width: 0; margin-inline: -4px; padding-inline: 4px; overflow-x: auto; }

.traffic-flow__table {
  width: 100%;
  border-collapse: collapse;
  font-size: var(--text-sm);
}

.traffic-flow__table th {
  padding: var(--space-1-5) var(--space-2);
  color: var(--color-text-tertiary);
  font-weight: var(--font-medium);
  text-align: start;
  white-space: nowrap;
}

.traffic-flow__table td {
  padding: var(--space-2);
  border-top: 1px solid var(--color-border-subtle);
  vertical-align: baseline;
}

.traffic-flow__table :is(th, td):first-child { padding-inline-start: 0; }
.traffic-flow__table :is(th, td):last-child { padding-inline-end: 0; }
.traffic-flow__table .traffic-flow__number { text-align: end; white-space: nowrap; font-variant-numeric: tabular-nums; }
.traffic-flow__table .traffic-flow__name { margin-inline-end: var(--space-2); overflow-wrap: anywhere; word-break: normal; white-space: normal; }
.traffic-flow__table .traffic-flow__state { flex-wrap: wrap; white-space: normal; overflow-wrap: anywhere; }

.traffic-flow__notes {
  display: grid;
  gap: var(--space-0-5);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  line-height: 1.5;
}

.traffic-flow__stale { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); color: var(--color-warning-text); }

@media (max-width: 640px) {
  .traffic-flow { padding-inline: var(--space-4); }
  .traffic-flow:not(.traffic-flow--closed) { padding-block: var(--space-3-5); }
  /* Few rows on this side: long node names may take two lines. */
  .traffic-flow__side--nodes .traffic-flow__name {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    overflow-wrap: break-word;
    word-break: normal;
    white-space: normal;
  }
}

@container (max-width: 285px) {
  .traffic-flow__chart { grid-template-columns: minmax(0, 1fr) 2rem minmax(0, 1.25fr); }
  .traffic-flow__meta { line-height: 1.15; }
}

@media (prefers-reduced-motion: reduce) {
  .traffic-flow__ribbon { transition: none; }
}
</style>
