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
  <div :data-test="change ? `marketplace-permission-${change}` : undefined">
    <strong v-if="change" class="permission-change" :class="{ 'is-added': change === 'added' }">
      {{ change === 'added'
        ? t('plugins.marketplace.confirm.addedPermissions', { count: permissions.length })
        : t('plugins.marketplace.confirm.removedPermissions', { count: permissions.length }) }}
    </strong>
    <ul class="permission-list">
      <li v-for="permission in permissions" :key="permission">
        <span>{{ describePluginPermission(permission) }}</span>
        <code>{{ permission }}</code>
      </li>
    </ul>
  </div>
</template>

<style scoped>
.permission-list {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  min-width: 0;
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
  min-width: 0;
  gap: 0.1rem 0.75rem;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  overflow-wrap: break-word; word-break: normal;
}

.permission-list li > * { min-width: 0; max-width: 100%; }

.permission-list code {
  color: var(--color-text-secondary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  user-select: all;
}

.permission-change {
  display: block;
  margin-bottom: var(--space-2);
  color: var(--color-text-primary);
  font-size: var(--text-sm);
}

.permission-change.is-added {
  color: var(--color-warning);
}
</style>
