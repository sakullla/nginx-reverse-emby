<template>
  <div class="ds-preview" data-testid="design-system-preview">
    <PageHeader :title="t('designSystem.title')" :description="t('designSystem.description')">
      <template #meta>
        <StatusPill status="active" :label="t('designSystem.themeNow', { theme: themeLabel })" />
      </template>
      <template #actions>
        <BaseSegmented
          v-if="theme"
          :model-value="theme.currentThemeId.value"
          :options="modeOptions"
          :aria-label="t('themes.modeGroup')"
          size="sm"
          @update:model-value="theme.setTheme"
        />
        <BaseSegmented
          v-if="theme"
          :model-value="theme.currentAccent.value"
          :options="accentOptions"
          :aria-label="t('themes.accentGroup')"
          size="sm"
          @update:model-value="theme.setAccent"
        />
      </template>
    </PageHeader>

    <section class="ds-section" data-ds-section="tokens">
      <h2 class="ds-section__title">{{ t('designSystem.sections.tokens') }}</h2>
      <div class="ds-swatches">
        <div v-for="swatch in swatches" :key="swatch.token" class="ds-swatch">
          <span class="ds-swatch__chip" :style="{ background: `var(${swatch.token})` }"></span>
          <span class="ds-swatch__name">{{ swatch.label }}</span>
          <code class="ds-swatch__token">{{ swatch.token }}</code>
        </div>
      </div>
      <div class="ds-type">
        <p class="ds-type__display">{{ t('designSystem.typeDisplay') }}</p>
        <p class="ds-type__body">{{ t('designSystem.typeBody') }}</p>
        <p class="ds-type__mono">https://emby.example.com → 127.0.0.1:8096 · tcp/25565</p>
      </div>
    </section>

    <section class="ds-section" data-ds-section="actions">
      <h2 class="ds-section__title">{{ t('designSystem.sections.actions') }}</h2>
      <div class="ds-row">
        <BaseButton>{{ t('designSystem.publish') }}</BaseButton>
        <BaseButton variant="secondary">{{ t('common.cancel') }}</BaseButton>
        <BaseButton variant="ghost">{{ t('designSystem.ghost') }}</BaseButton>
        <BaseButton variant="danger-soft">{{ t('common.delete') }}</BaseButton>
        <BaseButton variant="danger">{{ t('common.confirmDelete') }}</BaseButton>
        <BaseButton loading>{{ t('common.save') }}</BaseButton>
        <BaseButton size="sm" variant="secondary">{{ t('designSystem.small') }}</BaseButton>
        <BaseMenu :label="t('common.moreActions')" :items="menuItems" @select="lastMenu = $event.label" />
        <BaseMenu variant="icon" :aria-label="t('common.moreActions')" :items="menuItems" @select="lastMenu = $event.label" />
        <BaseTooltip :content="t('designSystem.tooltip')">
          <BaseButton variant="secondary">{{ t('designSystem.hoverMe') }}</BaseButton>
        </BaseTooltip>
      </div>
      <p v-if="lastMenu" class="ds-hint">{{ t('designSystem.menuPicked', { label: lastMenu }) }}</p>
    </section>

    <section class="ds-section" data-ds-section="forms">
      <h2 class="ds-section__title">{{ t('designSystem.sections.forms') }}</h2>
      <div class="ds-grid">
        <BaseField
          :label="t('designSystem.fieldBackend')"
          :description="t('designSystem.fieldBackendHelp')"
          learn-more-href="https://sakullla.github.io/nginx-reverse-emby/"
          required
        >
          <template #default="{ id, describedBy }">
            <BaseCombobox
              :id="id"
              v-model="backend"
              :options="backendOptions"
              :aria-describedby="describedBy"
              allow-custom
              clearable
              mono
              :placeholder="'http://127.0.0.1:8096'"
            />
          </template>
        </BaseField>
        <BaseField :label="t('designSystem.fieldDomain')" :error="domainError">
          <template #default="{ id, describedBy, invalid }">
            <BaseInput :id="id" v-model="domain" mono :invalid="invalid" :aria-describedby="describedBy" placeholder="emby.example.com" />
          </template>
        </BaseField>
        <BaseField :label="t('designSystem.fieldNode')" optional>
          <template #default="{ id }">
            <BaseSelect :id="id" v-model="node" :options="nodeOptions" :aria-label="t('designSystem.fieldNode')" />
          </template>
        </BaseField>
        <BaseField :label="t('designSystem.fieldProtocol')">
          <BaseSegmented v-model="protocol" :options="protocolOptions" :aria-label="t('designSystem.fieldProtocol')" block />
        </BaseField>
      </div>
      <div class="ds-row ds-row--switches">
        <BaseSwitch v-model="https" :label="t('designSystem.switchHttps')" :description="t('designSystem.switchHttpsHelp')" />
        <BaseSwitch v-model="http3" :label="t('designSystem.switchHttp3')" size="sm" />
        <BaseSwitch :model-value="false" :label="t('designSystem.switchDisabled')" disabled />
      </div>
      <div class="ds-stack">
        <BaseCallout tone="info" :title="t('designSystem.calloutInfoTitle')">{{ t('designSystem.calloutInfoBody') }}</BaseCallout>
        <BaseCallout tone="warning" :title="t('designSystem.calloutWarnTitle')" dismissible>
          {{ t('designSystem.calloutWarnBody') }}
          <template #actions><BaseButton size="sm" variant="secondary">{{ t('designSystem.upgradeGuide') }}</BaseButton></template>
        </BaseCallout>
        <BaseCallout tone="danger" compact>{{ t('designSystem.calloutDangerBody') }}</BaseCallout>
      </div>
    </section>

    <section class="ds-section" data-ds-section="navigation">
      <h2 class="ds-section__title">{{ t('designSystem.sections.navigation') }}</h2>
      <BaseTabs v-model="tab" :tabs="tabs" :aria-label="t('designSystem.sections.navigation')" />
      <BaseStepper class="ds-stepper" :steps="steps" current="entry" clickable />
    </section>

    <section class="ds-section" data-ds-section="data">
      <h2 class="ds-section__title">{{ t('designSystem.sections.data') }}</h2>
      <div class="ds-cards">
        <BaseCard v-for="service in services" :key="service.id" :hover="true" padding="md" class="ds-service-card">
          <div class="ds-service-card__head">
            <span class="ds-service-card__name">{{ service.name }}</span>
            <StatusPill :status="service.status" size="sm" />
          </div>
          <CopyField :value="service.entry" :label="t('designSystem.colEntry')" />
          <div class="ds-service-card__meta">
            <BaseBadge size="sm">{{ service.kindLabel }}</BaseBadge>
            <span>{{ service.node }}</span>
          </div>
        </BaseCard>
      </div>
      <div class="ds-pills">
        <StatusPill v-for="status in statuses" :key="status" :status="status" />
      </div>
      <BaseKeyValue :items="keyValues" :columns="3" class="ds-kv" />
      <DataTable
        v-model:selected="selectedRows"
        :columns="columns"
        :rows="services"
        :aria-label="t('designSystem.tableAria')"
        label-key="name"
        selectable
      >
        <template #cell-status="{ row }"><StatusPill :status="row.status" size="sm" /></template>
        <template #row-actions><BaseMenu variant="icon" :aria-label="t('common.moreActions')" :items="menuItems" /></template>
      </DataTable>
    </section>

    <section class="ds-section" data-ds-section="feedback" data-capture-ignore-busy>
      <h2 class="ds-section__title">{{ t('designSystem.sections.feedback') }}</h2>
      <div class="ds-grid">
        <BaseCard :hover="false">
          <EmptyState
            compact
            :title="t('designSystem.emptyTitle')"
            :description="t('designSystem.emptyBody')"
            learn-more-href="https://sakullla.github.io/nginx-reverse-emby/"
          >
            <template #action><BaseButton size="sm">{{ t('designSystem.publish') }}</BaseButton></template>
          </EmptyState>
        </BaseCard>
        <BaseCard :hover="false">
          <BaseSkeleton variant="text" :lines="3" :animated="false" />
          <BaseSkeleton class="ds-skeleton-rect" variant="rect" height="4rem" :animated="false" />
        </BaseCard>
      </div>
      <div class="ds-row">
        <BaseButton variant="secondary" data-testid="ds-open-drawer" @click="drawerOpen = true">{{ t('designSystem.openDrawer') }}</BaseButton>
        <BaseButton variant="secondary" data-testid="ds-open-modal" @click="modalOpen = true">{{ t('designSystem.openModal') }}</BaseButton>
      </div>
    </section>

    <BaseDrawer
      v-model="drawerOpen"
      :title="t('designSystem.drawerTitle')"
      :subtitle="t('designSystem.drawerSubtitle')"
      size="md"
    >
      <template #header-extra>
        <StatusPill status="active" size="sm" />
      </template>
      <div class="ds-drawer-stack">
        <section class="ds-drawer-card">
          <header class="ds-drawer-card__head">{{ t('designSystem.drawerRoutingTitle') }}</header>
          <div class="ds-drawer-card__body">
            <BaseKeyValue :items="drawerRoutingItems" :columns="1" dense class="ds-drawer-kv" />
          </div>
        </section>
        <section class="ds-drawer-card">
          <header class="ds-drawer-card__head">{{ t('designSystem.drawerRuntimeTitle') }}</header>
          <div class="ds-drawer-card__body">
            <BaseKeyValue :items="drawerRuntimeItems" :columns="1" dense class="ds-drawer-kv" />
            <div class="ds-drawer-card__toggle">
              <BaseSwitch v-model="https" :label="t('designSystem.switchHttps')" :description="t('designSystem.switchHttpsHelp')" size="sm" />
            </div>
          </div>
        </section>
        <BaseCallout tone="success">{{ t('designSystem.calloutSuccessBody') }}</BaseCallout>
      </div>
      <template #footer>
        <BaseButton variant="secondary" @click="drawerOpen = false">{{ t('common.close') }}</BaseButton>
        <BaseButton @click="drawerOpen = false">{{ t('designSystem.menuDiagnose') }}</BaseButton>
      </template>
    </BaseDrawer>
    <BaseModal v-model="modalOpen" :title="t('designSystem.modalTitle')" size="sm" show-footer>
      <p class="ds-modal-text">{{ t('designSystem.modalBody') }}</p>
      <template #footer>
        <BaseButton variant="secondary" @click="modalOpen = false">{{ t('common.cancel') }}</BaseButton>
        <BaseButton @click="modalOpen = false">{{ t('common.confirm') }}</BaseButton>
      </template>
    </BaseModal>
  </div>
