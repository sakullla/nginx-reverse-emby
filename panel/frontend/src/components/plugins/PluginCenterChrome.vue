<template>
  <div class="plugin-center">
    <PageHeader :title="title" compact inline-actions>
      <template v-if="$slots.actions" #actions>
        <slot name="actions" />
      </template>
    </PageHeader>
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
  </div>
</template>

<script setup>
import { computed } from 'vue'
import PageHeader from '../base/PageHeader.vue'
import { useI18n } from '../../i18n'

// Shared navigation used by Installed Plugins, Marketplace and Repositories.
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
.plugin-center {
  display: grid;
  min-width: 0;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-3);
}
.plugin-center :deep(.page-header) { margin: 0; }
.plugin-center__switcher {
  display: flex;
  align-items: stretch;
  gap: var(--space-4);
  padding-inline: 1px;
  box-shadow: inset 0 -1px var(--color-border-default);
  container-type: inline-size;
}
.plugin-center__tab {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: var(--space-2);
  min-width: 0;
  min-height: 2.625rem;
  padding: var(--space-1) var(--space-2);
  text-decoration: none;
  text-align: center;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.3;
  font-weight: var(--font-medium);
  transition: color var(--duration-fast) var(--ease-default);
}
.plugin-center__tab > span:first-child { font-size: 1.1rem; flex-shrink: 0; }
.plugin-center__tab:hover { color: var(--color-text-primary); }
.plugin-center__tab--active {
  color: var(--color-primary);
  font-weight: var(--font-semibold);
}
.plugin-center__tab--active::after {
  content: '';
  position: absolute;
  inset: auto 0 0;
  height: 2.5px;
  border-radius: var(--radius-full);
  background: currentColor;
}
.plugin-center__tab:focus-visible {
  outline: 2px solid var(--color-focus-ring);
  outline-offset: -1px;
  border-radius: var(--radius-sm);
}
@container (max-width: 36rem) {
  .plugin-center__tab { flex: 1 1 0; gap: var(--space-1-5); padding-inline: 1px; }
}
@container (max-width: 26rem) {
  .plugin-center__tab { flex: auto; font-size: var(--text-xs); }
  .plugin-center__tab > span:first-child { display: none; }
}
@media (max-width: 540px) {
  .plugin-center { gap: var(--space-1-5); }
  .plugin-center__switcher { gap: var(--space-1); }
}
</style>
