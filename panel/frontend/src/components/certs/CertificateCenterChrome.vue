<template>
  <PageHeader class="cert-center" :title="title" compact inline-actions>
    <template #meta>
      <nav
        class="cert-center__switcher"
        :aria-label="t('infra.certCenter.switcherAria')"
        data-testid="cert-center-switcher"
      >
        <router-link
          v-for="tab in tabs"
          :key="tab.id"
          :to="tab.path"
          class="cert-center__tab"
          :class="{ 'cert-center__tab--active': tab.id === domain }"
          :aria-current="tab.id === domain ? 'page' : undefined"
          :data-testid="tab.id === domain ? `cert-center-tab-${tab.id}` : 'cert-center-switch'"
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
import { useResourceAccess } from '../../context/resourceAccess.js'
import { computed } from 'vue'
import PageHeader from '../base/PageHeader.vue'
import { useI18n } from '../../i18n'

// Unified segmented header shared by Public Certificates and Internal PKI.
// Provides direct one-click switching between both views without duplicating
// toolbar "More" menus.
defineProps({
  domain: {
    type: String,
    required: true,
    validator: value => ['public', 'internal'].includes(value)
  },
  title: { type: String, required: true }
})

const { t } = useI18n()

const { canRead, canAdmin } = useResourceAccess()
const tabs = computed(() => [
  { id: 'public', path: '/certs', icon: 'i-ph-certificate', label: t('infra.certCenter.publicTab') },
  { id: 'internal', path: '/pki', icon: 'i-ph-shield-check', label: t('infra.certCenter.internalTab') },
].filter(tab => tab.id === 'internal' ? canAdmin.value : canRead.value))
</script>

<style scoped>
.cert-center__switcher {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  max-width: 100%;
  box-shadow: inset 0 -1px 0 var(--color-border-subtle);
  overflow-x: auto;
  scrollbar-width: none;
}

.cert-center__switcher::-webkit-scrollbar {
  display: none;
}

.cert-center__tab {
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

.cert-center__tab:hover {
  color: var(--color-text-primary);
  background: var(--color-bg-hover);
}

.cert-center__tab--active {
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
}

.cert-center__tab--active::after {
  content: '';
  position: absolute;
  inset-inline: 0;
  bottom: 0;
  height: 2px;
  background: var(--color-primary);
  border-radius: var(--radius-full) var(--radius-full) 0 0;
}

.cert-center__tab--active:hover {
  background: transparent;
}

.cert-center__tab--active > span:first-child {
  color: var(--color-primary);
}

.cert-center__tab:focus-visible {
  outline: 2px solid var(--color-focus-ring);
  outline-offset: -2px;
}
</style>
