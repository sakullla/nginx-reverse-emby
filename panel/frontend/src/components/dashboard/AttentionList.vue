<template>
  <div v-if="clear" class="attention-clear" role="status" data-testid="attention-clear">
    <StatusMark :tone="summary ? 'neutral' : 'success'" />
    <RouterLink v-if="summaryTo" :to="summaryTo" class="attention-clear__title attention-row__link">{{ summary }}</RouterLink>
    <span v-else class="attention-clear__title">{{ summary || t('overview.attentionList.clear') }}</span>
    <RouterLink to="/notifications" class="attention-list__alerts" data-testid="attention-alerts-link">
      {{ t('overview.attentionList.alertsLink') }}
    </RouterLink>
  </div>

  <section v-else class="attention-list" data-testid="attention-list" :aria-labelledby="headingId">
    <span class="visually-hidden" role="status" aria-atomic="true">{{ items.map(itemTitle).join(' · ') }}</span>
    <header class="attention-list__header">
      <h2 :id="headingId">{{ t(loading && !items.length ? 'overview.attentionList.loading' : 'overview.attentionList.title') }}</h2>
      <button
        v-if="canShowScope"
        type="button"
        class="attention-list__scope"
        data-testid="attention-scope"
        :aria-expanded="scopeOpen"
        :aria-controls="`${headingId}-scope`"
        @click="scopeOpen = !scopeOpen"
      >
        {{ t('overview.attentionList.related', { count: related.length }) }}
        <span :class="scopeOpen ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true"></span>
      </button>
      <RouterLink to="/notifications" class="attention-list__alerts" data-testid="attention-alerts-link">
        {{ t('overview.attentionList.alertsLink') }}
      </RouterLink>
    </header>

    <div v-if="canShowScope" v-show="scopeOpen" :id="`${headingId}-scope`" class="attention-list__references">
      <template v-if="scopeOpen">
        <p>{{ t('overview.attentionList.relatedHint') }}</p>
        <RouterLink
          v-for="link in related.slice(0, visibleCount)" :key="link.key" :to="link.to"
          class="attention-row__link" data-testid="attention-related"
        >{{ link.label }}</RouterLink>
        <button
          v-if="related.length > visibleCount" type="button" class="attention-row__link"
          data-testid="attention-related-more" @click="showRelated($event)"
        >{{ t('overview.attentionList.showMore', { count: related.length - visibleCount }) }}</button>
      </template>
    </div>

    <div v-if="error" class="attention-row attention-callout" data-testid="attention-error" role="alert">
      <StatusMark tone="danger" />
      <div class="attention-row__text">
        <strong>{{ t('overview.attentionList.error') }}</strong>
        <span>{{ errorTime ? t('overview.stale', { time: errorTime }) : t('overview.attentionList.errorHint') }}</span>
      </div>
      <BaseButton variant="secondary" size="sm" data-testid="attention-retry" :loading="retrying" @click="emit('retry')">
        {{ t('common.retry') }}
      </BaseButton>
    </div>

    <div v-if="nodesError" class="attention-row attention-callout" data-testid="dashboard-agents-error" role="alert">
      <StatusMark tone="danger" />
      <div class="attention-row__text">
        <strong>{{ t('overview.agentsErrorTitle') }}</strong>
        <span>{{ nodesError }}</span>
        <span v-if="nodesErrorTime">{{ t('overview.stale', { time: nodesErrorTime }) }}</span>
      </div>
      <BaseButton variant="secondary" size="sm" data-testid="dashboard-agents-retry" :loading="nodesRetrying" @click="emit('retry-nodes')">
        {{ t('common.retry') }}
      </BaseButton>
    </div>

    <div v-if="noNodes" class="attention-row attention-callout" data-testid="dashboard-empty-nodes">
      <StatusMark tone="neutral" />
      <div class="attention-row__text">
        <strong>{{ t('overview.emptyNodesTitle') }}</strong>
        <span>{{ t(canJoin ? 'overview.emptyNodesDesc' : canWrite ? 'overview.joinRequiresAdmin' : 'overview.readOnly') }}</span>
      </div>
      <BaseButton v-if="canJoin" to="/agents" variant="secondary" size="sm">{{ t('overview.emptyNodesAction') }}</BaseButton>
    </div>

    <div
      v-for="group in groups" :key="group.id"
      class="attention-group" :class="{ 'attention-group--compact': group.id === 'plan' && collapsed }"
      @focusin="rememberPlanState(group.id)"
    >
      <h3 v-if="group.id === 'plan'" class="attention-list__plan">
        <button
          type="button"
          data-testid="attention-toggle-plan"
          :aria-expanded="!collapsed"
          :aria-controls="`${headingId}-plan`"
          @click="planOpen = collapsed"
        >
          <span :class="collapsed ? 'i-ph-caret-right' : 'i-ph-caret-down'" aria-hidden="true"></span>
          {{ t('overview.attentionList.plan', { count: group.items.length }) }}
        </button>
      </h3>
      <ul
        :id="`${headingId}-${group.id}`"
        class="attention-list__rows"
        :class="{ 'attention-list__rows--compact': group.id === 'plan' && collapsed }"
        :aria-label="t(`overview.attentionList.groups.${group.id}`)"
        :data-testid="`attention-group-${group.id}`"
      >
        <li v-for="item in group.items" :key="item.key" :data-testid="`attention-${item.key}`" :data-tone="item.tone">
          <template v-if="group.id === 'plan' && collapsed">
            <button
              v-if="item.allCertificates || !item.to" type="button"
              class="attention-row__link" :data-testid="`attention-action-${item.key}`"
              :aria-controls="`${headingId}-plan`" :aria-expanded="false"
              @click="openPlan($event)"
            >{{ item.unavailable ? itemTitle(item) : t(`overview.attentionList.items.${item.key}.short`, { count: item.count }) }}</button>
            <RouterLink
              v-else :to="item.to" class="attention-row__link"
              :data-testid="`attention-action-${item.key}`"
            >{{ t(`overview.attentionList.items.${item.key}.short`, { count: item.count }) }}</RouterLink>
          </template>
          <div v-else class="attention-row" :class="{ 'attention-row--lead': item === lead, 'attention-row--wide': item.allCount || item.allCertificates }">
            <StatusMark :tone="item.key === evidenceKey && headline ? headline.tone : item.tone" />
            <div class="attention-row__text">
              <component
                :is="item.to && !item.allCount && !item.allCertificates ? RouterLink : 'strong'"
                :to="item.to && !item.allCount && !item.allCertificates ? item.to : undefined"
                class="attention-row__title tabular-nums"
              >{{ itemTitle(item) }}</component>
              <div v-if="item.parts.length || item.links.length || details(item).length" class="attention-row__detail tabular-nums">
                <RouterLink
                  v-for="part in item.parts" :key="part.key" :to="part.to"
                  class="attention-row__link" :data-testid="`attention-part-${part.key}`"
                >{{ t('overview.attentionList.part', { count: part.count, status: t(`ui.status.${part.key}`) }) }}</RouterLink>
                <RouterLink
                  v-for="link in shownLinks(item)" :key="link.key" :to="link.to"
                  class="attention-row__link" :title="link.label" data-testid="attention-link"
                >{{ link.label }}</RouterLink>
                <template v-if="hiddenCount(item) > 0">
                  <button
                    v-if="!item.to || item.allCount || item.allCertificates" type="button" class="attention-row__link"
                    :data-testid="`attention-expand-${item.key}`" @click="expand(item, $event)"
                  >{{ expandLabel(item) }}</button>
                  <span v-else :data-testid="`attention-more-${item.key}`">{{ t('overview.attentionList.more', { count: hiddenCount(item) }) }}</span>
                </template>
                <span v-for="line in details(item)" :key="line">{{ line }}</span>
              </div>
              <slot v-if="item.key === evidenceKey" name="evidence-error" />
            </div>
            <BaseButton
              v-if="item.to" :to="item.to"
              :variant="item === lead && emphasize ? 'primary' : 'secondary'"
              :size="item === lead ? 'md' : 'sm'"
              class="attention-row__action"
              :aria-label="t('overview.attentionList.actionAria', { action: actionLabel(item), title: itemTitle(item) })"
              :data-testid="`attention-action-${item.key}`"
            >{{ actionLabel(item) }}</BaseButton>
            <span
              v-if="item.key === evidenceKey && headline?.text && headline.text !== headline.label"
              class="attention-row__evidence" data-testid="attention-evidence"
            >{{ headline.text }}</span>
          </div>
        </li>
      </ul>
    </div>

    <div
      v-if="loading && !items.length" class="attention-list__loading"
      role="status" :aria-label="t('overview.attentionList.loading')" data-testid="attention-loading"
    >
      <span v-for="index in 3" :key="index" class="skeleton"></span>
    </div>
  </section>
