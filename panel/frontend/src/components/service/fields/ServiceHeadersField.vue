<template>
  <div class="svc-field-stack" data-testid="service-headers-field">
    <ServiceField
      v-slot="{ describedBy }"
      :label="t('serviceFields.headers.requestTitle')"
      :description="t('serviceFields.headers.requestDesc')"
      :error="errors['options.custom_headers']"
    >
      <div class="svc-list-rows" role="group" :aria-label="t('serviceFields.headers.requestTitle')" :aria-describedby="describedBy">
        <div
          v-for="(header, index) in draft.custom_headers"
          :key="`req-header-${index}`"
          class="svc-kv-row"
        >
          <BaseInput
            v-model="header.name"
            mono
            :placeholder="t('serviceFields.headers.namePlaceholder')"
            :data-testid="`custom-header-name-${index}`"
          />
          <BaseInput
            v-model="header.value"
            mono
            :placeholder="t('serviceFields.headers.valuePlaceholder')"
            :data-testid="`custom-header-value-${index}`"
          />
          <BaseButton variant="danger-soft" size="sm" @click="removeRequestHeader(index)">
            {{ t('serviceFields.common.remove') }}
          </BaseButton>
        </div>
        <p v-if="!draft.custom_headers.length" class="svc-empty-hint">
          {{ t('serviceFields.headers.emptyRequest') }}
        </p>
        <div>
          <BaseButton variant="secondary" size="sm" data-testid="add-request-header" @click="addRequestHeader">
            + {{ t('serviceFields.headers.addRequestHeader') }}
          </BaseButton>
        </div>
      </div>
    </ServiceField>

    <ServiceField
      v-slot="{ describedBy }"
      :label="t('serviceFields.headers.responseTitle')"
      :description="t('serviceFields.headers.responseDesc')"
      :error="errors['options.response_headers']"
    >
      <div class="svc-list-rows" role="group" :aria-label="t('serviceFields.headers.responseTitle')" :aria-describedby="describedBy">
        <div
          v-for="(header, index) in draft.response_headers"
          :key="`res-header-${index}`"
          class="svc-resp-row"
        >
          <BaseSelect
            v-model="header.operation"
            :options="operationOptions"
            :aria-label="t('serviceFields.headers.responseTitle')"
            :data-testid="`response-header-op-${index}`"
          />
          <BaseInput
            v-model="header.name"
            mono
            :placeholder="t('serviceFields.headers.namePlaceholder')"
            :data-testid="`response-header-name-${index}`"
          />
          <BaseInput
            v-model="header.value"
            mono
            :disabled="header.operation === 'delete'"
            :placeholder="header.operation === 'delete'
              ? t('serviceFields.headers.deleteNoValue')
              : t('serviceFields.headers.valuePlaceholder')"
            :data-testid="`response-header-value-${index}`"
          />
          <BaseButton variant="danger-soft" size="sm" @click="removeResponseHeader(index)">
            {{ t('serviceFields.common.remove') }}
          </BaseButton>
        </div>
        <p v-if="!draft.response_headers.length" class="svc-empty-hint">
          {{ t('serviceFields.headers.emptyResponse') }}
        </p>
        <div>
          <BaseButton variant="secondary" size="sm" data-testid="add-response-header" @click="addResponseHeader">
            + {{ t('serviceFields.headers.addResponseHeader') }}
          </BaseButton>
        </div>
      </div>
    </ServiceField>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { BaseButton, BaseInput, BaseSelect } from '../../base'
import ServiceField from './ServiceField.vue'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  errors: { type: Object, default: () => ({}) }
})

const { t } = useI18n()

const operationOptions = computed(() => [
  { value: 'set', label: t('serviceFields.headers.opSet') },
  { value: 'add', label: t('serviceFields.headers.opAdd') },
  { value: 'delete', label: t('serviceFields.headers.opDelete') }
])

function addRequestHeader() {
  props.draft.custom_headers.push({ name: '', value: '' })
}

function removeRequestHeader(index) {
  props.draft.custom_headers.splice(index, 1)
}

function addResponseHeader() {
  props.draft.response_headers.push({ operation: 'set', name: '', value: '' })
}

function removeResponseHeader(index) {
  props.draft.response_headers.splice(index, 1)
}
</script>

<style scoped>
.svc-field-stack {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.svc-list-rows {
  display: grid;
  gap: var(--space-2);
  min-width: 0;
}

.svc-kv-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) auto;
  gap: var(--space-2);
  align-items: center;
  min-width: 0;
}

.svc-resp-row {
  display: grid;
  grid-template-columns: 7.5rem minmax(0, 1fr) minmax(0, 1fr) auto;
  gap: var(--space-2);
  align-items: center;
  min-width: 0;
}

.svc-empty-hint {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

@media (max-width: 720px) {
  .svc-kv-row,
  .svc-resp-row {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
