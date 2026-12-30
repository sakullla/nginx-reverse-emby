<template>
  <section
    class="alert-rules"
    :aria-label="t('settings.alerts.rules.sectionAria')"
    data-testid="alert-rules-section"
  >
    <BaseCallout
      v-if="channelsReady && !channels.length"
      tone="warning"
      compact
      data-testid="rules-no-channel-callout"
    >
      <strong>{{ t('settings.alerts.rules.noChannelsTitle') }}</strong>
      — {{ t('settings.alerts.rules.noChannelsDesc') }}
      <template #actions>
        <BaseButton
          size="sm"
          variant="secondary"
          data-testid="rules-add-channel-cta"
          @click="$emit('add-channel')"
        >
          {{ t('settings.alerts.rules.noChannelsCta') }}
        </BaseButton>
      </template>
    </BaseCallout>

    <ErrorState
      v-if="error"
      compact
      :title="t('settings.alerts.rules.loadError')"
      :message="error"
      :retrying="loading"
      data-testid="alert-rules-error"
      @retry="$emit('retry')"
    />

    <SkeletonList
      v-else-if="loading && !rules.length"
      variant="rows"
      :count="3"
      :label="t('settings.alerts.rules.loading')"
      data-testid="alert-rules-loading"
    />

    <div
      v-else-if="!rules.length"
      class="rules-onboarding"
      data-testid="alert-rules-empty"
    >
      <div class="rules-onboarding__head">
        <h2>{{ t('settings.alerts.rules.emptyTitle') }}</h2>
        <p>{{ t('settings.alerts.rules.emptyDesc') }}</p>
      </div>
      <div class="rules-templates-grid">
        <button
          v-for="tpl in templates"
          :key="tpl.id"
          type="button"
          class="rule-template-card"
          :data-severity="tpl.severity || 'warning'"
          data-testid="rule-empty-template"
          :data-template-id="tpl.id"
          @click="$emit('create-from-template', tpl.id)"
        >
          <span class="rule-template-card__icon" aria-hidden="true">
            <span :class="tpl.icon"></span>
          </span>
          <span class="rule-template-card__body">
            <strong>{{ t(`settings.alerts.rules.templates.${tpl.id}.title`) }}</strong>
            <span>{{ t(`settings.alerts.rules.templates.${tpl.id}.desc`) }}</span>
          </span>
          <span class="i-ph-caret-right rule-template-card__arrow" aria-hidden="true"></span>
        </button>
      </div>
    </div>

    <template v-else>
      <BaseCallout
        v-if="unserved?.size && channels.length"
        tone="warning"
        compact
        data-testid="rules-unserved"
      >
        {{ t('settings.alerts.unroutedCount', { count: unserved.size }) }}
        <template #actions>
          <BaseButton size="sm" variant="secondary" @click="toggleUnserved">
            {{ t(statusFilter === 'unserved' ? 'settings.alerts.allRules' : 'settings.alerts.checkRules') }}
          </BaseButton>
        </template>
      </BaseCallout>
      <FilterToolbar
        class="rules-toolbar"
        compact
        :search="searchQuery"
        :search-placeholder="t('settings.alerts.rules.searchPlaceholder')"
        :search-label="t('settings.alerts.rules.searchAria')"
        :chips="ruleChips"
        :filter-title="t('settings.alerts.conditionsFilter')"
        data-testid="alert-rules-search"
        @update:search="$emit('update:searchQuery', $event)"
        @remove-chip="clearChip"
        @clear-all="$emit('reset-filters')"
      >
        <template #after-segments>
          <BaseSegmented
            class="rules-status-filter"
            :options="statusFilterOptions"
            :model-value="statusFilter"
            :aria-label="t('settings.alerts.rules.filterStatusAria')"
            size="sm"
            data-testid="alert-rules-status-filter"
            @update:model-value="$emit('update:statusFilter', $event)"
          />
        </template>
        <template #filters>
          <span class="rules-filter-label">{{ t('settings.alerts.rules.filterSeverityAria') }}</span>
          <BaseSelect
            class="rules-severity-filter"
            :model-value="severityFilter"
            :options="severityFilterOptions"
            :aria-label="t('settings.alerts.rules.filterSeverityAria')"
            :teleport="false"
            data-testid="alert-rules-severity-filter"
            @update:model-value="$emit('update:severityFilter', $event)"
          />
          <BaseSwitch
            v-if="unserved?.size || statusFilter === 'unserved'"
            :model-value="statusFilter === 'unserved'"
            :label="t('settings.alerts.onlyUnrouted')"
            data-testid="rules-unserved-filter"
            @update:model-value="$emit('update:statusFilter', $event ? 'unserved' : '')"
          />
        </template>
      </FilterToolbar>

      <div v-if="!filteredRules.length" class="rules-no-matches" data-testid="alert-rules-no-matches">
        <span>{{ t('settings.alerts.rules.noMatches') }}</span>
        <BaseButton size="sm" variant="secondary" @click="$emit('reset-filters')">
          {{ t('settings.alerts.rules.resetSearch') }}
        </BaseButton>
      </div>

      <div v-else class="rules-surface">
        <ul class="rules-list" role="list" :aria-busy="loading">
          <li
            v-for="rule in filteredRules"
            :key="rule.id"
            class="alert-rule-card"
            :class="{
              'alert-rule-card--disabled': !rule.enabled,
              'alert-rule-card--firing': rule.enabled && rule.firing_count > 0,
              'alert-rule-card--highlighted': highlightedRuleId === rule.id
            }"
            :data-severity="rule.severity || 'warning'"
            data-testid="alert-rule-card"
            :data-rule-id="rule.id"
          >
            <div class="rule-main">
              <div class="rule-title-row">
                <button
                  type="button"
                  class="rule-name-btn"
                  :disabled="togglingIds.has(rule.id)"
                  :aria-label="t('settings.alerts.rules.editNamed', { name: rule.name })"
                  data-testid="rule-edit-btn"
                  @click="$emit('edit', rule)"
                >
                  <span class="rule-trigger-icon" aria-hidden="true">
                    <span :class="triggerIcon(rule.trigger_type)"></span>
                  </span>
                  <strong class="rule-name">{{ rule.name }}</strong>
                </button>
                <div class="rule-badges">
                  <StatusPill
                    :status="severityTone(rule.severity)"
                    :label="t(`settings.alerts.severity.${rule.severity || 'warning'}`)"
                    size="sm"
                    data-testid="rule-severity-pill"
                  />
                  <StatusPill
                    :status="ruleStateTone(rule)"
                    :label="ruleStateLabel(rule)"
                    :pulse="rule.enabled && rule.firing_count > 0"
                    size="sm"
                    data-testid="rule-state-pill"
                  />
                </div>
              </div>

              <div class="rule-meta-line">
                <span class="rule-condition" data-testid="rule-condition-summary">
                  {{ formatRuleConditionSummary(rule, t) }}
                </span>
                <span class="rule-sep" aria-hidden="true">·</span>
                <span class="rule-scope" data-testid="rule-scope-summary">
                  {{ formatRuleScopeSummary(rule.scope, { triggerType: rule.trigger_type, t, nodeMap, serviceMap }) }}
                </span>
                <span class="rule-sep" aria-hidden="true">·</span>
                <span class="rule-cooldown">{{ formatCooldown(rule.cooldown_seconds, t) }}</span>
                <template v-if="rule.quiet_hours?.enabled">
                  <span class="rule-sep" aria-hidden="true">·</span>
                  <span class="rule-quiet" data-testid="rule-quiet-badge">
                    <span class="i-ph-moon-stars" aria-hidden="true"></span>
                    {{ t('settings.alerts.rules.quietHoursBadge', { start: rule.quiet_hours.start, end: rule.quiet_hours.end }) }}
                  </span>
                </template>
              </div>
            </div>

            <div class="rule-routing">
              <span v-if="unserved?.has(rule.id)" class="rule-unserved">
                <span class="i-ph-warning" aria-hidden="true"></span>
                {{ t('settings.alerts.noEnabledChannel') }}
              </span>
              <div class="rule-channels" data-testid="rule-channels-list">
                <button
                  v-for="ch in resolveRuleChannels(rule)"
                  type="button"
                  :disabled="!ch.channel"
                  :aria-label="ch.channel ? t('settings.alerts.channelDetails', { name: ch.name }) : undefined"
                  data-testid="rule-channel-link"
                  @click="$emit('edit-channel', ch.channel)"
                  :key="ch.id"
                  class="rule-channel-chip"
                  :class="{ 'rule-channel-chip--warn': ch.missing || ch.enabled === false }"
                  :data-channel-tone="ch.missing || ch.enabled === false ? undefined : ch.tone"
                  :title="ch.tooltip"
                >
                  <AlertChannelIcon v-if="ch.type" :type="ch.type" :preset="ch.preset" />
                  <span class="rule-channel-chip__name">{{ ch.name }}</span>
                  <span v-if="ch.missing" class="rule-channel-chip__note">
                    ({{ t('settings.alerts.rules.channelMissing') }})
                  </span>
                  <span v-else-if="ch.enabled === false" class="rule-channel-chip__note">
                    ({{ t('settings.alerts.rules.channelDisabled') }})
                  </span>
                </button>
              </div>
              <button
                type="button"
                class="rule-last-fired"
                :title="t('settings.alerts.rules.viewDeliveriesBtn')"
                data-testid="rule-history"
                @click="$emit('view-deliveries', rule)"
              >
                <span class="i-ph-clock-counter-clockwise" aria-hidden="true"></span>
                <template v-if="rule.last_triggered_at">
                  <time :datetime="rule.last_triggered_at" :title="formatDateTime(rule.last_triggered_at, locale)">
                    {{ t('settings.alerts.rules.lastTriggered', { time: formatDeliveryTime(rule.last_triggered_at, locale) }) }}
                  </time>
                </template>
                <template v-else>
                  {{ t('settings.alerts.rules.neverTriggered') }}
                </template>
              </button>
            </div>

            <div class="rule-actions">
              <BaseButton
                variant="ghost"
                size="sm"
                class="rule-test-btn"
                :loading="testingRuleId === rule.id"
                :disabled="busy || togglingIds.has(rule.id)"
                data-testid="rule-test-btn"
                @click="$emit('test', rule)"
              >
                {{ testingRuleId === rule.id ? t('settings.alerts.rules.testingBtn') : t('settings.alerts.rules.testBtn') }}
              </BaseButton>
              <BaseSwitch
                class="rule-switch"
                :model-value="Boolean(rule.enabled)"
                :disabled="togglingIds.has(rule.id) || testingRuleId === rule.id"
                :aria-label="rule.enabled ? t('settings.alerts.rules.toggleDisableAria', { name: rule.name }) : t('settings.alerts.rules.toggleEnableAria', { name: rule.name })"
                data-testid="rule-toggle-switch"
                @update:model-value="$emit('toggle', rule)"
              />
              <BaseMenu
                variant="icon"
                :aria-label="t('settings.alerts.rules.moreActionsAria', { name: rule.name })"
                :items="menuItemsFor(rule)"
                :disabled="togglingIds.has(rule.id) || testingRuleId === rule.id"
                data-testid="rule-actions-menu"
                @select="(item) => handleMenuSelect(item, rule)"
              />
            </div>
          </li>
        </ul>
      </div>
    </template>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import {
  BaseButton,
  BaseCallout,
  BaseMenu,
  BaseSegmented,
  BaseSelect,
  BaseSwitch,
  ErrorState,
  SkeletonList,
  StatusPill
} from '../base'
import { channelChipTone } from './alertRouting.js'
import FilterToolbar from '../base/FilterToolbar.vue'
import AlertChannelIcon from './AlertChannelIcon.vue'
import {
  ALERT_RULE_TEMPLATES,
  formatCooldown,
  formatDateTime,
  formatDeliveryTime,
  formatRuleConditionSummary,
  formatRuleScopeSummary,
  isResourceTrigger,
  severityTone
} from './alertModel'
import { useI18n } from '../../i18n'

