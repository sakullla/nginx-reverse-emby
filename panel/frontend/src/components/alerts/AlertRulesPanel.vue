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
      <div class="rules-toolbar">
        <input
          :value="searchQuery"
          type="search"
          class="rules-search"
          :placeholder="t('settings.alerts.rules.searchPlaceholder')"
          :aria-label="t('settings.alerts.rules.searchAria')"
          data-testid="alert-rules-search"
          @input="$emit('update:searchQuery', $event.target.value)"
        />
        <div class="rules-toolbar__filters">
          <BaseSegmented
            class="rules-status-filter"
            :options="statusFilterOptions"
            :model-value="statusFilter"
            :aria-label="t('settings.alerts.rules.filterStatusAria')"
            size="sm"
            data-testid="alert-rules-status-filter"
            @update:model-value="$emit('update:statusFilter', $event)"
          />
          <BaseSelect
            class="rules-severity-filter"
            :model-value="severityFilter"
            :options="severityFilterOptions"
            :aria-label="t('settings.alerts.rules.filterSeverityAria')"
            size="sm"
            data-testid="alert-rules-severity-filter"
            @update:model-value="$emit('update:severityFilter', $event)"
          />
        </div>
      </div>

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
              <div class="rule-channels" data-testid="rule-channels-list">
                <span
                  v-for="ch in resolveRuleChannels(rule)"
                  :key="ch.id"
                  class="rule-channel-chip"
                  :class="{ 'rule-channel-chip--warn': ch.missing || !ch.enabled }"
                  :data-channel-tone="ch.missing || !ch.enabled ? undefined : ch.tone"
                  :title="ch.tooltip"
                >
                  <AlertChannelIcon v-if="ch.type" :type="ch.type" :preset="ch.preset" />
                  <span class="rule-channel-chip__name">{{ ch.name }}</span>
                  <span v-if="ch.missing" class="rule-channel-chip__note">
                    ({{ t('settings.alerts.rules.channelMissing') }})
                  </span>
                  <span v-else-if="!ch.enabled" class="rule-channel-chip__note">
                    ({{ t('settings.alerts.rules.channelDisabled') }})
                  </span>
                </span>
              </div>
              <span class="rule-last-fired">
                <template v-if="rule.last_triggered_at">
                  <time :datetime="rule.last_triggered_at" :title="formatDateTime(rule.last_triggered_at, locale)">
                    {{ t('settings.alerts.rules.lastTriggered', { time: formatDeliveryTime(rule.last_triggered_at, locale) }) }}
                  </time>
                </template>
                <template v-else>
                  {{ t('settings.alerts.rules.neverTriggered') }}
                </template>
              </span>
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
  'reset-filters',
  'update:searchQuery',
  'update:statusFilter',
  'update:severityFilter'
])

const { locale, t } = useI18n()
const templates = ALERT_RULE_TEMPLATES

const channelMap = computed(() => new Map((props.channels || []).map((ch) => [ch.id, ch])))

const statusFilterOptions = computed(() => [
  { value: '', label: t('settings.alerts.rules.filterStatusAll') },
  { value: 'enabled', label: t('settings.alerts.rules.filterStatusEnabled') },
  { value: 'firing', label: t('settings.alerts.rules.filterStatusFiring') },
  { value: 'disabled', label: t('settings.alerts.rules.filterStatusDisabled') }
])

const severityFilterOptions = computed(() => [
  { value: '', label: t('settings.alerts.rules.filterSeverityAll') },
  { value: 'critical', label: t('settings.alerts.severity.critical') },
  { value: 'warning', label: t('settings.alerts.severity.warning') },
  { value: 'info', label: t('settings.alerts.severity.info') }
])