</template>

<script setup>
// Development-only component gallery for the v2 design system (route /design-system).
import { computed, ref } from 'vue'
import {
  BaseBadge, BaseButton, BaseCallout, BaseCard, BaseCombobox, BaseDrawer, BaseField, BaseInput,
  BaseKeyValue, BaseMenu, BaseModal, BaseSegmented, BaseSelect, BaseSkeleton, BaseStepper, BaseSwitch,
  BaseTabs, BaseTooltip, CopyField, DataTable, EmptyState, PageHeader, StatusPill,
} from '../components/base'
import { accents, themes, useOptionalTheme } from '../context/ThemeContext'
import { useI18n } from '../i18n'

const { t } = useI18n()
const theme = useOptionalTheme()

const modeOptions = computed(() => themes.map((item) => ({ value: item.id, label: t(`themes.${item.id}`) })))
const accentOptions = computed(() => accents.map((item) => ({ value: item.id, label: t(`themes.accents.${item.id}`) })))
const themeLabel = computed(() => {
  if (!theme) return ''
  return `${t(`themes.${theme.currentThemeId.value}`)} · ${t(`themes.accents.${theme.currentAccent.value}`)}`
})

const swatches = computed(() => [
  ['--color-bg-canvas', 'canvas'], ['--color-bg-surface', 'surface'], ['--color-bg-subtle', 'subtle'],
  ['--color-border-strong', 'border'], ['--color-text-primary', 'text'], ['--color-text-tertiary', 'muted'],
  ['--color-primary', 'primary'], ['--color-accent', 'accent'], ['--color-success', 'success'],
  ['--color-warning', 'warning'], ['--color-danger', 'danger'], ['--color-info', 'info'],
].map(([token, key]) => ({ token, label: t(`designSystem.swatches.${key}`) })))

