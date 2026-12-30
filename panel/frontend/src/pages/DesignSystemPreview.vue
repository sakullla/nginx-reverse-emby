<template>
  <div class="ds-preview" data-testid="design-system-preview" data-capture-ignore-busy>
    <PageHeader :title="t('designSystem.title')" :description="t('designSystem.intro')">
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
          data-testid="ds-theme-mode"
          @update:model-value="theme.setTheme"
        />
        <BaseSegmented
          v-if="theme"
          :model-value="theme.currentAccent.value"
          :options="accentOptions"
          :aria-label="t('themes.accentGroup')"
          size="sm"
          data-testid="ds-theme-accent"
          @update:model-value="theme.setAccent"
        />
      </template>
    </PageHeader>

    <!-- ===== Tokens ===== -->
    <SectionCard :title="t('designSystem.sections.tokens')" data-ds-section="tokens">
      <div class="ds-stack">
        <h3 class="ds-sub">{{ t('designSystem.groups.surfaces') }}</h3>
        <div v-for="group in swatchGroups" :key="group.key" class="ds-swatch-group" :data-swatch-group="group.key">
          <p class="ds-swatch-group__label">{{ group.label }}</p>
          <div class="ds-swatches">
            <div v-for="swatch in group.items" :key="swatch.token" class="ds-swatch" :data-token="swatch.token">
              <span class="ds-swatch__chip" :style="{ background: `var(${swatch.token})` }"></span>
              <span class="ds-swatch__name">{{ swatch.label }}</span>
              <code class="ds-swatch__token">{{ swatch.token }}</code>
            </div>
          </div>
        </div>

        <h3 class="ds-sub">{{ t('designSystem.groups.status') }}</h3>
        <div class="ds-tones" role="table" :aria-label="t('designSystem.groups.status')">
          <div class="ds-tones__row ds-tones__row--head" role="row">
            <span role="columnheader"></span>
            <span role="columnheader">{{ t('designSystem.toneSoft') }}</span>
            <span role="columnheader">{{ t('designSystem.toneBorder') }}</span>
            <span role="columnheader">{{ t('designSystem.toneText') }}</span>
            <span role="columnheader">{{ t('designSystem.toneSolid') }}</span>
            <span role="columnheader">{{ t('designSystem.toneMark') }}</span>
          </div>
          <div v-for="tone in statusTones" :key="tone" class="ds-tones__row" role="row" :data-tone="tone">
            <span class="ds-tones__name" role="rowheader">{{ t(`designSystem.swatches.${tone}`) }}</span>
            <span role="cell" class="ds-tone ds-tone--soft" :style="{ background: `var(--color-${tone}-soft)`, color: `var(--color-${tone}-text)` }">--color-{{ tone }}-soft</span>
            <span role="cell" class="ds-tone ds-tone--border" :style="{ boxShadow: `inset 0 0 0 1px var(--color-${tone}-border)`, color: `var(--color-${tone}-text)` }">--color-{{ tone }}-border</span>
            <span role="cell" class="ds-tone ds-tone--text" :style="{ color: `var(--color-${tone}-text)` }">--color-{{ tone }}-text</span>
            <span role="cell" class="ds-tone ds-tone--solid" :style="{ background: `var(--color-${tone}-solid)`, color: `var(--color-${tone}-on-solid)` }">--color-{{ tone }}-solid</span>
            <span role="cell" class="ds-tone ds-tone--mark"><StatusMark :tone="tone" /> --color-{{ tone }}-mark</span>
          </div>
        </div>

        <h3 class="ds-sub">{{ t('designSystem.groups.type') }}</h3>
        <div class="ds-type-scale">
          <div v-for="step in typeScale" :key="step.token" class="ds-type-step">
            <span class="ds-type-step__meta"><code>{{ step.token }}</code> · {{ step.px }}px</span>
            <span class="ds-type-step__sample" :style="{ fontSize: `var(${step.token})`, fontWeight: step.weight }">{{ t('designSystem.typeDisplay') }}</span>
          </div>
          <p class="ds-mono">https://emby.example.com → 127.0.0.1:8096 · tcp/25565</p>
        </div>

        <h3 class="ds-sub">{{ t('designSystem.groups.shape') }}</h3>
        <div class="ds-shapes">
          <div v-for="shape in radii" :key="shape.token" class="ds-shape">
            <span class="ds-shape__box" :style="{ borderRadius: `var(${shape.token})` }"></span>
            <span class="ds-shape__label">{{ shape.label }}</span>
            <code class="ds-swatch__token">{{ shape.token }}</code>
          </div>
          <div v-for="shadow in shadows" :key="shadow.token" class="ds-shape">
            <span class="ds-shape__box ds-shape__box--shadow" :style="{ boxShadow: `var(${shadow.token})` }"></span>
            <span class="ds-shape__label">{{ shadow.label }}</span>
            <code class="ds-swatch__token">{{ shadow.token }}</code>
          </div>
        </div>

        <h3 class="ds-sub">{{ t('designSystem.groups.spacing') }}</h3>
        <div class="ds-spacing">
          <div v-for="space in spacing" :key="space.token" class="ds-spacing__step">
            <span class="ds-spacing__bar" :style="{ width: `var(${space.token})` }"></span>
            <code class="ds-swatch__token">{{ space.token }} · {{ space.px }}px</code>
          </div>
        </div>

        <h3 class="ds-sub">{{ t('designSystem.groups.motion') }}</h3>
        <p class="ds-note">{{ t('designSystem.motionNote') }}</p>
      </div>
    </SectionCard>

    <!-- ===== Light / dark side by side ===== -->
    <SectionCard :title="t('designSystem.groups.compare')" data-ds-section="compare">
      <div class="ds-compare">
        <div v-for="scheme in ['light', 'dark']" :key="scheme" class="ds-compare__pane" :data-theme="scheme" :data-testid="`ds-compare-${scheme}`">
          <p class="ds-compare__label">{{ t(`themes.${scheme}`) }}</p>
          <ul class="ds-compare__strip" :aria-label="t('designSystem.groups.surfaces')">
            <li
              v-for="swatch in compareTokens"
              :key="swatch.token"
              class="ds-compare__chip"
              :style="{ background: `var(${swatch.token})` }"
              :title="swatch.token"
            ><span class="visually-hidden">{{ swatch.token }}</span></li>
          </ul>
          <div class="ds-compare__card">
            <div class="ds-compare__head">
              <strong>Emby</strong>
              <StatusPill status="active" size="sm" />
            </div>
            <p class="ds-compare__text">https://media.example.com</p>
            <div class="ds-row">
              <BaseButton size="sm">{{ t('designSystem.publish') }}</BaseButton>
              <BaseButton size="sm" variant="secondary">{{ t('common.cancel') }}</BaseButton>
              <BaseButton size="sm" variant="ghost">{{ t('designSystem.ghost') }}</BaseButton>
              <BaseButton size="sm" variant="danger-soft">{{ t('common.delete') }}</BaseButton>
            </div>
            <div class="ds-row">
              <StatusPill v-for="status in statuses" :key="status" :status="status" size="sm" />
            </div>
            <div class="ds-row">
              <BaseBadge v-for="tone in badgeTones" :key="tone" :tone="tone" dot>{{ t(`designSystem.badges.${tone}`) }}</BaseBadge>
            </div>
            <div class="ds-row">
              <BaseBadge v-for="proto in protocolBadges" :key="proto.tone" :tone="proto.tone" mono>{{ proto.label }}</BaseBadge>
            </div>
            <div class="ds-row">
              <BaseInput model-value="media.example.com" mono :aria-label="`${t('designSystem.fieldDomain')} · ${t(`themes.${scheme}`)}`" />
              <BaseSwitch :model-value="true" :label="t('designSystem.switchHttps')" size="sm" />
            </div>
            <BaseCallout tone="warning" compact>{{ t('designSystem.calloutWarnBody') }}</BaseCallout>
          </div>
        </div>
      </div>
    </SectionCard>

    <!-- ===== Component states ===== -->
    <SectionCard :title="t('designSystem.groups.states')" :description="t('designSystem.focusNote')" data-ds-section="actions">
      <div class="ds-states" data-testid="ds-states">
        <div v-for="variant in buttonVariants" :key="variant.id" class="ds-states__row" :data-variant="variant.id">
          <p class="ds-states__name">{{ variant.label }}</p>
          <ul class="ds-states__cells">
            <li v-for="state in stateColumns" :key="state" class="ds-states__cell" :class="`ds-force-${state}`" :data-state="state">
              <span class="ds-states__caption">{{ t(`designSystem.states.${state}`) }}</span>
              <BaseButton
                :variant="variant.id"
                size="sm"
                :disabled="state === 'disabled'"
                :loading="state === 'loading'"
                :tabindex="state === 'hover' || state === 'focus' ? -1 : undefined"
              >{{ variant.text }}</BaseButton>
            </li>
          </ul>
        </div>
        <div class="ds-states__row" data-variant="input">
          <p class="ds-states__name">{{ t('designSystem.fieldDomain') }}</p>
          <ul class="ds-states__cells ds-states__cells--fields">
            <li v-for="state in fieldStates" :key="state" class="ds-states__cell" :class="`ds-force-${state}`" :data-state="state">
              <span class="ds-states__caption">{{ t(`designSystem.states.${state}`) }}</span>
              <BaseInput
                :model-value="state === 'error' ? 'media.example' : 'media.example.com'"
                mono
                :disabled="state === 'disabled'"
                :invalid="state === 'error'"
                :aria-label="`${t('designSystem.fieldDomain')} · ${t(`designSystem.states.${state}`)}`"
              />
            </li>
          </ul>
        </div>
        <div class="ds-states__row" data-variant="select">
          <p class="ds-states__name">{{ t('designSystem.fieldNode') }}</p>
          <ul class="ds-states__cells ds-states__cells--fields">
            <li v-for="state in fieldStates" :key="state" class="ds-states__cell" :class="`ds-force-${state}`" :data-state="state">
              <span class="ds-states__caption">{{ t(`designSystem.states.${state}`) }}</span>
              <BaseSelect
                :model-value="state === 'default' ? node : 'local'"
                :options="nodeOptions"
                :disabled="state === 'disabled'"
                :invalid="state === 'error'"
                :aria-label="`${t('designSystem.fieldNode')} · ${t(`designSystem.states.${state}`)}`"
                @update:model-value="(value) => { if (state === 'default') node = value }"
              />
            </li>
          </ul>
        </div>
      </div>

      <div class="ds-grid">
        <BaseField
          :label="t('designSystem.fieldBackend')"
          :hint="t('designSystem.fieldBackendHelp')"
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
        <BaseField :label="t('designSystem.fieldProtocol')">
          <BaseSegmented v-model="protocol" :options="protocolOptions" :aria-label="t('designSystem.fieldProtocol')" block />
        </BaseField>
        <div class="ds-inline-help">
          <BaseTooltip :content="t('designSystem.tooltip')">
            <BaseButton variant="ghost" size="sm">{{ t('designSystem.hoverMe') }}</BaseButton>
          </BaseTooltip>
        </div>
      </div>

      <div class="ds-row ds-row--switches">
        <BaseSwitch v-model="https" :label="t('designSystem.switchHttps')" :description="t('designSystem.switchHttpsHelp')" />
        <BaseSwitch v-model="http3" :label="t('designSystem.switchHttp3')" :hint="t('designSystem.switchHttp3Hint')" size="sm" />
        <span class="ds-force-focus ds-force-focus--switch"><BaseSwitch :model-value="true" :label="t('designSystem.states.focus')" size="sm" /></span>
        <BaseSwitch :model-value="false" :label="t('designSystem.switchDisabled')" disabled />
      </div>

      <div class="ds-row">
        <BaseMenu :label="t('common.moreActions')" :items="menuItems" @select="lastMenu = $event.label" />
        <BaseMenu variant="icon" :aria-label="t('common.moreActions')" :items="menuItems" @select="lastMenu = $event.label" />
        <BaseButton variant="secondary" size="sm" to="/services/new">{{ t('designSystem.linkButton') }}</BaseButton>
        <BaseButton variant="ghost" size="sm" href="https://sakullla.github.io/nginx-reverse-emby/" target="_blank">{{ t('ui.field.learnMore') }}</BaseButton>
      </div>
      <p v-if="lastMenu" class="ds-note">{{ t('designSystem.menuPicked', { label: lastMenu }) }}</p>

      <div class="ds-pills">
        <StatusPill v-for="status in statuses" :key="status" :status="status" />
      </div>
      <div class="ds-pills">
        <BaseBadge v-for="tone in badgeTones" :key="tone" :tone="tone" dot>{{ t(`designSystem.badges.${tone}`) }}</BaseBadge>
        <span class="tag">emby</span>
        <span class="tag">media</span>
      </div>
      <div class="ds-pills">
        <BaseBadge v-for="proto in protocolBadges" :key="proto.tone" :tone="proto.tone" mono>{{ proto.label }}</BaseBadge>
      </div>
      <div class="ds-grid">
        <BaseMetricBar :label="t('designSystem.metrics.cpu')" value="38%" :percent="38" tone="success" />
        <BaseMetricBar :label="t('designSystem.metrics.memory')" value="76%" :percent="76" tone="warning" />
        <BaseMetricBar :label="t('designSystem.metrics.disk')" value="91%" :percent="91" tone="danger" />
        <BaseMetricBar :label="t('designSystem.metrics.quota')" value="420 GB" :percent="54" tone="primary" />
      </div>
      <div class="ds-stack">
        <BaseCallout tone="info" :title="t('designSystem.calloutInfoTitle')">{{ t('designSystem.calloutInfoBody') }}</BaseCallout>
        <BaseCallout tone="warning" :title="t('designSystem.calloutWarnTitle')" dismissible>
          {{ t('designSystem.calloutWarnBody') }}
          <template #actions><BaseButton size="sm" variant="secondary">{{ t('designSystem.upgradeGuide') }}</BaseButton></template>
        </BaseCallout>
        <BaseCallout tone="success" compact>{{ t('designSystem.calloutSuccessBody') }}</BaseCallout>
        <BaseCallout tone="danger" compact>{{ t('designSystem.calloutDangerBody') }}</BaseCallout>
      </div>
    </SectionCard>

    <!-- ===== Navigation ===== -->
    <SectionCard :title="t('designSystem.sections.navigation')" data-ds-section="navigation">
      <BaseTabs v-model="tab" :tabs="tabs" :aria-label="t('designSystem.sections.navigation')" />
    </SectionCard>

    <!-- ===== Lists: filter toolbar + compact rows ===== -->
    <SectionCard :title="t('designSystem.groups.lists')" data-ds-section="data">
      <FilterToolbar
        v-model:search="query"
        v-model:segment="kind"
        :segments="kindOptions"
        :segment-label="t('designSystem.filterKind')"
        :search-placeholder="t('designSystem.filterSearch')"
        :chips="chips"
        @remove-chip="removeChip"
        @clear-all="clearFilters"
      >
        <template #filters>
          <BaseField :label="t('designSystem.fieldNode')">
            <BaseSelect v-model="filterNode" :options="filterNodeOptions" :aria-label="t('designSystem.fieldNode')" :teleport="false" />
          </BaseField>
          <BaseField :label="t('designSystem.colStatus')">
            <BaseSelect v-model="filterStatus" :options="filterStatusOptions" :aria-label="t('designSystem.colStatus')" :teleport="false" />
          </BaseField>
        </template>
        <template #more>
          <ListMoreMenu
            can-bulk
            :bulk-mode="bulkMode"
            v-model:view="listView"
            v-model:sort="listSort"
            :sort-options="listSortOptions"
            @toggle-bulk="bulkMode = !bulkMode"
          />
        </template>
      </FilterToolbar>

      <div v-if="listView === 'card'" class="ds-tiles">
        <BaseListCard v-for="service in filteredServices" :key="service.id" :title="service.name" as="div">
          <template #header-left><StatusPill :status="service.status" size="sm" /></template>
          <template #header-right><BaseMenu variant="icon" :aria-label="t('common.moreActions')" :items="menuItems" /></template>
          <span class="ds-meta">{{ service.entry }}</span>
        </BaseListCard>
      </div>
      <ResourceList v-else :aria-label="t('designSystem.tableAria')" class="ds-list">
        <ResourceRow
          v-for="service in filteredServices"
          :key="service.id"
          :title="service.name"
          :subtitle="service.entry"
          :status="service.status"
          :selectable="bulkMode"
          :selected="selectedRows.includes(service.id)"
          :muted="service.status === 'disabled'"
          clickable
          @update:selected="toggleRow(service.id, $event)"
        >
          <template #leading><span :class="service.kind === 'web' ? 'i-ph-globe-simple' : 'i-ph-plugs-connected'"></span></template>
          <template #badges><BaseBadge v-for="tag in service.tags" :key="tag" size="sm">{{ tag }}</BaseBadge></template>
          <template #meta>
            <span class="ds-meta"><span class="i-ph-arrow-right" aria-hidden="true"></span>{{ service.backend }}</span>
            <span class="ds-meta"><span class="i-ph-hard-drives" aria-hidden="true"></span>{{ service.node }}</span>
          </template>
          <template #actions>
            <BaseMenu variant="icon" :aria-label="t('common.moreActions')" :items="menuItems" />
          </template>
        </ResourceRow>
      </ResourceList>
      <EmptyState
        v-if="!filteredServices.length"
        compact
        illustration="search"
        :title="t('designSystem.emptyTitle')"
        :description="t('designSystem.emptyBody')"
      />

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
    </SectionCard>

    <!-- ===== Layout ===== -->
    <section class="ds-layout" data-ds-section="layout">
      <h2 class="ds-section-title">{{ t('designSystem.groups.layout') }}</h2>
      <SplitLayout :aside-label="t('designSystem.splitTitle')">
        <SectionCard :title="t('designSystem.sectionCardTitle')" :description="t('designSystem.sectionCardDesc')">
          <div class="ds-stack">
            <CopyField value="https://media.example.com" :label="t('designSystem.colEntry')" />
            <SectionCard :title="t('designSystem.nestedTitle')" heading-tag="h3" padding="sm">
              <p class="ds-note">{{ t('designSystem.nestedBody') }}</p>
            </SectionCard>
          </div>
        </SectionCard>
        <template #aside>
          <h3 class="ds-sub">{{ t('designSystem.splitTitle') }}</h3>
          <BaseKeyValue :items="summaryItems" :columns="1" dense />
          <BaseCallout tone="success" compact>{{ t('designSystem.splitReady') }}</BaseCallout>
        </template>
        <template #aside-compact>{{ t('designSystem.splitCompact') }}</template>
        <template #aside-actions>
          <BaseButton>{{ t('designSystem.publish') }}</BaseButton>
        </template>
      </SplitLayout>
    </section>

    <!-- ===== Empty, loading and error ===== -->
    <SectionCard :title="t('designSystem.sections.feedback')" data-ds-section="feedback">
      <div class="ds-illustrations">
        <figure v-for="name in illustrations" :key="name" class="ds-illustration" :data-illustration="name">
          <EmptyIllustration :name="name" size="sm" />
          <figcaption>{{ t(`designSystem.illustrations.${name}`) }}</figcaption>
        </figure>
      </div>
      <div class="ds-grid">
        <SectionCard quiet padding="none">
          <EmptyState
            compact
            illustration="services"
            :title="t('designSystem.emptyServicesTitle')"
            :description="t('designSystem.emptyServicesBody')"
            learn-more-href="https://sakullla.github.io/nginx-reverse-emby/"
          >
            <template #action><BaseButton size="sm">{{ t('designSystem.publish') }}</BaseButton></template>
          </EmptyState>
        </SectionCard>
        <SectionCard quiet padding="none">
          <ErrorState
            compact
            :title="t('designSystem.errorTitle')"
            :message="t('designSystem.errorBody')"
            :retry-label="t('common.retry')"
          />
        </SectionCard>
        <SectionCard quiet>
          <BaseSkeleton variant="text" :lines="3" :animated="false" :label="t('ui.loading')" />
          <BaseSkeleton class="ds-skeleton-rect" variant="rect" height="4rem" :animated="false" :label="t('ui.loading')" />
        </SectionCard>
        <SkeletonList :count="2" :label="t('ui.loading')" />
      </div>
      <div class="ds-row">
        <BaseButton variant="secondary" data-testid="ds-open-drawer" @click="drawerOpen = true">{{ t('designSystem.openDrawer') }}</BaseButton>
        <BaseButton variant="secondary" data-testid="ds-open-modal" @click="modalOpen = true">{{ t('designSystem.openModal') }}</BaseButton>
      </div>
    </SectionCard>

    <BaseDrawer
      v-model="drawerOpen"
      :title="t('designSystem.drawerTitle')"
      :subtitle="t('designSystem.drawerSubtitle')"
      size="md"
    >
      <template #header-extra>
        <StatusPill status="active" size="sm" />
      </template>
      <div class="ds-stack">
        <SectionCard :title="t('designSystem.drawerRoutingTitle')" heading-tag="h3" padding="sm">
          <BaseKeyValue :items="drawerRoutingItems" :columns="1" dense />
        </SectionCard>
        <SectionCard :title="t('designSystem.drawerRuntimeTitle')" heading-tag="h3" padding="sm">
          <BaseKeyValue :items="drawerRuntimeItems" :columns="1" dense />
          <BaseSwitch v-model="https" class="ds-drawer-switch" :label="t('designSystem.switchHttps')" :description="t('designSystem.switchHttpsHelp')" size="sm" />
        </SectionCard>
        <BaseCallout tone="success">{{ t('designSystem.calloutSuccessBody') }}</BaseCallout>
      </div>
      <template #footer>
        <BaseButton variant="secondary" @click="drawerOpen = false">{{ t('common.close') }}</BaseButton>
        <BaseButton @click="drawerOpen = false">{{ t('designSystem.menuDiagnose') }}</BaseButton>
      </template>
    </BaseDrawer>
    <BaseModal v-model="modalOpen" :title="t('designSystem.modalTitle')" size="sm" show-footer>
      <p class="ds-note">{{ t('designSystem.modalBody') }}</p>
      <template #footer>
        <BaseButton variant="secondary" @click="modalOpen = false">{{ t('common.cancel') }}</BaseButton>
        <BaseButton variant="danger" @click="modalOpen = false">{{ t('common.delete') }}</BaseButton>
      </template>
    </BaseModal>
  </div>
