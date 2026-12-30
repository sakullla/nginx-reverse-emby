<template>
  <div class="tg-access">
    <fieldset>
      <legend class="visually-hidden">{{ t('telegramCenter.bindings.roleLabel') }}</legend>
      <div class="tg-roles">
        <label v-for="key in ['readonly', 'operator']" :key="key" :class="{ selected: role === key }">
          <input
            v-model="role"
            :name="radioName"
            :value="key"
            type="radio"
            :data-testid="testPrefix + '-role-' + key"
          />
          {{ t('telegramCenter.bindings.roles.' + key) }}
        </label>
      </div>
      <p>{{ t('telegramCenter.bindings.roles.' + role + 'Desc') }}</p>
    </fieldset>
    <fieldset v-if="group && role === 'operator'">
      <legend>
        {{ t('telegramCenter.bindings.allowedUsersLabel') }}
        <span v-if="validOperators(users)" role="status">{{ t('telegramCenter.bindings.allowedUsersCount', { count: users.length }) }}</span>
      </legend>
      <div v-if="options.length" class="tg-members">
        <label v-for="id in options" :key="id" :class="{ selected: users.includes(id) }">
          <input v-model="users" type="checkbox" :value="id" />
          <span>{{ id === claimant ? t('telegramCenter.bindings.claimant') : '' }} {{ id }}</span>
        </label>
      </div>
      <div class="tg-add">
        <BaseInput
          v-model="input"
          :aria-label="t('telegramCenter.bindings.allowedUsersLabel')"
          :placeholder="t('telegramCenter.bindings.allowedUsersPlaceholder')"
          :data-testid="testPrefix + '-allowed-users'"
          size="sm"
          @keydown.enter.prevent="addUsers"
        />
        <BaseButton type="button" size="sm" variant="secondary" :disabled="!validInput" @click="addUsers">
          {{ t('telegramCenter.bindings.addUsers') }}
        </BaseButton>
      </div>
      <p v-if="input.trim() && !validInput" class="danger" role="alert">{{ t('telegramCenter.bindings.invalidUsers') }}</p>
      <p v-else-if="input.trim()" role="status">{{ t('telegramCenter.bindings.addFirst') }}</p>
      <p v-else-if="!validOperators(users)" class="danger" role="alert">{{ t('telegramCenter.bindings.usersRequired') }}</p>
    </fieldset>
  </div>
</template>

<script setup>
import { computed, ref, useId, watch } from 'vue'
import { BaseButton, BaseInput } from '../base'
import { useI18n } from '../../i18n'
import { parseUserIdList, validOperators } from './telegramModel'

const props = defineProps({
  group: Boolean,
  claimant: { type: String, default: '' },
  testPrefix: { type: String, required: true }
})
const role = defineModel('role', { type: String, required: true })
const users = defineModel('users', { type: Array, required: true })
const pending = defineModel('pending', { type: Boolean, default: false })
const { t } = useI18n()
const radioName = useId()
const input = ref('')
const options = ref([...users.value])
const validInput = computed(() => validOperators(parseUserIdList(input.value)))

watch(input, (value) => { pending.value = Boolean(value.trim()) }, { flush: 'sync' })
watch([role, () => props.group], () => { input.value = '' })

function addUsers() {
  if (!validInput.value) return
  const additions = parseUserIdList(input.value)
  options.value = [...new Set([...options.value, ...additions])]
  users.value = [...new Set([...users.value, ...additions])]
  input.value = ''
}
</script>

<style scoped>
.tg-access, fieldset {
  min-width: 0;
  display: grid;
  gap: var(--space-1);
  border: 0;
  padding: 0;
  margin: 0;
}
.tg-access { gap: var(--space-4); }
.tg-roles { min-width: 0; }
.tg-roles label {
  box-sizing: border-box;
  padding-inline: var(--space-3);
  justify-content: center;
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  border-radius: var(--radius-md);
}
.tg-roles label.selected {
  color: var(--color-primary);
  border-color: var(--color-primary);
  background: var(--color-primary-subtle);
}
.tg-roles label:focus-within { outline: 2px solid var(--color-focus-ring); outline-offset: 1px; }
.tg-members label { gap: var(--space-1); font-size: var(--text-xs); }
.tg-members label.selected { color: var(--color-primary); }
legend span { color: var(--color-text-secondary); font-size: var(--text-xs); font-weight: var(--font-normal); margin-inline-start: var(--space-2); }
legend {
  padding: 0;
  margin-bottom: var(--space-1);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}
.tg-roles, .tg-members, .tg-add {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1) var(--space-2);
}
.tg-add > :first-child {
  flex: 1 1 10rem;
  min-width: 0;
}
.tg-add .btn { align-self: center; }
label {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-height: 36px;
  padding-inline-end: var(--space-2);
  font-size: var(--text-sm);
  line-height: 1.5;
  cursor: pointer;
  overflow-wrap: anywhere;
}

input {
  margin: 0;
  width: 16px;
  height: 16px;
  accent-color: var(--color-primary);
  flex: none;
}

label.selected { font-weight: var(--font-medium); }
p {
  margin: 0;
  font-size: var(--text-xs);
  line-height: 1.6;
  color: var(--color-text-secondary);
}
.danger {
  color: var(--color-danger-text);
}
</style>