const lastMenu = ref('')
const menuItems = computed(() => [
  { id: 'open', label: t('designSystem.menuOpen') },
  { id: 'diagnose', label: t('designSystem.menuDiagnose') },
  { id: 'disable', label: t('common.disable'), disabled: true },
  { id: 'delete', label: t('common.delete'), danger: true, separatorBefore: true },
])

const backend = ref('http://127.0.0.1:8096')
const backendOptions = [
  { value: 'http://127.0.0.1:8096', label: 'http://127.0.0.1:8096', description: 'Emby · local' },
  { value: 'http://192.168.1.20:8096', label: 'http://192.168.1.20:8096', description: 'Jellyfin · LAN' },
  { value: 'http://10.0.0.8:32400', label: 'http://10.0.0.8:32400', description: 'Plex · edge-1' },
]
const domain = ref('emby.example')
const domainError = computed(() => (/\.[a-z]{2,}$/i.test(domain.value) && !domain.value.endsWith('.example') ? '' : t('designSystem.domainError')))
const node = ref('local')
const nodeOptions = computed(() => [
  { value: 'local', label: t('designSystem.nodeLocal') },
  { value: 'edge-1', label: 'edge-1 · Hong Kong' },
  { value: 'edge-2', label: 'edge-2 · Tokyo' },
])
const protocol = ref('https')
const protocolOptions = [
  { value: 'https', label: 'HTTPS' },
  { value: 'http', label: 'HTTP' },
  { value: 'tcp', label: 'TCP' },
  { value: 'udp', label: 'UDP', disabled: true },
]
const https = ref(true)
const http3 = ref(false)

