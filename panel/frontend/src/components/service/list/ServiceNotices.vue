<template>
  <div v-if="notices.length" class="svc-notices">
    <div
      v-for="notice in notices"
      :key="notice.id"
      class="svc-notice"
      :class="`svc-notice--${notice.tone}`"
      :data-testid="`${testPrefix}-${notice.id}`"
    >
      <span class="svc-notice__text" :title="notice.reason">{{ notice.reason }}</span>
      <RouterLink
        v-if="notice.to"
        class="svc-notice__action"
        :to="notice.to"
        :data-testid="`${testPrefix}-${notice.id}-action`"
        @click.stop
      >{{ notice.action.label }}</RouterLink>
      <button
        v-else-if="notice.action"
        type="button"
        class="svc-notice__action"
        :disabled="notice.action.key === 'retry' && retrying"
        :data-testid="`${testPrefix}-${notice.id}-action`"
        @click.stop="$emit('action', notice.action.key)"
      >{{ notice.action.key === 'retry' && retrying ? t('serviceCenter.list.retrying') : notice.action.label }}</button>
    </div>
  </div>
</template>

<script setup>
// Problems of one service (list row and card), or what a change is waiting
// for: the reason and, next to it, the step that fixes it. Healthy services
// render nothing.
import { RouterLink } from 'vue-router'
import { useI18n } from '../../../i18n'

defineProps({
  notices: { type: Array, required: true },
  retrying: { type: Boolean, default: false },
  testPrefix: { type: String, default: 'service-row' }
})
defineEmits(['action'])
const { t } = useI18n()
</script>

<style scoped>
.svc-notices { min-width: 0; }

.svc-notice {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
  font-size: var(--text-xs);
  line-height: 1.0625rem;
  min-height: 1.5rem;
}

.svc-notice--danger { color: var(--color-danger-text); }
.svc-notice--warning { color: var(--color-warning-text); }
.svc-notice--info { color: var(--color-text-tertiary); }

.svc-notice__text {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  overflow-wrap: break-word;
  word-break: normal;
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}

.svc-notice__action {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 1.5rem;
  min-height: 1.5rem;
  flex-shrink: 0;
  padding: 0;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: inherit;
  font: inherit;
  font-weight: var(--font-medium);
  text-decoration: underline;
  text-underline-offset: 2px;
  cursor: pointer;
}

.svc-notice__action:hover { text-decoration-thickness: 2px; }
.svc-notice__action:disabled { opacity: 0.6; cursor: wait; }
.svc-notice--info .svc-notice__action { color: var(--color-primary); }

/* The reason comes first: in a narrow route column its action moves below. */
@container svc-list (width > 38rem) {
  .svc-notice { flex-wrap: wrap; column-gap: var(--space-1-5); row-gap: 0; }
  .svc-notice__text { -webkit-line-clamp: 3; }
}

/* One line where the panel can dock, see ServiceListRow. */
@media (min-width: 1200px) and (min-height: 520px) {
  @container svc-list (width > 38rem) {
    .svc-notice { flex-wrap: nowrap; }
    .svc-notice__text { display: block; white-space: nowrap; }
  }
}

@container svc-list (max-width: 38rem) {
  .svc-notice {
    justify-content: space-between;
    gap: var(--space-2);
    min-height: 2.25rem;
  }
  .svc-notice__text { -webkit-line-clamp: unset; }
  .svc-notice__action {
    min-height: 2.25rem;
    padding: 0 var(--space-1-5);
    margin-right: calc(var(--space-1-5) * -1);
  }
}

@media (max-width: 640px) {
  .svc-notice__action {
    min-height: 2.25rem;
    padding: 0 var(--space-1-5);
  }
}

/* A larger touch target without a taller row. */
@media (pointer: coarse) {
  .svc-notice__action { position: relative; }
  .svc-notice__action::after {
    content: '';
    position: absolute;
    inset: -0.125rem;
  }
}
</style>
