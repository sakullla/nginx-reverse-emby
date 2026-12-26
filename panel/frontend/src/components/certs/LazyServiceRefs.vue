<template>
  <div class="lazy-service-refs" :class="{ 'lazy-service-refs--compact': compact }" @click.stop>
    <button
      type="button"
      class="lazy-service-refs__toggle"
      :aria-expanded="open ? 'true' : 'false'"
      data-testid="lazy-service-refs-toggle"
      @click="open = !open"
    >
      <span class="i-ph-link-simple" aria-hidden="true"></span>
      <span>{{ open ? t('infra.common.hideReferences') : (label || t('infra.common.showReferences')) }}</span>
    </button>
    <LazyServiceRefsBody
      v-if="open"
      :relay-listener-id="relayListenerId"
      :egress-profile-id="egressProfileId"
      :max-visible="maxVisible"
    />
  </div>
</template>

<script setup>
// Services that use one Relay listener or egress profile, loaded only when
// the user asks (one filtered GET /services page in LazyServiceRefsBody)
// instead of loading every service for the whole list.
import { ref } from 'vue'
import LazyServiceRefsBody from './LazyServiceRefsBody.vue'
import { useI18n } from '../../i18n'

defineProps({
  relayListenerId: { type: [Number, String], default: null },
  egressProfileId: { type: [Number, String], default: null },
  label: { type: String, default: '' },
  maxVisible: { type: Number, default: 3 },
  compact: { type: Boolean, default: false }
})

const { t } = useI18n()
const open = ref(false)
</script>

<style scoped>
.lazy-service-refs {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-2);
  min-width: 0;
}

.lazy-service-refs__toggle,
.lazy-service-refs__retry {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  min-height: 1.5rem;
  text-align: start;
  padding: 0;
  border: 0;
  background: none;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  cursor: pointer;
}

.lazy-service-refs__toggle > [aria-hidden] { flex-shrink: 0; }

.lazy-service-refs__toggle:hover,
.lazy-service-refs__retry:hover {
  color: var(--color-primary);
}

.lazy-service-refs__toggle:focus-visible,
.lazy-service-refs__retry:focus-visible {
  outline: 2px solid var(--color-primary);
  outline-offset: 2px;
  border-radius: var(--radius-sm);
}

.lazy-service-refs__body {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-2);
  min-width: 0;
}

.lazy-service-refs__muted {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.lazy-service-refs__error {
  display: inline-flex;
  gap: var(--space-2);
  color: var(--color-danger);
  font-size: var(--text-xs);
}

.lazy-service-refs__retry {
  color: var(--color-primary);
}
</style>
