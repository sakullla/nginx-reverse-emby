<template>
  <BaseDrawer
    :model-value="modelValue"
    :title="drawerTitle"
    :subtitle="t('settings.alerts.rules.drawerSubtitle')"
    size="lg"
    mobile-full
    :before-close="guard.guardBeforeClose"
    :prevent-close="saving"
    data-testid="alert-rule-drawer"
    @update:model-value="$emit('update:modelValue', $event)"
  >
    <form
      ref="formRef"
      id="alert-rule-form"
      class="rule-form"
      novalidate
      @submit.prevent="handleSubmit"
    >
      <BaseCallout
        v-if="serverError"
        tone="danger"
        compact
        live
        data-testid="rule-server-error"
      >
        {{ serverError }}
      </BaseCallout>

      <!-- Live Natural Language Preview -->
      <div ref="preview" tabindex="-1" class="rule-preview" role="status" aria-live="polite" data-testid="rule-natural-preview">
        <div class="rule-preview__label">
          <span class="i-ph-sparkle" aria-hidden="true"></span>
          <span>{{ t('settings.alerts.rules.previewLabel') }}</span>
        </div>
        <p v-if="!form.enabled" class="rule-preview__paused">{{ t('settings.alerts.rules.draftNotSending') }}</p>
        <p class="rule-preview__text">{{ naturalSummary }}</p>
      </div>

      <!-- One-click Scenario Templates (create mode) -->
      <section v-if="!isEditing && !cloningFrom" class="rule-section" data-testid="rule-templates-section">
        <div class="rule-section__head">
          <div class="rule-section__actions">
            <h4>{{ t('settings.alerts.rules.templatesTitle') }}</h4>
            <button v-if="canUndo" type="button" class="template-undo" data-testid="rule-template-undo" @click="undoTemplate">
              <span class="i-ph-arrow-counter-clockwise" aria-hidden="true"></span>
              {{ t('settings.alerts.rules.undoTemplate') }}
            </button>
          </div>
          <p>{{ t(canUndo ? 'settings.alerts.rules.templateApplied' : 'settings.alerts.rules.templatesHint') }}</p>
        </div>
        <div class="rule-template-pills">
          <button
            v-for="tpl in templates"
            :key="tpl.id"
            type="button"
            class="template-pill"
            :class="{ 'template-pill--active': activeTemplateId === tpl.id }"
            data-testid="rule-drawer-template"
            :data-template-id="tpl.id"
            :aria-pressed="activeTemplateId === tpl.id"
            @click="selectTemplate(tpl.id)"
          >
            <span :class="tpl.icon" aria-hidden="true"></span>
            <span>{{ t(`settings.alerts.rules.templates.${tpl.id}.title`) }}</span>
          </button>
        </div>
      </section>

      <!-- Section 1: Basics & Trigger Condition -->
      <section class="rule-section">
        <div class="rule-section__head">
          <h4>{{ t('settings.alerts.rules.sectionBasic') }}</h4>
        </div>

        <BaseField
          :label="t('settings.alerts.rules.nameLabel')"
          required
          :error="errors.name"
        >
          <BaseInput
            v-model="form.name"
            :placeholder="t('settings.alerts.rules.namePlaceholder')"
            :invalid="Boolean(errors.name)"
            maxlength="120"
            data-testid="rule-name-input"
            @update:model-value="clearServerError"
          />
        </BaseField>

        <div class="rule-grid-2">
          <BaseField
            :label="t('settings.alerts.rules.triggerLabel')"
            required
            :error="errors.trigger_type"
          >
            <BaseSelect
              v-model="form.trigger_type"
              :options="triggerOptions"
              :invalid="Boolean(errors.trigger_type)"
              data-testid="rule-trigger-select"
              @update:model-value="handleTriggerChange"
            />
          </BaseField>

          <BaseField :label="t('settings.alerts.rules.severityLabel')">
            <BaseSegmented
              v-model="form.severity"
              :options="severityOptions"
              :aria-label="t('settings.alerts.rules.severityLabel')"
              block
              data-testid="rule-severity-segmented"
            />
          </BaseField>
        </div>

        <!-- Resource Trigger Condition Controls -->
        <div v-if="isResource" class="condition-panel" data-testid="rule-condition-resource">
          <div class="condition-metric-row">
            <span class="condition-label">{{ t('settings.alerts.rules.metricLabel') }}</span>
            <BaseSegmented
              :model-value="form.trigger_type"
              :options="resourceMetricOptions"
              size="sm"
              data-testid="rule-resource-metric"
              @update:model-value="handleTriggerChange"
            />
          </div>

          <div class="rule-grid-2">
            <BaseField
              :label="t('settings.alerts.rules.thresholdLabel')"
              :hint="t('settings.alerts.rules.thresholdHint')"
              :error="errors.threshold_percent"
            >
              <div class="preset-input-group">
                <BaseInput
                  v-model="form.condition.threshold_percent"
                  input-type="number"
                  inputmode="decimal"
                  min="1"
                  max="100"
                  :invalid="Boolean(errors.threshold_percent)"
                  data-testid="rule-threshold-input"
                />
                <div class="quick-chips">
                  <button
                    v-for="val in [75, 85, 90, 95]"
                    :key="val"
                    type="button"
                    class="quick-chip"
                    :class="{ 'quick-chip--active': Number(form.condition.threshold_percent) === val }"
                    @click="form.condition.threshold_percent = val"
                  >{{ val }}%</button>
                </div>
              </div>
            </BaseField>

            <BaseField
              :label="t('settings.alerts.rules.hysteresisLabel')"
              :hint="t('settings.alerts.rules.hysteresisHint', { recoverAt: recoveryThresholdPreview })"
              :error="errors.hysteresis_percent"
            >
              <BaseInput
                v-model="form.condition.hysteresis_percent"
                input-type="number"
                inputmode="decimal"
                min="0"
                max="20"
                :invalid="Boolean(errors.hysteresis_percent)"
                data-testid="rule-hysteresis-input"
              />
            </BaseField>
          </div>

          <BaseField
            :label="t('settings.alerts.rules.durationLabel')"
            :hint="t('settings.alerts.rules.durationHint')"
            :error="errors.duration_seconds"
          >
            <div class="preset-input-group">
              <div class="quick-chips">
                <button
                  v-for="sec in durationPresets"
                  :key="sec"
                  type="button"
                  class="quick-chip"
                  :class="{ 'quick-chip--active': Number(form.condition.duration_seconds) === sec }"
                  @click="form.condition.duration_seconds = sec"
                >{{ formatDurationHuman(sec, t) }}</button>
              </div>
              <BaseInput
                v-model="form.condition.duration_seconds"
                input-type="number"
                inputmode="numeric"
                min="0"
                max="86400"
                :placeholder="t('settings.alerts.rules.durationCustom')"
                :invalid="Boolean(errors.duration_seconds)"
                data-testid="rule-duration-input"
              />
            </div>
          </BaseField>
        </div>

        <!-- Node Offline Grace Period -->
        <div v-else-if="form.trigger_type === 'node.offline'" class="condition-panel" data-testid="rule-condition-offline">
          <BaseField
            :label="t('settings.alerts.rules.offlineGraceLabel')"
            :hint="t('settings.alerts.rules.offlineGraceHint')"
            :error="errors.duration_seconds"
          >
            <div class="preset-input-group">
              <div class="quick-chips">
                <button
                  v-for="sec in durationPresets"
                  :key="sec"
                  type="button"
                  class="quick-chip"
                  :class="{ 'quick-chip--active': Number(form.condition.duration_seconds) === sec }"
                  @click="form.condition.duration_seconds = sec"
                >{{ formatDurationHuman(sec, t) }}</button>
              </div>
              <BaseInput
                v-model="form.condition.duration_seconds"
                input-type="number"
                inputmode="numeric"
                min="0"
                max="86400"
                :placeholder="t('settings.alerts.rules.durationCustom')"
                :invalid="Boolean(errors.duration_seconds)"
                data-testid="rule-duration-input"
              />
            </div>
          </BaseField>
        </div>

        <!-- Certificate Expiring Days -->
        <div v-else-if="form.trigger_type === 'cert.expiring'" class="condition-panel" data-testid="rule-condition-cert">
          <BaseField
            :label="t('settings.alerts.rules.certDaysLabel')"
            :hint="t('settings.alerts.rules.certDaysHint')"
            :error="errors.days_before_expiry"
          >
            <div class="preset-input-group">
              <div class="quick-chips">
                <button
                  v-for="days in certDaysPresets"
                  :key="days"
                  type="button"
                  class="quick-chip"
                  :class="{ 'quick-chip--active': Number(form.condition.days_before_expiry) === days }"
                  @click="form.condition.days_before_expiry = days"
                >{{ t('settings.alerts.rules.certDaysUnit', { days }) }}</button>
              </div>
              <BaseInput
                v-model="form.condition.days_before_expiry"
                input-type="number"
                inputmode="numeric"
                min="1"
                max="365"
                :invalid="Boolean(errors.days_before_expiry)"
                data-testid="rule-cert-days-input"
              />
            </div>
          </BaseField>
        </div>

        <!-- Traffic Quota Warning Percent -->
        <div v-else-if="form.trigger_type === 'traffic.quota_warning'" class="condition-panel" data-testid="rule-condition-traffic">
          <BaseField
            :label="t('settings.alerts.rules.trafficThresholdLabel')"
            :hint="t('settings.alerts.rules.trafficThresholdHint')"
            :error="errors.threshold_percent"
          >
            <div class="preset-input-group">
              <div class="quick-chips">
                <button
                  v-for="pct in trafficThresholdPresets"
                  :key="pct"
                  type="button"
                  class="quick-chip"
                  :class="{ 'quick-chip--active': Number(form.condition.threshold_percent) === pct }"
                  @click="form.condition.threshold_percent = pct"
                >{{ pct }}%</button>
              </div>
              <BaseInput
                v-model="form.condition.threshold_percent"
                input-type="number"
                inputmode="decimal"
                min="1"
                max="100"
                :invalid="Boolean(errors.threshold_percent)"
                data-testid="rule-threshold-input"
              />
            </div>
          </BaseField>
        </div>

        <p v-else class="condition-auto-note">
          {{ t('settings.alerts.rules.eventConditionAuto') }}
        </p>

        <BaseSwitch
          v-model="form.enabled"
          :label="t('settings.alerts.rules.enabledLabel')"
          data-testid="rule-enabled-switch"
        />
      </section>

      <!-- Section 2: Target Scope -->
      <section class="rule-section">
        <div class="rule-section__head">
          <h4>{{ t('settings.alerts.rules.sectionScope') }}</h4>
        </div>

        <BaseField
          :label="t('settings.alerts.rules.scopeModeLabel')"
          :error="errors.scope"
        >
          <BaseSegmented
            v-model="form.scope.mode"
            :options="scopeModeOptions"
            :aria-label="t('settings.alerts.rules.scopeModeLabel')"
            block
            data-testid="rule-scope-mode"
          />
        </BaseField>

        <p v-if="form.scope.mode === 'all'" class="scope-hint">
          {{ t('settings.alerts.rules.scopeAllHint') }}
        </p>

        <AlertScopePicker
          v-else-if="form.scope.mode === 'nodes'"
          key="nodes"
          v-model="form.scope.node_ids"
          nodes
          :names="nodeMap"
          @loaded="rememberNames(nodeMap, $event)"
          @update:model-value="clearServerError"
        />
        <AlertScopePicker
          v-else-if="form.scope.mode === 'services'"
          key="services"
          v-model="form.scope.service_ids"
          :names="serviceMap"
          @loaded="rememberNames(serviceMap, $event)"
          @update:model-value="clearServerError"
        />

        <div v-else-if="form.scope.mode === 'tags'" data-testid="rule-scope-tags">
          <BaseField
            :label="t('settings.alerts.rules.scopeTagsLabel')"
            :hint="t('settings.alerts.rules.scopeTagsHint')"
          >
            <BaseTagsInput
              v-model="form.scope.tags"
              :placeholder="t('settings.alerts.rules.scopeTagsPlaceholder')"
              data-testid="rule-scope-tags-input"
            />
          </BaseField>
        </div>
      </section>

      <!-- Section 3: Notification Channels -->
      <section ref="channelSection" class="rule-section" tabindex="-1">
        <div class="rule-section__head">
          <div class="rule-section__actions">
            <h4>{{ t('settings.alerts.rules.sectionChannels') }}</h4>
            <BaseButton
              v-if="channels.length"
              size="sm"
              variant="ghost"
              data-testid="rule-drawer-add-channel-btn"
              :disabled="saving"
              @click="$emit('request-create-channel', isDirty)"
            >
              <span class="i-ph-plus" aria-hidden="true"></span>
              {{ t('settings.alerts.rules.channelAdd') }}
            </BaseButton>
          </div>
          <p v-if="channels.length">{{ t('settings.alerts.rules.channelsHint') }}</p>
        </div>

        <BaseCallout
          v-if="prunedChannelIds.length"
          tone="warning"
          compact
          data-testid="rule-pruned-channels-callout"
        >
          {{ t('settings.alerts.rules.prunedDeletedChannels', { count: prunedChannelIds.length, ids: prunedChannelIds.join(', ') }) }}
        </BaseCallout>

        <BaseCallout v-if="channelError" tone="warning" compact>
          {{ channelError }}
          <template #actions>
            <BaseButton size="sm" variant="secondary" :loading="loadingChannels" @click="$emit('retry-channels')">
              {{ t('common.retry') }}
            </BaseButton>
          </template>
        </BaseCallout>
        <BaseCallout v-if="resumeDraft?.channelId && form.channel_ids.includes(resumeDraft.channelId)" tone="success" compact live>
          {{ t('settings.alerts.rules.draftResumed') }}
        </BaseCallout>
        <p v-if="loadingChannels && !channels.length" class="scope-hint" role="status">
          {{ t('settings.alerts.rules.channelsLoading') }}
        </p>
        <BaseCallout
          v-else-if="!channels.length && !channelError"
          tone="warning"
          compact
          data-testid="rule-drawer-no-channels"
        >
          <strong>{{ t('settings.alerts.rules.noChannelsTitle') }}</strong> —
          {{ t('settings.alerts.rules.noChannelsDesc') }}
          <template #actions>
            <BaseButton
              size="sm"
              variant="primary"
              data-testid="rule-drawer-add-channel-btn"
              :disabled="saving"
              @click="$emit('request-create-channel', isDirty)"
            >
              {{ t('settings.alerts.rules.noChannelsCta') }}
            </BaseButton>
          </template>
        </BaseCallout>

        <template v-else-if="channels.length">
          <BaseCallout
            v-if="allChannelsDisabled || (form.channel_ids.length && !enabledRecipients && channelsReady)"
            tone="warning"
            compact
          >
            {{ t(allChannelsDisabled ? 'settings.alerts.rules.allChannelsDisabledHint' : 'settings.alerts.rules.selectionUnavailable') }}
          </BaseCallout>
          <div class="channel-picker" data-testid="rule-channel-picker">
            <label
              v-for="ch in channels"
              :key="ch.id"
              class="channel-option"
              :class="{
                'channel-option--selected': form.channel_ids.includes(ch.id),
                'channel-option--disabled': !ch.enabled
              }"
              data-testid="rule-channel-option"
              :data-channel-id="ch.id"
            >
              <input
                type="checkbox"
                :value="ch.id"
                :checked="form.channel_ids.includes(ch.id)"
                :aria-invalid="Boolean(errors.channel_ids) || undefined"
                @change="toggleChannelId(ch.id)"
              />
              <span class="channel-option__icon"><AlertChannelIcon :type="ch.type" /></span>
              <span class="channel-option__info">
                <strong>{{ ch.name }}</strong>
                <span>{{ channelTypeLabel(ch.type, t) }}</span>
              </span>
              <span v-if="!ch.enabled" class="channel-option__badge">
                {{ t('settings.alerts.rules.channelDisabled') }}
              </span>
            </label>
          </div>
        </template>
        <FieldError v-if="errors.channel_ids" data-testid="rule-channels-error">{{ errors.channel_ids }}</FieldError>
      </section>

      <!-- Section 4: Advanced (Cooldown, Recovery, Quiet Hours, Description) -->
      <details
        ref="advancedRef"
        class="rule-advanced"
        :open="advancedOpen"
        @toggle="handleAdvancedToggle"
      >
        <summary class="rule-advanced__summary" data-testid="rule-advanced-toggle">
          <span>{{ t('settings.alerts.rules.sectionAdvanced') }}</span>
          <span class="rule-advanced__meta">
            {{ formatCooldown(form.cooldown_seconds, t) }}
            <template v-if="form.quiet_hours.enabled">
              · {{ t('settings.alerts.rules.quietHoursBadge', { start: form.quiet_hours.start, end: form.quiet_hours.end }) }}
            </template>
          </span>
        </summary>

        <div class="rule-advanced__body">
          <BaseField
            :label="t('settings.alerts.rules.cooldownLabel')"
            :hint="t('settings.alerts.cooldownHint')"
            :error="errors.cooldown_seconds"
          >
            <div class="preset-input-group">
              <div class="quick-chips">
                <button
                  v-for="preset in cooldownPresets"
                  :key="preset.value"
                  type="button"
                  class="quick-chip"
                  :class="{ 'quick-chip--active': !form.customCooldownMode && Number(form.cooldown_seconds) === preset.value }"
                  @click="selectCooldownPreset(preset.value)"
                >{{ preset.label }}</button>
                <button
                  type="button"
                  class="quick-chip"
                  :class="{ 'quick-chip--active': form.customCooldownMode }"
                  @click="form.customCooldownMode = true"
                >{{ t('settings.alerts.cooldownCustom') }}</button>
              </div>
              <BaseInput
                v-if="form.customCooldownMode"
                v-model="form.cooldown_seconds"
                input-type="number"
                inputmode="numeric"
                min="0"
                max="86400"
                :invalid="Boolean(errors.cooldown_seconds)"
                data-testid="rule-cooldown-input"
              />
            </div>
          </BaseField>

          <div class="recovery-row">
            <BaseSwitch
              v-model="form.notify_recovery"
              :disabled="!canRecover"
              :label="t('settings.alerts.rules.notifyRecoveryLabel')"
              :description="canRecover ? t('settings.alerts.rules.notifyRecoveryDesc') : t('settings.alerts.rules.notifyRecoveryUnsupported')"
              data-testid="rule-recovery-switch"
            />
          </div>

          <div class="quiet-hours-block">
            <BaseSwitch
              v-model="form.quiet_hours.enabled"
              :label="t('settings.alerts.rules.quietHoursLabel')"
              :description="t('settings.alerts.rules.quietHoursDesc')"
              data-testid="rule-quiet-switch"
            />

            <div v-if="form.quiet_hours.enabled" class="quiet-hours-fields" data-testid="rule-quiet-fields">
              <div class="rule-grid-3">
                <BaseField :label="t('settings.alerts.rules.quietHoursStart')">
                  <input
                    v-model="form.quiet_hours.start"
                    type="time"
                    class="time-input"
                    data-testid="rule-quiet-start"
                  />
                </BaseField>
                <BaseField :label="t('settings.alerts.rules.quietHoursEnd')">
                  <input
                    v-model="form.quiet_hours.end"
                    type="time"
                    class="time-input"
                    data-testid="rule-quiet-end"
                  />
                </BaseField>
                <BaseField :label="t('settings.alerts.rules.quietHoursTimezone')">
                  <BaseSelect
                    v-model="form.quiet_hours.timezone"
                    :options="timezoneOptions"
                    data-testid="rule-quiet-timezone"
                  />
                </BaseField>
              </div>
              <div class="quiet-days">
                <span class="quiet-days__label">{{ t('settings.alerts.rules.quietHoursDays') }}</span>
                <div class="quick-chips">
                  <button
                    v-for="day in [1, 2, 3, 4, 5, 6, 0]"
                    :key="day"
                    type="button"
                    class="quick-chip"
                    :class="{ 'quick-chip--active': form.quiet_hours.days.includes(day) }"
                    :data-testid="`rule-quiet-day-${day}`"
                    @click="toggleQuietDay(day)"
                  >{{ t(`settings.alerts.rules.weekdays.${day}`) }}</button>
                </div>
              </div>
              <FieldError v-if="errors.quiet_hours" data-testid="rule-quiet-error">{{ errors.quiet_hours }}</FieldError>
            </div>
          </div>

          <BaseField
            :label="t('settings.alerts.rules.descLabel')"
            :error="errors.description"
          >
            <BaseInput
              v-model="form.description"
              :placeholder="t('settings.alerts.rules.descPlaceholder')"
              maxlength="512"
              data-testid="rule-desc-input"
            />
          </BaseField>
        </div>
      </details>
    </form>

    <template #footer>
      <div class="rule-drawer-footer">
        <button
          type="button"
          class="rule-review"
          :class="{ 'rule-review--warning': !form.enabled || !enabledRecipients }"
          :aria-label="t('settings.alerts.rules.reviewDraft') + ' · ' + reviewText"
          :title="naturalSummary"
          data-testid="rule-review"
          @click="reviewRule"
        >
          <span class="i-ph-arrow-up" aria-hidden="true"></span>
          {{ reviewText }}
        </button>
        <BaseButton variant="ghost" :disabled="saving" @click="requestClose">
          {{ t('common.cancel') }}
        </BaseButton>
        <BaseButton
          type="submit"
          form="alert-rule-form"
          variant="primary"
          :loading="saving"
          data-testid="rule-submit-btn"
        >
          {{ isEditing ? t('settings.alerts.rules.saveEdit') : t('settings.alerts.rules.saveCreate') }}
        </BaseButton>
      </div>
    </template>
  </BaseDrawer>

  <ConfirmDialog
    v-model="guard.confirmOpen.value"
    :title="t('infra.common.unsavedTitle')"
    :message="t('infra.common.unsavedMessage')"
    :confirm-text="t('infra.common.unsavedConfirm')"
    :cancel-text="t('infra.common.unsavedCancel')"
    data-test="alert-rule-unsaved-confirm"
    @confirm="guard.confirmLeave"
    @cancel="guard.cancelLeave"
  />