const props = defineProps({
  rules: { type: Array, default: () => [] },
  channels: { type: Array, default: () => [] },
  channelsReady: { type: Boolean, default: false },
  channelFilter: { type: Object, default: null },
  unserved: { type: Set, default: null },
  loading: { type: Boolean, default: false },
  error: { type: String, default: '' },
  searchQuery: { type: String, default: '' },
  statusFilter: { type: String, default: '' },
  severityFilter: { type: String, default: '' },
  togglingIds: { type: Object, default: () => new Set() },
  testingRuleId: { type: String, default: '' },
  highlightedRuleId: { type: String, default: '' },
  busy: { type: Boolean, default: false },
  nodeMap: { type: Object, default: null },
  serviceMap: { type: Object, default: null }
})

const emit = defineEmits([
  'retry',
  'create-from-template',
  'add-channel',
  'edit',
  'clone',
  'delete',
  'toggle',
  'test',
  'view-deliveries',
  'edit-channel',
  'clear-channel',
  'reset-filters',
  'update:searchQuery',
  'update:statusFilter',
  'update:severityFilter'
])

const { locale, t } = useI18n()
const templates = ALERT_RULE_TEMPLATES

const channelMap = computed(() => new Map((props.channels || []).map((ch) => [ch.id, ch])))