</template>

<script setup>
// Development-only gallery (route /design-system): every token, component state
// and shared building block, switchable between light/dark and the themes of
// ThemeContext, plus a side-by-side comparison.
import { computed, ref } from 'vue'
import {
  BaseBadge, BaseButton, BaseCallout, BaseCombobox, BaseDrawer, BaseField, BaseInput,
  BaseKeyValue, BaseMenu, BaseModal, BaseSegmented, BaseSelect, BaseSkeleton,
  BaseSwitch, BaseTabs, BaseTooltip, CopyField, DataTable, EmptyIllustration, EmptyState,
  ErrorState, FilterToolbar, PageHeader, ResourceList, ResourceRow, SectionCard,
  SkeletonList, SplitLayout, StatusMark, StatusPill,
} from '../components/base'
import BaseListCard from '../components/base/BaseListCard.vue'
import BaseMetricBar from '../components/base/BaseMetricBar.vue'
import ListMoreMenu from '../components/common/ListMoreMenu.vue'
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

// The colour tokens of styles/themes.css.
const SWATCH_GROUPS = [
  ['backgrounds', [
    ['--color-bg-canvas', 'canvas'],
    ['--color-bg-surface', 'surface'], ['--color-bg-surface-raised', 'raised'], ['--color-bg-sunken', 'sunken'],
    ['--color-bg-subtle', 'subtle'], ['--color-bg-hover', 'hover'], ['--color-bg-active', 'active'],
  ]],
  ['sidebar', [
    ['--color-bg-sidebar', 'sidebar'], ['--color-sidebar-hover', 'sidebarHover'],
    ['--color-sidebar-active-bg', 'sidebarActive'], ['--color-sidebar-text', 'sidebarText'],
  ]],
  ['borders', [
    ['--color-border-default', 'border'], ['--color-border-subtle', 'borderSubtle'], ['--color-border-strong', 'borderStrong'],
    ['--color-border-control', 'borderControl'],
  ]],
  ['text', [
    ['--color-text-primary', 'text'], ['--color-text-secondary', 'textSecondary'],
    ['--color-text-tertiary', 'textTertiary'], ['--color-text-muted', 'muted'],
  ]],
  ['accent', [
    ['--color-primary', 'primary'], ['--color-primary-hover', 'primaryHover'],
    ['--color-primary-subtle', 'primarySoft'], ['--color-button-bg', 'buttonBg'],
    ['--color-brand-bg', 'brand'],
  ]],
  ['charts', [1, 2, 3, 4, 5, 6, 7].map((index) => [`--color-chart-${index}`, `chart${index}`])],
]
const swatchGroups = computed(() => SWATCH_GROUPS.map(([key, items]) => ({
  key,
  label: t(`designSystem.swatchGroups.${key}`),
  items: items.map(([token, labelKey]) => ({ token, label: t(`designSystem.swatches.${labelKey}`) })),
})))
const compareTokens = SWATCH_GROUPS.slice(0, 5).flatMap(([, items]) => items.map(([token]) => ({ token })))