</template>

<script setup>
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { ALERT_RULE_TRIGGER_TYPES } from '../../api/alerts'
import AlertScopePicker from './AlertScopePicker.vue'
import { useDirtySnapshot } from '../../composables/useUnsavedGuard'
import { useOptionalRouter } from '../../composables/useOptionalRouter'
import { usePageDraftGuard } from '../../composables/usePageDraftGuard'
import { useI18n } from '../../i18n'
import {
  BaseButton,
  BaseCallout,
  BaseDrawer,
  BaseField,
  BaseInput,
  BaseSegmented,
  BaseSelect,
  BaseSwitch,
  BaseTagsInput,
  ConfirmDialog,
  FieldError
} from '../base'
import { focusInvalidField } from '../common/focusInvalidField'
import AlertChannelIcon from './AlertChannelIcon.vue'
import {
  ALERT_RULE_TEMPLATES,
  RULE_CERT_DAYS_PRESETS,
  RULE_DURATION_PRESETS,
  RULE_QUIET_TIMEZONE_OPTIONS,
  RULE_RESOURCE_TRIGGERS,
  RULE_TRAFFIC_THRESHOLD_PRESETS,
  applyRuleTemplate,
  buildRuleNaturalSummary,
  buildRulePayload,
  channelTypeLabel,
  createRuleFormState,
  eventLabel,
  formatCooldown,
  formatDurationHuman,
  isResourceTrigger,
  supportsRecoveryTrigger,
  validateRuleForm
} from './alertModel'

