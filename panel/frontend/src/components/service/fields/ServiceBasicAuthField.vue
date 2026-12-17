<template>
  <div class="svc-field-stack" data-testid="service-basic-auth-field">
    <BaseField :error="errors['options.basic_auth']">
      <BaseSwitch
        v-model="draft.basic_auth.enabled"
        :label="t('serviceFields.basicAuth.enableLabel')"
        :description="t('serviceFields.basicAuth.enableDesc')"
        data-testid="basic-auth-switch"
      />
    </BaseField>

    <template v-if="draft.basic_auth.enabled">
      <BaseField
        :label="t('serviceFields.basicAuth.realmLabel')"
        :error="errors['options.basic_auth.realm']"
      >
        <BaseInput
          v-model="draft.basic_auth.realm"
          :placeholder="t('serviceFields.basicAuth.realmPlaceholder')"
          data-testid="basic-auth-realm"
        />
      </BaseField>

      <BaseField :label="t('serviceFields.basicAuth.usersLabel')">
        <div class="svc-list-rows">
          <div
            v-for="(user, index) in draft.basic_auth.users"
            :key="`ba-user-${index}`"
            class="svc-kv-row"
          >
            <BaseInput
              v-model="user.username"
              autocomplete="off"
              :placeholder="t('serviceFields.basicAuth.usernamePlaceholder')"
              :data-testid="`basic-auth-user-${index}`"
            />
            <BaseInput
              v-model="user.password"
              input-type="password"
              autocomplete="new-password"
              :placeholder="user.existing
                ? t('serviceFields.basicAuth.passwordKeepPlaceholder')
                : t('serviceFields.basicAuth.passwordPlaceholder')"
              :data-testid="`basic-auth-pass-${index}`"
            />
            <BaseButton variant="danger-soft" size="sm" @click="removeUser(index)">
              {{ t('serviceFields.common.remove') }}
            </BaseButton>
          </div>
          <p v-if="!draft.basic_auth.users.length" class="svc-empty-hint">
            {{ t('serviceFields.basicAuth.emptyUsers') }}
          </p>
          <div>
            <BaseButton variant="secondary" size="sm" data-testid="add-basic-auth-user" @click="addUser">
              + {{ t('serviceFields.basicAuth.addUser') }}
            </BaseButton>
          </div>
        </div>
      </BaseField>
    </template>
  </div>
</template>

<script setup>
import { BaseButton, BaseField, BaseInput, BaseSwitch } from '../../base'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  errors: { type: Object, default: () => ({}) }
})

const { t } = useI18n()

function addUser() {
  props.draft.basic_auth.users.push({ username: '', password: '', existing: false })
}

function removeUser(index) {
  props.draft.basic_auth.users.splice(index, 1)
}
</script>

<style scoped>
.svc-field-stack {
  display: grid;
  gap: var(--space-3);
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

.svc-empty-hint {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

@media (max-width: 640px) {
  .svc-kv-row {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