const statusTones = ['success', 'warning', 'danger', 'info']

const typeScale = [
  { token: '--text-xs', px: 12, weight: 400 },
  { token: '--text-sm', px: 13, weight: 400 },
  { token: '--text-base', px: 14, weight: 400 },
  { token: '--text-lg', px: 16, weight: 600 },
  { token: '--text-xl', px: 18, weight: 600 },
  { token: '--text-2xl', px: 22, weight: 600 },
  { token: '--text-3xl', px: 28, weight: 600 },
]

const radii = computed(() => [
  { token: '--radius-control', label: t('designSystem.radius.control') },
  { token: '--radius-control-lg', label: t('designSystem.radius.controlLg') },
  { token: '--radius-container', label: t('designSystem.radius.container') },
  { token: '--radius-container-lg', label: t('designSystem.radius.dialog') },
  { token: '--radius-pill', label: t('designSystem.radius.pill') },
])

const shadows = computed(() => [
  { token: '--shadow-surface', label: t('designSystem.shadow.surface') },
  { token: '--shadow-tile', label: t('designSystem.shadow.tile') },
  { token: '--shadow-popover', label: t('designSystem.shadow.popover') },
  { token: '--shadow-modal-deep', label: t('designSystem.shadow.modal') },
  { token: '--shadow-focus', label: t('designSystem.shadow.focus') },
])