const props = defineProps({
  modelValue: { type: Boolean, default: false },
  editingRule: { type: Object, default: null },
  cloningFrom: { type: Object, default: null },
  initialTemplate: { type: String, default: '' },
  resumeDraft: { type: Object, default: null },
  loadingChannels: Boolean,
  channelError: { type: String, default: '' },
  channels: { type: Array, default: () => [] },
  channelsReady: { type: Boolean, default: true },
  saving: { type: Boolean, default: false },
  serverError: { type: String, default: '' }
})

const emit = defineEmits(['update:modelValue', 'submit', 'clear-error', 'request-create-channel', 'retry-channels'])

const { t } = useI18n()
const templates = ALERT_RULE_TEMPLATES
const durationPresets = RULE_DURATION_PRESETS
const certDaysPresets = RULE_CERT_DAYS_PRESETS
const trafficThresholdPresets = RULE_TRAFFIC_THRESHOLD_PRESETS

const formRef = ref(null)
const advancedRef = ref(null)
const advancedOpen = ref(false)
const attempted = ref(false)
const activeTemplateId = ref('')
const templateUndo = ref(null)
const canUndo = computed(() => templateUndo.value && templateUndo.value.applied === JSON.stringify(form))
const prunedChannelIds = ref([])

const nodeMap = reactive(new Map())
const serviceMap = reactive(new Map())
const channelSection = ref(null)
const preview = ref(null)