const statusFilterOptions = computed(() => [
  { value: '', label: t('common.all'), count: props.rules.length },
  { value: 'enabled', label: t('settings.alerts.rules.filterStatusEnabled'), count: props.rules.filter(rule => rule.enabled).length },
  { value: 'firing', label: t('settings.alerts.rules.filterStatusFiring'), count: props.rules.filter(rule => rule.enabled && rule.firing_count > 0).length },
  { value: 'disabled', label: t('settings.alerts.rules.filterStatusDisabled'), count: props.rules.filter(rule => !rule.enabled).length }
])

const severityFilterOptions = computed(() => [
  { value: '', label: t('settings.alerts.rules.filterSeverityAll') },
  { value: 'critical', label: t('settings.alerts.severity.critical') },
  { value: 'warning', label: t('settings.alerts.severity.warning') },
  { value: 'info', label: t('settings.alerts.severity.info') }
])

const ruleChips = computed(() => {
  const result = []
  if (props.severityFilter) {
    result.push({ key: 'severity', label: t('settings.alerts.severity.' + props.severityFilter) })
  }
  if (props.channelFilter) {
    const channel = channelMap.value.get(props.channelFilter.id) || props.channelFilter
    result.push({ key: 'channel', label: t('settings.alerts.channelRuleFilter', { name: channel.name }) })
  }
  if (props.statusFilter === 'unserved') {
    result.push({ key: 'unserved', label: t('settings.alerts.noEnabledChannel') })
  }
  return result
})

