<template>
  <div class="logs-page">
    <!-- Page Header -->
    <header class="logs-page__header">
      <div class="logs-page__heading">
        <h1 class="logs-page__title">{{ t('logs.title') }}</h1>
        <p class="logs-page__desc">{{ t('logs.desc') }}</p>
      </div>

      <div class="logs-page__header-actions">
        <button
          type="button"
          class="logs-auto-refresh"
          :class="{
            'logs-auto-refresh--active': autoRefreshEnabled,
            'logs-auto-refresh--paused': autoRefreshPaused && !autoRefreshEnabled
          }"
          :aria-pressed="autoRefreshEnabled ? 'true' : 'false'"
          data-testid="logs-auto-refresh-toggle"
          @click="toggleAutoRefresh"
        >
          <span class="logs-auto-refresh__dot" aria-hidden="true" />
          <span class="logs-auto-refresh__label">{{ autoRefreshLabel }}</span>
        </button>
      </div>
    </header>

    <!-- 3-in-1 Segmented View Tabs -->
    <div class="logs-tabs" role="tablist" :aria-label="t('logs.tabsAria')">
      <button
        type="button"
        role="tab"
        class="logs-tabs__item"
        :class="{ 'logs-tabs__item--active': activeTab === 'access' }"
        :aria-selected="activeTab === 'access' ? 'true' : 'false'"
        data-testid="logs-tab-access"
        @click="selectTab('access')"
      >
        {{ t('logs.tabAccess') }}
      </button>
      <button
        type="button"
        role="tab"
        class="logs-tabs__item"
        :class="{ 'logs-tabs__item--active': activeTab === 'runtime' }"
        :aria-selected="activeTab === 'runtime' ? 'true' : 'false'"
        data-testid="logs-tab-runtime"
        @click="selectTab('runtime')"
      >
        {{ t('logs.tabRuntime') }}
      </button>
      <button
        type="button"
        role="tab"
        class="logs-tabs__item"
        :class="{ 'logs-tabs__item--active': activeTab === 'audit' }"
        :aria-selected="activeTab === 'audit' ? 'true' : 'false'"
        data-testid="logs-tab-audit"
        @click="selectTab('audit')"
      >
        {{ t('logs.tabAudit') }}
      </button>
    </div>

    <!-- =========================================================
         1. PROXY ACCESS LOGS PANEL
         ========================================================= -->
    <section v-if="activeTab === 'access'" class="logs-panel" data-testid="logs-panel-access">
      <!-- Summary Metrics Strip -->
      <div class="logs-metrics" data-testid="logs-metrics-strip">
        <div class="logs-metric">
          <span class="logs-metric__label">{{ t('logs.metricTotal') }}</span>
          <strong class="logs-metric__value logs-mono">{{ filteredAccessEntries.length }}</strong>
        </div>
        <div class="logs-metric" :class="{ 'logs-metric--danger': accessErrorCount > 0 }">
          <span class="logs-metric__label">{{ t('logs.metricErrors') }}</span>
          <strong class="logs-metric__value logs-mono">{{ accessErrorCount }}</strong>
        </div>
        <div class="logs-metric">
          <span class="logs-metric__label">{{ t('logs.metricAvgLatency') }}</span>
          <strong class="logs-metric__value logs-mono">{{ accessAvgLatencyLabel }}</strong>
        </div>
        <div class="logs-metric">
          <span class="logs-metric__label">{{ t('logs.metricTraffic') }}</span>
          <strong class="logs-metric__value logs-mono">{{ accessTrafficSummary }}</strong>
        </div>
      </div>

      <!-- Unified Nova Filter Toolbar -->
      <form class="logs-toolbar" @submit.prevent="loadAccessLogs()">
        <div class="logs-toolbar__row">
          <div class="logs-field logs-field--agent">
            <div class="logs-field__header">
              <span class="logs-field__label">{{ t('logs.agentLabel') }}</span>
              <span
                v-if="selectedAgent"
                class="logs-agent-state"
                :class="selectedAgentOnline ? 'logs-agent-state--online' : 'logs-agent-state--offline'"
                data-testid="access-agent-status"
              >
                <span class="logs-agent-state__dot" aria-hidden="true" />
                {{ selectedAgentOnline ? t('common.online') : t('common.offline') }}
              </span>
            </div>
            <BaseSelect
              :model-value="selectedAgentId"
              :options="agentOptions"
              :aria-label="t('logs.agentLabel')"
              :placeholder="t('logs.noAgents')"
              :disabled="!agents.length"
              data-testid="access-filter-agent"
              @update:model-value="handleAgentChange"
            />
          </div>

          <div class="logs-field logs-field--compact">
            <span class="logs-field__label">{{ t('logs.protocolLabel') }}</span>
            <BaseSelect
              :model-value="accessFilter.protocol"
              :options="protocolOptions"
              :aria-label="t('logs.protocolLabel')"
              :placeholder="t('logs.allProtocols')"
              data-testid="access-filter-protocol"
              @update:model-value="handleAccessProtocolChange"
            />
          </div>

          <div class="logs-field logs-field--rule">
            <span class="logs-field__label">{{ t('logs.ruleFilterLabel') }}</span>
            <BaseSelect
              :model-value="accessFilter.ruleId"
              :options="accessRuleOptions"
              :aria-label="t('logs.ruleFilterLabel')"
              :placeholder="t('logs.allRules')"
              data-testid="access-filter-rule"
              @update:model-value="handleAccessRuleChange"
            />
          </div>

          <label class="logs-field logs-field--grow">
            <span class="logs-field__label">{{ t('logs.keywordLabel') }}</span>
            <input
              v-model.trim="accessFilter.q"
              type="search"
              class="logs-text-input"
              :placeholder="t('logs.accessKeywordPlaceholder')"
              data-testid="access-filter-q"
            />
          </label>

          <div class="logs-toolbar__actions">
            <BaseButton
              v-if="hasAccessFilters"
              type="button"
              variant="secondary"
              size="md"
              :disabled="accessLoading"
              data-testid="access-reset-filters-btn"
              @click="resetAccessFilters"
            >
              {{ t('logs.resetFilters') }}
            </BaseButton>
            <BaseButton
              type="submit"
              variant="primary"
              size="md"
              :loading="accessLoading"
              data-testid="access-refresh-btn"
            >
              {{ accessLoading ? t('common.querying') : t('common.refresh') }}
            </BaseButton>
          </div>
        </div>

        <!-- Quick Filter Pills Row -->
        <div class="logs-toolbar__pills">
          <div class="logs-pill-group" role="group" :aria-label="t('logs.statusLabel')" data-testid="access-filter-status">
            <span class="logs-pill-group__label">{{ t('logs.statusLabel') }}</span>
            <div class="logs-pill-group__items">
              <button
                v-for="pill in accessStatusPills"
                :key="pill.key"
                type="button"
                class="logs-pill"
                :class="[
                  pill.tone ? `logs-pill--${pill.tone}` : null,
                  { 'logs-pill--active': accessFilter.statusClass === pill.value }
                ]"
                :aria-pressed="accessFilter.statusClass === pill.value ? 'true' : 'false'"
                :data-testid="`access-status-pill-${pill.key}`"
                @click="selectAccessStatus(pill.value)"
              >
                {{ pill.label }}
              </button>
            </div>
          </div>

          <div class="logs-pill-group" role="group" :aria-label="t('logs.timeRangeLabel')" data-testid="access-filter-time-range">
            <span class="logs-pill-group__label">{{ t('logs.timeRangeLabel') }}</span>
            <div class="logs-pill-group__items">
              <button
                v-for="pill in timeRangePills"
                :key="pill.key"
                type="button"
                class="logs-pill"
                :class="{ 'logs-pill--active': accessFilter.timeRange === pill.value }"
                :aria-pressed="accessFilter.timeRange === pill.value ? 'true' : 'false'"
                :data-testid="`access-time-pill-${pill.key}`"
                @click="selectAccessTimeRange(pill.value)"
              >
                {{ pill.label }}
              </button>
            </div>
          </div>
        </div>

        <!-- Custom Time Inputs -->
        <div v-if="accessFilter.timeRange === 'custom'" class="logs-custom-time">
          <label class="logs-field">
            <span class="logs-field__label">{{ t('logs.startTime') }}</span>
            <input
              v-model="accessFilter.since"
              type="datetime-local"
              class="logs-text-input"
              data-testid="access-filter-since"
            />
          </label>
          <label class="logs-field">
            <span class="logs-field__label">{{ t('logs.endTime') }}</span>
            <input
              v-model="accessFilter.until"
              type="datetime-local"
              class="logs-text-input"
              data-testid="access-filter-until"
            />
          </label>
          <BaseButton type="submit" variant="secondary" size="sm" :disabled="accessLoading">
            {{ t('logs.applyCustomTime') }}
          </BaseButton>
        </div>
      </form>

      <!-- Access Status Banners -->
      <div v-if="accessOfflineNotice" class="logs-banner logs-banner--warn" role="status" data-testid="logs-agent-offline">
        <strong>{{ t('logs.offlinePrefix') }}</strong>{{ accessOfflineNotice }}
      </div>
      <div v-else-if="effectiveAccessError" class="logs-banner logs-banner--error logs-banner--with-action" role="alert" data-testid="logs-access-error">
        <span>{{ effectiveAccessError }}</span>
        <BaseButton
          type="button"
          variant="secondary"
          size="sm"
          :disabled="accessLoading"
          data-testid="access-retry-btn"
          @click="loadAccessLogs()"
        >
          {{ t('common.retry') }}
        </BaseButton>
      </div>
      <div v-else-if="accessLogEnabled === false" class="logs-banner logs-banner--warn" role="status" data-testid="logs-access-disabled">
        <strong>{{ t('logs.accessDisabledTitle') }}</strong>{{ t('logs.accessDisabledDesc') }}
      </div>
      <div v-if="accessTruncated && filteredAccessEntries.length > 0" class="logs-banner logs-banner--info" role="status">
        {{ t('logs.truncatedHint', { count: accessEntries.length }) }}
      </div>

      <!-- Desktop Table -->
      <div class="logs-table-wrap">
        <table class="logs-table logs-table--access" data-testid="access-logs-table">
          <colgroup>
            <col class="logs-col--access-time" />
            <col class="logs-col--access-rule" />
            <col class="logs-col--access-target" />
            <col class="logs-col--access-status" />
            <col class="logs-col--access-duration" />
            <col class="logs-col--access-traffic" />
          </colgroup>
          <thead>
            <tr>
              <th>{{ t('logs.colTimeClient') }}</th>
              <th>{{ t('logs.colProtoRule') }}</th>
              <th>{{ t('logs.colRequestTarget') }}</th>
              <th>{{ t('logs.statusLabel') }}</th>
              <th>{{ t('logs.colDuration') }}</th>
              <th>{{ t('logs.colTraffic') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="accessLoading && !pagedAccessEntries.length">
              <td colspan="6" class="logs-empty">{{ t('logs.loadingLogs') }}</td>
            </tr>
            <tr v-else-if="!accessLoading && !pagedAccessEntries.length">
              <td colspan="6" class="logs-empty">
                <div class="logs-empty-state">
                  <span>{{ hasAccessFilters ? t('logs.emptyAccessFiltered') : t('logs.emptyAccess') }}</span>
                  <BaseButton
                    v-if="hasAccessFilters"
                    type="button"
                    variant="secondary"
                    size="sm"
                    data-testid="access-empty-clear-filters-btn"
                    @click="resetAccessFilters"
                  >
                    {{ t('logs.clearFiltersBtn') }}
                  </BaseButton>
                </div>
              </td>
            </tr>
            <tr
              v-for="(entry, idx) in pagedAccessEntries"
              :key="`${entry.timestamp}-${idx}`"
              class="logs-row"
              tabindex="0"
              :title="t('logs.inspectHint')"
              data-testid="access-log-row"
              @click="openDetail('access', entry)"
              @keydown.enter.prevent="openDetail('access', entry)"
              @keydown.space.prevent="openDetail('access', entry)"
            >
              <td class="logs-time-stack">
                <div class="logs-mono logs-time-cell logs-ellipsis" :title="formatTime(entry.timestamp)">
                  {{ formatTime(entry.timestamp) }}
                </div>
                <div class="logs-mono logs-subtext logs-ellipsis" :title="entry.client_ip || ''">
                  {{ entry.client_ip || '—' }}
                </div>
              </td>
              <td class="logs-rule-cell">
                <div class="logs-rule-top">
                  <BaseBadge tone="neutral" size="sm" mono>
                    {{ (entry.protocol || 'http').toUpperCase() }}
                  </BaseBadge>
                  <span v-if="entry.rule_id" class="logs-rule-id logs-mono">#{{ entry.rule_id }}</span>
                  <span v-else class="logs-muted logs-mono">—</span>
                </div>
                <div
                  v-if="entry.rule_id && resolveRuleLabel(entry)"
                  class="logs-rule-label"
                  :title="`${resolveRuleLabel(entry)} (#${entry.rule_id})`"
                >
                  {{ resolveRuleLabel(entry) }}
                </div>
              </td>
              <td class="logs-target">
                <div class="logs-target__main">
                  <span v-if="entry.method" class="logs-method" :class="methodClass(entry.method)">
                    {{ entry.method }}
                  </span>
                  <span class="logs-mono logs-target__text" :title="formatAccessTarget(entry)">
                    {{ formatAccessTarget(entry) }}
                  </span>
                </div>
                <div
                  v-if="entry.upstream"
                  class="logs-mono logs-target__upstream logs-ellipsis"
                  :title="entry.upstream"
                >
                  → {{ entry.upstream }}
                </div>
                <div v-if="entry.error" class="logs-target__err" :title="entry.error">{{ entry.error }}</div>
              </td>
              <td class="logs-nowrap">
                <BaseBadge :tone="accessStatusTone(entry)" size="sm" mono>
                  {{ entry.status ? `${entry.status}` : (entry.outcome || 'ok') }}
                </BaseBadge>
              </td>
              <td class="logs-mono logs-nowrap logs-ellipsis" :class="latencyClass(entry.duration_ms)">
                {{ entry.duration_ms != null ? `${entry.duration_ms} ms` : '—' }}
              </td>
              <td class="logs-mono logs-traffic-cell">
                <template v-if="entry.bytes_in || entry.bytes_out">
                  <div class="logs-traffic-line logs-ellipsis">↓ {{ formatBytes(entry.bytes_in) }}</div>
                  <div class="logs-traffic-line logs-subtext logs-ellipsis">↑ {{ formatBytes(entry.bytes_out) }}</div>
                </template>
                <span v-else class="logs-muted">—</span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <!-- Mobile Card List -->
      <div class="logs-card-list" data-testid="access-logs-cards">
        <div v-if="accessLoading && !pagedAccessEntries.length" class="logs-empty-card">
          {{ t('logs.loadingLogs') }}
        </div>
        <div v-else-if="!accessLoading && !pagedAccessEntries.length" class="logs-empty-card">
          <div class="logs-empty-state">
            <span>{{ hasAccessFilters ? t('logs.emptyAccessFiltered') : t('logs.emptyAccess') }}</span>
            <BaseButton
              v-if="hasAccessFilters"
              type="button"
              variant="secondary"
              size="sm"
              data-testid="access-card-empty-clear-filters-btn"
              @click="resetAccessFilters"
            >
              {{ t('logs.clearFiltersBtn') }}
            </BaseButton>
          </div>
        </div>
        <article
          v-for="(entry, idx) in pagedAccessEntries"
          :key="`card-${entry.timestamp}-${idx}`"
          class="logs-card"
          tabindex="0"
          data-testid="access-log-card"
          @click="openDetail('access', entry)"
          @keydown.enter.prevent="openDetail('access', entry)"
          @keydown.space.prevent="openDetail('access', entry)"
        >
          <div class="logs-card__top">
            <div class="logs-card__badges">
              <BaseBadge :tone="accessStatusTone(entry)" size="sm" mono>
                {{ entry.status ? `${entry.status}` : (entry.outcome || 'ok') }}
              </BaseBadge>
              <span v-if="entry.method" class="logs-method" :class="methodClass(entry.method)">
                {{ entry.method }}
              </span>
              <BaseBadge tone="neutral" size="sm" mono>
                {{ (entry.protocol || 'http').toUpperCase() }}
              </BaseBadge>
            </div>
            <span class="logs-mono logs-card__time">{{ formatTime(entry.timestamp) }}</span>
          </div>
          <div class="logs-card__main logs-mono">{{ formatAccessTarget(entry) }}</div>
          <div v-if="entry.upstream" class="logs-card__upstream logs-mono">→ {{ entry.upstream }}</div>
          <div v-if="entry.error" class="logs-target__err">{{ entry.error }}</div>
          <div class="logs-card__meta">
            <span v-if="entry.rule_id">
              {{ resolveRuleLabel(entry) ? `${resolveRuleLabel(entry)} (#${entry.rule_id})` : `#${entry.rule_id}` }}
            </span>
            <span v-if="entry.client_ip" class="logs-mono">{{ entry.client_ip }}</span>
            <span v-if="entry.duration_ms != null" class="logs-mono" :class="latencyClass(entry.duration_ms)">
              {{ entry.duration_ms }} ms
            </span>
            <span v-if="entry.bytes_in || entry.bytes_out" class="logs-mono">
              {{ formatBytePair(entry.bytes_in, entry.bytes_out) }}
            </span>
          </div>
        </article>
      </div>

      <!-- Access Pagination -->
      <div v-if="filteredAccessEntries.length > 0" class="logs-pagination" data-testid="access-pagination">
        <span class="logs-pagination__info">
          {{ t('logs.paginationSummary', { total: filteredAccessEntries.length, page: accessPage, totalPages: accessTotalPages }) }}
        </span>
        <div class="logs-pagination__controls">
          <div class="logs-pagination__size">
            <span>{{ t('logs.pageSizeLabel') }}</span>
            <BaseSelect
              :model-value="accessPageSize"
              :options="clientPageSizeOptions"
              size="sm"
              :aria-label="t('logs.pageSizeLabel')"
              :placeholder="String(accessPageSize)"
              data-testid="access-page-size"
              @update:model-value="handleAccessPageSizeChange"
            />
          </div>
          <BaseButton variant="secondary" size="sm" :disabled="accessPage <= 1" data-testid="access-first-btn" @click="accessPage = 1">
            {{ t('logs.firstPage') }}
          </BaseButton>
          <BaseButton variant="secondary" size="sm" :disabled="accessPage <= 1" data-testid="access-prev-btn" @click="accessPage = Math.max(1, accessPage - 1)">
            {{ t('logs.prevPage') }}
          </BaseButton>
          <BaseButton variant="secondary" size="sm" :disabled="accessPage >= accessTotalPages" data-testid="access-next-btn" @click="accessPage = Math.min(accessTotalPages, accessPage + 1)">
            {{ t('logs.nextPage') }}
          </BaseButton>
          <BaseButton variant="secondary" size="sm" :disabled="accessPage >= accessTotalPages" data-testid="access-last-btn" @click="accessPage = accessTotalPages">
            {{ t('logs.lastPage') }}
          </BaseButton>
        </div>
      </div>
    </section>

    <!-- =========================================================
         2. NODE RUNTIME LOGS PANEL
         ========================================================= -->
    <section v-else-if="activeTab === 'runtime'" class="logs-panel" data-testid="logs-panel-runtime">
      <!-- Summary Metrics Strip -->
      <div class="logs-metrics" data-testid="logs-metrics-strip">
        <div class="logs-metric">
          <span class="logs-metric__label">{{ t('logs.metricTotal') }}</span>
          <strong class="logs-metric__value logs-mono">{{ runtimeEntries.length }}</strong>
        </div>
        <div class="logs-metric" :class="{ 'logs-metric--danger': runtimeErrorCount > 0 }">
          <span class="logs-metric__label">{{ t('logs.levelError') }}</span>
          <strong class="logs-metric__value logs-mono">{{ runtimeErrorCount }}</strong>
        </div>
        <div class="logs-metric" :class="{ 'logs-metric--warn': runtimeWarnCount > 0 }">
          <span class="logs-metric__label">{{ t('logs.metricWarnings') }}</span>
          <strong class="logs-metric__value logs-mono">{{ runtimeWarnCount }}</strong>
        </div>
        <div class="logs-metric">
          <span class="logs-metric__label">{{ t('logs.metricShown') }}</span>
          <strong class="logs-metric__value logs-mono">{{ pagedRuntimeEntries.length }} / {{ runtimeEntries.length }}</strong>
        </div>
      </div>

      <!-- Runtime Toolbar -->
      <form class="logs-toolbar" @submit.prevent="loadRuntimeLogs()">
        <div class="logs-toolbar__row">
          <div class="logs-field logs-field--agent">
            <div class="logs-field__header">
              <span class="logs-field__label">{{ t('logs.agentLabel') }}</span>
              <span
                v-if="selectedAgent"
                class="logs-agent-state"
                :class="selectedAgentOnline ? 'logs-agent-state--online' : 'logs-agent-state--offline'"
                data-testid="runtime-agent-status"
              >
                <span class="logs-agent-state__dot" aria-hidden="true" />
                {{ selectedAgentOnline ? t('common.online') : t('common.offline') }}
              </span>
            </div>
            <BaseSelect
              :model-value="selectedAgentId"
              :options="agentOptions"
              :aria-label="t('logs.agentLabel')"
              :placeholder="t('logs.noAgents')"
              :disabled="!agents.length"
              data-testid="runtime-filter-agent"
              @update:model-value="handleAgentChange"
            />
          </div>

          <label class="logs-field logs-field--grow">
            <span class="logs-field__label">{{ t('logs.keywordLabel') }}</span>
            <input
              v-model.trim="runtimeFilter.q"
              type="search"
              class="logs-text-input"
              :placeholder="t('logs.runtimeKeywordPlaceholder')"
              data-testid="runtime-filter-q"
            />
          </label>

          <div class="logs-toolbar__actions">
            <BaseButton
              v-if="hasRuntimeFilters"
              type="button"
              variant="secondary"
              size="md"
              :disabled="runtimeLoading"
              data-testid="runtime-reset-filters-btn"
              @click="resetRuntimeFilters"
            >
              {{ t('logs.resetFilters') }}
            </BaseButton>
            <BaseButton
              type="submit"
              variant="primary"
              size="md"
              :loading="runtimeLoading"
              data-testid="runtime-refresh-btn"
            >
              {{ runtimeLoading ? t('common.querying') : t('common.refresh') }}
            </BaseButton>
          </div>
        </div>

        <div class="logs-toolbar__pills">
          <div class="logs-pill-group" role="group" :aria-label="t('logs.levelLabel')" data-testid="runtime-filter-level">
            <span class="logs-pill-group__label">{{ t('logs.levelLabel') }}</span>
            <div class="logs-pill-group__items">
              <button
                v-for="pill in runtimeLevelPills"
                :key="pill.key"
                type="button"
                class="logs-pill"
                :class="[
                  pill.tone ? `logs-pill--${pill.tone}` : null,
                  { 'logs-pill--active': runtimeFilter.level === pill.value }
                ]"
                :aria-pressed="runtimeFilter.level === pill.value ? 'true' : 'false'"
                :data-testid="`runtime-level-pill-${pill.key}`"
                @click="selectRuntimeLevel(pill.value)"
              >
                {{ pill.label }}
              </button>
            </div>
          </div>

          <div class="logs-pill-group" role="group" :aria-label="t('logs.timeRangeLabel')" data-testid="runtime-filter-time-range">
            <span class="logs-pill-group__label">{{ t('logs.timeRangeLabel') }}</span>
            <div class="logs-pill-group__items">
              <button
                v-for="pill in timeRangePills"
                :key="pill.key"
                type="button"
                class="logs-pill"
                :class="{ 'logs-pill--active': runtimeFilter.timeRange === pill.value }"
                :aria-pressed="runtimeFilter.timeRange === pill.value ? 'true' : 'false'"
                :data-testid="`runtime-time-pill-${pill.key}`"
                @click="selectRuntimeTimeRange(pill.value)"
              >
                {{ pill.label }}
              </button>
            </div>
          </div>
        </div>

        <div v-if="runtimeFilter.timeRange === 'custom'" class="logs-custom-time">
          <label class="logs-field">
            <span class="logs-field__label">{{ t('logs.startTime') }}</span>
            <input
              v-model="runtimeFilter.since"
              type="datetime-local"
              class="logs-text-input"
              data-testid="runtime-filter-since"
            />
          </label>
          <label class="logs-field">
            <span class="logs-field__label">{{ t('logs.endTime') }}</span>
            <input
              v-model="runtimeFilter.until"
              type="datetime-local"
              class="logs-text-input"
              data-testid="runtime-filter-until"
            />
          </label>
          <BaseButton type="submit" variant="secondary" size="sm" :disabled="runtimeLoading">
            {{ t('logs.applyCustomTime') }}
          </BaseButton>
        </div>
      </form>

      <!-- Runtime Banners -->
      <div v-if="runtimeOfflineNotice" class="logs-banner logs-banner--warn" role="status" data-testid="logs-agent-offline">
        <strong>{{ t('logs.offlinePrefix') }}</strong>{{ runtimeOfflineNotice }}
      </div>
      <div v-else-if="effectiveRuntimeError" class="logs-banner logs-banner--error logs-banner--with-action" role="alert" data-testid="logs-runtime-error">
        <span>{{ effectiveRuntimeError }}</span>
        <BaseButton
          type="button"
          variant="secondary"
          size="sm"
          :disabled="runtimeLoading"
          data-testid="runtime-retry-btn"
          @click="loadRuntimeLogs()"
        >
          {{ t('common.retry') }}
        </BaseButton>
      </div>
      <div v-if="runtimeTruncated && runtimeEntries.length > 0" class="logs-banner logs-banner--info" role="status">
        {{ t('logs.truncatedHint', { count: runtimeEntries.length }) }}
      </div>

      <!-- Runtime Desktop Table -->
      <div class="logs-table-wrap">
        <table class="logs-table logs-table--runtime" data-testid="runtime-logs-table">
          <colgroup>
            <col class="logs-col--runtime-time" />
            <col class="logs-col--runtime-level" />
            <col class="logs-col--runtime-source" />
            <col class="logs-col--runtime-message" />
          </colgroup>
          <thead>
            <tr>
              <th>{{ t('logs.colTime') }}</th>
              <th>{{ t('logs.colLevel') }}</th>
              <th>{{ t('logs.colSource') }}</th>
              <th>{{ t('logs.colMessage') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="runtimeLoading && !pagedRuntimeEntries.length">
              <td colspan="4" class="logs-empty">{{ t('logs.loadingLogs') }}</td>
            </tr>
            <tr v-else-if="!runtimeLoading && !pagedRuntimeEntries.length">
              <td colspan="4" class="logs-empty">
                <div class="logs-empty-state">
                  <span>{{ hasRuntimeFilters ? t('logs.emptyRuntimeFiltered') : t('logs.emptyRuntime') }}</span>
                  <BaseButton
                    v-if="hasRuntimeFilters"
                    type="button"
                    variant="secondary"
                    size="sm"
                    data-testid="runtime-empty-clear-filters-btn"
                    @click="resetRuntimeFilters"
                  >
                    {{ t('logs.clearFiltersBtn') }}
                  </BaseButton>
                </div>
              </td>
            </tr>
            <tr
              v-for="(entry, idx) in pagedRuntimeEntries"
              :key="`${entry.timestamp}-${idx}`"
              class="logs-row"
              tabindex="0"
              :title="t('logs.inspectHint')"
              data-testid="runtime-log-row"
              @click="openDetail('runtime', entry)"
              @keydown.enter.prevent="openDetail('runtime', entry)"
              @keydown.space.prevent="openDetail('runtime', entry)"
            >
              <td class="logs-mono logs-time-cell logs-ellipsis" :title="formatTime(entry.timestamp)">
                {{ formatTime(entry.timestamp) }}
              </td>
              <td class="logs-nowrap">
                <BaseBadge :tone="runtimeLevelTone(entry.level)" size="sm" mono>
                  {{ (entry.level || 'info').toUpperCase() }}
                </BaseBadge>
              </td>
              <td class="logs-mono logs-source-cell logs-ellipsis" :title="entry.source || ''">
                {{ entry.source || '—' }}
              </td>
              <td class="logs-message-cell">
                <span class="logs-mono logs-message-text">{{ entry.message || '—' }}</span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <!-- Runtime Mobile Card List -->
      <div class="logs-card-list" data-testid="runtime-logs-cards">
        <div v-if="runtimeLoading && !pagedRuntimeEntries.length" class="logs-empty-card">
          {{ t('logs.loadingLogs') }}
        </div>
        <div v-else-if="!runtimeLoading && !pagedRuntimeEntries.length" class="logs-empty-card">
          <div class="logs-empty-state">
            <span>{{ hasRuntimeFilters ? t('logs.emptyRuntimeFiltered') : t('logs.emptyRuntime') }}</span>
            <BaseButton
              v-if="hasRuntimeFilters"
              type="button"
              variant="secondary"
              size="sm"
              data-testid="runtime-card-empty-clear-filters-btn"
              @click="resetRuntimeFilters"
            >
              {{ t('logs.clearFiltersBtn') }}
            </BaseButton>
          </div>
        </div>
        <article
          v-for="(entry, idx) in pagedRuntimeEntries"
          :key="`rt-card-${entry.timestamp}-${idx}`"
          class="logs-card"
          tabindex="0"
          data-testid="runtime-log-card"
          @click="openDetail('runtime', entry)"
          @keydown.enter.prevent="openDetail('runtime', entry)"
          @keydown.space.prevent="openDetail('runtime', entry)"
        >
          <div class="logs-card__top">
            <div class="logs-card__badges">
              <BaseBadge :tone="runtimeLevelTone(entry.level)" size="sm" mono>
                {{ (entry.level || 'info').toUpperCase() }}
              </BaseBadge>
              <span v-if="entry.source" class="logs-mono logs-card__source">{{ entry.source }}</span>
            </div>
            <span class="logs-mono logs-card__time">{{ formatTime(entry.timestamp) }}</span>
          </div>
          <div class="logs-card__main logs-mono logs-message-text">{{ entry.message || '—' }}</div>
        </article>
      </div>

      <!-- Runtime Pagination -->
      <div v-if="runtimeEntries.length > 0" class="logs-pagination" data-testid="runtime-pagination">
        <span class="logs-pagination__info">
          {{ t('logs.paginationSummary', { total: runtimeEntries.length, page: runtimePage, totalPages: runtimeTotalPages }) }}
        </span>
        <div class="logs-pagination__controls">
          <div class="logs-pagination__size">
            <span>{{ t('logs.pageSizeLabel') }}</span>
            <BaseSelect
              :model-value="runtimePageSize"
              :options="clientPageSizeOptions"
              size="sm"
              :aria-label="t('logs.pageSizeLabel')"
              :placeholder="String(runtimePageSize)"
              data-testid="runtime-page-size"
              @update:model-value="handleRuntimePageSizeChange"
            />
          </div>
          <BaseButton variant="secondary" size="sm" :disabled="runtimePage <= 1" data-testid="runtime-first-btn" @click="runtimePage = 1">
            {{ t('logs.firstPage') }}
          </BaseButton>
          <BaseButton variant="secondary" size="sm" :disabled="runtimePage <= 1" data-testid="runtime-prev-btn" @click="runtimePage = Math.max(1, runtimePage - 1)">
            {{ t('logs.prevPage') }}
          </BaseButton>
          <BaseButton variant="secondary" size="sm" :disabled="runtimePage >= runtimeTotalPages" data-testid="runtime-next-btn" @click="runtimePage = Math.min(runtimeTotalPages, runtimePage + 1)">
            {{ t('logs.nextPage') }}
          </BaseButton>
          <BaseButton variant="secondary" size="sm" :disabled="runtimePage >= runtimeTotalPages" data-testid="runtime-last-btn" @click="runtimePage = runtimeTotalPages">
            {{ t('logs.lastPage') }}
          </BaseButton>
        </div>
      </div>
    </section>

    <!-- =========================================================
         3. GLOBAL AUDIT LOGS PANEL
         ========================================================= -->
    <section v-else class="logs-panel" data-testid="logs-panel-audit">
      <!-- Summary Metrics Strip -->
      <div class="logs-metrics" data-testid="logs-metrics-strip">
        <div class="logs-metric">
          <span class="logs-metric__label">{{ t('logs.metricTotal') }}</span>
          <strong class="logs-metric__value logs-mono">{{ auditTotal }}</strong>
        </div>
        <div class="logs-metric logs-metric--success">
          <span class="logs-metric__label">{{ t('logs.metricSucceeded') }}</span>
          <strong class="logs-metric__value logs-mono">{{ auditSucceededCount }}</strong>
        </div>
        <div class="logs-metric" :class="{ 'logs-metric--danger': auditFailureCount > 0 }">
          <span class="logs-metric__label">{{ t('logs.metricErrors') }}</span>
          <strong class="logs-metric__value logs-mono">{{ auditFailureCount }}</strong>
        </div>
        <div class="logs-metric">
          <span class="logs-metric__label">{{ t('logs.metricPage') }}</span>
          <strong class="logs-metric__value logs-mono">{{ auditPage }} / {{ auditTotalPages }}</strong>
        </div>
      </div>

      <!-- Audit Toolbar -->
      <form class="logs-toolbar" @submit.prevent="loadAuditLogs(1)">
        <div class="logs-toolbar__row">
          <div class="logs-field logs-field--compact">
            <span class="logs-field__label">{{ t('logs.resourceKindLabel') }}</span>
            <BaseSelect
              :model-value="auditFilter.targetKind"
              :options="auditKindOptions"
              :aria-label="t('logs.resourceKindLabel')"
              :placeholder="t('logs.allResources')"
              data-testid="audit-filter-kind"
              @update:model-value="handleAuditKindChange"
            />
          </div>

          <label class="logs-field logs-field--grow">
            <span class="logs-field__label">{{ t('logs.auditKeywordLabel') }}</span>
            <input
              v-model.trim="auditFilter.q"
              type="search"
              class="logs-text-input"
              :placeholder="t('logs.auditKeywordPlaceholder')"
              data-testid="audit-filter-q"
            />
          </label>

          <div class="logs-toolbar__actions">
            <BaseButton
              v-if="hasAuditFilters"
              type="button"
              variant="secondary"
              size="md"
              :disabled="auditLoading"
              data-testid="audit-reset-filters-btn"
              @click="resetAuditFilters"
            >
              {{ t('logs.resetFilters') }}
            </BaseButton>
            <BaseButton
              type="submit"
              variant="primary"
              size="md"
              :loading="auditLoading"
              data-testid="audit-refresh-btn"
            >
              {{ auditLoading ? t('common.querying') : t('common.refresh') }}
            </BaseButton>
            <BaseButton
              type="button"
              variant="danger-soft"
              size="md"
              :disabled="auditLoading || auditClearing || auditTotal === 0"
              data-testid="audit-clear-btn"
              @click="confirmClearAudit = true"
            >
              {{ auditClearing ? t('logs.clearingAudit') : t('logs.clearAuditBtn') }}
            </BaseButton>
          </div>
        </div>

        <div class="logs-toolbar__pills">
          <div class="logs-pill-group" role="group" :aria-label="t('logs.resultLabel')" data-testid="audit-filter-result">
            <span class="logs-pill-group__label">{{ t('logs.resultLabel') }}</span>
            <div class="logs-pill-group__items">
              <button
                v-for="pill in auditResultPills"
                :key="pill.key"
                type="button"
                class="logs-pill"
                :class="[
                  pill.tone ? `logs-pill--${pill.tone}` : null,
                  { 'logs-pill--active': auditFilter.result === pill.value }
                ]"
                :aria-pressed="auditFilter.result === pill.value ? 'true' : 'false'"
                :data-testid="`audit-result-pill-${pill.key}`"
                @click="selectAuditResult(pill.value)"
              >
                {{ pill.label }}
              </button>
            </div>
          </div>

          <div class="logs-pill-group" role="group" :aria-label="t('logs.timeRangeLabel')" data-testid="audit-filter-time-range">
            <span class="logs-pill-group__label">{{ t('logs.timeRangeLabel') }}</span>
            <div class="logs-pill-group__items">
              <button
                v-for="pill in timeRangePills"
                :key="pill.key"
                type="button"
                class="logs-pill"
                :class="{ 'logs-pill--active': auditFilter.timeRange === pill.value }"
                :aria-pressed="auditFilter.timeRange === pill.value ? 'true' : 'false'"
                :data-testid="`audit-time-pill-${pill.key}`"
                @click="selectAuditTimeRange(pill.value)"
              >
                {{ pill.label }}
              </button>
            </div>
          </div>
        </div>

        <div v-if="auditFilter.timeRange === 'custom'" class="logs-custom-time">
          <label class="logs-field">
            <span class="logs-field__label">{{ t('logs.startTime') }}</span>
            <input
              v-model="auditFilter.since"
              type="datetime-local"
              class="logs-text-input"
              data-testid="audit-filter-since"
            />
          </label>
          <label class="logs-field">
            <span class="logs-field__label">{{ t('logs.endTime') }}</span>
            <input
              v-model="auditFilter.until"
              type="datetime-local"
              class="logs-text-input"
              data-testid="audit-filter-until"
            />
          </label>
          <BaseButton type="submit" variant="secondary" size="sm" :disabled="auditLoading">
            {{ t('logs.applyCustomTime') }}
          </BaseButton>
        </div>
      </form>

      <!-- Audit Confirm Clear Banner -->
      <div v-if="confirmClearAudit" class="logs-banner logs-banner--warn logs-confirm-bar" role="alertdialog" data-testid="audit-clear-confirm-banner">
        <span>{{ t('logs.clearAuditConfirm', { total: auditTotal }) }}</span>
        <div class="logs-confirm-bar__actions">
          <BaseButton
            type="button"
            variant="danger"
            size="sm"
            :loading="auditClearing"
            data-testid="audit-clear-confirm-btn"
            @click="handleClearAuditLogs"
          >
            {{ auditClearing ? t('logs.clearingAudit') : t('logs.clearAuditConfirmBtn') }}
          </BaseButton>
          <BaseButton
            type="button"
            variant="secondary"
            size="sm"
            :disabled="auditClearing"
            data-testid="audit-clear-cancel-btn"
            @click="confirmClearAudit = false"
          >
            {{ t('logs.clearAuditCancelBtn') }}
          </BaseButton>
        </div>
      </div>

      <div v-if="auditNotice" class="logs-banner logs-banner--info" role="status" data-testid="logs-audit-notice">
        {{ auditNotice }}
      </div>
      <div v-if="auditError" class="logs-banner logs-banner--error logs-banner--with-action" role="alert" data-testid="logs-audit-error">
        <span>{{ auditError }}</span>
        <BaseButton
          type="button"
          variant="secondary"
          size="sm"
          :disabled="auditLoading"
          data-testid="audit-retry-btn"
          @click="loadAuditLogs(auditPage)"
        >
          {{ t('common.retry') }}
        </BaseButton>
      </div>

      <!-- Audit Desktop Table -->
      <div class="logs-table-wrap">
        <table class="logs-table logs-table--audit" data-testid="audit-logs-table">
          <colgroup>
            <col class="logs-col--audit-time" />
            <col class="logs-col--audit-actor" />
            <col class="logs-col--audit-action" />
            <col class="logs-col--audit-target" />
            <col class="logs-col--audit-result" />
            <col class="logs-col--audit-meta" />
          </colgroup>
          <thead>
            <tr>
              <th>{{ t('logs.colTime') }}</th>
              <th>{{ t('logs.colActor') }}</th>
              <th>{{ t('logs.colAction') }}</th>
              <th>{{ t('logs.colTarget') }}</th>
              <th>{{ t('logs.colResult') }}</th>
              <th>{{ t('logs.colMetadata') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="auditLoading && !auditEvents.length">
              <td colspan="6" class="logs-empty">{{ t('logs.loadingLogs') }}</td>
            </tr>
            <tr v-else-if="!auditLoading && !auditEvents.length">
              <td colspan="6" class="logs-empty">
                <div class="logs-empty-state">
                  <span>{{ hasAuditFilters ? t('logs.emptyAuditFiltered') : t('logs.emptyAudit') }}</span>
                  <BaseButton
                    v-if="hasAuditFilters"
                    type="button"
                    variant="secondary"
                    size="sm"
                    data-testid="audit-empty-clear-filters-btn"
                    @click="resetAuditFilters"
                  >
                    {{ t('logs.clearFiltersBtn') }}
                  </BaseButton>
                </div>
              </td>
            </tr>
            <tr
              v-for="ev in auditEvents"
              :key="ev.id"
              class="logs-row"
              tabindex="0"
              :title="t('logs.inspectHint')"
              data-testid="audit-log-row"
              @click="openDetail('audit', ev)"
              @keydown.enter.prevent="openDetail('audit', ev)"
              @keydown.space.prevent="openDetail('audit', ev)"
            >
              <td class="logs-mono logs-time-cell logs-ellipsis" :title="formatTime(ev.created_at)">
                {{ formatTime(ev.created_at) }}
              </td>
              <td class="logs-mono logs-ellipsis" :title="ev.actor_id || 'bootstrap'">
                {{ ev.actor_id || 'bootstrap' }}
              </td>
              <td class="logs-mono logs-action-cell">{{ ev.action }}</td>
              <td class="logs-mono logs-audit-target-cell">{{ formatAuditTarget(ev) }}</td>
              <td class="logs-nowrap">
                <BaseBadge :tone="auditResultTone(ev.result)" size="sm">
                  {{ formatAuditResultLabel(ev.result) }}
                </BaseBadge>
              </td>
              <td class="logs-meta-cell">
                <code class="logs-meta-code">{{ formatMetadataPreview(ev.metadata) }}</code>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <!-- Audit Mobile Card List -->
      <div class="logs-card-list" data-testid="audit-logs-cards">
        <div v-if="auditLoading && !auditEvents.length" class="logs-empty-card">
          {{ t('logs.loadingLogs') }}
        </div>
        <div v-else-if="!auditLoading && !auditEvents.length" class="logs-empty-card">
          <div class="logs-empty-state">
            <span>{{ hasAuditFilters ? t('logs.emptyAuditFiltered') : t('logs.emptyAudit') }}</span>
            <BaseButton
              v-if="hasAuditFilters"
              type="button"
              variant="secondary"
              size="sm"
              data-testid="audit-card-empty-clear-filters-btn"
              @click="resetAuditFilters"
            >
              {{ t('logs.clearFiltersBtn') }}
            </BaseButton>
          </div>
        </div>
        <article
          v-for="ev in auditEvents"
          :key="`audit-card-${ev.id}`"
          class="logs-card"
          tabindex="0"
          data-testid="audit-log-card"
          @click="openDetail('audit', ev)"
          @keydown.enter.prevent="openDetail('audit', ev)"
          @keydown.space.prevent="openDetail('audit', ev)"
        >
          <div class="logs-card__top">
            <div class="logs-card__badges">
              <BaseBadge :tone="auditResultTone(ev.result)" size="sm">
                {{ formatAuditResultLabel(ev.result) }}
              </BaseBadge>
              <span class="logs-mono logs-card__action">{{ ev.action }}</span>
            </div>
            <span class="logs-mono logs-card__time">{{ formatTime(ev.created_at) }}</span>
          </div>
          <div class="logs-card__meta">
            <span class="logs-mono">{{ ev.actor_id || 'bootstrap' }}</span>
            <span class="logs-mono">{{ formatAuditTarget(ev) }}</span>
          </div>
          <code v-if="ev.metadata && Object.keys(ev.metadata).length" class="logs-meta-code logs-card__meta-code">
            {{ formatMetadataPreview(ev.metadata) }}
          </code>
        </article>
      </div>

      <!-- Audit Pagination -->
      <div v-if="auditTotal > 0" class="logs-pagination" data-testid="audit-pagination">
        <span class="logs-pagination__info">
          {{ t('logs.paginationSummary', { total: auditTotal, page: auditPage, totalPages: auditTotalPages }) }}
        </span>
        <div class="logs-pagination__controls">
          <div class="logs-pagination__size">
            <span>{{ t('logs.pageSizeLabel') }}</span>
            <BaseSelect
              :model-value="auditPageSize"
              :options="auditPageSizeOptions"
              size="sm"
              :aria-label="t('logs.pageSizeLabel')"
              :placeholder="String(auditPageSize)"
              data-testid="audit-page-size"
              @update:model-value="handleAuditPageSizeChange"
            />
          </div>
          <BaseButton variant="secondary" size="sm" :disabled="auditLoading || auditPage <= 1" data-testid="audit-first-btn" @click="loadAuditLogs(1)">
            {{ t('logs.firstPage') }}
          </BaseButton>
          <BaseButton variant="secondary" size="sm" :disabled="auditLoading || auditPage <= 1" data-testid="audit-prev-btn" @click="loadAuditLogs(Math.max(1, auditPage - 1))">
            {{ t('logs.prevPage') }}
          </BaseButton>
          <BaseButton variant="secondary" size="sm" :disabled="auditLoading || (!auditHasMore && auditPage >= auditTotalPages)" data-testid="audit-next-btn" @click="loadAuditLogs(auditPage + 1)">
            {{ t('logs.nextPage') }}
          </BaseButton>
          <BaseButton variant="secondary" size="sm" :disabled="auditLoading || auditPage >= auditTotalPages" data-testid="audit-last-btn" @click="loadAuditLogs(auditTotalPages)">
            {{ t('logs.lastPage') }}
          </BaseButton>
        </div>
      </div>
    </section>

    <!-- Full Log Detail Inspector Drawer -->
    <LogDetailDrawer
      v-model="detailOpen"
      :kind="detailKind"
      :entry="detailEntry"
      :rule-label="detailRuleLabel"
      :agent-name="detailAgentName"
    />
  </div>
</template>

<script setup>
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import BaseBadge from '../components/base/BaseBadge.vue'
import BaseButton from '../components/base/BaseButton.vue'
import BaseSelect from '../components/base/BaseSelect.vue'
import LogDetailDrawer from '../components/logs/LogDetailDrawer.vue'
import * as panelApi from '../api'
import * as logsApi from '../api/logs'
import { clearAuditEvents, fetchAuditEventsPage } from '../api/access'
import { getAgentStatus } from '../utils/agentHelpers.js'
import { useI18n } from '../i18n'

const { locale, t } = useI18n()
const route = useRoute()
const router = useRouter()

const VALID_TABS = new Set(['access', 'runtime', 'audit'])
const AUTO_REFRESH_INTERVAL_MS = 5000

function normalizeTab(raw) {
  const val = Array.isArray(raw) ? raw[0] : raw
  return VALID_TABS.has(val) ? val : 'access'
}

const PRESET_MS = {
  '15m': 15 * 60 * 1000,
  '1h': 60 * 60 * 1000,
  '6h': 6 * 60 * 60 * 1000,
  '24h': 24 * 60 * 60 * 1000
}

function toRFC3339(raw) {
  const val = String(raw || '').trim()
  if (!val) return ''
  const parsed = new Date(val)
  if (Number.isNaN(parsed.getTime())) return ''
  return parsed.toISOString()
}

function resolveTimeWindow(filter) {
  const preset = String(filter?.timeRange || '').trim()
  if (!preset) return { since: '', until: '' }
  if (preset === 'custom') {
    return {
      since: toRFC3339(filter.since),
      until: toRFC3339(filter.until)
    }
  }
  const offsetMs = PRESET_MS[preset]
  if (!offsetMs) return { since: '', until: '' }
  const now = new Date()
  return {
    since: new Date(now.getTime() - offsetMs).toISOString(),
    until: now.toISOString()
  }
}

const activeTab = ref(normalizeTab(route.query?.tab))
const agents = ref([])
const agentsError = ref('')
const selectedAgentId = ref('')

// Monotonic request sequence counters to prevent out-of-order async settlement
let accessRequestSeq = 0
let runtimeRequestSeq = 0
let auditRequestSeq = 0

// Non-blocking rule label cache per agent: { [agentId]: { http: Record<string,string>, l4: Record<string,string>, list: Array } }
const ruleCache = reactive({})
const ruleFetchInFlight = new Set()

// Access Logs state
const accessFilter = reactive({
  protocol: '',
  statusClass: '',
  timeRange: '',
  since: '',
  until: '',
  ruleId: '',
  q: ''
})
const accessEntries = ref([])
const accessTruncated = ref(false)
const accessLoaded = ref(false)
const accessPage = ref(1)
const accessPageSize = ref(50)
const accessLogEnabled = ref(true)
const accessLoading = ref(false)
const accessError = ref('')
const accessOfflineNotice = ref('')

// Runtime Logs state
const runtimeFilter = reactive({
  level: '',
  timeRange: '',
  since: '',
  until: '',
  q: ''
})
const runtimeEntries = ref([])
const runtimeTruncated = ref(false)
const runtimeLoaded = ref(false)
const runtimePage = ref(1)
const runtimePageSize = ref(50)
const runtimeLoading = ref(false)
const runtimeError = ref('')
const runtimeOfflineNotice = ref('')

// Audit Logs state
const auditFilter = reactive({
  targetKind: '',
  result: '',
  timeRange: '',
  since: '',
  until: '',
  q: ''
})
const auditEvents = ref([])
const auditLoaded = ref(false)
const auditPage = ref(1)
const auditPageSize = ref(50)
const auditHasMore = ref(false)
const auditTotal = ref(0)
const auditLoading = ref(false)
const auditClearing = ref(false)
const confirmClearAudit = ref(false)
const auditNotice = ref('')
const auditError = ref('')

// Auto-refresh polling state
const autoRefreshEnabled = ref(false)
const autoRefreshPaused = ref(false)
let autoRefreshTimer = null

// Detail drawer state
const detailOpen = ref(false)
const detailKind = ref('access')
const detailEntry = ref(null)

// Derived helpers
function isAgentOnline(agent) {
  return getAgentStatus(agent) === 'online'
}

const selectedAgent = computed(() => agents.value.find((a) => a.id === selectedAgentId.value) || null)
const selectedAgentOnline = computed(() => Boolean(selectedAgent.value && (selectedAgent.value.is_local || isAgentOnline(selectedAgent.value))))

const effectiveAccessError = computed(() => accessError.value || agentsError.value)
const effectiveRuntimeError = computed(() => runtimeError.value || agentsError.value)

const hasAccessFilters = computed(() =>
  Boolean(
    accessFilter.protocol ||
    accessFilter.statusClass ||
    accessFilter.timeRange ||
    (accessFilter.timeRange === 'custom' && (accessFilter.since || accessFilter.until)) ||
    accessFilter.ruleId ||
    accessFilter.q
  )
)

const hasRuntimeFilters = computed(() =>
  Boolean(
    runtimeFilter.level ||
    runtimeFilter.timeRange ||
    (runtimeFilter.timeRange === 'custom' && (runtimeFilter.since || runtimeFilter.until)) ||
    runtimeFilter.q
  )
)

const hasAuditFilters = computed(() =>
  Boolean(
    auditFilter.targetKind ||
    auditFilter.result ||
    auditFilter.timeRange ||
    (auditFilter.timeRange === 'custom' && (auditFilter.since || auditFilter.until)) ||
    auditFilter.q
  )
)

const agentOptions = computed(() =>
  agents.value.map((item) => ({
    value: item.id,
    label: `${item.name || item.id} (${item.is_local || isAgentOnline(item) ? t('common.online') : t('common.offline')})`
  }))
)

const protocolOptions = computed(() => [
  { value: '', label: t('logs.allProtocols') },
  { value: 'http', label: t('logs.httpProtocol') },
  { value: 'l4', label: t('logs.l4Protocol') }
])

const accessStatusPills = computed(() => [
  { key: 'all', value: '', label: t('logs.statusAll') },
  { key: '2xx', value: '2xx', label: '2xx', tone: 'success' },
  { key: '3xx', value: '3xx', label: '3xx', tone: 'primary' },
  { key: '4xx', value: '4xx', label: '4xx', tone: 'warning' },
  { key: '5xx', value: '5xx', label: '5xx', tone: 'danger' },
  { key: 'errors', value: 'errors', label: t('logs.statusErrorsOnly'), tone: 'danger' }
])

const runtimeLevelPills = computed(() => [
  { key: 'all', value: '', label: t('logs.allLevels') },
  { key: 'error', value: 'error', label: t('logs.levelError'), tone: 'danger' },
  { key: 'warn', value: 'warn', label: t('logs.levelWarn'), tone: 'warning' },
  { key: 'info', value: 'info', label: t('logs.levelInfo'), tone: 'primary' },
  { key: 'debug', value: 'debug', label: t('logs.levelDebug') }
])

const auditResultPills = computed(() => [
  { key: 'all', value: '', label: t('logs.resultAll') },
  { key: 'succeeded', value: 'succeeded', label: t('common.succeeded'), tone: 'success' },
  { key: 'failed', value: 'failed', label: t('common.failed'), tone: 'danger' },
  { key: 'denied', value: 'denied', label: t('common.denied'), tone: 'warning' }
])

const timeRangePills = computed(() => [
  { key: 'all', value: '', label: t('logs.timeShortAll') },
  { key: '15m', value: '15m', label: t('logs.timeShort15m') },
  { key: '1h', value: '1h', label: t('logs.timeShort1h') },
  { key: '6h', value: '6h', label: t('logs.timeShort6h') },
  { key: '24h', value: '24h', label: t('logs.timeShort24h') },
  { key: 'custom', value: 'custom', label: t('logs.timeShortCustom') }
])

const auditKindOptions = computed(() => [
  { value: '', label: t('logs.allResources') },
  { value: 'http_rule', label: t('logs.kindHttpRule') },
  { value: 'l4_rule', label: t('logs.kindL4Rule') },
  { value: 'service', label: t('logs.kindService') },
  { value: 'certificate', label: t('logs.kindCert') },
  { value: 'relay_listener', label: t('logs.kindRelay') },
  { value: 'egress_profile', label: t('logs.kindEgress') },
  { value: 'agent', label: t('logs.kindAgent') },
  { value: 'alert_channel', label: t('logs.kindAlertChannel') },
  { value: 'alert_delivery', label: t('logs.kindAlertDelivery') },
  { value: 'plugin', label: t('logs.kindPlugin') },
  { value: 'system', label: t('logs.kindSystem') },
  { value: 'pki', label: t('logs.kindPki') }
])

const clientPageSizeOptions = [
  { value: 20, label: '20' },
  { value: 50, label: '50' },
  { value: 100, label: '100' }
]

const auditPageSizeOptions = [
  { value: 20, label: '20' },
  { value: 50, label: '50' },
  { value: 100, label: '100' },
  { value: 200, label: '200' }
]

const autoRefreshLabel = computed(() => {
  if (autoRefreshEnabled.value) return t('logs.autoRefreshOn')
  if (autoRefreshPaused.value) return t('logs.autoRefreshPaused')
  return t('logs.autoRefresh')
})

// Access computed slices & metrics
function isAccessErrorEntry(entry) {
  const status = Number(entry?.status || 0)
  const outcome = String(entry?.outcome || '').toLowerCase()
  return (
    status >= 400 ||
    outcome === 'error' ||
    outcome === 'denied' ||
    outcome === 'blocked' ||
    outcome === 'unauthorized' ||
    Boolean(entry?.error)
  )
}

const filteredAccessEntries = computed(() => {
  if (accessFilter.statusClass === 'errors') {
    return accessEntries.value.filter(isAccessErrorEntry)
  }
  return accessEntries.value
})

const accessTotalPages = computed(() => Math.max(1, Math.ceil(filteredAccessEntries.value.length / accessPageSize.value)))
const pagedAccessEntries = computed(() => {
  const start = (accessPage.value - 1) * accessPageSize.value
  return filteredAccessEntries.value.slice(start, start + accessPageSize.value)
})

const accessErrorCount = computed(() => filteredAccessEntries.value.filter(isAccessErrorEntry).length)

const accessAvgLatencyLabel = computed(() => {
  const durations = filteredAccessEntries.value
    .map((e) => Number(e?.duration_ms))
    .filter((n) => Number.isFinite(n) && n >= 0)
  if (!durations.length) return '—'
  const avg = Math.round(durations.reduce((acc, n) => acc + n, 0) / durations.length)
  return `${avg} ms`
})

const accessTrafficSummary = computed(() => {
  if (!filteredAccessEntries.value.length) return '—'
  let totalIn = 0
  let totalOut = 0
  for (const e of filteredAccessEntries.value) {
    totalIn += Number(e?.bytes_in || 0)
    totalOut += Number(e?.bytes_out || 0)
  }
  return formatBytePair(totalIn, totalOut)
})

// Runtime computed slices & metrics
const runtimeTotalPages = computed(() => Math.max(1, Math.ceil(runtimeEntries.value.length / runtimePageSize.value)))
const pagedRuntimeEntries = computed(() => {
  const start = (runtimePage.value - 1) * runtimePageSize.value
  return runtimeEntries.value.slice(start, start + runtimePageSize.value)
})

const runtimeErrorCount = computed(() =>
  runtimeEntries.value.filter((e) => String(e?.level || '').toLowerCase() === 'error').length
)
const runtimeWarnCount = computed(() =>
  runtimeEntries.value.filter((e) => {
    const lv = String(e?.level || '').toLowerCase()
    return lv === 'warn' || lv === 'warning'
  }).length
)

// Audit computed slices & metrics
const auditTotalPages = computed(() => Math.max(1, Math.ceil(auditTotal.value / auditPageSize.value)))
const auditSucceededCount = computed(() =>
  auditEvents.value.filter((ev) => {
    const r = String(ev?.result || '').toLowerCase()
    return r === 'succeeded' || r === 'ok' || r === 'allowed'
  }).length
)
const auditFailureCount = computed(() =>
  auditEvents.value.filter((ev) => {
    const r = String(ev?.result || '').toLowerCase()
    return r === 'failed' || r === 'error' || r === 'denied'
  }).length
)

// Rule label lookup & selector options
function formatHttpRuleLabel(rule) {
  const rawUrl = String(rule?.frontend_url || '').trim()
  if (rawUrl) {
    return rawUrl.replace(/^https?:\/\//i, '').replace(/\/+$/, '')
  }
  if (rule?.name) return String(rule.name).trim()
  return `#${rule?.id}`
}

function formatL4RuleLabel(rule) {
  const proto = String(rule?.protocol || 'tcp').toUpperCase()
  const startPort = Number(rule?.listen_port || 0)
  const endPort = Number(rule?.listen_port_end || 0)
  if (startPort > 0) {
    const portPart = endPort > startPort ? `${startPort}-${endPort}` : `${startPort}`
    return `${proto} :${portPart}`
  }
  if (rule?.name) return String(rule.name).trim()
  return `#${rule?.id}`
}

function safeApiFn(mod, key) {
  try {
    const fn = mod?.[key]
    return typeof fn === 'function' ? fn : null
  } catch {
    return null
  }
}

async function ensureRuleLabels(agentId) {
  const id = String(agentId || '').trim()
  if (!id || ruleCache[id] || ruleFetchInFlight.has(id)) return
  const fetchRulesFn = safeApiFn(panelApi, 'fetchRules')
  const fetchL4RulesFn = safeApiFn(panelApi, 'fetchL4Rules')
  if (!fetchRulesFn && !fetchL4RulesFn) return

  ruleFetchInFlight.add(id)
  try {
    const [httpRes, l4Res] = await Promise.allSettled([
      fetchRulesFn ? fetchRulesFn(id) : Promise.resolve([]),
      fetchL4RulesFn ? fetchL4RulesFn(id) : Promise.resolve([])
    ])
    const httpRules = httpRes.status === 'fulfilled' && Array.isArray(httpRes.value) ? httpRes.value : []
    const l4Rules = l4Res.status === 'fulfilled' && Array.isArray(l4Res.value) ? l4Res.value : []

    const httpMap = {}
    const l4Map = {}
    const list = []

    for (const r of httpRules) {
      if (r?.id == null) continue
      const key = String(r.id)
      const label = formatHttpRuleLabel(r)
      httpMap[key] = label
      list.push({ id: key, protocol: 'http', label })
    }
    for (const r of l4Rules) {
      if (r?.id == null) continue
      const key = String(r.id)
      const label = formatL4RuleLabel(r)
      l4Map[key] = label
      list.push({ id: key, protocol: 'l4', label })
    }

    ruleCache[id] = { http: httpMap, l4: l4Map, list }
  } catch {
    // Non-blocking: silently fall back to #id
  } finally {
    ruleFetchInFlight.delete(id)
  }
}

function resolveRuleLabel(entry) {
  if (!entry?.rule_id) return ''
  const cache = ruleCache[selectedAgentId.value]
  if (!cache) return ''
  const key = String(entry.rule_id)
  const proto = String(entry.protocol || '').toLowerCase()
  const isHttp = proto === 'http' || proto === 'https'
  if (isHttp) {
    return cache.http[key] || cache.l4[key] || ''
  }
  return cache.l4[key] || cache.http[key] || ''
}

const accessRuleOptions = computed(() => {
  const options = [{ value: '', label: t('logs.allRules') }]
  const seen = new Set()
  const cache = ruleCache[selectedAgentId.value]
  const protoFilter = accessFilter.protocol

  if (cache?.list?.length) {
    for (const item of cache.list) {
      if (protoFilter && item.protocol !== protoFilter) continue
      if (seen.has(item.id)) continue
      seen.add(item.id)
      options.push({
        value: item.id,
        label: `#${item.id} · ${item.label}`
      })
    }
  }

  for (const entry of accessEntries.value) {
    if (!entry?.rule_id) continue
    const id = String(entry.rule_id)
    if (seen.has(id)) continue
    seen.add(id)
    const label = resolveRuleLabel(entry)
    options.push({
      value: id,
      label: label ? `#${id} · ${label}` : `#${id}`
    })
  }

  const activeRuleId = String(accessFilter.ruleId || '').trim()
  if (activeRuleId && !seen.has(activeRuleId)) {
    const fallbackLabel =
      (protoFilter === 'http'
        ? cache?.http?.[activeRuleId]
        : protoFilter === 'l4'
          ? cache?.l4?.[activeRuleId]
          : cache?.http?.[activeRuleId] || cache?.l4?.[activeRuleId]) || ''
    options.push({
      value: activeRuleId,
      label: fallbackLabel ? `#${activeRuleId} · ${fallbackLabel}` : `#${activeRuleId}`
    })
  }

  return options
})

// Detail Drawer computed helpers
const detailRuleLabel = computed(() => {
  if (detailKind.value !== 'access' || !detailEntry.value) return ''
  return resolveRuleLabel(detailEntry.value)
})

const detailAgentName = computed(() => {
  if (detailKind.value === 'audit') return ''
  if (selectedAgent.value) return selectedAgent.value.name || selectedAgent.value.id
  return selectedAgentId.value || ''
})

function openDetail(kind, entry) {
  detailKind.value = kind
  detailEntry.value = entry
  detailOpen.value = true
}

// Auto-refresh polling lifecycle
function clearAutoRefreshTimer() {
  if (autoRefreshTimer !== null) {
    clearInterval(autoRefreshTimer)
    autoRefreshTimer = null
  }
}

function stopAutoRefresh({ paused = false } = {}) {
  clearAutoRefreshTimer()
  autoRefreshEnabled.value = false
  autoRefreshPaused.value = paused
}

function startAutoRefresh() {
  clearAutoRefreshTimer()
  autoRefreshEnabled.value = true
  autoRefreshPaused.value = false
  autoRefreshTimer = setInterval(() => {
    runAutoRefreshTick()
  }, AUTO_REFRESH_INTERVAL_MS)
}

function toggleAutoRefresh() {
  if (autoRefreshEnabled.value) {
    stopAutoRefresh({ paused: false })
  } else {
    startAutoRefresh()
    runAutoRefreshTick()
  }
}

function runAutoRefreshTick() {
  if (activeTab.value === 'access') {
    if (!accessLoading.value) loadAccessLogs({ fromPoll: true })
  } else if (activeTab.value === 'runtime') {
    if (!runtimeLoading.value) loadRuntimeLogs({ fromPoll: true })
  } else if (activeTab.value === 'audit') {
    if (!auditLoading.value) loadAuditLogs(auditPage.value, { fromPoll: true })
  }
}

// Tab switching & URL sync
function selectTab(tab) {
  const next = normalizeTab(tab)
  activeTab.value = next
  router?.replace?.({ query: { ...route.query, tab: next } }).catch?.(() => {})
  if (next === 'audit' && !auditLoaded.value) {
    loadAuditLogs(1)
  } else if (next === 'runtime' && !runtimeLoaded.value && (selectedAgentId.value || !agentsError.value)) {
    loadRuntimeLogs()
  } else if (next === 'access' && !accessLoaded.value && (selectedAgentId.value || !agentsError.value)) {
    loadAccessLogs()
  }
}

watch(
  () => route.query?.tab,
  (next) => {
    const normalized = normalizeTab(next)
    if (activeTab.value !== normalized) {
      activeTab.value = normalized
      if (normalized === 'audit' && !auditLoaded.value) {
        loadAuditLogs(1)
      } else if (normalized === 'runtime' && !runtimeLoaded.value && (selectedAgentId.value || !agentsError.value)) {
        loadRuntimeLogs()
      } else if (normalized === 'access' && !accessLoaded.value && (selectedAgentId.value || !agentsError.value)) {
        loadAccessLogs()
      }
    }
  }
)

// Filter change handlers
function handleAgentChange(nextId) {
  selectedAgentId.value = String(nextId || '')
  accessFilter.ruleId = ''
  accessLoaded.value = false
  runtimeLoaded.value = false
  if (selectedAgentId.value) {
    void ensureRuleLabels(selectedAgentId.value)
  }
  if (activeTab.value === 'runtime') {
    loadRuntimeLogs()
  } else if (activeTab.value === 'access') {
    loadAccessLogs()
  }
}

function handleAccessProtocolChange(nextVal) {
  const nextProto = String(nextVal || '')
  if (accessFilter.protocol !== nextProto) {
    accessFilter.protocol = nextProto
    accessFilter.ruleId = ''
  }
  loadAccessLogs()
}

function resetAccessFilters() {
  accessFilter.protocol = ''
  accessFilter.statusClass = ''
  accessFilter.timeRange = ''
  accessFilter.since = ''
  accessFilter.until = ''
  accessFilter.ruleId = ''
  accessFilter.q = ''
  accessPage.value = 1
  loadAccessLogs()
}

function resetRuntimeFilters() {
  runtimeFilter.level = ''
  runtimeFilter.timeRange = ''
  runtimeFilter.since = ''
  runtimeFilter.until = ''
  runtimeFilter.q = ''
  runtimePage.value = 1
  loadRuntimeLogs()
}

function resetAuditFilters() {
  auditFilter.targetKind = ''
  auditFilter.result = ''
  auditFilter.timeRange = ''
  auditFilter.since = ''
  auditFilter.until = ''
  auditFilter.q = ''
  loadAuditLogs(1)
}

function handleAccessRuleChange(nextVal) {
  accessFilter.ruleId = String(nextVal || '')
  loadAccessLogs()
}

function selectAccessStatus(nextVal) {
  accessFilter.statusClass = nextVal
  accessPage.value = 1
  loadAccessLogs()
}

function selectAccessTimeRange(nextVal) {
  accessFilter.timeRange = nextVal
  if (nextVal !== 'custom') {
    accessFilter.since = ''
    accessFilter.until = ''
    loadAccessLogs()
  }
}

function handleAccessPageSizeChange(val) {
  accessPageSize.value = Number(val) || 50
  accessPage.value = 1
}

function selectRuntimeLevel(nextVal) {
  runtimeFilter.level = nextVal
  runtimePage.value = 1
  loadRuntimeLogs()
}

function selectRuntimeTimeRange(nextVal) {
  runtimeFilter.timeRange = nextVal
  if (nextVal !== 'custom') {
    runtimeFilter.since = ''
    runtimeFilter.until = ''
    loadRuntimeLogs()
  }
}

function handleRuntimePageSizeChange(val) {
  runtimePageSize.value = Number(val) || 50
  runtimePage.value = 1
}

function handleAuditKindChange(nextVal) {
  auditFilter.targetKind = String(nextVal || '')
  loadAuditLogs(1)
}

function selectAuditResult(nextVal) {
  auditFilter.result = nextVal
  loadAuditLogs(1)
}

function selectAuditTimeRange(nextVal) {
  auditFilter.timeRange = nextVal
  if (nextVal !== 'custom') {
    auditFilter.since = ''
    auditFilter.until = ''
    loadAuditLogs(1)
  }
}

function handleAuditPageSizeChange(val) {
  auditPageSize.value = Number(val) || 50
  loadAuditLogs(1)
}

// Data loaders
async function loadAgents() {
  agentsError.value = ''
  try {
    const list = await panelApi.fetchAgents()
    agents.value = Array.isArray(list) ? list : []
    if (!selectedAgentId.value && agents.value.length > 0) {
      const preferred =
        agents.value.find((a) => a.is_local) ||
        agents.value.find((a) => isAgentOnline(a)) ||
        agents.value[0]
      selectedAgentId.value = preferred?.id || ''
    }
    if (selectedAgentId.value) {
      void ensureRuleLabels(selectedAgentId.value)
    }
    return true
  } catch (err) {
    agentsError.value = err?.serverMessage || err?.message || t('logs.errorLoadAgents')
    return false
  }
}

async function loadAccessLogs({ fromPoll = false } = {}) {
  const seq = ++accessRequestSeq
  accessLoading.value = true
  accessError.value = ''
  accessOfflineNotice.value = ''
  accessLogEnabled.value = true

  if (!selectedAgentId.value || !agents.value.length) {
    await loadAgents()
    if (seq !== accessRequestSeq) return
    if (!selectedAgentId.value) {
      accessEntries.value = []
      accessTruncated.value = false
      accessLoaded.value = true
      accessLoading.value = false
      if (agentsError.value && autoRefreshEnabled.value) stopAutoRefresh({ paused: true })
      return
    }
  }

  const selected = agents.value.find((a) => a.id === selectedAgentId.value)
  if (selected && !selected.is_local && !isAgentOnline(selected)) {
    accessEntries.value = []
    accessTruncated.value = false
    accessLoaded.value = true
    accessOfflineNotice.value = t('logs.errorAgentOfflineDetail', { name: selected.name || selected.id })
    accessLoading.value = false
    if (autoRefreshEnabled.value) stopAutoRefresh({ paused: true })
    return
  }

  try {
    const { since, until } = resolveTimeWindow(accessFilter)
    const apiStatusClass = accessFilter.statusClass === 'errors' ? '' : accessFilter.statusClass
    const res = await logsApi.fetchAgentAccessLogs(selectedAgentId.value, {
      protocol: accessFilter.protocol,
      status_class: apiStatusClass,
      rule_id: accessFilter.ruleId,
      q: accessFilter.q,
      since,
      until,
      limit: 200
    })
    if (seq !== accessRequestSeq) return
    accessEntries.value = res?.entries || []
    accessTruncated.value = Boolean(res?.truncated)
    accessLoaded.value = true
    if (!fromPoll) accessPage.value = 1
    else if (accessPage.value > accessTotalPages.value) accessPage.value = accessTotalPages.value
    accessLogEnabled.value = res?.enabled !== false
  } catch (err) {
    if (seq !== accessRequestSeq) return
    accessEntries.value = []
    accessTruncated.value = false
    accessLoaded.value = true
    if (err?.agent_offline || err?.code === 'agent_offline' || err?.response?.status === 503) {
      accessOfflineNotice.value = err?.serverMessage || t('logs.errorAgentOfflineFallback')
    } else {
      accessError.value = err?.serverMessage || err?.message || t('logs.errorQueryAccess')
    }
    if (autoRefreshEnabled.value) stopAutoRefresh({ paused: true })
  } finally {
    if (seq === accessRequestSeq) {
      accessLoading.value = false
    }
  }
}

async function loadRuntimeLogs({ fromPoll = false } = {}) {
  const seq = ++runtimeRequestSeq
  runtimeLoading.value = true
  runtimeError.value = ''
  runtimeOfflineNotice.value = ''

  if (!selectedAgentId.value || !agents.value.length) {
    await loadAgents()
    if (seq !== runtimeRequestSeq) return
    if (!selectedAgentId.value) {
      runtimeEntries.value = []
      runtimeTruncated.value = false
      runtimeLoaded.value = true
      runtimeLoading.value = false
      if (agentsError.value && autoRefreshEnabled.value) stopAutoRefresh({ paused: true })
      return
    }
  }

  const selected = agents.value.find((a) => a.id === selectedAgentId.value)
  if (selected && !selected.is_local && !isAgentOnline(selected)) {
    runtimeEntries.value = []
    runtimeTruncated.value = false
    runtimeLoaded.value = true
    runtimeOfflineNotice.value = t('logs.errorAgentOfflineRuntime', { name: selected.name || selected.id })
    runtimeLoading.value = false
    if (autoRefreshEnabled.value) stopAutoRefresh({ paused: true })
    return
  }

  const fetchRuntimeFn = safeApiFn(logsApi, 'fetchAgentRuntimeLogs')
  if (!fetchRuntimeFn) {
    runtimeEntries.value = []
    runtimeTruncated.value = false
    runtimeLoaded.value = true
    runtimeLoading.value = false
    return
  }

  try {
    const { since, until } = resolveTimeWindow(runtimeFilter)
    const res = await fetchRuntimeFn(selectedAgentId.value, {
      level: runtimeFilter.level,
      q: runtimeFilter.q,
      since,
      until,
      limit: 200
    })
    if (seq !== runtimeRequestSeq) return
    runtimeEntries.value = res?.entries || []
    runtimeTruncated.value = Boolean(res?.truncated)
    runtimeLoaded.value = true
    if (!fromPoll) runtimePage.value = 1
    else if (runtimePage.value > runtimeTotalPages.value) runtimePage.value = runtimeTotalPages.value
  } catch (err) {
    if (seq !== runtimeRequestSeq) return
    runtimeEntries.value = []
    runtimeTruncated.value = false
    runtimeLoaded.value = true
    if (err?.agent_offline || err?.code === 'agent_offline' || err?.response?.status === 503) {
      runtimeOfflineNotice.value = err?.serverMessage || t('logs.errorAgentOfflineRuntimeFallback')
    } else {
      runtimeError.value = err?.serverMessage || err?.message || t('logs.errorQueryRuntime')
    }
    if (autoRefreshEnabled.value) stopAutoRefresh({ paused: true })
  } finally {
    if (seq === runtimeRequestSeq) {
      runtimeLoading.value = false
    }
  }
}

async function loadAuditLogs(targetPage = 1, { fromPoll = false } = {}) {
  const seq = ++auditRequestSeq
  const nextPage = Number.isFinite(Number(targetPage)) && Number(targetPage) >= 1 ? Math.floor(Number(targetPage)) : 1
  auditLoading.value = true
  auditError.value = ''
  try {
    const { since, until } = resolveTimeWindow(auditFilter)
    const page = await fetchAuditEventsPage({
      target_kind: auditFilter.targetKind,
      result: auditFilter.result,
      q: auditFilter.q,
      since,
      until,
      limit: auditPageSize.value,
      page: nextPage
    })
    if (seq !== auditRequestSeq) return
    const nextEvents = page.audit_events || []
    const nextTotal = Number(page.total ?? nextEvents.length)
    const maxPages = Math.max(1, Math.ceil(nextTotal / auditPageSize.value))
    if (nextTotal > 0 && nextPage > maxPages) {
      auditTotal.value = nextTotal
      auditPage.value = maxPages
      return loadAuditLogs(maxPages, { fromPoll })
    }
    auditEvents.value = nextEvents
    auditLoaded.value = true
    auditPage.value = nextTotal === 0 ? 1 : nextPage
    auditHasMore.value = Boolean(page.has_more)
    auditTotal.value = nextTotal
  } catch (err) {
    if (seq !== auditRequestSeq) return
    auditLoaded.value = true
    auditError.value = err?.response?.data?.message || err?.message || t('logs.errorQueryAudit')
    if (autoRefreshEnabled.value) stopAutoRefresh({ paused: true })
  } finally {
    if (seq === auditRequestSeq) {
      auditLoading.value = false
    }
  }
}

async function handleClearAuditLogs() {
  auditClearing.value = true
  auditError.value = ''
  auditNotice.value = ''
  try {
    const res = await clearAuditEvents()
    confirmClearAudit.value = false
    auditNotice.value = t('logs.clearAuditSuccess', { deleted: res.deleted })
    await loadAuditLogs(1)
  } catch (err) {
    auditError.value = err?.response?.data?.message || err?.message || t('logs.errorClearAudit')
  } finally {
    auditClearing.value = false
  }
}

// Formatting helpers
function formatTime(raw) {
  if (!raw) return '—'
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return String(raw)
  return date.toLocaleString(locale.value)
}

function formatAccessTarget(entry) {
  if (entry.host && entry.path) return `${entry.host}${entry.path}`
  return entry.host || entry.path || entry.upstream || '—'
}

function formatBytes(n) {
  const val = Number(n || 0)
  if (val >= 1024 * 1024) return `${(val / (1024 * 1024)).toFixed(1)} MB`
  if (val >= 1024) return `${(val / 1024).toFixed(1)} KB`
  return `${val} B`
}

function formatBytePair(inBytes, outBytes) {
  if (!inBytes && !outBytes) return '—'
  return `↓${formatBytes(inBytes)} / ↑${formatBytes(outBytes)}`
}

function accessStatusTone(entry) {
  const status = Number(entry.status || 0)
  const outcome = String(entry.outcome || '').toLowerCase()
  if (status >= 500 || outcome === 'error') return 'danger'
  if (status >= 400 || outcome === 'denied' || outcome === 'blocked' || outcome === 'unauthorized') return 'warning'
  if (status >= 200 && status < 400) return 'success'
  return outcome === 'ok' ? 'success' : 'neutral'
}

function runtimeLevelTone(level) {
  switch (String(level || '').toLowerCase()) {
    case 'error':
      return 'danger'
    case 'warn':
    case 'warning':
      return 'warning'
    case 'debug':
      return 'neutral'
    default:
      return 'primary'
  }
}

function methodClass(method) {
  const m = String(method || '').toUpperCase()
  if (m === 'GET' || m === 'HEAD') return 'logs-method--get'
  if (m === 'POST') return 'logs-method--post'
  if (m === 'PUT' || m === 'PATCH') return 'logs-method--put'
  if (m === 'DELETE') return 'logs-method--delete'
  return 'logs-method--other'
}

function latencyClass(ms) {
  const n = Number(ms || 0)
  if (n >= 2000) return 'logs-latency--danger'
  if (n >= 500) return 'logs-latency--warn'
  return ''
}

function formatAuditTarget(ev) {
  if (ev.target_kind && ev.target_id) return `${ev.target_kind}:${ev.target_id}`
  return ev.target_kind || ev.target_id || '—'
}

function auditResultTone(result) {
  const r = String(result || '').toLowerCase()
  if (r === 'succeeded' || r === 'ok' || r === 'allowed') return 'success'
  if (r === 'denied') return 'warning'
  if (r === 'failed' || r === 'error') return 'danger'
  return 'neutral'
}

function formatAuditResultLabel(result) {
  const r = String(result || '').toLowerCase()
  if (r === 'succeeded') return t('common.succeeded')
  if (r === 'failed') return t('common.failed')
  if (r === 'denied') return t('common.denied')
  return result || t('common.unknown')
}

function formatMetadataPreview(meta) {
  if (!meta || typeof meta !== 'object' || Object.keys(meta).length === 0) return '—'
  try {
    const serialized = JSON.stringify(meta)
    return serialized.length > 140 ? `${serialized.slice(0, 140)}…` : serialized
  } catch {
    return '—'
  }
}

onMounted(async () => {
  if (activeTab.value === 'audit') {
    await Promise.all([loadAgents(), loadAuditLogs(1)])
  } else if (activeTab.value === 'runtime') {
    await loadRuntimeLogs()
  } else {
    await loadAccessLogs()
  }
})

onUnmounted(() => {
  clearAutoRefreshTimer()
})
</script>

<style scoped>
.logs-page {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
  min-width: 0;
}

.logs-page__header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-3);
}

.logs-page__heading {
  min-width: 0;
  flex: 1 1 260px;
}

.logs-page__title {
  margin: 0;
  font-size: var(--text-xl);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.logs-page__desc {
  margin: var(--space-1) 0 0;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}

.logs-page__header-actions {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-shrink: 0;
}

/* Auto-refresh toggle button */
.logs-auto-refresh {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  min-height: var(--control-height-sm);
  padding: 0 var(--space-3);
  border-radius: var(--radius-full);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.logs-auto-refresh:hover {
  background: var(--color-bg-hover);
  border-color: var(--color-border-strong);
  color: var(--color-text-primary);
}

.logs-auto-refresh:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.logs-auto-refresh__dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--color-text-muted);
  flex-shrink: 0;
}

.logs-auto-refresh--active {
  background: var(--color-success-50);
  border-color: color-mix(in srgb, var(--color-success) 32%, transparent);
  color: var(--color-success);
}

.logs-auto-refresh--active .logs-auto-refresh__dot {
  background: var(--color-success);
  box-shadow: 0 0 0 3px color-mix(in srgb, var(--color-success) 24%, transparent);
  animation: logs-pulse 1.6s ease-in-out infinite;
}

.logs-auto-refresh--paused {
  background: var(--color-warning-50);
  border-color: color-mix(in srgb, var(--color-warning) 32%, transparent);
  color: var(--color-warning);
}

.logs-auto-refresh--paused .logs-auto-refresh__dot {
  background: var(--color-warning);
}

@keyframes logs-pulse {
  0%, 100% {
    opacity: 1;
    transform: scale(1);
  }
  50% {
    opacity: 0.45;
    transform: scale(0.85);
  }
}

/* Segmented Tabs */
.logs-tabs {
  display: inline-flex;
  flex-wrap: wrap;
  gap: var(--space-1);
  padding: var(--space-1);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  align-self: flex-start;
  max-width: 100%;
  box-sizing: border-box;
}

.logs-tabs__item {
  border: 0;
  background: transparent;
  padding: var(--space-1-5) var(--space-3-5, 0.875rem);
  border-radius: var(--radius-md);
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  cursor: pointer;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.logs-tabs__item:hover {
  color: var(--color-text-primary);
}

.logs-tabs__item--active {
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  box-shadow: var(--shadow-xs);
}

/* Main Panel */
.logs-panel {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
  padding: var(--space-4);
  border-radius: var(--radius-xl);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
  box-shadow: var(--shadow-xs);
  min-width: 0;
}

/* Summary Metrics Strip */
.logs-metrics {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-3);
}

.logs-metric {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  min-width: 0;
}

.logs-metric__label {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.logs-metric__value {
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.logs-metric--danger {
  background: var(--color-danger-50);
  border-color: color-mix(in srgb, var(--color-danger) 24%, transparent);
}

.logs-metric--danger .logs-metric__value {
  color: var(--color-danger);
}

.logs-metric--warn {
  background: var(--color-warning-50);
  border-color: color-mix(in srgb, var(--color-warning) 26%, transparent);
}

.logs-metric--warn .logs-metric__value {
  color: var(--color-warning);
}

.logs-metric--success .logs-metric__value {
  color: var(--color-success);
}

/* Toolbar */
.logs-toolbar {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
}

.logs-toolbar__row {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2-5);
  align-items: flex-end;
}

.logs-field {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  min-width: 0;
}

.logs-field--agent {
  flex: 0 1 230px;
  min-width: 190px;
}

.logs-field--compact {
  flex: 0 1 175px;
  min-width: 150px;
}

.logs-field--rule {
  flex: 0 1 210px;
  min-width: 165px;
}

.logs-field--grow {
  flex: 1 1 220px;
  min-width: 180px;
}

.logs-field__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.logs-field__label {
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-tertiary);
}

.logs-agent-state {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: var(--text-2xs);
  font-weight: var(--font-medium);
}

.logs-agent-state__dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
}

.logs-agent-state--online {
  color: var(--color-success);
}

.logs-agent-state--offline {
  color: var(--color-text-muted);
}

.logs-text-input {
  width: 100%;
  min-height: var(--control-height-md, 36px);
  padding: 0 var(--space-3);
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-sm);
  box-sizing: border-box;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.logs-text-input:hover {
  border-color: var(--color-border-strong);
}

.logs-text-input:focus {
  outline: none;
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.logs-toolbar__actions {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-shrink: 0;
}

/* Quick Filter Pills */
.logs-toolbar__pills {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2-5) var(--space-4);
  padding-top: var(--space-2);
  border-top: 1px solid var(--color-border-subtle);
}

.logs-pill-group {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1-5);
  min-width: 0;
}

.logs-pill-group__label {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  margin-right: var(--space-0-5);
}

.logs-pill-group__items {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1);
}