const spacing = [1, 2, 3, 4, 6, 8].map((step) => ({ token: `--space-${step}`, px: step * 4 }))

const stateColumns = ['default', 'hover', 'focus', 'disabled', 'loading']
const fieldStates = ['default', 'hover', 'focus', 'disabled', 'error']
const buttonVariants = computed(() => [
  { id: 'primary', label: t('designSystem.variants.primary'), text: t('designSystem.publish') },
  { id: 'secondary', label: t('designSystem.variants.secondary'), text: t('common.cancel') },
  { id: 'ghost', label: t('designSystem.variants.ghost'), text: t('designSystem.ghost') },
  { id: 'danger-soft', label: t('designSystem.variants.dangerSoft'), text: t('common.delete') },
  { id: 'danger', label: t('designSystem.variants.danger'), text: t('common.confirmDelete') },
])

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
  { id: 'diagnostics', label: t('serviceShell.detail.tabs.diagnostics'), disabled: true },
])

const statuses = ['active', 'pending', 'degraded', 'failed', 'offline', 'sync_failed', 'blocked', 'deleting', 'disabled']
const badgeTones = ['primary', 'success', 'info', 'warning', 'danger', 'neutral']
const protocolBadges = [
  { tone: 'https', label: 'HTTPS' },
  { tone: 'http', label: 'HTTP' },
  { tone: 'tcp', label: 'TCP' },
  { tone: 'udp', label: 'UDP' },
  { tone: 'sni', label: 'TLS SNI' },
  { tone: 'quic', label: 'QUIC' },
  { tone: 'proxy', label: 'PROXY' },
  { tone: 'relay', label: 'RELAY' },
]