function rememberNames(map, items) {
  for (const item of items) {
    if (item.name) map.set(item.id, item.name)
  }
}

const form = reactive(createRuleFormState(null, { t }))
const { isDirty, markClean } = useDirtySnapshot(() => JSON.stringify(form))
const guard = usePageDraftGuard({
  router: useOptionalRouter(),
  isDirty: () => props.modelValue && isDirty.value,
  saving: computed(() => props.modelValue && props.saving),
  keepsDraft: (to, from) => to.path === from.path && to.query.tab === from.query.tab
})

const isEditing = computed(() => Boolean(props.editingRule?.id))
const drawerTitle = computed(() => {
  if (isEditing.value) return t('settings.alerts.rules.drawerEditTitle')
  if (props.cloningFrom) return t('settings.alerts.rules.drawerCloneTitle')
  return t('settings.alerts.rules.drawerCreateTitle')
})

const isResource = computed(() => isResourceTrigger(form.trigger_type))
const canRecover = computed(() => supportsRecoveryTrigger(form.trigger_type))
const enabledRecipients = computed(() => props.channels.filter(ch => ch.enabled && form.channel_ids.includes(ch.id)).length)
const reviewText = computed(() => {
  if (!form.enabled) return t('settings.alerts.rules.rulePaused')
  if (!props.channelsReady) return t('settings.alerts.rules.reviewDraft')
  if (!enabledRecipients.value) return t('settings.alerts.rules.noEnabledChannel')
  if (enabledRecipients.value === 1) return t('settings.alerts.rules.selectedOne')
  return t('settings.alerts.rules.enabledRecipients', { count: enabledRecipients.value })
})
const allChannelsDisabled = computed(() =>
  props.channels.length > 0 && props.channels.every((ch) => !ch.enabled)
)