.logs-pill {
  display: inline-flex;
  align-items: center;
  height: 1.75rem;
  padding: 0 var(--space-2-5);
  border-radius: var(--radius-full);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
  white-space: nowrap;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.logs-pill:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.logs-pill--active {
  background: var(--color-primary-50);
  border-color: var(--color-primary);
  color: var(--color-primary);
}

.logs-pill--active.logs-pill--success {
  background: var(--color-success-50);
  border-color: var(--color-success);
  color: var(--color-success);
}

.logs-pill--active.logs-pill--warning {
  background: var(--color-warning-50);
  border-color: var(--color-warning);
  color: var(--color-warning);
}

.logs-pill--active.logs-pill--danger {
  background: var(--color-danger-50);
  border-color: var(--color-danger);
  color: var(--color-danger);
}

.logs-custom-time {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  gap: var(--space-2-5);
  padding-top: var(--space-2);
  border-top: 1px dashed var(--color-border-subtle);
}

/* Status Banners */
.logs-banner {
  padding: var(--space-2-5) var(--space-3-5, 0.875rem);
  border-radius: var(--radius-md);
  font-size: var(--text-sm);
  border: 1px solid transparent;
  line-height: 1.5;
}

.logs-banner--warn {
  background: var(--color-warning-50);
  border-color: color-mix(in srgb, var(--color-warning) 30%, transparent);
  color: var(--color-warning);
}

.logs-banner--error {
  background: var(--color-danger-50);
  border-color: color-mix(in srgb, var(--color-danger) 30%, transparent);
  color: var(--color-danger);
}

.logs-banner--with-action {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  flex-wrap: wrap;
}

.logs-empty-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: var(--space-2-5);
}