const services = computed(() => [
  { id: 12, name: 'Emby', kind: 'web', kindLabel: t('serviceShell.kinds.web'), entry: 'https://emby.example.com', backend: 'http://127.0.0.1:8096', node: t('designSystem.nodeLocal'), status: 'active', requests: 18421, tags: ['media'] },
  { id: 18, name: 'Jellyfin', kind: 'web', kindLabel: t('serviceShell.kinds.web'), entry: 'https://jf.example.com', backend: 'http://192.168.1.20:8096', node: 'edge-1', status: 'pending', requests: 6210, tags: [] },
  { id: 31, name: 'Minecraft', kind: 'port', kindLabel: t('serviceShell.kinds.port'), entry: 'tcp://edge-2:25565', backend: '10.0.0.8:25565', node: 'edge-2', status: 'blocked', requests: 402, tags: ['game'] },
  { id: 44, name: 'Nextcloud', kind: 'web', kindLabel: t('serviceShell.kinds.web'), entry: 'https://cloud.example.com', backend: 'http://10.0.0.12:8080', node: 'edge-1', status: 'disabled', requests: 0, tags: [] },
])

const query = ref('')
const kind = ref('all')
const filterNode = ref('')
const filterStatus = ref('')
const kindOptions = computed(() => [
  { value: 'all', label: t('serviceShell.kinds.all'), count: services.value.length },
  { value: 'web', label: t('serviceShell.kinds.web'), count: services.value.filter((item) => item.kind === 'web').length },
  { value: 'port', label: t('serviceShell.kinds.port'), count: services.value.filter((item) => item.kind === 'port').length },
])
const filterNodeOptions = computed(() => [
  { value: '', label: t('designSystem.filterAny') },
  { value: 'edge-1', label: 'edge-1' },
  { value: 'edge-2', label: 'edge-2' },
])
const filterStatusOptions = computed(() => [
  { value: '', label: t('designSystem.filterAny') },
  ...statuses.map((status) => ({ value: status, label: t(`ui.status.${status}`) })),
])
const chips = computed(() => [
  filterNode.value ? { key: 'node', label: t('designSystem.chipNode', { name: filterNode.value }) } : null,
  filterStatus.value ? { key: 'status', label: t('designSystem.chipStatus', { status: t(`ui.status.${filterStatus.value}`) }) } : null,
].filter(Boolean))
const bulkMode = ref(false)
const listView = ref('list')
const listSort = ref('id')
const listSortOptions = computed(() => [
  { value: 'id', label: 'ID' },
  { value: 'name', label: t('designSystem.colName') },
  { value: 'status', label: t('designSystem.colStatus') },
])
const filteredServices = computed(() => services.value.filter((item) => {
  if (kind.value !== 'all' && item.kind !== kind.value) return false
  if (filterNode.value && item.node !== filterNode.value) return false
  if (filterStatus.value && item.status !== filterStatus.value) return false
  const q = query.value.trim().toLowerCase()
  return !q || [item.name, item.entry, item.backend].some((value) => value.toLowerCase().includes(q))
}).sort((a, b) => (listSort.value === 'id' ? a.id - b.id : String(a[listSort.value]).localeCompare(String(b[listSort.value])))))
function removeChip(key) {
  if (key === 'node') filterNode.value = ''
  if (key === 'status') filterStatus.value = ''
}
function clearFilters() {
  filterNode.value = ''
  filterStatus.value = ''
}