function hasAdvancedCustomizations() {
  return Boolean(form.quiet_hours.enabled || form.description || Number(form.cooldown_seconds) !== 300)
}

function handleAdvancedToggle(event) {
  advancedOpen.value = Boolean(event?.target?.open)
}

const recoveryThresholdPreview = computed(() => {
  const th = Number(form.condition.threshold_percent) || 85
  const hys = Math.max(0, Number(form.condition.hysteresis_percent) || 0)
  return Math.max(0, Math.round((th - hys) * 10) / 10)
})

const triggerOptions = computed(() =>
  ALERT_RULE_TRIGGER_TYPES.map((item) => ({
    value: item.id,
    label: eventLabel(item.id, t)
  }))
)

const resourceMetricOptions = computed(() =>
  RULE_RESOURCE_TRIGGERS.map((id) => ({
    value: id,
    label: t(`settings.alerts.rules.metricNames.${id}`)
  }))
)

const severityOptions = computed(() => [
  { value: 'info', label: t('settings.alerts.severity.info') },
  { value: 'warning', label: t('settings.alerts.severity.warning') },
  { value: 'critical', label: t('settings.alerts.severity.critical') }
])

const scopeModeOptions = computed(() => [
  { value: 'all', label: t('settings.alerts.rules.scopeAll') },
  { value: 'nodes', label: t('settings.alerts.rules.scopeNodes') },
  { value: 'services', label: t('settings.alerts.rules.scopeServices') },
  { value: 'tags', label: t('settings.alerts.rules.scopeTags') }
])