.logs-banner--info {
  background: var(--color-primary-50);
  border-color: color-mix(in srgb, var(--color-primary) 26%, transparent);
  color: var(--color-primary);
}

.logs-confirm-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  flex-wrap: wrap;
}

.logs-confirm-bar__actions {
  display: flex;
  gap: var(--space-2);
}

/* Desktop Table */
.logs-table-wrap {
  width: 100%;
  max-width: 100%;
  overflow-x: auto;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  box-sizing: border-box;
}

.logs-table {
  width: 100%;
  table-layout: fixed;
  border-collapse: collapse;
  font-size: var(--text-sm);
}

.logs-col--access-time {
  width: 18%;
}

.logs-col--access-rule {
  width: 16%;
}

.logs-col--access-target {
  width: 34%;
}

.logs-col--access-status {
  width: 10%;
}

.logs-col--access-duration {
  width: 9%;
}

.logs-col--access-traffic {
  width: 13%;
}

.logs-col--runtime-time {
  width: 18%;
}

.logs-col--runtime-level {
  width: 10%;
}

.logs-col--runtime-source {
  width: 18%;
}

.logs-col--runtime-message {
  width: 54%;
}

.logs-col--audit-time {
  width: 18%;
}

.logs-col--audit-actor {
  width: 11%;
}