function clearChip(key) {
  if (key === 'channel') emit('clear-channel')
  else if (key === 'unserved') emit('update:statusFilter', '')
  else if (key === 'severity') emit('update:severityFilter', '')
}

function toggleUnserved() {
  emit('reset-filters')
  if (props.statusFilter !== 'unserved') emit('update:statusFilter', 'unserved')
}

const filteredRules = computed(() => {
  const term = props.searchQuery.trim().toLowerCase()
  return (props.rules || []).filter((rule) => {
    if (props.statusFilter === 'enabled' && !rule.enabled) return false
    if (props.statusFilter === 'disabled' && rule.enabled) return false
    if (props.statusFilter === 'firing' && !(rule.enabled && rule.firing_count > 0)) return false
    if (props.channelFilter && !rule.channel_ids?.includes(props.channelFilter.id)) return false
    if (props.statusFilter === 'unserved' && !props.unserved?.has(rule.id)) return false
    if (props.severityFilter && rule.severity !== props.severityFilter) return false
    if (!term) return true
    const chNames = (rule.channel_ids || []).map((id) => channelMap.value.get(id)?.name || id)
    const haystack = [
      rule.name,
      rule.description,
      rule.trigger_type,
      formatRuleConditionSummary(rule, t),
      formatRuleScopeSummary(rule.scope, { triggerType: rule.trigger_type, t, nodeMap: props.nodeMap, serviceMap: props.serviceMap }),
      ...chNames
    ].join(' ').toLowerCase()
    return haystack.includes(term)
  })
})