</template>

<script setup>
import { computed, nextTick, ref, useId } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from '../../i18n'
import BaseButton from '../base/BaseButton.vue'
import StatusMark from '../base/StatusMark.vue'
import { ATTENTION_GROUPS, relatedServices } from './attentionItems'

const props = defineProps({
  items: { type: Array, default: () => [] },
  loading: Boolean,
  error: Boolean,
  errorTime: { type: String, default: '' },
  retrying: Boolean,
  nodesError: { type: String, default: '' },
  nodesErrorTime: { type: String, default: '' },
  nodesRetrying: Boolean,
  noNodes: Boolean,
  canWrite: { type: Boolean, default: true },
  canJoin: { type: Boolean, default: true },
  emphasize: { type: Boolean, default: true },
  summary: { type: String, default: '' },
  summaryTo: { type: String, default: '' },
  evidenceKey: { type: String, default: '' },
  headline: { type: Object, default: null }
})

const emit = defineEmits(['retry', 'retry-nodes'])
const { t, locale } = useI18n()
const headingId = `attention-${useId()}`
const MAX_LINKS = 3
const PAGE_SIZE = 12

const clear = computed(() =>
  !props.items.length && !props.loading && !props.error && !props.nodesError && !props.noNodes
)
const groups = computed(() => ATTENTION_GROUPS
  .map(id => ({ id, items: props.items.filter(item => item.group === id) }))
  .filter(group => group.items.length))