const filteredRules = computed(() => {
  const term = props.searchQuery.trim().toLowerCase()
  return (props.rules || []).filter((rule) => {
    if (props.statusFilter === 'enabled' && !rule.enabled) return false
    if (props.statusFilter === 'disabled' && rule.enabled) return false
    if (props.statusFilter === 'firing' && !(rule.enabled && rule.firing_count > 0)) return false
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

function triggerIcon(triggerType) {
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

function channelChipTone(type, preset) {
  if (type === 'telegram') return 'sky'
  if (type === 'smtp') return 'indigo'
  if (type === 'bark') return 'amber'
  if (type === 'webhook') {
    if (preset === 'feishu') return 'cyan'
    if (preset === 'dingtalk') return 'sky'
    if (preset === 'wecom' || preset === 'ntfy') return 'emerald'
    if (preset === 'discord') return 'violet'
    if (preset === 'slack') return 'fuchsia'
    return 'relay'
  }
  return 'neutral'
}

function resolveRuleChannels(rule) {
  return (rule.channel_ids || []).map((id) => {
    const ch = channelMap.value.get(id)
    if (!ch) {
      return { id, name: id, type: '', preset: '', tone: 'neutral', enabled: false, missing: true, tooltip: t('settings.alerts.rules.channelMissing') }
    }
    const rawPreset = ch.type === 'webhook' ? String(ch.config?.preset || '').trim().toLowerCase() : ''
    const preset = rawPreset && rawPreset !== 'generic' ? rawPreset : ''
    return {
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
  box-shadow: var(--shadow-surface), var(--surface-highlight);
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
    transform var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.rule-template-card:hover {
  transform: translateY(-1px);
  background: var(--color-bg-surface);
  border-color: var(--color-primary-300);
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
  width: 2.25rem;
  height: 2.25rem;
  border-radius: var(--radius-lg);
  border: 1px solid var(--color-primary-200);
  background: var(--color-primary-subtle);
  color: var(--color-primary);
  font-size: 1.125rem;
  flex-shrink: 0;
}

.rule-template-card[data-severity="critical"] .rule-template-card__icon {
  border-color: var(--color-danger-border);
  background: var(--color-danger-soft);
  color: var(--color-danger-text);
}

.rule-template-card[data-severity="warning"] .rule-template-card__icon {
  border-color: var(--color-warning-border);
  background: var(--color-warning-soft);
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

.rules-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2-5);
  justify-content: space-between;
}

.rules-search {
  flex: 1 1 14rem;
  max-width: 22rem;
  min-width: 0;
  min-height: var(--control-height-sm);
  padding: 0 var(--space-3);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  border: 1px solid var(--color-border-control);
  border-radius: var(--radius-control);
  font: inherit;
  font-size: var(--text-sm);
}

.rules-search:focus-visible {
  outline: none;
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.rules-toolbar__filters {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
}

.rules-severity-filter {
  min-width: 7.5rem;
}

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
  box-shadow: var(--shadow-surface), var(--surface-highlight);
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
  --rule-band: var(--color-info-solid);
  --rule-icon-bg: var(--color-info-soft);
  --rule-icon-border: var(--color-info-border);
  --rule-icon-ink: var(--color-info-text);
  position: relative;
  display: grid;
  grid-template-columns: minmax(0, 1.45fr) minmax(11rem, 0.95fr) auto;
  grid-template-areas: "main routing actions";
  align-items: center;
  gap: var(--space-4);
  padding: var(--space-3-5) var(--space-4) var(--space-3-5) calc(var(--space-4) + 3px);
  min-width: 0;
  transition: background-color var(--duration-fast) var(--ease-default);
}

/* 3px left severity accent band */
.alert-rule-card::before {
  content: '';
  position: absolute;
  left: 0;
  top: 0;
  bottom: 0;
  width: 3px;
  background: var(--rule-band);
  opacity: 0.9;
  pointer-events: none;
  transition: opacity var(--duration-fast) var(--ease-default);
}

.alert-rule-card[data-severity="critical"] {
  --rule-band: var(--color-danger-solid);
  --rule-icon-bg: var(--color-danger-soft);
  --rule-icon-border: var(--color-danger-border);
  --rule-icon-ink: var(--color-danger-text);
}

.alert-rule-card[data-severity="warning"] {
  --rule-band: var(--color-warning-solid);
  --rule-icon-bg: var(--color-warning-soft);
  --rule-icon-border: var(--color-warning-border);
  --rule-icon-ink: var(--color-warning-text);
}

.alert-rule-card[data-severity="info"] {
  --rule-band: var(--color-info-solid);
  --rule-icon-bg: var(--color-info-soft);
  --rule-icon-border: var(--color-info-border);
  --rule-icon-ink: var(--color-info-text);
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
  background: color-mix(in srgb, var(--color-danger-50) 88%, transparent);
}

.alert-rule-card--firing:hover {
  background: var(--color-danger-soft);
}

.alert-rule-card--highlighted {
  --rule-band: var(--color-primary);
  background: color-mix(in srgb, var(--color-primary-subtle) 50%, transparent);
}

.alert-rule-card--disabled {
  --rule-band: var(--color-border-strong);
  --rule-icon-bg: var(--color-bg-subtle);
  --rule-icon-border: var(--color-border-subtle);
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
  border: 1px solid var(--rule-icon-border);
  background: var(--rule-icon-bg);
  color: var(--rule-icon-ink);
  font-size: 1rem;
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

.rule-channel-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  max-width: 100%;
  padding: 2px var(--space-2-5);
  border-radius: var(--radius-full);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-default);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
}

.rule-channel-chip[data-channel-tone="sky"] {
  background: var(--color-proto-http-bg);
  border-color: var(--color-proto-http-border);
  color: var(--color-proto-http-text);
}

.rule-channel-chip[data-channel-tone="cyan"] {
  background: var(--color-proto-sni-bg);
  border-color: var(--color-proto-sni-border);
  color: var(--color-proto-sni-text);
}

.rule-channel-chip[data-channel-tone="emerald"] {
  background: var(--color-proto-https-bg);
  border-color: var(--color-proto-https-border);
  color: var(--color-proto-https-text);
}

.rule-channel-chip[data-channel-tone="indigo"] {
  background: var(--color-proto-tcp-bg);
  border-color: var(--color-proto-tcp-border);
  color: var(--color-proto-tcp-text);
}

.rule-channel-chip[data-channel-tone="violet"] {
  background: var(--color-proto-udp-bg);
  border-color: var(--color-proto-udp-border);
  color: var(--color-proto-udp-text);
}

.rule-channel-chip[data-channel-tone="fuchsia"] {
  background: var(--color-proto-proxy-bg);
  border-color: var(--color-proto-proxy-border);
  color: var(--color-proto-proxy-text);
}

.rule-channel-chip[data-channel-tone="amber"] {
  background: var(--color-warning-soft);
  border-color: var(--color-warning-border);
  color: var(--color-warning-text);
}

.rule-channel-chip[data-channel-tone="relay"] {
  background: var(--color-proto-relay-bg);
  border-color: var(--color-proto-relay-border);
  color: var(--color-proto-relay-text);
}

.rule-channel-chip__name {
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
  font-size: 0.6875rem;
  opacity: 0.85;
}

.rule-last-fired {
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
  .rules-search {
    max-width: none;
    flex-basis: 100%;
  }
  .rules-toolbar__filters {
    width: 100%;
    justify-content: space-between;
  }
}

@container rules (max-width: 46rem) {
  .alert-rule-card {
    grid-template-columns: minmax(0, 1fr) auto;
    grid-template-areas:
      "main actions"
      "routing routing";
    align-items: start;
    gap: var(--space-2-5) var(--space-3);
  }
  .rule-meta-line {
    padding-inline-start: 0;
  }
  .rule-test-btn {
    display: none;
  }
}
</style>
