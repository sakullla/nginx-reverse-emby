<script setup>
import { describePluginPermission } from '../../utils/pluginPermissions'
import { useI18n } from '../../i18n'

defineProps({
  permissions: { type: Array, required: true },
  change: { type: String, default: '' }
})
const { t } = useI18n()
</script>

<template>
  <ul class="permission-list">
    <li v-for="permission in permissions" :key="permission" :data-test="change ? `marketplace-permission-${change}` : undefined">
      <span>
        <b v-if="change" :class="{ 'is-added': change === 'added' }">
          {{ change === 'added' ? t('plugins.marketplace.confirm.permissionAddedTag') : t('plugins.marketplace.confirm.permissionRemovedTag') }}
        </b>
        {{ describePluginPermission(permission) }}
      </span>
      <code>{{ permission }}</code>
    </li>
  </ul>
</template>

<style scoped>
.permission-list {
  display: grid;
  gap: 0.5rem;
  padding: 0;
  margin: 0;
  list-style: none;
}

.permission-list li {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 0.1rem 0.75rem;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  overflow-wrap: anywhere;
}

.permission-list code {
  color: var(--color-text-secondary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  user-select: all;
}

.permission-list b {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  margin-inline-end: 0.35rem;
}

.permission-list .is-added {
  color: var(--color-warning);
}
</style>
