<script setup>
import { computed, useId } from 'vue'
import { useI18n } from '../../i18n'
import { buildFrontendURL, hasPrivateURLParts } from '../../utils/frontendURL'
import { sanitizePluginText } from '../../api/pluginSecurity'
import FieldError from '../base/FieldError.vue'

const props = defineProps({
  modelValue: { type: String, default: '' },
  https: Boolean,
  disabled: Boolean,
  error: { type: String, default: '' },
  testPrefix: { type: String, required: true }
})
const emit = defineEmits(['update:modelValue', 'update:https', 'blur'])
const { t } = useI18n()
const inputId = 'plugin-entry-' + useId()
const hintId = inputId + '-hint'
const errorId = inputId + '-error'
const preview = computed(() => sanitizePluginText(buildFrontendURL(props.modelValue, props.https)))

function setAddress(value) {
  const scheme = value.trim().match(/^(https?):\/\//i)
  if (scheme) emit('update:https', scheme[1].toLowerCase() === 'https')
  emit('update:modelValue', value)
}

function toggleHTTPS(https) {
  emit('update:https', https)
  // Keep an explicitly typed scheme and the published address in sync.
  if (/^https?:\/\//i.test(props.modelValue.trim())) {
    emit('update:modelValue', props.modelValue.trim().replace(/^https?:/i, https ? 'https:' : 'http:'))
  }
}
</script>

<template>
  <div class="plugin-entry">
    <div class="plugin-entry__head">
      <label :for="inputId">{{ t('plugins.deploy.entryLegend') }}</label>
      <label class="plugin-entry__protocol">
        <input
          type="checkbox"
          :data-test="testPrefix + '-https'"
          :checked="https"
          :disabled="disabled"
          @change="toggleHTTPS($event.target.checked)"
        >
        {{ t('plugins.deploy.useHttps') }}
      </label>
    </div>
    <input
      :id="inputId"
      :value="modelValue"
      class="plugin-entry__address"
      type="text"
      inputmode="url"
      autocomplete="off"
      autocapitalize="off"
      spellcheck="false"
      :data-test="testPrefix + '-domain'"
      :placeholder="t('plugins.deploy.hostPlaceholder')"
      :aria-invalid="error ? 'true' : undefined"
      :aria-describedby="error ? errorId + ' ' + hintId : hintId"
      :disabled="disabled"
      @input="setAddress($event.target.value)"
      @blur="emit('blur')"
    >
    <FieldError v-if="error" :id="errorId" :data-test="testPrefix + '-host-error'">{{ hasPrivateURLParts(modelValue) ? t('plugins.deploy.unsafeAddress') : error }}</FieldError>
    <div :id="hintId" class="plugin-entry__hint">
      <div v-if="preview" class="plugin-entry__preview" data-test="plugin-entry-preview">
        <span :class="https ? 'i-ph-lock-key' : 'i-ph-lock-key-open'" aria-hidden="true" />
        <code dir="ltr">{{ preview }}</code>
      </div>
      <span v-else>{{ t('plugins.deploy.entryExample') }}</span>
      <span>{{ t(https ? 'plugins.deploy.entryHint' : 'plugins.deploy.httpHint') }}</span>
    </div>
  </div>
</template>

<style scoped>
.plugin-entry {
  display: grid;
  gap: var(--space-1-5);
  min-width: 0;
  font-size: var(--text-sm);
}

.plugin-entry__head,
.plugin-entry__protocol,
.plugin-entry__preview {
  display: flex;
  align-items: center;
  gap: var(--space-2);
}

.plugin-entry__head { flex-wrap: wrap; justify-content: space-between; font-weight: var(--font-semibold); }
.plugin-entry__protocol { min-height: 2rem; cursor: pointer; color: var(--color-text-secondary); font-weight: var(--font-medium); }
.plugin-entry__protocol input { accent-color: var(--color-primary); width: 1rem; height: 1rem; margin: 0; }

.plugin-entry__address {
  min-width: 0;
  width: 100%;
  min-height: 2.625rem;
  box-sizing: border-box;
  padding: var(--space-2-5) var(--space-3);
  border: 1px solid var(--color-border-control);
  border-radius: var(--radius-control);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font: inherit;
}

.plugin-entry__address:focus-visible { outline: none; border-color: var(--color-primary); box-shadow: var(--shadow-focus); }
.plugin-entry__address[aria-invalid="true"] { border-color: var(--color-danger); }
.plugin-entry__hint {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-1);
  min-width: 0;
  font-size: var(--text-xs);
  line-height: 1.6;
  color: var(--color-text-secondary);
  overflow-wrap: break-word; word-break: normal;
}

.plugin-entry__preview {
  min-width: 0;
  padding: var(--space-2) var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  color: var(--color-text-primary);
}
.plugin-entry__preview > span { flex: none; font-size: 1rem; color: var(--color-primary); }
.plugin-entry__preview code { min-width: 0; font: inherit; font-family: var(--font-mono); white-space: pre-wrap; }
</style>