const cooldownPresets = computed(() => [
  { value: 0, label: t('settings.alerts.cooldownNone') },
  { value: 60, label: t('settings.alerts.cooldown1m') },
  { value: 300, label: t('settings.alerts.cooldown5m') },
  { value: 900, label: t('settings.alerts.cooldown15m') },
  { value: 3600, label: t('settings.alerts.cooldown1h') }
])

const timezoneOptions = computed(() => {
  const list = [...RULE_QUIET_TIMEZONE_OPTIONS]
  const current = String(form.quiet_hours.timezone || '').trim()
  if (current && !list.includes(current)) list.splice(1, 0, current)
  return list.map((tz) => ({
    value: tz,
    label: tz || t('settings.alerts.rules.quietHoursTimezoneLocal')
  }))
})

const validation = computed(() => validateRuleForm(form, { t }))
const errors = computed(() => (attempted.value ? validation.value : {}))

const naturalSummary = computed(() =>
  buildRuleNaturalSummary(form, {
    t,
    channels: props.channels,
    nodeMap,
    serviceMap
  })
)

function reviewRule() {
  preview.value?.scrollIntoView?.({ block: 'start' })
  preview.value?.focus({ preventScroll: true })
}

function clearServerError() {
  if (props.serverError) emit('clear-error')
}

function defaultSelectedChannelIds() {
  const enabled = props.channels.filter((ch) => ch.enabled)
  if (enabled.length) return [enabled[0].id]
  return props.channels.length ? [props.channels[0].id] : []
}

function pruneMissingChannelIds(ids) {
  if (!props.channelsReady) {
    return { valid: [...ids], removed: [] }
  }
  const available = new Set((props.channels || []).map((ch) => ch.id))
  const valid = []
  const removed = []
  for (const id of ids || []) {
    if (available.has(id)) valid.push(id)
    else if (id && !removed.includes(id)) removed.push(id)
  }
  return { valid, removed }
}

function resetForm() {
  templateUndo.value = null
  attempted.value = false
  nodeMap.clear()
  serviceMap.clear()
  const source = props.editingRule || props.cloningFrom || null
  const isClone = Boolean(!props.editingRule && props.cloningFrom)
  const tplId = !source ? (props.initialTemplate || '') : ''
  activeTemplateId.value = tplId
  const next = createRuleFormState(source, {
    template: tplId || null,
    clone: isClone,
    cloneSuffix: t('settings.alerts.cloneNameSuffix'),
    defaultChannelIds: defaultSelectedChannelIds(),
    t
  })
  Object.assign(form, next)
  form.condition = { ...next.condition }
  form.scope = {
    mode: next.scope.mode,
    node_ids: [...next.scope.node_ids],
    service_ids: [...next.scope.service_ids],
    tags: [...next.scope.tags]
  }
  const { valid, removed } = pruneMissingChannelIds(next.channel_ids)
  form.channel_ids = valid
  prunedChannelIds.value = source ? removed : []
  form.quiet_hours = {
    ...next.quiet_hours,
    days: [...next.quiet_hours.days]
  }
  advancedOpen.value = hasAdvancedCustomizations()
  nextTick(() => markClean())
}