function triggerIcon(triggerType = '') {
  if (triggerType === 'node.cpu_high') return 'i-ph-cpu'
  if (triggerType === 'node.memory_high') return 'i-ph-memory'
  if (triggerType === 'node.disk_high') return 'i-ph-hard-drives'
  if (triggerType === 'node.offline') return 'i-ph-plugs-connected'
  if (triggerType === 'service.backend_unhealthy') return 'i-ph-heartbeat'
  if (triggerType.startsWith('cert.')) return 'i-ph-certificate'
  if (triggerType.startsWith('traffic.')) return 'i-ph-chart-line-up'
  if (triggerType === 'pki.alert') return 'i-ph-shield-warning'
  if (triggerType.startsWith('mcp.')) return 'i-ph-robot'
  return isResourceTrigger(triggerType) ? 'i-ph-gauge' : 'i-ph-bell-ringing'
}

function ruleStateTone(rule) {
  if (!rule.enabled) return 'neutral'
  if (rule.firing_count > 0) return 'danger'
  return 'success'
}

function ruleStateLabel(rule) {
  if (!rule.enabled) return t('settings.alerts.rules.statusDisabled')
  if (rule.firing_count > 0) return t('settings.alerts.rules.statusFiringCount', { count: rule.firing_count })
  return t('settings.alerts.rules.statusMonitoring')
}

function resolveRuleChannels(rule) {
  return (rule.channel_ids || []).map((id) => {
    const ch = channelMap.value.get(id)
    if (!ch) {
      return { id, name: id, type: '', preset: '', tone: 'neutral', enabled: null, missing: props.channelsReady,
        tooltip: t(props.channelsReady ? 'settings.alerts.rules.channelMissing' : 'settings.alerts.channelUnknown') }
    }
    const rawPreset = ch.type === 'webhook' ? String(ch.config?.preset || '').trim().toLowerCase() : ''
    const preset = rawPreset && rawPreset !== 'generic' ? rawPreset : ''
    return {
      channel: ch,
      id: ch.id,
      name: ch.name,
      type: ch.type,
      preset,
      tone: channelChipTone(ch.type, preset),
      enabled: ch.enabled !== false,
      missing: false,
      tooltip: ch.enabled !== false ? ch.name : `${ch.name} (${t('settings.alerts.rules.channelDisabled')})`
    }
  })
}

function menuItemsFor(rule) {
  return [
    { id: 'edit', label: t('common.edit') },
    { id: 'test', label: t('settings.alerts.rules.testBtn'), disabled: props.busy },
    { id: 'deliveries', label: t('settings.alerts.rules.viewDeliveriesBtn') },
    { id: 'clone', label: t('settings.alerts.rules.cloneBtn') },
    { id: 'delete', label: t('common.delete'), danger: true, separatorBefore: true }
  ]
}

function handleMenuSelect(item, rule) {
  if (item.id === 'deliveries') {
    emit('view-deliveries', rule)
    return
  }
  emit(item.id, rule)
}
</script>

<style scoped>
.alert-rules {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-3-5);
  min-width: 0;
}

.rules-onboarding {
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-surface);
  padding: var(--space-5);
  display: grid;
  gap: var(--space-4);
}

.rules-onboarding__head h2 {
  margin: 0;
  font-size: var(--text-md);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.rules-onboarding__head p {
  margin: var(--space-1-5) 0 0;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  line-height: 1.5;
}

.rules-templates-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
}

.rule-template-card {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  gap: var(--space-3);
  padding: var(--space-3-5) var(--space-4);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-xs);
  text-align: start;
  font: inherit;
  color: var(--color-text-primary);
  cursor: pointer;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.rule-template-card:hover {
  background: var(--color-bg-surface);
  border-color: var(--color-border-strong);
  box-shadow: var(--shadow-surface-hover);
}

.rule-template-card:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.rule-template-card__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2.125rem;
  height: 2.125rem;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: 1.0625rem;
  flex-shrink: 0;
}

.rule-template-card[data-severity="critical"] .rule-template-card__icon {
  color: var(--color-danger-text);
}

.rule-template-card[data-severity="warning"] .rule-template-card__icon {
  color: var(--color-warning-text);
}

