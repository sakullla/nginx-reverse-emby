<template>
  <form class="egress-form" @submit.prevent="handleSubmit">
    <FieldError v-if="error" block>{{ error }}</FieldError>

    <div class="form-grid">
      <div class="form-group">
        <label class="form-label form-label--required">{{ t('infra.egressForm.nameLabel') }}</label>
        <input v-model="form.name" name="name" class="input" :placeholder="t('infra.egressForm.namePlaceholder')">
      </div>

      <div class="form-group">
        <label class="form-label form-label--required">{{ t('infra.egressForm.typeLabel') }}</label>
        <BaseSelect
          v-model="form.type"
          name="type"
          :aria-label="t('infra.egressForm.typeLabel')"
          class="egress-form__select"
          :options="profileTypeOptions"
          @update:model-value="error = ''"
        />
      </div>
    </div>

    <div v-if="usesProxyURL" class="form-group">
      <label class="form-label form-label--required">{{ t('infra.egressForm.proxyUrlLabel') }}</label>
      <input
        v-model="form.proxy_url"
        name="proxy_url"
        class="input input--mono"
        :placeholder="form.type === 'http' ? 'http://127.0.0.1:8080' : 'socks5://127.0.0.1:1080'"
        autocomplete="off"
        @input="error = ''"
      >
    </div>

    <label class="toggle-row">
      <input v-model="form.enabled" name="enabled" type="checkbox" class="toggle__input">
      <span class="toggle__slider"></span>
      <span class="toggle__label">{{ t('infra.egressForm.enabledLabel') }}</span>
    </label>

    <div class="form-group">
      <label class="form-label">{{ t('infra.egressForm.descriptionLabel') }}</label>
      <textarea
        v-model="form.description"
        name="description"
        class="textarea textarea--short"
        :placeholder="t('infra.egressForm.descriptionPlaceholder')"
      ></textarea>
    </div>

    <div class="form-actions">
      <BaseButton type="button" variant="secondary" :disabled="isLoading" @click="emit('cancel')">
        {{ t('infra.common.cancel') }}
      </BaseButton>
      <BaseButton type="submit" variant="primary" :disabled="isLoading" :loading="isLoading">
        {{ initialData ? t('infra.common.save') : t('infra.common.create') }}
      </BaseButton>
    </div>
  </form>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import BaseButton from '../base/BaseButton.vue'
import BaseSelect from '../base/BaseSelect.vue'
import FieldError from '../base/FieldError.vue'
import { useI18n } from '../../i18n'

const props = defineProps({
  initialData: { type: Object, default: null },
  isLoading: { type: Boolean, default: false }
})

const emit = defineEmits(['submit', 'cancel'])
const { t } = useI18n()

const profileTypeOptions = computed(() => [
  { value: 'direct', label: t('infra.egressForm.typeDirect') },
  { value: 'socks', label: t('infra.egressForm.typeSocks') },
  { value: 'http', label: t('infra.egressForm.typeHttp') }
])

const error = ref('')
const form = ref(createFormState(props.initialData))
const usesProxyURL = computed(() => form.value.type === 'socks' || form.value.type === 'http')

watch(() => props.initialData, (value) => {
  form.value = createFormState(value)
  error.value = ''
}, { immediate: true })

function createFormState(initialData) {
  return {
    name: initialData?.name || '',
    type: initialData?.type || 'direct',
    proxy_url: initialData?.proxy_url || '',
    enabled: initialData?.enabled !== false,
    description: initialData?.description || ''
  }
}

function validate() {
  error.value = ''
  if (!form.value.name.trim()) {
    error.value = t('infra.egressForm.nameRequired')
    return false
  }
  if (usesProxyURL.value) {
    const proxyURL = form.value.proxy_url.trim()
    if (!proxyURL) {
      error.value = t('infra.egressForm.proxyUrlRequired')
      return false
    }
  }
  return true
}

function handleSubmit() {
  if (!validate()) return

  const payload = {
    name: form.value.name.trim(),
    type: form.value.type,
    proxy_url: '',
    enabled: form.value.enabled,
    description: form.value.description.trim()
  }

  if (usesProxyURL.value) {
    payload.proxy_url = form.value.proxy_url.trim()
  }

  emit('submit', payload)
}
</script>

<style scoped>
.egress-form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.egress-form__select {
  width: 100%;
}

.form-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
}

.form-group {
  display: flex;
  flex-direction: column;
  gap: var(--space-1-5);
}

.form-label {
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
}

.form-label--required::after {
  content: ' *';
  color: var(--color-danger);
}

.input,
.textarea {
  width: 100%;
  min-width: 0;
  box-sizing: border-box;
  padding: var(--space-2) var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-control);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-family: inherit;
}

.input {
  height: var(--control-height-md);
}

.input--mono {
  font-family: var(--font-mono);
}

.textarea {
  min-height: 86px;
  resize: vertical;
}

.textarea--short {
  min-height: 64px;
}

.input:focus,
.textarea:focus {
  outline: none;
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.toggle-row {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  cursor: pointer;
}

.toggle__input {
  position: absolute;
  opacity: 0;
  width: 0;
  height: 0;
}

.toggle__slider {
  position: relative;
  width: 40px;
  height: 22px;
  background: var(--color-border-strong);
  border-radius: var(--radius-full);
  transition: background var(--duration-fast) var(--ease-default);
  flex-shrink: 0;
}

.toggle__slider::after {
  content: '';
  position: absolute;
  top: 2px;
  left: 2px;
  width: 18px;
  height: 18px;
  background: var(--color-on-primary);
  border-radius: var(--radius-full);
  transition: transform var(--duration-fast) var(--ease-default);
  box-shadow: var(--shadow-xs);
}

.toggle__input:checked + .toggle__slider {
  background: var(--color-primary);
}

.toggle__input:checked + .toggle__slider::after {
  transform: translateX(18px);
}

.toggle__input:focus-visible + .toggle__slider {
  box-shadow: var(--shadow-focus);
}

.toggle__label {
  font-size: var(--text-sm);
  color: var(--color-text-primary);
}

.form-actions {
  display: flex;
  justify-content: flex-end;
  gap: var(--space-2);
}

@media (max-width: 640px) {
  .form-grid {
    grid-template-columns: 1fr;
  }
}
</style>
