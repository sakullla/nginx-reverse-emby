<template>
  <div v-if="clear" class="attention-clear" data-testid="attention-clear" role="status">
    <StatusMark tone="success" />
    <div class="attention-clear__copy">
      <span class="attention-clear__title">{{ t('overview.attentionList.clear') }}</span>
      <span class="attention-clear__desc">{{ t('overview.attentionList.clearDesc') }}</span>
    </div>
    <RouterLink to="/notifications" class="attention-list__alerts-link" data-testid="attention-alerts-link">
      {{ t('overview.attentionList.alertsLink') }}
    </RouterLink>
  </div>

  <section v-else class="attention-list" data-testid="attention-list" :aria-labelledby="headingId">
    <header class="attention-list__header">
      <h2 :id="headingId">{{ t('overview.attentionList.title') }}</h2>
      <RouterLink to="/notifications" class="attention-list__alerts-link" data-testid="attention-alerts-link">
        {{ t('overview.attentionList.alertsLink') }}
      </RouterLink>
    </header>

    <div v-if="error" class="attention-callout" data-testid="attention-error" role="alert">
      <StatusMark tone="danger" />
      <div class="attention-row__text">
        <strong class="attention-row__title">{{ t('overview.attentionList.error') }}</strong>
        <span class="attention-row__detail">{{ t('overview.attentionList.errorHint') }}</span>
      </div>
      <BaseButton variant="secondary" size="sm" data-testid="attention-retry" :loading="retrying" @click="emit('retry')">
        {{ t('overview.attentionList.retry') }}
      </BaseButton>
    </div>

    <div v-if="nodesError" class="attention-callout" data-testid="dashboard-agents-error" role="alert">
      <StatusMark tone="danger" />
      <div class="attention-row__text">
        <strong class="attention-row__title">{{ t('overview.agentsErrorTitle') }}</strong>
        <span class="attention-row__detail">{{ nodesError }}</span>
      </div>
      <BaseButton variant="secondary" size="sm" data-testid="dashboard-agents-retry" :loading="nodesRetrying" @click="emit('retry-nodes')">
        {{ t('common.retry') }}
      </BaseButton>
    </div>

    <template v-for="group in groups" :key="group.id">
      <h3 :id="`${headingId}-${group.id}`" class="attention-list__group">{{ t(`overview.attentionList.groups.${group.id}`) }}</h3>
      <ul class="attention-list__rows" :aria-labelledby="`${headingId}-${group.id}`" :data-testid="`attention-group-${group.id}`">
        <li
          v-for="item in group.items"
          :key="item.key"
          class="attention-row"
          :data-testid="`attention-${item.key}`"
          :data-tone="item.tone"
        >
          <StatusMark :tone="item.tone" />
          <div class="attention-row__text">
            <strong class="attention-row__title tabular-nums">{{ t(`overview.attentionList.items.${item.key}.title`, { count: item.count }) }}</strong>
            <div v-if="item.parts.length || item.links.length || details(item).length" class="attention-row__detail tabular-nums">
              <RouterLink
                v-for="part in item.parts"
                :key="part.key"
                :to="part.to"
                class="attention-row__link"
                :data-testid="`attention-part-${part.key}`"
              >{{ t('overview.attentionList.part', { count: part.count, status: t(`ui.status.${part.key}`) }) }}</RouterLink>
              <RouterLink
                v-for="link in shownLinks(item)"
                :key="link.key"
                :to="link.to"
                class="attention-row__link"
                :title="link.label"
                data-testid="attention-link"
              >{{ link.label }}</RouterLink>
              <template v-if="hiddenCount(item) > 0">
                <button
                  v-if="!item.to"
                  type="button"
                  class="attention-row__link attention-row__expand"
                  :data-testid="`attention-expand-${item.key}`"
                  @click="expand(item, $event)"
                >{{ t('overview.attentionList.showMore', { count: hiddenCount(item) }) }}</button>
                <span v-else :data-testid="`attention-more-${item.key}`">{{ t('overview.attentionList.more', { count: hiddenCount(item) }) }}</span>
              </template>
              <span v-for="line in details(item)" :key="line">{{ line }}</span>
            </div>
          </div>
          <BaseButton
            v-if="item.to"
            :to="item.to"
            variant="secondary"
            size="sm"
            class="attention-row__action"
            :aria-label="t('overview.attentionList.actionAria', {
              action: t(`overview.attentionList.cta.${item.cta}`),
              title: t(`overview.attentionList.items.${item.key}.title`, { count: item.count })
            })"
            :data-testid="`attention-action-${item.key}`"
          >{{ t(`overview.attentionList.cta.${item.cta}`) }}</BaseButton>
        </li>
      </ul>
    </template>

    <div v-if="noNodes" class="attention-callout" data-testid="dashboard-empty-nodes">
      <StatusMark tone="neutral" />
      <div class="attention-row__text">
        <strong class="attention-row__title">{{ t('overview.emptyNodesTitle') }}</strong>
        <span class="attention-row__detail">{{ t('overview.emptyNodesDesc') }}</span>
      </div>
      <BaseButton to="/agents" variant="secondary" size="sm">{{ t('overview.emptyNodesAction') }}</BaseButton>
    </div>

    <div
      v-if="loading && !items.length"
      class="attention-list__loading"
      role="status"
      :aria-label="t('overview.attentionList.loading')"
      data-testid="attention-loading"
    >
      <span v-for="index in 4" :key="index" class="attention-list__shimmer skeleton"></span>
    </div>
  </section>
</template>

<script setup>
import { computed, nextTick, ref, useId } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from '../../i18n'
import BaseButton from '../base/BaseButton.vue'
import StatusMark from '../base/StatusMark.vue'
import { ATTENTION_GROUPS } from './attentionItems'