.rule-template-card__body {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.rule-template-card__body strong {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.rule-template-card__body span {
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  line-height: 1.45;
}

.rule-template-card__arrow {
  color: var(--color-text-tertiary);
  font-size: 0.9375rem;
}

.rules-toolbar :deep(.filter-toolbar__search) { max-width: 26rem; }
.rules-toolbar :deep(.filter-toolbar__tools) { margin-inline-start: auto; }
.rules-filter-label { font-size: var(--text-xs); font-weight: var(--font-medium); color: var(--color-text-secondary); }

.rules-no-matches {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  gap: var(--space-3);
  padding: var(--space-6) var(--space-4);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}

.rules-surface {
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  box-shadow: var(--shadow-surface);
  overflow: hidden;
  min-width: 0;
}

.rules-list {
  container: rules / inline-size;
  margin: 0;
  padding: 0;
  list-style: none;
  min-width: 0;
}

.alert-rule-card {
  --rule-band: var(--color-border-strong);
  --rule-icon-ink: var(--color-text-secondary);
  position: relative;
  display: grid;
  grid-template-columns: minmax(0, 1.45fr) minmax(11rem, 0.95fr) auto;
  grid-template-areas: "main routing actions";
  align-items: center;
  gap: var(--space-4);
  padding: var(--space-3-5) var(--space-4) var(--space-3-5) calc(var(--space-4) + 2.5px);
  min-width: 0;
  transition: background-color var(--duration-fast) var(--ease-default);
}

/* Restrained 2.5px left severity accent band */
.alert-rule-card::before {
  content: '';
  position: absolute;
  left: 0;
  top: 0;
  bottom: 0;
  width: 2.5px;
  background: var(--rule-band);
  opacity: 0.85;
  pointer-events: none;
  transition: opacity var(--duration-fast) var(--ease-default);
}

.alert-rule-card[data-severity="critical"] {
  --rule-band: var(--color-danger-solid);
  --rule-icon-ink: var(--color-danger-text);
}

.alert-rule-card[data-severity="warning"] {
  --rule-band: var(--color-warning-solid);
  --rule-icon-ink: var(--color-warning-text);
}

.alert-rule-card[data-severity="info"] {
  --rule-band: var(--color-info-solid);
  --rule-icon-ink: var(--color-text-secondary);
}

.alert-rule-card + .alert-rule-card {
  border-top: 1px solid var(--color-border-subtle);
}

.alert-rule-card:first-child {
  border-top-left-radius: calc(var(--radius-xl) - 1px);
  border-top-right-radius: calc(var(--radius-xl) - 1px);
}

.alert-rule-card:last-child {
  border-bottom-left-radius: calc(var(--radius-xl) - 1px);
  border-bottom-right-radius: calc(var(--radius-xl) - 1px);
}

.alert-rule-card:hover {
  background: var(--color-bg-subtle);
}

.alert-rule-card:hover::before {
  opacity: 1;
}

.alert-rule-card--firing {
  --rule-band: var(--color-danger-solid);
  background: var(--color-danger-50);
}

.alert-rule-card--firing:hover {
  background: var(--color-danger-soft);
}

.alert-rule-card--highlighted {
  --rule-band: var(--color-primary);
  background: var(--color-primary-50);
}

.alert-rule-card--disabled {
  --rule-band: var(--color-border-default);
  --rule-icon-ink: var(--color-text-muted);
}

.alert-rule-card--disabled::before {
  opacity: 0.55;
}

.alert-rule-card--disabled .rule-name,
.alert-rule-card--disabled .rule-trigger-icon {
  color: var(--color-text-muted);
}

.rule-main {
  grid-area: main;
  display: grid;
  gap: var(--space-1-5);
  min-width: 0;
}

.rule-title-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.rule-name-btn {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  padding: 0;
  border: 0;
  background: none;
  font: inherit;
  color: var(--color-text-primary);
  text-align: start;
  cursor: pointer;
  min-width: 0;
  max-width: 100%;
  border-radius: var(--radius-sm);
}

.rule-name-btn:hover .rule-name {
  color: var(--color-primary);
  text-decoration: underline;
  text-underline-offset: 3px;
}

.rule-name-btn:focus-visible {
  outline: 2px solid var(--color-focus-ring);
  outline-offset: 2px;
}

.rule-trigger-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.875rem;
  height: 1.875rem;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  color: var(--rule-icon-ink);
  font-size: 0.9375rem;
  flex-shrink: 0;
}

.rule-name {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  overflow-wrap: anywhere;
}

.rule-badges {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  flex-wrap: wrap;
}

.rule-meta-line {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-1-5);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
  padding-inline-start: calc(1.875rem + var(--space-2));
}

