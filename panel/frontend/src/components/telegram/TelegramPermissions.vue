<template>
  <div class="tg-access">
    <fieldset>
      <legend>{{ t('telegramCenter.bindings.roleLabel') }}</legend>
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
      <legend>{{ t('telegramCenter.bindings.allowedUsersLabel') }}</legend>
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
        <BaseButton type="button" size="sm" variant="secondary" :disabled="!input.trim()" @click="addUsers">
          {{ t('telegramCenter.bindings.addUsers') }}
        </BaseButton>
      </div>
      <p v-if="input.trim() && !validInput" class="danger" role="alert">{{ t('telegramCenter.bindings.invalidUsers') }}</p>
      <p v-else-if="input.trim()" role="status">{{ t('telegramCenter.bindings.addFirst') }}</p>
      <p v-else-if="!validOperators(users)" class="danger" role="alert">{{ t('telegramCenter.bindings.usersRequired') }}</p>
      <p v-else role="status">{{ t('telegramCenter.bindings.allowedUsersCount', { count: users.length }) }}</p>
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
  gap: var(--space-2);
  border: 0;
  padding: 0;
  margin: 0;
}
legend {
  padding: 0;
  margin-bottom: var(--space-1-5);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}
.tg-roles, .tg-members, .tg-add {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
}
.tg-add > :first-child {
  flex: 1 1 10rem;
  min-width: 0;
}
label {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  padding: var(--space-2) var(--space-3);
  font-size: var(--text-sm);
  background: var(--color-bg-surface);
  cursor: pointer;
}
.tg-roles label {
  flex: 1;
}
input {
  margin: 0;
  accent-color: var(--color-primary);
}
label.selected {
  border-color: var(--color-primary);
  color: var(--color-primary);
}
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