.logs-col--audit-action {
  width: 17%;
}

.logs-col--audit-target {
  width: 16%;
}

.logs-col--audit-result {
  width: 10%;
}

.logs-col--audit-meta {
  width: 28%;
}

.logs-table th,
.logs-table td {
  padding: var(--space-2-5);
  text-align: left;
  border-bottom: 1px solid var(--color-border-subtle);
  vertical-align: top;
  min-width: 0;
  box-sizing: border-box;
}

.logs-table th {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-tertiary);
  background: var(--color-bg-subtle);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.logs-table tbody tr:last-child td {
  border-bottom: 0;
}

.logs-row {
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default);
}

.logs-row:hover {
  background: var(--color-bg-hover);
}

.logs-row:focus-visible {
  outline: 2px solid var(--color-primary);
  outline-offset: -2px;
  background: var(--color-bg-hover);
}

.logs-empty {
  text-align: center;
  color: var(--color-text-tertiary);
  padding: var(--space-8) var(--space-4) !important;
}

.logs-mono {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}

.logs-nowrap {
  white-space: nowrap;
}

.logs-ellipsis {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.logs-muted {
  color: var(--color-text-muted);
}

.logs-subtext {
  color: var(--color-text-tertiary);
}

.logs-time-stack {
  line-height: 1.45;
}

.logs-time-cell {
  color: var(--color-text-secondary);
}

.logs-rule-cell {
  min-width: 0;
}

.logs-rule-top {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
}

.logs-rule-label {
  display: block;
  margin-top: 3px;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.logs-rule-id {
  color: var(--color-text-tertiary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.logs-method {
  display: inline-flex;
  align-items: center;
  padding: 1px 6px;
  border-radius: var(--radius-xs);
  font-family: var(--font-mono);
  font-size: var(--text-2xs);
  font-weight: var(--font-semibold);
  flex-shrink: 0;
}

.logs-method--get {
  background: var(--color-primary-50);
  color: var(--color-primary);
}

.logs-method--post {
  background: var(--color-success-50);
  color: var(--color-success);
}

.logs-method--put {
  background: var(--color-warning-50);
  color: var(--color-warning);
}

.logs-method--delete {
  background: var(--color-danger-50);
  color: var(--color-danger);
}

.logs-method--other {
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
}

.logs-target {
  min-width: 0;
}

.logs-target__main {
  display: flex;
  align-items: flex-start;
  gap: var(--space-1-5);
  min-width: 0;
}

.logs-target__text {
  min-width: 0;
  flex: 1 1 auto;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  word-break: break-all;
  line-height: 1.45;
  color: var(--color-text-primary);
}

.logs-target__upstream {
  margin-top: 3px;
  color: var(--color-text-tertiary);
  line-height: 1.35;
}

.logs-target__err {
  margin-top: 3px;
  font-size: var(--text-xs);
  color: var(--color-danger);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  word-break: break-word;
}

.logs-latency--warn {
  color: var(--color-warning);
  font-weight: var(--font-semibold);
}

.logs-latency--danger {
  color: var(--color-danger);
  font-weight: var(--font-semibold);
}

.logs-traffic-cell {
  color: var(--color-text-secondary);
  line-height: 1.4;
}

.logs-traffic-line {
  font-variant-numeric: tabular-nums;
}

.logs-source-cell {
  color: var(--color-text-secondary);
}

.logs-message-cell {
  min-width: 0;
}

.logs-message-text {
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  word-break: break-word;
  overflow-wrap: anywhere;
  line-height: 1.5;
}

.logs-action-cell {
  font-weight: var(--font-medium);
  color: var(--color-text-primary);
  word-break: break-word;
  overflow-wrap: anywhere;
}

.logs-audit-target-cell {
  word-break: break-word;
  overflow-wrap: anywhere;
}

.logs-meta-cell {
  min-width: 0;
}

.logs-meta-code {
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  font-family: var(--font-mono);
  font-size: var(--text-2xs);
  color: var(--color-text-secondary);
  word-break: break-all;
}

/* Tablet & Mobile Card List (shown <= 1024px) */
.logs-card-list {
  display: none;
  flex-direction: column;
  gap: var(--space-2-5);
}

.logs-empty-card {
  padding: var(--space-6) var(--space-4);
  text-align: center;
  border-radius: var(--radius-lg);
  border: 1px dashed var(--color-border-default);
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
}

.logs-card {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
  cursor: pointer;
  min-width: 0;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default);
}

.logs-card:hover {
  border-color: var(--color-border-strong);
  background: var(--color-bg-hover);
}

.logs-card__top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  flex-wrap: wrap;
}

.logs-card__badges {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  flex-wrap: wrap;
  min-width: 0;
}

.logs-card__time {
  color: var(--color-text-tertiary);
}

.logs-card__source,
.logs-card__action {
  color: var(--color-text-primary);
  font-weight: var(--font-medium);
  word-break: break-all;
}

.logs-card__main {
  color: var(--color-text-primary);
  word-break: break-word;
  overflow-wrap: anywhere;
}

.logs-card__upstream {
  color: var(--color-text-tertiary);
  word-break: break-word;
  overflow-wrap: anywhere;
}

.logs-card__meta {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5) var(--space-3);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.logs-card__meta-code {
  padding: var(--space-1-5) var(--space-2);
  border-radius: var(--radius-sm);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
}

/* Pagination */
.logs-pagination {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-3);
  padding-top: var(--space-1);
}

.logs-pagination__info {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.logs-pagination__controls {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}

.logs-pagination__size {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  margin-right: var(--space-1);
}

/* Responsive Breakpoints */
@media (max-width: 1024px) {
  .logs-metrics {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .logs-table-wrap {
    display: none;
  }

  .logs-card-list {
    display: flex;
  }
}

@media (max-width: 768px) {
  .logs-panel {
    padding: var(--space-3);
  }

  .logs-field--agent,
  .logs-field--compact,
  .logs-field--rule,
  .logs-field--grow {
    flex: 1 1 100%;
    min-width: 0;
  }

  .logs-toolbar__actions {
    width: 100%;
  }

  .logs-toolbar__actions > * {
    flex: 1 1 auto;
  }

  .logs-tabs {
    width: 100%;
  }

  .logs-tabs__item {
    flex: 1 1 auto;
    text-align: center;
    padding: var(--space-1-5) var(--space-2);
    font-size: var(--text-xs);
  }
}

@media (prefers-reduced-motion: reduce) {
  .logs-auto-refresh--active .logs-auto-refresh__dot {
    animation: none;
  }
}
</style>
