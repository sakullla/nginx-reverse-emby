<template>
  <BaseField :label="t(usingPicker ? 'settings.alerts.telegram.recipient' : 'settings.alerts.chatIdLabel')" :error="error" required>
    <template #label-extra>
      <button
        v-if="chats.length"
        type="button"
        class="chat-action"
        data-testid="alert-chat-mode"
        @click="manual = !manual"
      >
        {{ t(usingPicker ? 'settings.alerts.telegram.enterChat' : 'settings.alerts.telegram.pickChat') }}
      </button>
      <button v-else-if="failed" type="button" class="chat-action" data-testid="alert-chat-retry" @click="reload++">
        {{ t('settings.alerts.telegram.retryChats') }}
      </button>
    </template>
    <template #default="{ id, invalid, describedBy }">
      <BaseSelect
        v-if="usingPicker"
        :id="id"
        :model-value="modelValue"
        :options="options"
        :invalid="invalid"
        :aria-describedby="describedBy"
        :placeholder="t('settings.alerts.telegram.pickChat')"
        data-testid="alert-chat-picker"
        @update:model-value="$emit('update:modelValue', $event)"
      />
      <BaseInput
        v-else
        :id="id"
        :model-value="modelValue"
        :invalid="invalid"
        :aria-describedby="describedBy"
        required
        mono
        placeholder="-1001234567890"
        data-testid="telegram-chat-id-input"
        @update:model-value="enterChat"
      />
    </template>
  </BaseField>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { fetchTelegramBindings } from '../../api/telegram'
import { useI18n } from '../../i18n'
import { BaseField, BaseInput, BaseSelect } from '../base'

const props = defineProps({
  bot: { type: Object, default: null },
  modelValue: { type: [String, Number], default: '' },
  error: { type: String, default: '' }
})
const emit = defineEmits(['update:modelValue'])

const { t } = useI18n()
const reload = ref(0)
const failed = ref(false)
const chats = ref([])
const manual = ref(false)
const usingPicker = computed(() => chats.value.length > 0 && !manual.value)
const options = computed(() => {
  const current = String(props.modelValue || '')
  if (!current || chats.value.some(chat => chat.value === current)) return chats.value
  return [{ value: current, label: current }, ...chats.value]
})

function enterChat(value) {
  manual.value = true
  emit('update:modelValue', value)
}

// Never choose a recipient implicitly. Standalone bots and unbound chats
// continue to use the same manual Chat ID field.
watch([() => props.bot?.id, () => props.bot?.binding_count, reload], async ([id, count], [previous], onCleanup) => {
  if (id !== previous) manual.value = false
  chats.value = []
  failed.value = false
  if (!id || !count) return
  let current = true
  onCleanup(() => { current = false })
  try {
    const bindings = await fetchTelegramBindings(id)
    if (!current) return
    chats.value = bindings
      .filter(item => item.enabled && item.chat_id && item.bot_id === id)
      .map(item => ({
        value: String(item.chat_id),
        label: [item.chat_title, item.chat_id].filter(Boolean).join(' · ')
      }))
  } catch {
    if (current) failed.value = true
  }
}, { immediate: true })
</script>

<style scoped>
.chat-action {
  margin-inline-start: auto;
  padding: 0;
  min-height: 0;
  color: var(--color-primary);
  font: inherit;
  font-size: var(--text-xs);
  background: transparent;
  border: 0;
  cursor: pointer;
}
</style>
