<template>
  <BaseCard :title="t('settings.tokenConfig.title')" class="token-config">
    <BaseField :label="t('login.tokenLabel')">
      <template #default="{ id }">
        <input
          :id="id"
          v-model="apiToken"
          type="password"
          class="token-config__input"
          :placeholder="t('settings.tokenConfig.placeholder')"
          @blur="saveToken"
        >
      </template>
    </BaseField>
    <div v-if="apiToken" class="token-config__status">
      <StatusPill status="success" :label="t('settings.tokenConfig.configured')" size="sm" />
    </div>
  </BaseCard>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { BaseCard, BaseField, StatusPill } from './base'
import { messageStore } from '../stores/messages'
import { setAuthToken } from '../api/authState'
import { useI18n } from '../i18n'

const { t } = useI18n()
const apiToken = ref('')

onMounted(() => {
  if (typeof localStorage !== 'undefined') {
    localStorage.removeItem('panel_api_token')
  }
})

function saveToken() {
  const token = apiToken.value.trim()
  if (token) {
    setAuthToken(token)
    messageStore.success(t('settings.tokenConfig.saved'))
  } else {
    setAuthToken('')
    messageStore.info(t('settings.tokenConfig.cleared'))
  }
}
</script>

<style scoped>
.token-config__input {
  width: 100%;
  height: var(--control-height-md);
  padding: 0 var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-canvas);
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-family: inherit;
  box-sizing: border-box;
}

.token-config__input:focus {
  outline: none;
  border-color: var(--color-border-focus);
  box-shadow: var(--shadow-focus);
}

.token-config__status {
  margin-top: var(--space-3);
}
</style>