watch(
  () => props.modelValue,
  (open) => {
    if (!open) return
    guard.reset()
    // The component stays mounted while a channel is created, so the
    // original form, advanced options and dirty baseline remain intact.
    if (!props.resumeDraft) {
      resetForm()
      return
    }
    const added = props.resumeDraft.channelId
    if (added && !form.channel_ids.includes(added)) form.channel_ids.push(added)
    nextTick(() => channelSection.value?.scrollIntoView?.({ block: 'center' }))
  },
  { immediate: true }
)

// Keep form.channel_ids synced when channels finish loading or change while drawer is open.
watch(
  [() => props.channelsReady, () => props.channels],
  ([ready, nextChannels]) => {
    if (!props.modelValue) return
    if (ready && form.channel_ids.length > 0) {
      const wasClean = !isDirty.value
      const { valid, removed } = pruneMissingChannelIds(form.channel_ids)
      if (removed.length) {
        form.channel_ids = valid
        prunedChannelIds.value = [...new Set([...prunedChannelIds.value, ...removed])]
        if (wasClean) nextTick(() => markClean())
        return
      }
    }
    if (!isEditing.value && !props.cloningFrom && prunedChannelIds.value.length === 0 && form.channel_ids.length === 0 && nextChannels.length) {
      const first = nextChannels.find((ch) => ch.enabled) || nextChannels[0]
      if (first?.id && !isDirty.value) {
        form.channel_ids = [first.id]
        markClean()
      }
    }
  }
)

function selectTemplate(tplId) {
  clearServerError()
  const before = JSON.stringify(form)
  const previousId = activeTemplateId.value
  activeTemplateId.value = tplId
  applyRuleTemplate(form, tplId, { t })
  const applied = JSON.stringify(form)
  if (before !== applied) templateUndo.value = { before, previousId, applied }
}

function undoTemplate() {
  if (!canUndo.value) return
  clearServerError()
  activeTemplateId.value = templateUndo.value.previousId
  Object.assign(form, JSON.parse(templateUndo.value.before))
  templateUndo.value = null
}

function handleTriggerChange(nextTrigger) {
  clearServerError()
  form.trigger_type = nextTrigger
  if (isResourceTrigger(nextTrigger)) {
    if (!form.condition.threshold_percent) form.condition.threshold_percent = 85
    if (form.condition.duration_seconds == null) form.condition.duration_seconds = 300
    if (form.condition.hysteresis_percent == null) form.condition.hysteresis_percent = 5
  } else if (nextTrigger === 'node.offline') {
    if (form.condition.duration_seconds == null) form.condition.duration_seconds = 120
  } else if (nextTrigger === 'cert.expiring') {
    if (!form.condition.days_before_expiry) form.condition.days_before_expiry = 14
  } else if (nextTrigger === 'traffic.quota_warning') {
    if (!form.condition.threshold_percent) form.condition.threshold_percent = 80
  }
  form.notify_recovery = supportsRecoveryTrigger(nextTrigger)
}

function toggleChannelId(id) {
  clearServerError()
  const idx = form.channel_ids.indexOf(id)
  if (idx >= 0) form.channel_ids.splice(idx, 1)
  else form.channel_ids.push(id)
}

function selectCooldownPreset(val) {
  form.customCooldownMode = false
  form.cooldown_seconds = val
}

function toggleQuietDay(day) {
  const idx = form.quiet_hours.days.indexOf(day)
  if (idx >= 0) form.quiet_hours.days.splice(idx, 1)
  else form.quiet_hours.days.push(day)
}

async function requestClose() {
  if (await guard.guardBeforeClose()) {
    emit('update:modelValue', false)
  }
}

async function handleSubmit() {
  if (props.saving) return
  attempted.value = true
  if (props.channelsReady) {
    const { valid, removed } = pruneMissingChannelIds(form.channel_ids)
    if (removed.length) {
      form.channel_ids = valid
      prunedChannelIds.value = [...new Set([...prunedChannelIds.value, ...removed])]
    }
  }
  const { error, payload } = buildRulePayload(form, { t })
  if (error || !payload) {
    if (errors.value.cooldown_seconds || errors.value.quiet_hours || errors.value.description) {
      advancedOpen.value = true
      if (advancedRef.value) advancedRef.value.open = true
    }
    await nextTick()
    const field = await focusInvalidField(formRef.value)
    if (!field && errors.value.channel_ids) {
      channelSection.value?.scrollIntoView?.({ block: 'center' })
      channelSection.value?.focus({ preventScroll: true })
    }
    return
  }
  emit('submit', payload)
}
</script>

<style scoped>
.rule-form {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-5);
}

.rule-preview {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  min-width: 0;
  gap: var(--space-1-5);
  padding: var(--space-3) var(--space-3-5);
  background: var(--color-primary-subtle);
  border-inline-start: 3px solid var(--color-primary);
  border-radius: var(--radius-md);
}

.rule-preview__label {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-primary);
}