const tab = ref('overview')
const tabs = computed(() => [
  { id: 'overview', label: t('serviceShell.detail.tabs.overview') },
  { id: 'settings', label: t('serviceShell.detail.tabs.settings'), badge: 2, badgeTone: 'primary' },
  { id: 'traffic', label: t('serviceShell.detail.tabs.traffic') },
  { id: 'logs', label: t('serviceShell.detail.tabs.logs') },
  { id: 'diagnostics', label: t('serviceShell.detail.tabs.diagnostics'), disabled: true },
])
const steps = computed(() => ['type', 'backend', 'entry', 'https', 'confirm'].map((id) => ({
  id,
  label: t(`serviceShell.create.steps.${id}`),
  description: t(`designSystem.stepHints.${id}`),
})))

const statuses = ['active', 'pending', 'degraded', 'failed', 'blocked', 'deleting', 'disabled']
const services = computed(() => [
  { id: 12, name: 'Emby', kindLabel: t('serviceShell.kinds.web'), entry: 'https://emby.example.com', backend: 'http://127.0.0.1:8096', node: 'local', status: 'active', requests: 18421 },
  { id: 18, name: 'Jellyfin', kindLabel: t('serviceShell.kinds.web'), entry: 'https://jf.example.com', backend: 'http://192.168.1.20:8096', node: 'edge-1', status: 'pending', requests: 6210 },
  { id: 31, name: 'Minecraft', kindLabel: t('serviceShell.kinds.port'), entry: 'tcp://edge-2:25565', backend: '10.0.0.8:25565', node: 'edge-2', status: 'blocked', requests: 402 },
])
const columns = computed(() => [
  { key: 'name', label: t('designSystem.colName'), sortable: true },
  { key: 'status', label: t('designSystem.colStatus') },
  { key: 'entry', label: t('designSystem.colEntry'), mono: true },
  { key: 'backend', label: t('designSystem.colBackend'), mono: true, hideBelow: 'lg' },
  { key: 'requests', label: t('designSystem.colRequests'), sortable: true, align: 'end' },
])
const selectedRows = ref([12])
const keyValues = computed(() => [
  { key: 'entry', label: t('designSystem.colEntry'), value: 'https://emby.example.com', copy: true, mono: true },
  { key: 'backend', label: t('designSystem.colBackend'), value: 'http://127.0.0.1:8096', mono: true },
  { key: 'node', label: t('designSystem.fieldNode'), value: t('designSystem.nodeLocal') },
  { key: 'path', label: t('designSystem.kvPath'), value: t('designSystem.kvPathValue') },
  { key: 'cert', label: t('designSystem.kvCert'), value: 'Let’s Encrypt · 82d' },
  { key: 'updated', label: t('designSystem.kvUpdated'), value: '' },
])
const drawerRoutingItems = computed(() => keyValues.value.slice(0, 3))
const drawerRuntimeItems = computed(() => keyValues.value.slice(3))

