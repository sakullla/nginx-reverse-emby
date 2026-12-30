<template>
  <div class="lazy-service-refs" :class="{ 'lazy-service-refs--compact': compact }" @click.stop>
    <button
      type="button"
      class="lazy-service-refs__toggle"
      :aria-expanded="open ? 'true' : 'false'"
      data-testid="lazy-service-refs-toggle"
      @click="open = !open"
    >
      <span :class="open ? 'i-ph-caret-up' : 'i-ph-link-simple'" aria-hidden="true"></span>
      {{ open ? t('infra.common.hideReferences') : t('infra.common.viewServices') }}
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
  egressProfileId: { type: [Number, String], default: null },
  relayListenerId: { type: [Number, String], default: null },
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

.lazy-service-refs__toggle {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  min-height: 1.875rem;
  padding: 0;
  border: 0;
  background: none;
  color: var(--color-primary);
  font: inherit;
  font-size: var(--text-xs);
  text-align: start;
  cursor: pointer;
}

.lazy-service-refs__toggle > span { font-size: 1rem; flex-shrink: 0; }
.lazy-service-refs__toggle:hover { text-decoration: underline; }

.lazy-service-refs__toggle:focus-visible {
  outline: none;
  border-radius: var(--radius-xs);
  box-shadow: var(--shadow-focus);
}
</style>