.rule-preview__paused {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-warning-text);
}
.rule-preview__text {
  margin: 0;
  font-size: var(--text-sm);
  line-height: 1.55;
  color: var(--color-text-primary);
  overflow-wrap: break-word; word-break: normal;
}

.rule-section {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-3);
}

.rule-section + .rule-section,
.rule-advanced {
  padding-top: var(--space-4);
  border-top: 1px solid var(--color-border-subtle);
}

.rule-section__head h4 {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.rule-section__head p {
  margin: var(--space-1) 0 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.template-undo {
  display: inline-flex;
  gap: var(--space-1);
  align-items: center;
  cursor: pointer;
  border: 0;
  background: transparent;
  color: var(--color-primary);
  font: inherit;
  font-size: var(--text-xs);
  padding: var(--space-1);
}
.template-undo:hover { text-decoration: underline; }
.rule-template-pills {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.template-pill {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  padding: var(--space-1-5) var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-full);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.template-pill:hover {
  border-color: var(--color-primary);
  color: var(--color-primary);
}

.template-pill--active {
  background: var(--color-primary-subtle);
  border-color: var(--color-primary);
  color: var(--color-primary);
}

.rule-grid-2 :deep(.base-select) { width: 100%; }
.rule-grid-2 {
  display: grid;
  align-items: start;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
}

.rule-grid-3 {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-3);
}

.condition-panel {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-3);
  padding: var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
}

.condition-metric-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.condition-label {
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
}

.condition-auto-note,
.scope-hint {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  line-height: 1.5;
}

.preset-input-group {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  min-width: 0;
  gap: var(--space-2);
}

.quick-chips {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}

.quick-chip {
  padding: var(--space-1) var(--space-2-5);
  border: 1px solid var(--color-border-control);
  border-radius: var(--radius-full);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  cursor: pointer;
  transition: all var(--duration-fast) var(--ease-default);
}

.quick-chip:hover {
  border-color: var(--color-primary);
  color: var(--color-primary);
}

.quick-chip--active {
  background: var(--color-primary-subtle);
  border-color: var(--color-primary);
  color: var(--color-primary);
  font-weight: var(--font-medium);
}

.channel-picker {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-2);
}

.channel-option {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  padding: var(--space-2-5) var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  cursor: pointer;
  min-width: 0;
  transition: border-color var(--duration-fast) var(--ease-default), background-color var(--duration-fast) var(--ease-default);
}

.channel-option--selected {
  border-color: var(--color-primary);
  background: var(--color-primary-subtle);
}

.channel-option__icon {
  display: inline-flex;
  font-size: 1.0625rem;
  color: var(--color-text-secondary);
  flex-shrink: 0;
}

/* Still selectable, so only the icon recedes and the text keeps its contrast. */
.channel-option--disabled .channel-option__icon {
  color: var(--color-text-muted);
}

.channel-option__info {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  min-width: 0;
}

.channel-option__info strong {
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.channel-option__info span {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.channel-option__badge {
  margin-inline-start: auto;
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
  padding: 1px 6px;
  border: 1px solid var(--color-warning-border);
  border-radius: var(--radius-xs);
  background: var(--color-warning-soft);
  color: var(--color-warning-text);
  flex-shrink: 0;
}

.rule-advanced__summary {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  cursor: pointer;
  list-style: none;
}

.rule-advanced__summary::-webkit-details-marker {
  display: none;
}

.rule-advanced__meta {
  font-size: var(--text-xs);
  font-weight: var(--font-normal);
  color: var(--color-text-tertiary);
  font-variant-numeric: tabular-nums;
}

.rule-advanced__body {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  min-width: 0;
  gap: var(--space-4);
  margin-top: var(--space-3-5);
}

.quiet-hours-block {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  min-width: 0;
  gap: var(--space-3);
}

.quiet-hours-fields {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  min-width: 0;
  gap: var(--space-3);
  padding: var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
}

.time-input {
  width: 100%;
  box-sizing: border-box;
  min-height: var(--control-height-md);
  padding: 0 var(--space-3);
  border: 1px solid var(--color-border-control);
  border-radius: var(--radius-control);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font-family: var(--font-mono);
  font-size: var(--text-sm);
}

.quiet-days {
  display: grid;
  gap: var(--space-1-5);
}

.quiet-days__label {
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.rule-section__actions {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  flex-wrap: wrap;
}
.rule-review {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  margin-inline-end: auto;
  padding: var(--space-1) 0;
  font: inherit;
  font-size: var(--text-xs);
  border: 0;
  color: var(--color-primary);
  background: transparent;
  cursor: pointer;
  text-align: start;
}
.rule-review:hover { text-decoration: underline; }
.rule-review--warning { color: var(--color-warning-text); }
.rule-review > span { flex-shrink: 0; }
.rule-drawer-footer {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: var(--space-2);
  width: 100%;
}

@media (pointer: coarse) {
  .quick-chip, .template-pill, .template-undo { min-height: 2.25rem; }
}
@media (max-width: 540px) {
  .rule-drawer-footer { flex-wrap: wrap; gap: var(--space-1); }
  .rule-review { flex-basis: 100%; min-height: 2rem; }
}
@media (max-width: 640px) {
  .rule-grid-2,
  .rule-grid-3,
  .channel-picker {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
