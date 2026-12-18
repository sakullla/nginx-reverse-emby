<template>
  <div class="svc-field-stack" data-testid="service-backends-field">
    <template v-if="draft.kind === 'web'">
      <BaseField
        v-if="showModeSwitch"
        :label="t('serviceFields.backends.modeLabel')"
        :learn-more-href="SERVICE_DOC_LINKS.web"
      >
        <BaseSegmented
          v-model="draft.web_backend_mode"
          :options="webModeOptions"
          :aria-label="t('serviceFields.backends.modeLabel')"
          data-testid="web-backend-mode"
        />
      </BaseField>

      <BaseField
        v-if="showList && draft.web_backend_mode !== 'plugin_provider'"
        :label="t('serviceFields.backends.titleWeb')"
        :description="t('serviceFields.backends.descWeb')"
        :error="backendsError"
        :learn-more-href="SERVICE_DOC_LINKS.web"
        required
      >
        <div class="svc-list-rows">
          <div
            v-for="(backend, index) in draft.web_backends"
            :key="`web-backend-${index}`"
            class="svc-list-row"
          >
            <BaseInput
              v-model="backend.url"
              class="svc-list-row__grow"
              input-type="url"
              mono
              :placeholder="t('serviceFields.backends.urlPlaceholder')"
              :invalid="Boolean(fieldError(`backends[${index}].url`) || backendsError)"
              :data-testid="`web-backend-url-${index}`"
            />
            <div v-if="allowMultiple" class="svc-list-row__actions">
              <BaseButton
                v-if="draft.web_backends.length > 1 && index > 0"
                variant="ghost"
                size="sm"
                :aria-label="t('serviceFields.common.moveUp')"
                @click="moveWebBackend(index, -1)"
              >↑</BaseButton>
              <BaseButton
                v-if="draft.web_backends.length > 1 && index < draft.web_backends.length - 1"
                variant="ghost"
                size="sm"
                :aria-label="t('serviceFields.common.moveDown')"
                @click="moveWebBackend(index, 1)"
              >↓</BaseButton>
              <BaseButton
                v-if="draft.web_backends.length > 1"
                variant="danger-soft"
                size="sm"
                @click="removeWebBackend(index)"
              >{{ t('serviceFields.common.remove') }}</BaseButton>
            </div>
            <FieldError v-if="fieldError(`backends[${index}].url`)">{{ fieldError(`backends[${index}].url`) }}</FieldError>
          </div>

          <div v-if="allowMultiple" class="svc-list-footer">
            <BaseButton variant="secondary" size="sm" data-testid="add-web-backend" @click="addWebBackend">
              + {{ t('serviceFields.backends.addBackend') }}
            </BaseButton>
          </div>
        </div>
      </BaseField>

      <div v-else-if="showList" class="svc-grid-2" data-testid="web-plugin-provider-fields">
        <BaseField
          :label="t('serviceFields.backends.pluginInstanceLabel')"
          :error="backendsError"
          required
        >
          <BaseInput
            v-model="draft.plugin_provider.instance_id"
            mono
            :placeholder="t('serviceFields.backends.pluginInstancePlaceholder')"
            data-testid="plugin-provider-instance-id"
          />
        </BaseField>
        <BaseField :label="t('serviceFields.backends.pluginProviderIdLabel')" required>
          <BaseInput
            v-model="draft.plugin_provider.provider_id"
            mono
            :placeholder="t('serviceFields.backends.pluginProviderIdPlaceholder')"
            data-testid="plugin-provider-id"
          />
        </BaseField>
      </div>
    </template>

    <template v-else-if="showList">
      <BaseField
        :label="t('serviceFields.backends.titlePort')"
        :description="t('serviceFields.backends.descPort')"
        :error="backendsError"
        :learn-more-href="SERVICE_DOC_LINKS.port"
        required
      >
        <div class="svc-list-rows">
          <div
            v-for="(backend, index) in draft.port_backends"
            :key="`port-backend-${index}`"
            class="svc-port-backend-row"
          >
            <BaseInput
              v-model="backend.host"
              class="svc-port-backend-row__host"
              mono
              :placeholder="t('serviceFields.backends.hostPlaceholder')"
              :invalid="Boolean(fieldError(`backends[${index}].host`) || backendsError)"
              :data-testid="`port-backend-host-${index}`"
            />
            <BaseInput
              v-model="backend.port"
              class="svc-port-backend-row__port"
              input-type="number"
              inputmode="numeric"
              mono
              :placeholder="t('serviceFields.backends.portPlaceholder')"
              :invalid="Boolean(fieldError(`backends[${index}].port`) || backendsError)"
              :data-testid="`port-backend-port-${index}`"
            />
            <BaseButton
              v-if="allowMultiple && draft.port_backends.length > 1"
              variant="danger-soft"
              size="sm"
              @click="removePortBackend(index)"
            >{{ t('serviceFields.common.remove') }}</BaseButton>
            <FieldError v-if="fieldError(`backends[${index}].host`) || fieldError(`backends[${index}].port`)" class="svc-span-all">
              {{ fieldError(`backends[${index}].host`) || fieldError(`backends[${index}].port`) }}
            </FieldError>
          </div>

          <div v-if="allowMultiple" class="svc-list-footer">
            <BaseButton variant="secondary" size="sm" data-testid="add-port-backend" @click="addPortBackend">
              + {{ t('serviceFields.backends.addBackend') }}
            </BaseButton>
          </div>
        </div>
      </BaseField>
    </template>

    <BaseField
      v-if="showLoadBalancing"
      :label="t('serviceFields.backends.lbLabel')"
      :description="t('serviceFields.backends.lbDesc')"
    >
      <BaseSelect
        v-model="draft.load_balancing_strategy"
        :options="lbOptions"
        :aria-label="t('serviceFields.backends.lbLabel')"
        name="load-balancing-strategy"
        data-testid="load-balancing-select"
      />
    </BaseField>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { BaseButton, BaseField, BaseInput, BaseSegmented, BaseSelect, FieldError } from '../../base'