const drawerOpen = ref(false)
const modalOpen = ref(false)
</script>

<style scoped>
.ds-preview {
  display: grid;
  gap: var(--space-5);
}

.ds-section {
  display: grid;
  gap: var(--space-4);
  padding: var(--space-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  background: var(--color-bg-surface);
  min-width: 0;
}

.ds-section__title {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
}

.ds-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
}

.ds-row--switches {
  gap: var(--space-6);
}

.ds-stack {
  display: grid;
  gap: var(--space-3);
}

.ds-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-4);
}

.ds-hint {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.ds-swatches {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(13.5rem, 100%), 1fr));
  gap: var(--space-3);
}

.ds-swatch {
  display: grid;
  grid-template-columns: 2.25rem minmax(0, 1fr);
  grid-template-rows: auto auto;
  column-gap: var(--space-2-5);
  row-gap: 2px;
  align-items: center;
  padding: var(--space-2-5) var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
}

.ds-swatch__chip {
  grid-row: span 2;
  width: 2.25rem;
  height: 2.25rem;
  border-radius: var(--radius-md);
  box-shadow: inset 0 0 0 1px var(--color-border-default);
}

.ds-swatch__name {
  color: var(--color-text-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.ds-swatch__token {
  overflow-wrap: anywhere;
  line-height: 1.35;
  color: var(--color-text-tertiary);
  font-size: var(--text-2xs);
}

.ds-type {
  display: grid;
  gap: var(--space-1);
}

.ds-type p {
  margin: 0;
}

.ds-type__display {
  color: var(--color-text-primary);
  font-size: var(--text-2xl);
  font-weight: var(--font-semibold);
  letter-spacing: -0.02em;
}

.ds-type__body {
  color: var(--color-text-secondary);
}

.ds-type__mono {
  color: var(--color-text-secondary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  overflow-wrap: anywhere;
}

.ds-stepper {
  margin-top: var(--space-2);
}

.ds-cards {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(16rem, 1fr));
  gap: var(--space-3);
}

.ds-service-card {
  display: grid;
  gap: var(--space-3);
}

.ds-service-card :deep(.card-body) {
  display: grid;
  gap: var(--space-3);
}

.ds-service-card__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.ds-service-card__name {
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
}

.ds-service-card__meta {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.ds-pills {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.ds-kv {
  padding: var(--space-4);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-card);
  background: var(--color-bg-subtle);
}

.ds-drawer-stack {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.ds-drawer-card {
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  overflow: hidden;
}

.ds-drawer-card__head {
  padding: var(--space-2-5) var(--space-4);
  border-bottom: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  letter-spacing: 0.01em;
}

.ds-drawer-card__body {
  padding: var(--space-3-5) var(--space-4);
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}

.ds-drawer-kv {
  gap: 0;
}

.ds-drawer-kv :deep(.base-kv__item) {
  padding: var(--space-2) 0;
}

.ds-drawer-kv :deep(.base-kv__item:first-child) {
  padding-top: 0;
}

.ds-drawer-kv :deep(.base-kv__item:last-child) {
  padding-bottom: 0;
}

.ds-drawer-kv :deep(.base-kv__item + .base-kv__item) {
  border-top: 1px solid var(--color-border-subtle);
}

.ds-drawer-card__toggle {
  padding-top: var(--space-3);
  border-top: 1px solid var(--color-border-subtle);
}

.ds-skeleton-rect {
  margin-top: var(--space-4);
}

.ds-modal-text {
  margin: 0;
  color: var(--color-text-secondary);
}

@media (max-width: 900px) {
  .ds-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 640px) {
  .ds-section {
    padding: var(--space-4);
  }
}
</style>
