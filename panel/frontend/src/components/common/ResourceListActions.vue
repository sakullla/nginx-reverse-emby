<template>
  <BaseButton
    v-if="canBulk"
    :variant="bulkMode ? 'secondary' : 'ghost'"
    class="list-actions__bulk"
    :aria-label="bulkLabel"
    :aria-pressed="bulkMode"
    :title="bulkMode ? bulkLabel : t('infra.common.bulkTitle')"
    :data-testid="prefix + '-bulk-toggle'"
    :disabled="busy"
    @click="$emit('toggle-bulk')"
  >
    <span :class="bulkMode ? 'i-ph-x' : 'i-ph-checks'" aria-hidden="true"></span>
    <span class="btn-text">{{ bulkLabel }}</span>
  </BaseButton>
  <BaseButton
    v-if="canCreate && !bulkMode"
    variant="primary"
    class="list-actions__create"
    :title="createLabel"
    :aria-label="createLabel"
    :data-testid="prefix + '-create'"
    @click="$emit('create')"
  >
    <span class="i-ph-plus-bold" aria-hidden="true"></span>
    <span class="btn-text">{{ createLabel }}</span>
  </BaseButton>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../i18n'
import BaseButton from '../base/BaseButton.vue'

const props = defineProps({
  prefix: { type: String, required: true },
  createLabel: { type: String, required: true },
  canCreate: { type: Boolean, default: true },
  canBulk: { type: Boolean, default: false },
  bulkMode: { type: Boolean, default: false },
  busy: { type: Boolean, default: false }
})
defineEmits(['create', 'toggle-bulk'])
const { t } = useI18n()
const bulkLabel = computed(() => t(props.bulkMode ? 'infra.common.exitBulk' : 'infra.common.bulk'))
</script>

<style scoped>
.list-actions__create { white-space: nowrap; }

.list-actions__bulk[aria-pressed="false"] {
  color: var(--color-text-secondary);
}

.list-actions__bulk[aria-pressed="false"]:hover:not(:disabled) {
  color: var(--color-text-primary);
}

@media (max-width: 640px) {
  .list-actions__bulk[aria-pressed="false"] {
    width: var(--control-height-md);
    padding-inline: 0;
  }
  .list-actions__bulk[aria-pressed="false"] .btn-text { display: none; }
}

@media (max-width: 520px) {
  :lang(en) .list-actions__create {
    width: var(--control-height-md);
    padding-inline: 0;
  }
  :lang(en) .list-actions__create .btn-text { display: none; }
}

@media (max-width: 359px) {
  .list-actions__create {
    width: var(--control-height-md);
    padding-inline: 0;
  }
  .list-actions__create .btn-text { display: none; }
}
</style>