import { SERVICE_DOC_LINKS } from '../../../constants/docLinks'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  errors: { type: Object, default: () => ({}) },
  allowMultiple: { type: Boolean, default: true },
  showModeSwitch: { type: Boolean, default: false },
  showLoadBalancing: { type: Boolean, default: false },
  // false renders only the mode switch / load balancing (the list lives elsewhere).
  showList: { type: Boolean, default: true }
})

const { t } = useI18n()

function fieldError(key) {
  return props.errors?.[key] || ''
}

const backendsError = computed(() => fieldError('backends'))

const webModeOptions = computed(() => [
  { value: 'url', label: t('serviceFields.backends.modeUrl') },
  { value: 'plugin_provider', label: t('serviceFields.backends.modePluginProvider') }
])

const lbOptions = computed(() => [
  { value: 'adaptive', label: t('serviceFields.backends.lbAdaptive') },
  { value: 'round_robin', label: t('serviceFields.backends.lbRoundRobin') },
  { value: 'random', label: t('serviceFields.backends.lbRandom') }
])

function addWebBackend() {
  props.draft.web_backends.push({ url: '' })
}

function removeWebBackend(index) {
  if (props.draft.web_backends.length <= 1) return
  props.draft.web_backends.splice(index, 1)
}

function moveWebBackend(index, delta) {
  const next = index + delta
  if (next < 0 || next >= props.draft.web_backends.length) return
  const [item] = props.draft.web_backends.splice(index, 1)
  props.draft.web_backends.splice(next, 0, item)
}

function addPortBackend() {
  props.draft.port_backends.push({ host: '', port: '' })
}

function removePortBackend(index) {
  if (props.draft.port_backends.length <= 1) return
  props.draft.port_backends.splice(index, 1)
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
  gap: var(--space-2-5);
  min-width: 0;
}

.svc-list-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.svc-list-row__grow {
  flex: 1 1 14rem;
  min-width: 0;
}

.svc-list-row__actions {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  flex-shrink: 0;
}

.svc-port-backend-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(5.5rem, 8rem) auto;
  align-items: start;
  gap: var(--space-2);
  min-width: 0;
}

.svc-span-all {
  grid-column: 1 / -1;
}

.svc-grid-2 {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
  min-width: 0;
}

.svc-list-footer {
  display: flex;
  justify-content: flex-start;
}

@media (max-width: 640px) {
  .svc-grid-2,
  .svc-port-backend-row {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