const lead = computed(() => props.items[0])
const impact = computed(() => props.items.filter(item => item.group === 'impact'))
const related = computed(() => relatedServices(props.items))
const canShowScope = computed(() => related.value.length && (impact.value.length > 1 || impact.value[0]?.affected > 0))
const scopeOpen = ref(false)
const visibleCount = ref(PAGE_SIZE)
const planOpen = ref(null)
const collapsed = computed(() => !(planOpen.value ?? !impact.value.length))
const linkLimits = ref({})

function rememberPlanState(group) {
  // A new issue should not remove the focused maintenance shortcut.
  if (group === 'plan' && planOpen.value === null) planOpen.value = !collapsed.value
}

function itemTitle(item) {
  if (item.unavailable) return t('overview.attentionList.unavailableService')
  if (item.key === props.evidenceKey && props.headline && item.key !== 'undelivered') return props.headline.label
  return t(`overview.attentionList.items.${item.key}.title`, { count: item.count })
}

function actionLabel(item) {
  if (item.allCount) return t('overview.attentionList.all', { count: item.allCount })
  if (item.key === props.evidenceKey && props.headline) return props.headline.actionLabel
  return t(`overview.attentionList.cta.${item.cta}`)
}

async function openPlan(event) {
  const row = event.currentTarget.closest('li')
  planOpen.value = true
  await nextTick()
  row?.querySelector('[data-testid="attention-link"], .btn')?.focus()
}

function shownLinks(item) {
  return item.links.slice(0, linkLimits.value[item.key] || MAX_LINKS)
}

function hiddenCount(item) {
  if (!item.links.length) return 0
  const total = item.to && !item.allCertificates ? item.count : item.links.length
  return Math.max(0, total - shownLinks(item).length)
}

function expandLabel(item) {
  const remaining = hiddenCount(item)
  return remaining > PAGE_SIZE
    ? t('overview.attentionList.showNext', { count: PAGE_SIZE })
    : t('overview.attentionList.showMore', { count: remaining })
}

async function showRelated(event) {
  const parent = event.currentTarget.parentElement
  const start = visibleCount.value
  visibleCount.value += PAGE_SIZE
  await nextTick()
  parent.querySelectorAll('a')[start]?.focus()
}

async function expand(item, event) {
  const row = event.currentTarget.closest('li')
  const start = shownLinks(item).length
  linkLimits.value[item.key] = start + PAGE_SIZE
  await nextTick()
  row?.querySelectorAll('[data-testid="attention-link"]')[start]?.focus()
}

function details(item) {
  const lines = []
  if (!item.unavailable && item.key === 'undelivered') lines.push(t('overview.attentionList.undeliveredHint'))
  if (item.key === 'upgrade') lines.push(t('overview.attentionList.upgradeHint'))
  if (item.expiresAt) {
    const date = new Date(item.expiresAt).toLocaleDateString(locale.value, { month: 'short', day: 'numeric' })
    lines.push(t('overview.attentionList.earliest', { date }))
  }
  if (item.key === 'certs') {
    lines.push(t('overview.attentionList.certsHint'))
    const missing = item.count - item.links.length
    if (missing > 0) lines.push(t('overview.attentionList.missingCertIds', { count: missing }))
  }
  if (item.affected > 0) lines.push(t('overview.attentionList.involves', { count: item.affected }))
  return lines
}
</script>

<style scoped>
.attention-clear, .attention-list {
  min-width: 0;
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}

.attention-list {
  --pad: var(--space-5);
  padding-inline: var(--pad);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-xl);
}

