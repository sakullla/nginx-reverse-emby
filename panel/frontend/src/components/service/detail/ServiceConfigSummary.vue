<template>
  <SectionCard :title="t('serviceCenter.overview.configTitle')" heading-tag="h3" class="config" data-testid="overview-config-summary">
    <dl class="config__facts">
      <div v-for="row in rows" :key="row.id" :data-fact="row.id">
        <dt>{{ row.label }}</dt>
        <dd :class="{ 'config__mono': row.mono }">
          <template v-if="row.mono"><template v-for="(part, idx) in breakableUrl(row.value)" :key="idx"><wbr v-if="idx" />{{ part }}</template></template>
          <template v-else>{{ row.value }}</template>
        </dd>
      </div>
    </dl>
  </SectionCard>
</template>

<script setup>
// What is configured, not how it is doing: states belong to the route and the
// conclusion, ids and links to the details below.
import { computed } from 'vue'
import { breakableUrl } from '../../../utils/breakableUrl.js'
import { SectionCard } from '../../base'
import { useI18n } from '../../../i18n'
import {
  formatServiceTimestamp,
  safeHttpHref,
  serviceBackendLabels,
  serviceEntrySummary,
  serviceKindLabel,
  servicePathBadge,
  serviceProtocolBadge
} from '../list/servicePresenter.js'

const props = defineProps({ service: { type: Object, required: true } })
const { t, locale } = useI18n()

const rows = computed(() => {
  const { service } = props
  const list = []
  const add = (id, label, value, mono = false) => { if (value) list.push({ id, label: t(label), value, mono }) }

  add('kind', 'serviceCenter.fields.kind', [...new Set([serviceKindLabel(service, t), serviceProtocolBadge(service, t).label])].join(' · '))
  if (service.kind === 'port') add('entry', 'serviceCenter.overview.listenAddress', serviceEntrySummary(service), true)
  else add('entry', 'serviceCenter.fields.entryAddress', safeHttpHref(service.entry?.frontend_url), true)

  const proxy = service.kind === 'port' && service.entry?.listen_mode === 'proxy'
  const backends = serviceBackendLabels(service, t)
  if (proxy) add('backends', 'serviceCenter.fields.backends', t('serviceCenter.common.proxyEntryNoBackend'))
  else if (backends.length > 1) add('backends', 'serviceCenter.fields.backends', t('serviceCenter.overview.backendCount', { first: backends[0], count: backends.length }), true)
  else add('backends', 'serviceCenter.fields.backends', backends[0] || t('serviceCenter.common.noBackend'), Boolean(backends[0]))

  const path = servicePathBadge(service, t)
  const automatic = (service.path?.requested || service.routing?.path_mode) === 'auto' && path.mode !== 'auto'
  add('path', 'serviceCenter.fields.path', automatic ? t('serviceCenter.overview.autoPath', { path: path.label }) : path.label)

  if (backends.length > 1) {
    const strategy = String(service.load_balancing?.strategy || 'adaptive').toLowerCase()
    const key = `serviceCenter.lb.${strategy}`
    add('balancing', 'serviceCenter.fields.balancing', t(key) === key ? strategy : t(key))
  }
  if (!proxy) {
    const check = service.options?.health_check
    const every = check?.interval_seconds
    add('health', 'serviceCenter.overview.healthCheck', !check
      ? t('serviceCenter.overview.healthCheckOff')
      : every ? t('serviceCenter.overview.healthCheckEvery', { seconds: every }) : t('serviceCenter.overview.healthCheckOn'))
  }
  if (service.updated_at) add('updated', 'serviceCenter.fields.updatedAt', formatServiceTimestamp(service.updated_at, locale.value))
  return list
})
</script>

<style scoped>
.config { align-content: start; font-size: var(--text-sm); font-variant-numeric: tabular-nums; }
.config__facts { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-2-5); margin: 0; }
.config__facts > div {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: var(--space-4);
}
.config__facts dt { flex-shrink: 0; color: var(--color-text-tertiary); }
.config__facts dd { min-width: 0; margin: 0; text-align: end; color: var(--color-text-primary); overflow-wrap: break-word; word-break: normal; }
.config__facts .config__mono { font-family: var(--font-mono); font-size: var(--text-xs); }
</style>
