<template>
  <div
    class="agent-upgrade-notice"
    role="status"
    :class="{ 'agent-upgrade-notice--compact': compact }"
    :title="detail || (compact ? resolvedMessage : undefined)"
    :data-testid="bannerTestid"
  >
    <span class="agent-upgrade-notice__icon i-ph-arrow-circle-up" aria-hidden="true"></span>
    <span :class="compact ? 'visually-hidden' : 'agent-upgrade-notice__text'">
      {{ resolvedMessage }}
    </span>
    <span
      v-if="detail"
      :id="detailId"
      class="visually-hidden"
      :data-testid="detailTestid"
    >{{ detail }}</span>
    <RouterLink
      v-if="to"
      class="agent-upgrade-notice__action"
      :to="to"
      :aria-describedby="detail ? detailId : undefined"
      :data-testid="actionTestid"
    >
      {{ resolvedActionLabel }}
    </RouterLink>
    <button
      v-else
      type="button"
      class="agent-upgrade-notice__action"
      :aria-describedby="detail ? detailId : undefined"
      :data-testid="actionTestid"
      @click="emit('action')"
    >
      {{ resolvedActionLabel }}
    </button>
    <button
      v-if="dismissible"
      type="button"
      class="agent-upgrade-notice__close"
      :aria-label="resolvedDismissLabel"
      :title="resolvedDismissLabel"
      :data-testid="dismissTestid"
      @click="emit('dismiss')"
    >
      <span class="i-ph-x" aria-hidden="true"></span>
    </button>
  </div>
</template>

<script setup>
import { computed, useId } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from '../../i18n'

// Upgrade notices wrap in narrow columns so the impact remains readable.
// Used on both ServicesListPage (links to /agents?upgrade=1) and AgentsPage
// (opens AgentUpgradeGuideModal directly) so upgrade prompts share one
// consistent visual and interaction grammar across the console.
const props = defineProps({
  count: { type: Number, default: 0 },
  compact: Boolean,
  message: { type: String, default: '' },
  detail: { type: String, default: '' },
  actionLabel: { type: String, default: '' },
  to: { type: [String, Object], default: '' },
  dismissible: { type: Boolean, default: true },
  dismissLabel: { type: String, default: '' },
  bannerTestid: { type: String, default: 'agent-upgrade-notice' },
  actionTestid: { type: String, default: 'agent-upgrade-notice-action' },
  detailTestid: { type: String, default: 'agent-upgrade-notice-detail' },
  dismissTestid: { type: String, default: 'agent-upgrade-notice-dismiss' },
})

const emit = defineEmits(['action', 'dismiss'])

const { t } = useI18n()
const detailId = `agent-upgrade-notice-detail-${useId()}`

const resolvedMessage = computed(() => props.message || t(
  props.count === 1 ? 'agents.upgrade.bannerOne' : 'agents.upgrade.bannerTitle',
  { count: props.count }
))
const resolvedActionLabel = computed(() => props.actionLabel || t('agents.upgrade.openGuide'))
const resolvedDismissLabel = computed(() => props.dismissLabel || t('agents.upgrade.dismissNotice'))
</script>

<style scoped>
.agent-upgrade-notice {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
  min-height: 2.375rem;
  padding: 2px var(--space-1-5) 2px var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-warning-soft);
  color: var(--color-warning-text);
  font-size: var(--text-sm);
}

.agent-upgrade-notice__icon {
  flex-shrink: 0;
  width: 1.125rem;
  height: 1.125rem;
  color: var(--color-warning-text);
}

.agent-upgrade-notice__text {
  flex: 1 1 auto;
  min-width: 0;
  overflow-wrap: anywhere;
  line-height: 1.5;
}

.agent-upgrade-notice__action {
  flex-shrink: 0;
  padding: var(--space-0-5) var(--space-1);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: inherit;
  font: inherit;
  font-weight: var(--font-semibold);
  text-decoration: underline;
  text-decoration-color: color-mix(in srgb, currentColor 35%, transparent);
  text-underline-offset: 3px;
  cursor: pointer;
}

.agent-upgrade-notice__action:hover {
  background: color-mix(in srgb, currentColor 10%, transparent);
}

.agent-upgrade-notice__action:focus-visible,
.agent-upgrade-notice__close:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.agent-upgrade-notice__close {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: 1.75rem;
  height: 1.75rem;
  padding: 0;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: inherit;
  cursor: pointer;
}

.agent-upgrade-notice__close:hover {
  background: color-mix(in srgb, currentColor 12%, transparent);
}

@media (max-width: 640px) {
  .agent-upgrade-notice {
    min-height: 2.25rem;
    padding: var(--space-1-5) var(--space-1) var(--space-1-5) var(--space-2-5);
    gap: var(--space-1-5);
    font-size: var(--text-xs);
  }

  .agent-upgrade-notice__action {
    display: inline-flex;
    align-items: center;
    min-height: 2.25rem;
    max-width: 30%;
    overflow-wrap: anywhere;
    text-align: start;
  }
  .agent-upgrade-notice__close {
    width: 2.25rem;
    height: 2.25rem;
  }
}

.agent-upgrade-notice--compact {
  gap: var(--space-1);
  padding: 0 var(--space-1) 0 var(--space-2);
  font-size: var(--text-xs);
  min-height: 2.25rem;
}

.agent-upgrade-notice--compact .agent-upgrade-notice__action {
  display: inline-flex;
  align-items: center;
  padding-block: 0;
  max-width: none;
  min-height: 2.25rem;
}

.agent-upgrade-notice--compact .agent-upgrade-notice__close {
  width: 2.25rem;
  height: 2.25rem;
}
</style>