.attention-clear, .attention-list__header, .attention-list__scope, .attention-list__plan button {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-height: 2.5rem;
}

.attention-list__header { flex-wrap: wrap; padding-top: var(--space-2); }
.attention-list__header h2, .attention-list__plan { font-size: var(--text-md); font-weight: var(--font-semibold); margin: 0; }
.attention-group + .attention-group { border-top: 1px solid var(--color-border-subtle); }
.attention-clear__title { font-weight: var(--font-medium); }
.attention-list__alerts { margin-inline-start: auto; white-space: nowrap; }

.attention-list :where(button:not(.btn)) { font: inherit; cursor: pointer; padding: 0; background: none; border: 0; }
.attention-list__plan button { font-size: var(--text-base); color: var(--color-text-primary); min-height: 2.75rem; }
.attention-list .attention-list__scope, .attention-list__alerts, .attention-row__link, .attention-list button.attention-row__link {
  color: var(--color-primary);
  font-size: var(--text-sm);
  text-decoration: underline;
  text-decoration-color: var(--color-border-strong);
  text-underline-offset: 3px;
}
.attention-list__alerts, .attention-row__link { display: inline-flex; align-items: center; min-height: 1.625rem; max-width: 100%; overflow-wrap: anywhere; }
.attention-list a:not(.btn):hover, .attention-list button:not(.btn):hover, .attention-list__alerts:hover { color: var(--color-primary); text-decoration-color: currentColor; }
.attention-list__references, .attention-row__detail, .attention-list__rows--compact {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1) var(--space-4);
  align-items: center;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}
.attention-list__references { padding-bottom: var(--space-3); }
.attention-list__references p { flex-basis: 100%; margin: 0; }
.attention-list__rows { margin: 0; padding: 0; list-style: none; }
.attention-list__rows:not(.attention-list__rows--compact) > li + li { border-top: 1px solid var(--color-border-subtle); }
.attention-list__rows--compact { padding: 0 0 var(--space-4) var(--space-5); }
.attention-list .attention-list__rows--compact .attention-row__link { color: var(--color-text-secondary); }
.attention-row {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  gap: var(--space-3);
  align-items: center;
  padding-block: var(--space-3);
}
.attention-row__text { min-width: 0; display: grid; gap: var(--space-1); line-height: 1.5; }
.attention-row__title { justify-self: start; color: var(--color-text-primary); font-weight: var(--font-medium); text-decoration: none; }
.attention-row__title:is(a):hover { text-decoration: underline; text-underline-offset: 3px; }
.attention-row--lead { padding-bottom: var(--space-4); }
.attention-row--lead .attention-row__title { font-size: var(--text-xl); font-weight: var(--font-semibold); }
.attention-row:has(.attention-row__evidence) { row-gap: var(--space-1); }
.attention-row__evidence { grid-column: 2 / -1; line-height: 1.5; }
.attention-row__evidence, .attention-callout .attention-row__text span { color: var(--color-text-secondary); font-size: var(--text-base); }
.attention-list__loading { display: grid; gap: var(--space-3); padding-block: var(--space-4); }
.attention-list__loading .skeleton { display: block; height: 2.75rem; border-radius: var(--radius-md); }

@container (min-width: 760px) {
  .attention-group--compact {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    align-items: center;
    gap: var(--space-5);
    padding-block: var(--space-2);
  }
  .attention-list__rows--compact { padding: 0; }
}

@media (max-width: 640px) {
  .attention-list { --pad: var(--space-4); }
  .attention-row { gap: var(--space-2); }
  .attention-row__detail { gap: 0 var(--space-2); }
  .attention-list__rows--compact { gap: 0 var(--space-4); }
  .attention-row--lead .attention-row__title { font-size: var(--text-lg); }
  .attention-row__action, .attention-callout :deep(.btn) { min-height: 2.75rem; }
  .attention-row__link, .attention-list__alerts { min-height: 2rem; }
  .attention-row--wide .attention-row__link { padding-block: var(--space-1); }
  .attention-row--wide .attention-row__action { grid-column: 2 / -1; justify-self: start; }
}

@container (max-width: 420px) {
  .attention-list__header:lang(en) {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 0 var(--space-2);
  }
  .attention-list__header:lang(en) .attention-list__alerts { grid-area: 1 / 2; }
  .attention-list__header:lang(en) .attention-list__scope { grid-column: 1 / -1; min-height: 2rem; }
}

@container (max-width: 320px) {
  .attention-row { grid-template-columns: auto minmax(0, 1fr); }
  .attention-row__action, .attention-callout :deep(.btn) { grid-column: 2; justify-self: start; }
}
</style>