const selectedRows = ref([12])
function toggleRow(id, selected) {
  selectedRows.value = selected ? [...new Set([...selectedRows.value, id])] : selectedRows.value.filter((item) => item !== id)
}

const columns = computed(() => [
  { key: 'name', label: t('designSystem.colName'), sortable: true },
  { key: 'status', label: t('designSystem.colStatus') },
  { key: 'entry', label: t('designSystem.colEntry'), mono: true },
  { key: 'backend', label: t('designSystem.colBackend'), mono: true, hideBelow: 'lg' },
  { key: 'requests', label: t('designSystem.colRequests'), sortable: true, align: 'end' },
])
const keyValues = computed(() => [
  { key: 'entry', label: t('designSystem.colEntry'), value: 'https://emby.example.com', copy: true, mono: true },
  { key: 'backend', label: t('designSystem.colBackend'), value: 'http://127.0.0.1:8096', mono: true },
  { key: 'node', label: t('designSystem.fieldNode'), value: t('designSystem.nodeLocal') },
  { key: 'path', label: t('designSystem.kvPath'), value: t('designSystem.kvPathValue') },
  { key: 'cert', label: t('designSystem.kvCert'), value: 'Let’s Encrypt · 82d' },
  { key: 'updated', label: t('designSystem.kvUpdated'), value: '' },
])
const summaryItems = computed(() => [
  { key: 'address', label: t('designSystem.colEntry'), value: 'https://media.example.com', mono: true },
  { key: 'path', label: t('designSystem.kvPath'), value: t('designSystem.kvPathValue') },
  { key: 'cert', label: t('designSystem.kvCert'), value: t('designSystem.splitCertValue') },
])
const drawerRoutingItems = computed(() => keyValues.value.slice(0, 3))
const drawerRuntimeItems = computed(() => keyValues.value.slice(3))

