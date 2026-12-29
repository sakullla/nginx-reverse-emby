<template>
  <div v-if="crumbs.title" class="shell-location visually-hidden" role="group" :aria-label="t('nav.breadcrumbAria')">
    <template v-for="ancestor in crumbs.ancestors" :key="ancestor.label">
      <span class="shell-location__parent">{{ ancestor.label }}</span>
      <span aria-hidden="true"> / </span>
    </template>
    <span aria-current="page">{{ crumbs.title }}</span>
  </div>
</template>

<script setup>
// Location for screen readers only. It holds no links: detail pages have their
// own back button, and a hidden link would take invisible focus.
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from '../../i18n'
import { translateZhText } from '../../i18n/domTranslator'
import { navBreadcrumbs } from './navigation'

const route = useRoute()
const { locale, t } = useI18n()

const ROUTE_TITLE_KEYS = {
  setup: 'routes.setup',
  login: 'routes.login',
  dashboard: 'routes.dashboard',
  services: 'routes.services',
  'service-create': 'routes.serviceCreate',
  'service-detail': 'routes.serviceDetail',
  agents: 'routes.agents',
  'agent-detail': 'routes.agentDetail',
  logs: 'routes.logs',
  notifications: 'routes.notifications',
  certs: 'routes.certs',
  pki: 'routes.pki',
  'relay-listeners': 'routes.relayListeners',
  'egress-profiles': 'routes.egressProfiles',
  plugins: 'routes.plugins',
  'plugin-marketplace': 'routes.pluginMarketplace',
  'plugin-marketplace-detail': 'routes.pluginMarketplaceDetail',
  'plugin-repositories': 'routes.pluginRepositories',
  'plugin-detail': 'routes.pluginDetail',
  settings: 'routes.settings',
  'design-system': 'routes.designSystem'
}

// Where the current page sits in the navigation (announced, not shown). The
// search box therefore keeps one position on list and detail pages.
const crumbs = computed(() => {
  const ancestors = navBreadcrumbs(route.name, t)
  // The desktop brand lives in the Sidebar; a route without a title shows no crumbs.
  let rawTitle = ''
  if (route.meta?.titleKey) {
    rawTitle = t(route.meta.titleKey)
  } else if (route.meta?.title) {
    const routeKey = ROUTE_TITLE_KEYS[route.name]
    rawTitle = routeKey ? t(routeKey) : (locale.value === 'en-US' ? translateZhText(String(route.meta.title)) : String(route.meta.title))
  }
  const title = String(rawTitle || '').split(' · ')[0]
  return { ancestors, title }
})
</script>