.rule-condition {
  font-weight: var(--font-medium);
  color: var(--color-text-primary);
}

.rule-sep {
  color: var(--color-text-muted);
}

.rule-quiet {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  color: var(--color-text-tertiary);
}

.rule-routing {
  grid-area: routing;
  display: grid;
  gap: var(--space-1);
  min-width: 0;
}

.rule-channels {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
  min-width: 0;
}

.rule-unserved {
  display: inline-flex;
  gap: var(--space-1);
  align-items: center;
  color: var(--color-warning-text);
  font-size: var(--text-xs);
}
.rule-channel-chip, .rule-last-fired {
  font: inherit;
  background: transparent;
  cursor: pointer;
}
.rule-channel-chip:disabled { cursor: default; }
.rule-channel-chip:not(:disabled):hover, .rule-last-fired:hover { color: var(--color-primary); text-decoration: underline; text-underline-offset: 3px; }
.rule-channel-chip:focus-visible, .rule-last-fired:focus-visible { outline: 2px solid var(--color-focus-ring); outline-offset: 2px; }

.rule-channel-chip {
  min-height: 1.625rem;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  max-width: 100%;
  padding: 2px var(--space-2);
  border-radius: var(--radius-xs);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-default);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
}

.rule-channel-chip[data-channel-tone] {
  background: var(--color-bg-subtle);
  border-color: var(--color-border-default);
  color: var(--color-text-secondary);
}

.rule-channel-chip__name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.rule-channel-chip--warn {
  border-color: var(--color-warning-border);
  background: var(--color-warning-soft);
  color: var(--color-warning-text);
}

.rule-channel-chip__note {
  overflow-wrap: anywhere;
  font-size: 0.6875rem;
  opacity: 0.85;
}

.rule-last-fired {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  padding: 0;
  border: none;
  text-align: left;
  justify-self: start;
  min-height: 1.5rem;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  font-variant-numeric: tabular-nums;
}

.rule-actions {
  grid-area: actions;
  display: flex;
  align-items: center;
  gap: var(--space-2);
  justify-self: end;
}

.rule-test-btn {
  white-space: nowrap;
}

@media (max-width: 760px) {
  .rules-templates-grid {
    grid-template-columns: minmax(0, 1fr);
  }
  .rules-toolbar :deep(.filter-toolbar__search) { max-width: none; flex-basis: 50%; }
  .rules-status-filter { order: 3; width: 100%; }
  .rules-status-filter :deep(.base-segmented__item) { flex: 1 1 auto; padding-inline: var(--space-1); }
}

@media (max-width: 390px) {
  .rules-status-filter :deep(.base-segmented__count) { display: none; }
}

@container rules (max-width: 46rem) {
  .alert-rule-card {
    grid-template-columns: minmax(0, 1fr) auto;
    grid-template-areas:
      "name actions"
      "badges badges"
      "details details"
      "routing routing";
    align-items: center;
    gap: var(--space-1-5) var(--space-2);
  }
  .rule-main, .rule-title-row { display: contents; }
  .rule-name-btn { grid-area: name; }
  .rule-badges { grid-area: badges; }
  .rule-meta-line { grid-area: details; padding-inline-start: 0; }
  .rule-actions { gap: var(--space-1); }
  .rule-channel-chip { max-width: 100%; }
  .rule-routing { margin-top: var(--space-1); }
  .rule-last-fired { min-height: 1.875rem; }
  .rule-channel-chip { min-height: 1.875rem; }
  .rule-test-btn {
    display: none;
  }
}
</style>