const props = defineProps({
  // Rows from buildAttentionItems(), already in display order.
  items: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false },
  error: { type: Boolean, default: false },
  retrying: { type: Boolean, default: false },
  // Why the node list could not be loaded; empty when it was.
  nodesError: { type: String, default: '' },
  nodesRetrying: { type: Boolean, default: false },
  // The node list loaded and is empty.
  noNodes: { type: Boolean, default: false }
})

const emit = defineEmits(['retry', 'retry-nodes'])
const { t, locale } = useI18n()
const headingId = `attention-${useId()}`
const MAX_LINKS = 3

const clear = computed(() =>
  !props.items.length && !props.loading && !props.error && !props.nodesError && !props.noNodes
)

const groups = computed(() => ATTENTION_GROUPS
  .map((id) => ({ id, items: props.items.filter((item) => item.group === id) }))
  .filter((group) => group.items.length))

// Only rows without a page of their own can be expanded in place.
const expanded = ref(new Set())

function shownLinks(item) {
  return expanded.value.has(item.key) ? item.links : item.links.slice(0, MAX_LINKS)
}

function hiddenCount(item) {
  if (!item.links.length) return 0
  const known = item.to ? item.count : item.links.length
  return known - shownLinks(item).length
}

async function expand(item, event) {
  const row = event.currentTarget.closest('li')
  expanded.value = new Set([...expanded.value, item.key])
  await nextTick()
  row?.querySelectorAll('[data-testid="attention-link"]')[MAX_LINKS]?.focus()
}

function details(item) {
  const lines = []
  if (item.key === 'undelivered') lines.push(t('overview.attentionList.undeliveredHint'))
  if (item.key === 'upgrade') lines.push(t('overview.attentionList.upgradeHint'))
  if (item.expiresAt) {
    const date = new Date(item.expiresAt).toLocaleDateString(locale.value, { month: 'short', day: 'numeric' })
    lines.push(t('overview.attentionList.earliest', { date }))
  }
  // The certificate page lists expired ones too, so it may show more.
  if (item.key === 'certs') lines.push(t('overview.attentionList.certsHint'))
  if (item.affected > 0) {
    lines.push(t(`overview.attentionList.${item.group === 'impact' ? 'affects' : 'involves'}`, { count: item.affected }))
  }
  return lines
}
</script>

<style scoped>
.attention-clear,
.attention-list {
  min-width: 0;
  box-sizing: border-box;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-xl);
}

.attention-clear {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2) var(--space-3);
  padding: var(--space-3-5) var(--space-5);
}

.attention-clear__copy {
  display: flex;
  flex: 1;
  flex-wrap: wrap;
  align-items: baseline;
  gap: var(--space-1) var(--space-2-5);
  min-width: 0;
}

.attention-clear__title {
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
}

.attention-clear__desc {
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
}

.attention-list { padding-block: var(--space-4) var(--space-2); }

.attention-list__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding-inline: var(--space-5);
}

.attention-list h2 {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-md);
  font-weight: var(--font-semibold);
  letter-spacing: var(--tracking-tight);
  line-height: var(--leading-tight);
}

.attention-list__alerts-link {
  flex-shrink: 0;
  color: var(--color-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  text-decoration: underline;
  text-decoration-color: var(--color-border-strong);
  text-underline-offset: 3px;
}

.attention-list__alerts-link:hover { text-decoration-color: currentColor; }

.attention-list__group {
  margin: var(--space-3-5) 0 0;
  padding-inline: var(--space-5);
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  line-height: var(--leading-tight);
}

.attention-list__rows {
  margin: 0;
  padding: 0;
  list-style: none;
}

.attention-row,
.attention-callout {
  display: flex;
  align-items: center;
  gap: var(--space-3-5);
  padding: var(--space-2-5) var(--space-5);
}

.attention-row + .attention-row { border-top: 1px solid var(--color-border-subtle); }
.attention-callout { margin-top: var(--space-2); }

.attention-row__text {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  flex: 1;
  gap: 0.0625rem;
  min-width: 0;
  overflow-wrap: break-word;
  word-break: normal;
}

.attention-row__title {
  color: var(--color-text-primary);
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  line-height: 1.45;
}

.attention-row__detail {
  display: flex;
  flex-wrap: wrap;
  gap: 0 var(--space-2-5);
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
  line-height: 1.5;
}

.attention-row__link {
  max-width: 100%;
  /* Room between the text and the focus outline. */
  margin-inline: -2px;
  padding-inline: 2px;
  box-sizing: border-box;
  overflow: hidden;
  color: var(--color-text-secondary);
  text-decoration: underline;
  text-decoration-color: var(--color-border-strong);
  text-underline-offset: 3px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.attention-row__link:hover {
  color: var(--color-primary);
  text-decoration-color: currentColor;
}

.attention-row__link:focus-visible { border-radius: var(--radius-xs); outline-offset: 0; }

.attention-row__expand {
  padding-block: 0;
  border: 0;
  background: none;
  font: inherit;
  cursor: pointer;
}

.attention-row__action { flex-shrink: 0; }

.attention-list__loading {
  display: grid;
  gap: var(--space-3);
  padding: var(--space-4) var(--space-5) var(--space-2);
}

.attention-list__shimmer { display: block; height: 2.75rem; border-radius: var(--radius-md); }

@media (max-width: 640px) {
  .attention-list__header,
  .attention-list__group,
  .attention-row,
  .attention-callout,
  .attention-list__loading { padding-inline: var(--space-4); }
  .attention-clear { padding: var(--space-3) var(--space-4); }
  .attention-row, .attention-callout { gap: var(--space-3); }
}

@media (pointer: coarse) {
  .attention-row__link { line-height: 1.75rem; }
}
</style>
