<template>
  <PageHeader class="network-center" :title="title" compact inline-actions>
    <template #meta>
      <nav
        class="network-center__switcher"
        :aria-label="t('infra.networkCenter.switcherAria')"
        data-testid="network-center-switcher"
      >
        <router-link
          v-for="tab in tabs"
          :key="tab.id"
          :to="tab.path"
          class="network-center__tab"
          :class="{ 'network-center__tab--active': tab.id === domain }"
          :aria-current="tab.id === domain ? 'page' : undefined"
          :data-testid="`network-center-tab-${tab.id}`"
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

// Unified segmented header shared by Relay Listeners and Egress Profiles.
defineProps({
  domain: {
    type: String,
    required: true,
    validator: value => ['relays', 'egress'].includes(value)
  },
  title: { type: String, required: true }
})

const { t } = useI18n()

const tabs = computed(() => [
  { id: 'relays', path: '/relay-listeners', icon: 'i-ph-broadcast', label: t('infra.networkCenter.relaysTab') },
  { id: 'egress', path: '/egress-profiles', icon: 'i-ph-sign-out', label: t('infra.networkCenter.egressTab') },
])
</script>

<style scoped>
.network-center__switcher {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  max-width: 100%;
  box-shadow: inset 0 -1px 0 var(--color-border-subtle);
  overflow-x: auto;
  scrollbar-width: none;
}

.network-center__switcher::-webkit-scrollbar {
  display: none;
}

.network-center__tab {
  position: relative;
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  flex-shrink: 0;
  min-height: 2.25rem;
  padding: 0 var(--space-2-5);
  border-radius: var(--radius-sm) var(--radius-sm) 0 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  text-decoration: none;
  white-space: nowrap;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.network-center__tab:hover {
  color: var(--color-text-primary);
  background: var(--color-bg-hover);
}

.network-center__tab--active {
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
}

.network-center__tab--active::after {
  content: '';
  position: absolute;
  inset-inline: 0;
  bottom: 0;
  height: 2px;
  background: var(--color-primary);
  border-radius: var(--radius-full) var(--radius-full) 0 0;
}

.network-center__tab--active:hover {
  background: transparent;
}

.network-center__tab--active > span:first-child {
  color: var(--color-primary);
}

.network-center__tab:focus-visible {
  outline: 2px solid var(--color-focus-ring);
  outline-offset: -2px;
}
</style>