const illustrations = ['services', 'nodes', 'certs', 'logs', 'search', 'plugins', 'generic']

const drawerOpen = ref(false)
const modalOpen = ref(false)
</script>

<style scoped>
.ds-preview {
  display: grid;
  gap: var(--page-gap);
  min-width: 0;
}

.ds-stack {
  display: grid;
  gap: var(--space-3);
  min-width: 0;
}

.ds-sub {
  margin: var(--space-2) 0 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
}

.ds-section-title {
  margin: 0 0 var(--space-3);
  color: var(--color-text-primary);
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
}

.ds-note {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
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

.ds-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-4);
  align-items: start;
}

.ds-swatches {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(13.5rem, 100%), 1fr));
  gap: var(--space-3);
}

.ds-swatch-group {
  display: grid;
  gap: var(--space-2);
}

.ds-swatch-group__label {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.ds-swatch {
  display: grid;
  grid-template-columns: 2.25rem minmax(0, 1fr);
  grid-template-rows: auto auto;
  column-gap: var(--space-2-5);
  row-gap: 2px;
  align-items: center;
  padding: var(--space-2) var(--space-2-5);
  border-radius: var(--radius-lg);
  box-shadow: inset 0 0 0 1px var(--color-border-subtle);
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
  font-size: var(--text-xs);
}

.ds-tones {
  display: grid;
  gap: var(--space-1-5);
  min-width: 0;
}

.ds-tones__row {
  display: grid;
  grid-template-columns: 5rem repeat(5, minmax(0, 1fr));
  align-items: center;
  gap: var(--space-2);
}

.ds-tones__row--head {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.ds-tones__name {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

.ds-tone {
  min-width: 0;
  padding: var(--space-1-5) var(--space-2-5);
  border-radius: var(--radius-pill);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ds-tone--text {
  background: var(--color-bg-surface);
  box-shadow: inset 0 0 0 1px var(--color-border-subtle);
}

.ds-type-scale {
  display: grid;
  gap: var(--space-2);
}

.ds-type-step {
  display: grid;
  grid-template-columns: 9rem minmax(0, 1fr);
  align-items: baseline;
  gap: var(--space-3);
}

.ds-type-step__meta {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.ds-type-step__sample {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-primary);
  line-height: var(--leading-tight);
}

.ds-mono {
  margin: 0;
  color: var(--color-text-secondary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  overflow-wrap: anywhere;
}

.ds-shapes {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(9rem, 100%), 1fr));
  gap: var(--space-4);
}

.ds-shape {
  display: grid;
  justify-items: start;
  gap: var(--space-1);
}

.ds-shape__box {
  width: 100%;
  height: 3.5rem;
  background: var(--color-primary-100);
}

.ds-shape__box--shadow {
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
}

.ds-shape__label {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

.ds-spacing {
  display: grid;
  gap: var(--space-1-5);
}

.ds-spacing__step {
  display: grid;
  grid-template-columns: 2.5rem minmax(0, 1fr);
  align-items: center;
  gap: var(--space-3);
}

.ds-spacing__bar {
  height: 0.625rem;
  border-radius: var(--radius-pill);
  background: var(--color-primary-300);
}

.ds-compare {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-4);
}

.ds-compare__pane {
  display: grid;
  gap: var(--space-2-5);
  padding: var(--space-4);
  border-radius: var(--radius-xl);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-canvas);
  color: var(--color-text-primary);
  min-width: 0;
}

.ds-compare__strip {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.ds-compare__chip {
  width: 1.5rem;
  height: 1.5rem;
  border-radius: var(--radius-xs);
  box-shadow: inset 0 0 0 1px var(--color-border-default);
}

.ds-compare__label {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.ds-compare__card {
  display: grid;
  gap: var(--space-2-5);
  padding: var(--space-4);
  border-radius: var(--radius-card);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
}

.ds-compare__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.ds-compare__text {
  margin: 0;
  color: var(--color-text-secondary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}

.ds-states {
  display: grid;
  gap: var(--space-4);
}

.ds-states__row {
  display: grid;
  grid-template-columns: 7rem minmax(0, 1fr);
  align-items: start;
  gap: var(--space-3);
}

.ds-states__name {
  margin: 0;
  padding-top: var(--space-5);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

.ds-states__cells {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(8rem, 1fr));
  gap: var(--space-3);
  margin: 0;
  padding: 0;
  list-style: none;
}

.ds-states__cells--fields {
  grid-template-columns: repeat(auto-fill, minmax(11rem, 1fr));
}

.ds-states__cell {
  display: grid;
  justify-items: start;
  gap: var(--space-1-5);
  min-width: 0;
}

.ds-states__cells--fields .ds-states__cell {
  justify-items: stretch;
}

.ds-states__caption {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

/* Static pseudo-states for the gallery: mirror the :hover / :focus-visible
   styles so every state is visible in one screenshot. */
.ds-force-hover :deep(.btn--primary) {
  background: var(--color-button-hover-bg);
}

.ds-force-hover :deep(.btn--secondary) {
  background: var(--color-bg-hover);
  border-color: var(--color-border-control-hover);
}

.ds-force-hover :deep(.btn--ghost) {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.ds-force-hover :deep(.btn--danger-soft) {
  background: color-mix(in srgb, var(--color-danger) 16%, transparent);
}

.ds-force-hover :deep(.btn--danger) {
  background: color-mix(in srgb, var(--color-danger-solid) 88%, black);
}

.ds-force-hover :deep(input),
.ds-force-hover :deep(.base-select__trigger) {
  border-color: var(--color-border-control-hover);
}

.ds-force-focus :deep(.btn),
.ds-force-focus :deep(.base-select__trigger),
.ds-force-focus--switch :deep(.base-switch__control) {
  box-shadow: var(--shadow-focus);
}

.ds-force-focus :deep(input:not([type='checkbox'])) {
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.ds-inline-help {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  align-self: end;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}

.ds-pills {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
}

.ds-tiles {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(16rem, 100%), 1fr));
  gap: var(--space-4);
}

.ds-list {
  margin-top: var(--space-1);
}

.ds-meta {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  min-width: 0;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  white-space: nowrap;
}

.ds-kv {
  padding: var(--space-4);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.ds-layout {
  min-width: 0;
}

.ds-illustrations {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(7rem, 1fr));
  gap: var(--space-4);
}

.ds-illustration {
  display: grid;
  justify-items: center;
  gap: var(--space-1-5);
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.ds-skeleton-rect {
  margin-top: var(--space-4);
}

.ds-drawer-switch {
  margin-top: var(--space-3);
}

@media (max-width: 900px) {
  .ds-grid,
  .ds-compare {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 640px) {
  .ds-states__row {
    grid-template-columns: minmax(0, 1fr);
    gap: var(--space-2);
  }

  .ds-states__name {
    padding-top: 0;
  }

  .ds-type-step {
    grid-template-columns: minmax(0, 1fr);
    gap: 0;
  }

  .ds-tones__row {
    grid-template-columns: 3.5rem repeat(5, minmax(0, 1fr));
    gap: var(--space-1);
  }
}
</style>
