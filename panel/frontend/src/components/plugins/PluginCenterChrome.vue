<template>
  <PageHeader class="plugin-center" :title="title" compact inline-actions>
    <template #meta>
      <nav
        class="plugin-center__switcher"
        :aria-label="t('plugins.center.switcherAria')"
        data-testid="plugin-center-switcher"
      >
        <router-link
          v-for="tab in tabs"
          :key="tab.id"
          :to="tab.path"
          class="plugin-center__tab"
          :class="{ 'plugin-center__tab--active': tab.id === domain }"
          :aria-current="tab.id === domain ? 'page' : undefined"
          :data-testid="`plugin-center-tab-${tab.id}`"
          :data-test="tab.dataTest || undefined"
          :data-tab="tab.id"
        >
          <span :class="tab.icon" aria-hidden="true"></span>
          <span>{{ tab.label }}</span>
        </router-link>
      </nav>
    </template>
    <template v-if="$slots.actions" #actions>
      <slot name="actions" />
    </template>
  </PageHeader>
</template>

<script setup>
import { computed } from 'vue'
import PageHeader from '../base/PageHeader.vue'
import { useI18n } from '../../i18n'

// Unified segmented header shared by Installed Plugins, Marketplace and Repositories.
const props = defineProps({
  domain: {
    type: String,
    required: true,
    validator: value => ['installed', 'marketplace', 'repositories'].includes(value)
  },
  title: { type: String, required: true }
})

const { t } = useI18n()

const tabs = computed(() => [
  {
    id: 'installed',
    path: '/plugins',
    icon: 'i-ph-puzzle-piece',
    label: t('plugins.center.installedTab'),
    dataTest: '',
  },
  {
    id: 'marketplace',
    path: '/plugins/marketplace',
    icon: 'i-ph-storefront',
    label: t('plugins.center.marketplaceTab'),
    dataTest: props.domain === 'installed'
      ? 'plugins-open-marketplace'
      : (props.domain === 'repositories' ? 'repositories-go-marketplace' : ''),
  },
  {
    id: 'repositories',
    path: '/plugins/repositories',
    icon: 'i-ph-git-branch',
    label: t('plugins.center.repositoriesTab'),
    dataTest: '',
  },
])
</script>

<style scoped>
.plugin-center__switcher {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  padding: 3px;
  max-width: 100%;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-control);
  background: var(--color-segment-bg, var(--color-bg-sunken));
  box-shadow: var(--shadow-inner);
  overflow-x: auto;
  scrollbar-width: none;
}

.plugin-center__tab {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-height: calc(var(--control-height-sm) - 4px);
  padding: 0 var(--space-3);
  border-radius: var(--radius-sm);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  text-decoration: none;
  white-space: nowrap;
  transition: background-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default), box-shadow var(--duration-fast) var(--ease-default);
}

.plugin-center__tab:hover {
  color: var(--color-text-primary);
}

.plugin-center__tab--active {
  background: var(--color-segment-active-bg, var(--color-bg-surface));
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
  box-shadow: var(--shadow-sidebar-active);
}

.plugin-center__tab--active > span:first-child {
  color: var(--color-primary);
}

.plugin-center__tab:focus-visible {
  outline: 2px solid var(--color-focus-ring);
  outline-offset: -1px;
}
</style>
