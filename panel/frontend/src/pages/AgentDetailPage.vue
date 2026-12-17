<template>
  <div class="agent-detail" v-if="agent">
    <div class="agent-detail__stack">
      <div class="agent-detail__back">
        <RouterLink to="/agents" class="back-link">← {{ t('agents.detail.backToAgents') }}</RouterLink>
      </div>

      <OperationStatusList :agent-id="agentId" />

      <!-- Needs-upgrade gate banner -->
      <BaseCallout
        v-if="agentNeedsUpgrade"
        tone="warning"
        class="agent-detail__upgrade-banner"
        data-testid="detail-needs-upgrade-banner"
        :title="t('agents.upgrade.detailBannerTitle')"
      >
        <p>{{ t('agents.upgrade.detailBannerBody', { version: runningPackageVersion }) }}</p>
        <template #actions>
          <BaseButton
            variant="secondary"
            size="sm"
            data-testid="detail-upgrade-guide-btn"
            @click="upgradeGuideOpen = true"
          >
            {{ t('agents.upgrade.openGuide') }}
          </BaseButton>
        </template>
      </BaseCallout>

      <BaseListCard class="agent-detail__summary-card agent-detail__panel" :status="statusTone" :clickable="false">
        <template #header-left>
          <div class="agent-detail__identity">
            <div class="agent-detail__identity-primary">
              <h1 class="agent-detail__name" data-testid="detail-name">{{ agent.name }}</h1>
              <AgentStatusBadge :agent="agent" class="agent-detail__status-badge" />
              <StatusPill
                v-if="agentNeedsUpgrade"
                status="blocked"
                size="sm"
                class="agent-detail__status-badge"
                data-testid="detail-needs-upgrade-badge"
              />
              <BaseBadge
                v-if="agent.last_apply_status"
                class="agent-detail__status-badge"
                :tone="syncStatusTone"
                size="sm"
                data-testid="detail-header-sync"
              >{{ syncStatusLabel }}</BaseBadge>
            </div>
            <div class="agent-detail__identity-meta">
              <span class="agent-detail__header-meta" data-testid="detail-header-lastseen">{{ lastSeenText }}</span>
              <template v-if="agent.ddns_domain">
                <span class="agent-detail__identity-sep" aria-hidden="true">·</span>
                <button
                  type="button"
                  class="agent-detail__ddns-domain"
                  data-testid="detail-ddns-domain"
                  :title="t('agents.ddns.configButtonTitle')"
                  @click="ddnsModalVisible = true"
                >{{ agent.ddns_domain }}</button>
                <BaseBadge :tone="ddnsBadge.tone" size="sm" data-testid="detail-ddns-status">{{ ddnsBadge.label }}</BaseBadge>
              </template>
              <template v-if="displayIPv4">
                <span class="agent-detail__identity-sep" aria-hidden="true">·</span>
                <span class="agent-detail__header-meta" data-testid="detail-header-ipv4">IPv4 {{ displayIPv4 }}</span>
              </template>
              <span class="agent-detail__identity-sep" aria-hidden="true">·</span>
              <span class="agent-detail__header-meta" data-testid="detail-header-version">{{ runningPackageVersion }}</span>
            </div>
          </div>
        </template>

        <template #header-right>
          <div class="agent-detail-actions">
            <BaseIconButton
              data-testid="detail-action-refresh"
              :title="refreshing ? t('agents.detail.refreshingTitle') : t('agents.detail.refreshTitle')"
              :disabled="refreshing"
              @click="refreshDetail"
            >
              <span class="i-mdi-refresh" aria-hidden="true" />
            </BaseIconButton>
            <BaseIconButton
              data-testid="detail-action-apply"
              :title="applyingConfig ? t('agents.detail.applyingTitle') : t('agents.detail.applyTitle')"
              :disabled="applyingConfig"
              @click="handleApplyConfig"
            >
              <span class="i-mdi-cloud-upload" aria-hidden="true" />
            </BaseIconButton>
            <BaseIconButton
              v-if="!agent?.is_local"
              data-testid="detail-action-edit"
              :title="t('agents.detail.editAction')"
              @click="openEditModal"
            >
              <span class="i-mdi-pencil" aria-hidden="true" />
            </BaseIconButton>
            <BaseMenu
              data-testid="detail-action-more"
              variant="icon"
              :aria-label="t('common.moreActions')"
              :items="headerMenuItems"
              @select="onHeaderMenuSelect"
            />
          </div>
        </template>

        <div v-if="!summaryCollapsed" class="agent-detail__summary-body" data-testid="detail-summary-body">
          <!-- Overview zone: host resources -->
          <section class="agent-detail__zone agent-detail__zone--overview" data-testid="detail-zone-overview">
            <header class="agent-detail__zone-head">
              <h3 class="agent-detail__zone-title">{{ t('agents.detail.zones.overview') }}</h3>
            </header>
            <div class="agent-detail__info-grid agent-detail__info-grid--resources" data-testid="detail-info-grid">
              <ErrorState
                v-if="metricsLoadError"
                compact
                class="agent-detail__metrics-span agent-detail__stats-error"
                data-testid="detail-metrics-error"
                :title="t('agents.detail.metrics.errorTitle')"
                :message="t('agents.detail.metrics.errorMessage')"
                :retrying="metricsRetrying"
                @retry="retryAgentStats"
              />
              <div
                v-else-if="showOfflinePanel"
                class="agent-detail__metrics-span agent-detail__offline"
                data-testid="detail-offline"
              >
                <svg class="agent-detail__offline-icon" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                  <line x1="1" y1="1" x2="23" y2="23"/>
                  <path d="M16.72 11.06A10.94 10.94 0 0 1 19 12.55"/>
                  <path d="M5 12.55a10.94 10.94 0 0 1 5.17-2.39"/>
                  <path d="M10.71 5.05A16 16 0 0 1 22.58 9"/>
                  <path d="M1.42 9a15.91 15.91 0 0 1 4.7-2.88"/>
                  <path d="M8.53 16.11a6 6 0 0 1 6.95 0"/>
                  <line x1="12" y1="20" x2="12.01" y2="20"/>
                </svg>
                <div class="agent-detail__offline-text">
                  <span class="agent-detail__offline-title" data-testid="detail-offline-title">{{ offlineTitle }}</span>
                  <span class="agent-detail__offline-sub" data-testid="detail-offline-last-seen">{{ lastSeenText }}</span>
                </div>
              </div>
              <template v-else>
                <AgentMetricTile
                  data-testid="detail-metric-cpu"
                  icon="i-mdi-cpu-64-bit"
                  :label="t('agents.detail.metrics.cpu')"
                  :value="cpuUsage(agentMetricsData)"
                  :percent="agentMetricsData.cpu_usage_percent"
                  :tone="barTone(agentMetricsData.cpu_usage_percent)"
                  display-mode="bar"
                />
                <AgentMetricTile
                  data-testid="detail-metric-memory"
                  icon="i-mdi-memory"
                  :label="t('agents.detail.metrics.memory')"
                  :value="bytesPair(agentMetricsData.memory_used_bytes, agentMetricsData.memory_total_bytes)"
                  :percent="agentMetricsData.memory_usage_percent"
                  :tone="barTone(agentMetricsData.memory_usage_percent)"
                  display-mode="bar"
                />
                <AgentMetricTile
                  data-testid="detail-metric-disk"
                  icon="i-mdi-harddisk"
                  :label="t('agents.detail.metrics.disk')"
                  :value="bytesPair(agentMetricsData.disk_used_bytes, agentMetricsData.disk_total_bytes)"
                  :percent="agentMetricsData.disk_usage_percent"
                  :tone="barTone(agentMetricsData.disk_usage_percent)"
                  display-mode="bar"
                />
              </template>
              <div
                class="agent-detail__info-item agent-detail__info-item--ip"
                :class="{ 'agent-detail__info-item--ip-empty': !displayIPv4 && !displayIPv6 }"
                data-testid="detail-info-ip"
              >
                <div class="agent-detail__info-ip-head">
                  <span class="agent-detail__info-label">IP</span>
                </div>
                <div class="agent-detail__info-ip-line">
                  <span class="agent-detail__info-ip-main" data-testid="detail-info-ipv4" :title="displayIPv4 || undefined">{{ displayIPv4 || '—' }}</span>
                  <CopyButton
                    :value="displayIPv4"
                    :label="t('agents.detail.metrics.copyIpv4')"
                    :success-message="t('agents.detail.metrics.copiedIpv4')"
                    data-testid="detail-copy-ipv4"
                  />
                </div>
                <div v-if="displayIPv6" class="agent-detail__info-ip-line">
                  <span
                    class="agent-detail__info-ip-sub"
                    data-testid="detail-info-ipv6"
                    :title="displayIPv6"
                  >{{ displayIPv6 }}</span>
                  <CopyButton
                    :value="displayIPv6"
                    :label="t('agents.detail.metrics.copyIpv6')"
                    :success-message="t('agents.detail.metrics.copiedIpv6')"
                    data-testid="detail-copy-ipv6"
                  />
                </div>
              </div>
            </div>
          </section>

          <!-- Traffic zone -->
          <section v-if="trafficStatsEnabled" class="agent-detail__zone agent-detail__zone--traffic" data-testid="detail-zone-traffic">
            <header class="agent-detail__zone-head">
              <h3 class="agent-detail__zone-title">{{ t('agents.detail.zones.traffic') }}</h3>
              <BaseBadge data-testid="traffic-health-badge" :tone="trafficHealthBadge.tone" size="sm">{{ trafficHealthBadge.label }}</BaseBadge>
            </header>
            <div class="agent-detail__traffic-health" data-testid="detail-traffic-health">
              <TrafficSummaryCards
                :summary="trafficSummary"
                :direction="trafficPolicyForm.direction"
                :network-metrics="networkMetrics"
                :loading="trafficSummaryLoading"
                @open-analysis="analysisModalVisible = true"
                @open-management="managementModalVisible = true"
              />
            </div>
            <div class="agent-detail__traffic-trend" data-testid="detail-traffic-trend">
              <div class="agent-detail__traffic-head">
                <span class="agent-detail__info-label">{{ t('agents.detail.traffic.trendTitle') }}</span>
                <div class="traffic-trend__controls traffic-trend__controls--compact" role="group" :aria-label="t('agents.detail.traffic.granularityAria')">
                  <button
                    v-for="option in trafficTrendGranularityOptions"
                    :key="option.value"
                    class="traffic-trend__mode"
                    :class="{ 'traffic-trend__mode--active': trafficTrendGranularity === option.value }"
                    type="button"
                    :aria-pressed="trafficTrendGranularity === option.value ? 'true' : 'false'"
                    @click="trafficTrendGranularity = option.value"
                  >
                    {{ option.label }}
                  </button>
                </div>
              </div>
              <div class="agent-detail__traffic-trend-chart">
                <TrafficTrendChart
                  :points="trafficTrendPoints"
                  :granularity="trafficTrendGranularity"
                  :quota-bytes="trafficSummary.monthly_quota_bytes ?? null"
                  :refresh-key="agentStatsRefreshKey"
                  :loading="trafficTrendLoading"
                />
              </div>
            </div>
          </section>
        </div>
      </BaseListCard>

      <div
        v-if="agent.last_apply_status === 'failed' && agent.last_apply_message"
        class="agent-detail__error agent-detail__alert"
        role="alert"
      >
        <div class="error-block">
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
            <circle cx="12" cy="12" r="10"/>
            <line x1="12" y1="8" x2="12" y2="12"/>
            <line x1="12" y1="16" x2="12.01" y2="16"/>
          </svg>
          <div class="error-block__content">
            <div class="error-block__title">{{ t('agents.detail.sync.failedTitle') }}</div>
            <div class="error-block__text">{{ agent.last_apply_message }}</div>
          </div>
        </div>
      </div>

      <div class="agent-detail__sections agent-detail__detail-panels">
        <section class="agent-detail__group" data-testid="detail-group-associations">
          <header class="agent-detail__group-head">
            <h2 class="agent-detail__group-title">{{ t('agents.detail.groups.associations') }}</h2>
          </header>
          <div class="agent-detail__group-body">
            <!-- Services on this node (entry + service side) -->
            <TrafficCollapsibleSection
              class="agent-detail__section"
              icon="i-mdi-layers-outline"
              :title="t('agents.detail.services.title')"
              :subtitle="servicesSubtitle"
              :default-expanded="true"
              data-testid="detail-services-section"
            >
              <BaseListCard class="rules-list-card agent-detail__panel agent-detail__panel--inset" :clickable="false">
                <div class="simple-list simple-list--services" data-testid="detail-services-list">
                  <div
                    v-for="service in visibleServices"
                    :key="service.id"
                    class="simple-list__row simple-list__row--clickable simple-list__row--compact simple-list__row--services"
                    role="button"
                    tabindex="0"
                    :data-testid="`detail-service-row-${service.id}`"
                    @click="navigateToService(service)"
                    @keydown.enter.prevent="navigateToService(service)"
                    @keydown.space.prevent="navigateToService(service)"
                  >
                    <span class="simple-list__service-identity">
                      <span class="simple-list__primary" :title="servicePrimary(service)">{{ servicePrimary(service) }}</span>
                      <span v-if="serviceEntrySubtitle(service)" class="simple-list__service-entry" :title="serviceEntrySubtitle(service)">{{ serviceEntrySubtitle(service) }}</span>
                    </span>
                    <span class="simple-list__meta">
                      <span class="simple-list__arrow" aria-hidden="true">{{ serviceBackend(service) ? '→' : '' }}</span>
                      <span class="simple-list__secondary" :title="serviceBackend(service)">{{ serviceBackend(service) }}</span>
                    </span>
                    <span class="simple-list__tags-inline" :title="listTags(service.tags).join(', ')">
                      <BaseBadge
                        v-for="tag in listTags(service.tags).slice(0, 4)"
                        :key="tag"
                        tone="neutral"
                        size="sm"
                      >{{ tag }}</BaseBadge>
                      <BaseBadge v-if="listTags(service.tags).length > 4" tone="neutral" size="sm">+{{ listTags(service.tags).length - 4 }}</BaseBadge>
                    </span>
                    <span class="simple-list__side">
                      <BaseBadge
                        v-for="role in serviceNodeRoles(service)"
                        :key="role.key"
                        :tone="role.tone"
                        size="sm"
                        :data-testid="`detail-service-role-${role.key}`"
                      >{{ role.label }}</BaseBadge>
                      <BaseBadge :tone="service.kind === 'web' ? 'primary' : 'neutral'" size="sm">
                        {{ service.kind === 'web' ? t('agents.detail.services.kindWeb') : t('agents.detail.services.kindPort') }}
                      </BaseBadge>
                      <StatusPill :status="serviceStatus(service)" size="sm" />
                    </span>
                  </div>
                  <div v-if="!agentServices.length" class="simple-list__empty-services">
                    <p class="empty-hint empty-hint--inline">{{ t('agents.detail.services.empty') }}</p>
                    <RouterLink
                      :to="{ path: '/services/new', query: { agentId: agentId } }"
                      class="simple-list__publish-link"
                      data-testid="detail-services-publish"
                    >
                      {{ t('agents.detail.services.publishCta') }}
                    </RouterLink>
                  </div>
                  <button
                    v-if="agentServices.length > LIST_PREVIEW_LIMIT"
                    type="button"
                    class="simple-list__more"
                    data-testid="detail-services-more"
                    @click="toggleListExpanded('services')"
                  >{{ listMoreLabel(agentServices.length, 'services') }}</button>
                </div>
              </BaseListCard>
            </TrafficCollapsibleSection>

            <TrafficCollapsibleSection class="agent-detail__section" icon="i-mdi-certificate-outline" :title="t('agents.detail.sections.certificates')" :subtitle="certificatesSubtitle">
              <BaseListCard class="rules-list-card agent-detail__panel agent-detail__panel--inset" :clickable="false">
                <div class="simple-list simple-list--certs" data-testid="detail-certificates-list">
                  <div
                    v-for="cert in visibleCertificates"
                    :key="cert.id"
                    class="simple-list__row simple-list__row--clickable simple-list__row--compact simple-list__row--certs"
                    role="button"
                    tabindex="0"
                    @click="navigateToCertificate(cert)"
                    @keydown.enter.prevent="navigateToCertificate(cert)"
                    @keydown.space.prevent="navigateToCertificate(cert)"
                  >
                    <span class="simple-list__primary" :title="certificatePrimary(cert)">{{ certificatePrimary(cert) }}</span>
                    <span class="simple-list__meta">
                      <span class="simple-list__secondary" :title="certificateSecondary(cert)">{{ certificateSecondary(cert) }}</span>
                    </span>
                    <span class="simple-list__tags-inline" :title="listTags(cert.tags).join(', ')">
                      <BaseBadge
                        v-for="tag in listTags(cert.tags).slice(0, 5)"
                        :key="tag"
                        tone="neutral"
                        size="sm"
                      >{{ tag }}</BaseBadge>
                      <BaseBadge v-if="listTags(cert.tags).length > 5" tone="neutral" size="sm">+{{ listTags(cert.tags).length - 5 }}</BaseBadge>
                    </span>
                    <span class="simple-list__side">
                      <BaseBadge :tone="certificateStatusBadge(cert).tone" size="sm">{{ certificateStatusBadge(cert).label }}</BaseBadge>
                    </span>
                  </div>
                  <p v-if="!certificates.length" class="empty-hint">{{ t('agents.detail.empty.certificates') }}</p>
                  <button
                    v-if="certificates.length > LIST_PREVIEW_LIMIT"
                    type="button"
                    class="simple-list__more"
                    data-testid="detail-certificates-more"
                    @click="toggleListExpanded('certificates')"
                  >{{ listMoreLabel(certificates.length, 'certificates') }}</button>
                </div>
              </BaseListCard>
            </TrafficCollapsibleSection>

            <TrafficCollapsibleSection class="agent-detail__section" icon="i-mdi-transit-connection-variant" :title="t('agents.detail.sections.relayListeners')" :subtitle="relayListenersSubtitle">
              <BaseListCard class="rules-list-card agent-detail__panel agent-detail__panel--inset" :clickable="false">
                <div class="simple-list simple-list--listeners" data-testid="detail-listeners-list">
                  <div
                    v-for="listener in visibleListeners"
                    :key="listener.id"
                    class="simple-list__row simple-list__row--clickable simple-list__row--compact simple-list__row--listeners"
                    role="button"
                    tabindex="0"
                    @click="navigateToListener(listener)"
                    @keydown.enter.prevent="navigateToListener(listener)"
                    @keydown.space.prevent="navigateToListener(listener)"
                  >
                    <span class="simple-list__primary" :title="listenerPrimary(listener)">{{ listenerPrimary(listener) }}</span>
                    <span class="simple-list__meta">
                      <span class="simple-list__secondary" :title="listenerListenAddr(listener)">{{ listenerListenAddr(listener) }}</span>
                      <span class="simple-list__arrow" aria-hidden="true">{{ listenerPublicAddr(listener) ? '→' : '' }}</span>
                      <span class="simple-list__secondary" :title="listenerPublicAddr(listener)">{{ listenerPublicAddr(listener) }}</span>
                    </span>
                    <span class="simple-list__tags-inline" :title="listTags(listener.tags).join(', ')">
                      <BaseBadge
                        v-for="tag in listTags(listener.tags).slice(0, 5)"
                        :key="tag"
                        tone="neutral"
                        size="sm"
                      >{{ tag }}</BaseBadge>
                      <BaseBadge v-if="listTags(listener.tags).length > 5" tone="neutral" size="sm">+{{ listTags(listener.tags).length - 5 }}</BaseBadge>
                    </span>
                    <span class="simple-list__side">
                      <BaseBadge
                        v-if="listener.managed_by_service_id"
                        tone="primary"
                        size="sm"
                      >{{ t('agents.detail.listener.managedByService') }}</BaseBadge>
                      <BaseBadge
                        v-if="listenerTransportLabel(listener)"
                        tone="neutral"
                        subtone="secondary"
                        size="sm"
                      >{{ listenerTransportLabel(listener) }}</BaseBadge>
                      <BaseBadge :tone="listener.enabled !== false ? 'success' : 'neutral'" size="sm">
                        {{ listener.enabled !== false ? t('agents.detail.listener.enabled') : t('agents.detail.listener.disabled') }}
                      </BaseBadge>
                    </span>
                  </div>
                  <p v-if="!relayListeners.length" class="empty-hint">{{ t('agents.detail.empty.relayListeners') }}</p>
                  <button
                    v-if="relayListeners.length > LIST_PREVIEW_LIMIT"
                    type="button"
                    class="simple-list__more"
                    data-testid="detail-listeners-more"
                    @click="toggleListExpanded('listeners')"
                  >{{ listMoreLabel(relayListeners.length, 'listeners') }}</button>
                </div>
              </BaseListCard>
            </TrafficCollapsibleSection>
          </div>
        </section>

        <section class="agent-detail__group" data-testid="detail-group-system">
          <header class="agent-detail__group-head">
            <h2 class="agent-detail__group-title">{{ t('agents.detail.groups.system') }}</h2>
          </header>
          <div class="agent-detail__group-body">
            <TrafficCollapsibleSection class="agent-detail__section" icon="i-mdi-information-outline" :title="t('agents.detail.sections.systemInfo')">
              <div class="info-sections">
                <BaseListCard class="info-card agent-detail__panel agent-detail__panel--inset" :title="t('agents.detail.system.packageTitle')" :clickable="false">
                  <div class="info-grid">
                    <div class="info-row info-row--clean"><span>{{ t('agents.detail.system.version') }}</span><span>{{ runningPackageVersion }}</span></div>
                    <div class="info-row info-row--clean"><span>{{ t('agents.detail.system.platform') }}</span><span>{{ agent.runtime_package_platform || agent.platform || '—' }}</span></div>
                    <div class="info-row info-row--clean"><span>{{ t('agents.detail.system.arch') }}</span><span>{{ agent.runtime_package_arch || '—' }}</span></div>
                    <div class="info-row info-row--clean"><span>{{ t('agents.detail.system.runningSha') }}</span><span :title="runningPackageSha">{{ shortSha(runningPackageSha) }}</span></div>
                    <div class="info-row info-row--clean"><span>{{ t('agents.detail.system.desiredSha') }}</span><span :title="agent.desired_package_sha256 || ''">{{ shortSha(agent.desired_package_sha256) }}</span></div>
                    <div class="info-row info-row--clean"><span>{{ t('agents.detail.system.packageStatus') }}</span><span>{{ packageStatusLabel(runningPackageStatus) }}</span></div>
                  </div>
                </BaseListCard>

                <BaseListCard class="info-card agent-detail__panel agent-detail__panel--inset" :title="t('agents.detail.system.identityTitle')" :clickable="false">
                  <div class="info-grid">
                    <div class="info-row info-row--clean"><span>{{ t('agents.detail.system.role') }}</span><span>{{ modeLabel(agent.mode) }}</span></div>
                    <div class="info-row info-row--clean" data-testid="detail-identity-ipv4">
                      <span>IPv4</span>
                      <span class="info-row__value-copy">
                        <code class="info-row__value-code">{{ identityIPv4 || '—' }}</code>
                        <CopyButton
                          :value="identityIPv4"
                          :label="t('agents.detail.metrics.copyIpv4')"
                          :success-message="t('agents.detail.metrics.copiedIpv4')"
                          data-testid="detail-identity-copy-ipv4"
                        />
                      </span>
                    </div>
                    <div class="info-row info-row--clean" data-testid="detail-identity-ipv6">
                      <span>IPv6</span>
                      <span class="info-row__value-copy">
                        <code class="info-row__value-code">{{ displayIPv6 || '—' }}</code>
                        <CopyButton
                          :value="displayIPv6"
                          :label="t('agents.detail.metrics.copyIpv6')"
                          :success-message="t('agents.detail.metrics.copiedIpv6')"
                          data-testid="detail-identity-copy-ipv6"
                        />
                      </span>
                    </div>
                    <div class="info-row info-row--clean" data-testid="detail-identity-domain"><span>{{ t('agents.detail.system.domain') }}</span><span>{{ agent.ddns_domain || '—' }}</span></div>
                    <div class="info-row info-row--clean" data-testid="detail-identity-ddns-status">
                      <span>{{ t('agents.detail.system.ddnsStatus') }}</span>
                      <span><BaseBadge :tone="ddnsBadge.tone" size="sm">{{ ddnsBadge.label }}</BaseBadge></span>
                    </div>
                    <div class="info-row info-row--clean"><span>{{ t('agents.detail.system.lastSeen') }}</span><span>{{ agent.last_seen_at ? new Date(agent.last_seen_at).toLocaleString(locale) : '—' }}</span></div>
                  </div>
                </BaseListCard>
              </div>
            </TrafficCollapsibleSection>

            <TrafficCollapsibleSection
              class="agent-detail__section"
              icon="i-mdi-sync"
              :title="t('agents.detail.sections.syncEvents')"
              :subtitle="syncStatusLabel"
              :default-expanded="agent.last_apply_status === 'failed'"
            >
              <BaseListCard class="info-card agent-detail__panel agent-detail__panel--inset" :clickable="false">
                <div class="info-grid">
                  <div class="info-row info-row--clean">
                    <span>{{ t('agents.detail.sync.status') }}</span>
                    <BaseBadge :tone="syncStatusTone" size="sm">{{ syncStatusLabel }}</BaseBadge>
                  </div>
                  <div class="info-row info-row--clean"><span>{{ t('agents.detail.sync.message') }}</span><span>{{ agent.last_apply_message || '—' }}</span></div>
                  <div class="info-row info-row--clean"><span>{{ t('agents.detail.sync.time') }}</span><span>{{ agent.last_apply_at ? new Date(agent.last_apply_at).toLocaleString(locale) : '—' }}</span></div>
                </div>
              </BaseListCard>
            </TrafficCollapsibleSection>

            <TrafficCollapsibleSection
              class="agent-detail__section"
              icon="i-mdi-text-box-outline"
              :title="t('agents.detail.sections.runtimeLogs')"
              :subtitle="runtimeLogsSubtitle"
              data-testid="detail-runtime-logs-section"
            >
              <BaseListCard class="info-card agent-detail__panel agent-detail__panel--inset" :clickable="false">
                <div class="runtime-logs" data-testid="detail-runtime-logs-panel">
                  <form class="runtime-logs__toolbar" @submit.prevent="loadRuntimeLogs">
                    <BaseSelect
                      v-model="runtimeLogLevel"
                      class="runtime-logs__select"
                      :options="runtimeLogLevelOptions"
                      :aria-label="t('agents.detail.runtimeLogs.levelAria')"
                      data-testid="detail-runtime-logs-level"
                      @update:model-value="loadRuntimeLogs"
                    />
                    <input
                      v-model.trim="runtimeLogKeyword"
                      type="search"
                      class="input-base runtime-logs__search"
                      :placeholder="t('agents.detail.runtimeLogs.searchPlaceholder')"
                      data-testid="detail-runtime-logs-search"
                    />
                    <BaseButton
                      type="submit"
                      variant="secondary"
                      size="sm"
                      :disabled="runtimeLogsLoading"
                      data-testid="detail-runtime-logs-refresh"
                    >
                      {{ runtimeLogsLoading ? t('agents.detail.runtimeLogs.loading') : (runtimeLogsLoaded ? t('agents.detail.runtimeLogs.refresh') : t('agents.detail.runtimeLogs.fetch')) }}
                    </BaseButton>
                  </form>

                  <p v-if="runtimeLogsOffline" class="runtime-logs__notice runtime-logs__notice--warn" data-testid="detail-runtime-logs-offline">
                    {{ runtimeLogsOffline }}
                  </p>
                  <p v-else-if="runtimeLogsError" class="runtime-logs__notice runtime-logs__notice--error" data-testid="detail-runtime-logs-error">
                    {{ runtimeLogsError }}
                  </p>
                  <div v-else-if="runtimeLogEntries.length" class="runtime-logs__list" data-testid="detail-runtime-logs-list">
                    <div v-for="(entry, idx) in runtimeLogEntries" :key="`${entry.timestamp}-${idx}`" class="runtime-logs__row">
                      <span class="runtime-logs__time">{{ formatRuntimeLogTime(entry.timestamp) }}</span>
                      <BaseBadge :tone="runtimeLogLevelTone(entry.level)" size="sm">{{ (entry.level || 'info').toUpperCase() }}</BaseBadge>
                      <span class="runtime-logs__msg">{{ entry.message }}</span>
                    </div>
                  </div>
                  <p v-else class="empty-hint">
                    {{ runtimeLogsLoaded ? t('agents.detail.runtimeLogs.emptyLoaded') : t('agents.detail.runtimeLogs.emptyIdle') }}
                  </p>
                </div>
              </BaseListCard>
            </TrafficCollapsibleSection>
          </div>
        </section>
      </div>

      <AgentUpgradeGuideModal
        v-model="upgradeGuideOpen"
        :agent="agent"
      />

      <BaseModal
        v-model="analysisModalVisible"
        :title="t('agents.detail.traffic.analysisTitle')"
        :subtitle="t('agents.detail.traffic.analysisSubtitle')"
        size="lg"
        :show-footer="false"
      >
        <div class="traffic-scenario-modal traffic-scenario-modal--analysis" data-testid="traffic-analysis-modal-body">
          <div class="traffic-scenario-modal__context" data-testid="traffic-analysis-context">
            <div class="traffic-scenario-modal__context-main">
              <span class="traffic-scenario-modal__context-label">{{ t('agents.detail.traffic.analysisTotalLabel') }}</span>
              <span class="traffic-scenario-modal__context-value">{{ trafficUsedDisplay }}</span>
            </div>
            <span v-if="trafficAnalysisContextHint" class="traffic-scenario-modal__context-hint">{{ trafficAnalysisContextHint }}</span>
          </div>
          <section class="traffic-scenario-modal__section" data-testid="traffic-analysis-section-breakdown">
            <header class="traffic-scenario-modal__section-header traffic-scenario-modal__section-header--analysis">
              <h3 class="traffic-scenario-modal__section-title">{{ t('agents.detail.traffic.breakdownTitle') }}</h3>
              <p class="traffic-scenario-modal__section-desc">{{ t('agents.detail.traffic.breakdownDesc') }}</p>
            </header>
            <div class="traffic-scenario-modal__panel traffic-scenario-modal__panel--table" data-testid="traffic-analysis-breakdown-panel">
              <TrafficBreakdownTable :tabs="trafficBreakdownTabs" :clickable="true" @click-row="openBreakdownTrendModal" />
            </div>
          </section>
        </div>
      </BaseModal>

      <BaseModal
        v-model="managementModalVisible"
        :title="t('agents.detail.traffic.managementTitle')"
        :subtitle="t('agents.detail.traffic.managementSubtitle')"
        size="lg"
        :show-footer="false"
      >
        <div class="traffic-scenario-modal traffic-scenario-modal--management" data-testid="traffic-management-modal-body">
          <div class="traffic-scenario-modal__context traffic-scenario-modal__context--status" data-testid="traffic-management-context">
            <div class="traffic-scenario-modal__context-main">
              <span class="traffic-scenario-modal__context-kicker">{{ t('agents.detail.traffic.quotaStatusKicker') }}</span>
              <span class="traffic-scenario-modal__context-label">{{ t('agents.detail.traffic.remainingLabel') }}</span>
              <span class="traffic-scenario-modal__context-value">{{ trafficRemainingDisplay }}</span>
            </div>
            <div v-if="trafficManagementContextHint" class="traffic-scenario-modal__context-meta">
              <span
                class="traffic-scenario-modal__context-hint"
                :class="{
                  'traffic-scenario-modal__context-hint--alert': trafficManagementContextTone === 'alert',
                  'traffic-scenario-modal__context-hint--muted': trafficManagementContextTone === 'muted',
                }"
              >{{ trafficManagementContextHint }}</span>
              <span class="traffic-scenario-modal__context-guide">{{ t('agents.detail.traffic.managementGuide') }}</span>
            </div>
          </div>
          <section class="traffic-scenario-modal__section traffic-scenario-modal__section--primary" data-testid="traffic-management-section-policy">
            <header class="traffic-scenario-modal__section-header traffic-scenario-modal__section-header--primary">
              <div class="traffic-scenario-modal__section-heading">
                <h3 class="traffic-scenario-modal__section-title">{{ t('agents.detail.traffic.policySectionTitle') }}</h3>
              </div>
              <p class="traffic-scenario-modal__section-desc">{{ t('agents.detail.traffic.policySectionDesc') }}</p>
            </header>
            <div class="traffic-scenario-modal__panel traffic-scenario-modal__panel--policy">
              <TrafficPolicyForm v-model="trafficPolicyForm" :saving="updateTrafficPolicyMutation.isPending.value || updateAgent.isPending.value" @save="saveTrafficPolicy" />
            </div>
          </section>
          <section class="traffic-scenario-modal__section traffic-scenario-modal__section--secondary" data-testid="traffic-management-section-history">
            <header class="traffic-scenario-modal__section-header traffic-scenario-modal__section-header--secondary">
              <div class="traffic-scenario-modal__section-heading">
                <h3 class="traffic-scenario-modal__section-title">{{ t('agents.detail.traffic.historySectionTitle') }}</h3>
              </div>
              <p class="traffic-scenario-modal__section-desc">{{ t('agents.detail.traffic.historySectionDesc') }}</p>
            </header>
            <div class="traffic-scenario-modal__panel traffic-scenario-modal__panel--history">
              <TrafficHistoryManager
                :policy="trafficPolicyForm"
                :calibrating="calibrateTrafficMutation.isPending.value"
                :cleaning="cleanupTrafficMutation.isPending.value"
                @calibrate="calibrateModalVisible = true"
                @calibrate-zero="showCalibrateZeroConfirm"
                @cleanup="showCleanupConfirm"
              />
            </div>
          </section>
        </div>
      </BaseModal>

      <TrafficTrendModal
        v-model:visible="trendModal.visible"
        :agent-id="agentId"
        :scope-type="trendModal.scopeType"
        :scope-id="trendModal.scopeId"
        :scope-label="trendModal.scopeLabel"
        :direction="trafficPolicyForm.direction"
      />
      <TrafficCalibrateModal
        v-model:visible="calibrateModalVisible"
        :agent-id="agentId"
        :current-used-bytes="trafficSummary.used_bytes ?? 0"
        :cycle-start="trafficSummary.cycle_start ?? ''"
        :cycle-end="trafficSummary.cycle_end ?? ''"
        @confirm="onCalibrateConfirm"
      />

      <BaseModal
        v-model="ddnsModalVisible"
        :title="t('agents.ddns.configModalTitle')"
        :subtitle="t('agents.ddns.configModalSubtitle')"
        size="md"
        :show-footer="false"
      >
        <div class="agent-detail__ddns-modal" data-testid="detail-ddns-modal-body">
          <AgentDdnsForm
            v-if="agent"
            v-model="ddnsForm"
            :saving="updateAgent.isPending.value"
            :status="agent.ddns_status || null"
            :active-domain="agent.ddns_domain || ''"
            @save="saveDdns"
            @cancel="ddnsModalVisible = false"
          />
        </div>
      </BaseModal>

      <BaseModal
        :model-value="editModalVisible"
        :title="t('agents.detail.editAction')"
        size="md"
        :show-footer="true"
        :before-close="guardEditBeforeClose"
        :prevent-close="updateAgent.isPending.value"
        data-test="detail-edit-modal"
        @update:model-value="onEditModalUpdate"
        @confirm="confirmEdit"
      >
        <div class="agent-detail__edit-modal" data-testid="detail-edit-modal-body">
          <div class="form-group">
            <label for="detail-edit-name">{{ t('agents.edit.nameLabel') }}</label>
            <input
              id="detail-edit-name"
              ref="editNameInputRef"
              v-model="editName"
              class="input-base"
              :class="{ 'input-error': Boolean(editErrors.name) }"
              data-testid="detail-edit-name"
              :placeholder="t('agents.edit.namePlaceholder')"
              :aria-invalid="editErrors.name ? 'true' : undefined"
              :aria-describedby="editErrors.name ? 'detail-edit-name-error' : undefined"
              @input="editErrors.name = ''"
              @keyup.enter="confirmEdit"
            />
            <FieldError v-if="editErrors.name" id="detail-edit-name-error" data-testid="detail-edit-name-error">
              {{ editErrors.name }}
            </FieldError>
          </div>
          <div v-if="!agent?.is_local" class="form-group">
            <label for="detail-edit-outbound">{{ t('agents.edit.outboundLabel') }}</label>
            <input
              id="detail-edit-outbound"
              ref="editOutboundInputRef"
              v-model="editOutboundProxy"
              class="input-base"
              :class="{ 'input-error': Boolean(editErrors.outbound_proxy_url) }"
              data-testid="detail-edit-outbound"
              :placeholder="t('agents.edit.outboundPlaceholder')"
              :aria-invalid="editErrors.outbound_proxy_url ? 'true' : undefined"
              :aria-describedby="editErrors.outbound_proxy_url ? 'detail-edit-outbound-error' : undefined"
              @input="editErrors.outbound_proxy_url = ''"
              @keyup.enter="confirmEdit"
            />
            <FieldError v-if="editErrors.outbound_proxy_url" id="detail-edit-outbound-error" data-testid="detail-edit-outbound-error">
              {{ editErrors.outbound_proxy_url }}
            </FieldError>
          </div>
          <div class="form-group">
            <label for="detail-edit-tags">{{ t('agents.edit.tagsLabel') }}</label>
            <div class="agent-detail__tag-editor" data-testid="detail-edit-tags">
              <span v-for="(tag, index) in editTags" :key="tag" class="tag">
                {{ tag }}
                <button
                  type="button"
                  class="agent-detail__tag-remove"
                  :aria-label="t('agents.edit.removeTagAria', { tag })"
                  @click="removeEditTag(index)"
                >
                  <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                    <line x1="18" y1="6" x2="6" y2="18"/>
                    <line x1="6" y1="6" x2="18" y2="18"/>
                  </svg>
                </button>
              </span>
              <input
                id="detail-edit-tags"
                v-model="editTagInput"
                class="agent-detail__tag-input"
                data-testid="detail-edit-tag-input"
                :placeholder="t('agents.edit.tagsPlaceholder')"
                @keydown.enter.prevent="addEditTag"
              />
            </div>
          </div>
        </div>
        <template #footer>
          <BaseButton
            variant="secondary"
            data-testid="detail-edit-cancel"
            :disabled="updateAgent.isPending.value"
            @click="requestCloseEdit"
          >
            {{ t('agents.edit.cancel') }}
          </BaseButton>
          <BaseButton
            variant="primary"
            data-testid="detail-edit-save"
            :loading="updateAgent.isPending.value"
            :disabled="updateAgent.isPending.value"
            @click="confirmEdit"
          >
            {{ updateAgent.isPending.value ? t('agents.edit.saving') : t('agents.edit.save') }}
          </BaseButton>
        </template>
      </BaseModal>

      <ConfirmDialog
        v-model="editConfirmOpen"
        :title="editConfirmTitle"
        :message="editConfirmMessage"
        :confirm-text="editConfirmText"
        :cancel-text="editCancelText"
        tone="warning"
        data-test="detail-edit-unsaved-confirm"
        @confirm="confirmEditLeave"
        @cancel="cancelEditLeave"
      />

      <DeleteConfirmDialog
        :show="confirmDialog.visible"
        :title="confirmDialog.title"
        :message="confirmDialog.message"
        :confirm-text="confirmDialog.confirmText"
        :loading="confirmDialog.loading"
        @confirm="onConfirmDialogConfirm"
        @cancel="confirmDialog.visible = false"
      />
    </div>
  </div>
  <div v-else-if="isLoading" class="agent-detail agent-detail__loading" data-testid="detail-loading">
    <SkeletonList variant="cards" :count="4" :label="t('agents.detail.loadingLabel')" />
  </div>
  <div v-else-if="isAgentsError" class="agent-detail agent-detail__fetch-error">
    <ErrorState
      data-testid="detail-load-error"
      :title="t('agents.detail.loadErrorTitle')"
      :message="t('agents.detail.loadErrorMessage')"
      :retrying="isAgentsFetching"
      @retry="retryAgents"
    />
  </div>
  <div v-else class="agent-detail agent-detail__not-found" data-testid="detail-not-found">
    <EmptyState
      :title="t('agents.detail.notFoundTitle')"
      :description="t('agents.detail.notFoundDesc')"
    >
      <template #icon>
        <svg width="28" height="28" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" aria-hidden="true">
          <circle cx="12" cy="12" r="10"/>
          <line x1="12" y1="8" x2="12" y2="12"/>
          <line x1="12" y1="16" x2="12.01" y2="16"/>
        </svg>
      </template>
      <template #action>
        <RouterLink to="/agents" class="agent-detail__not-found-link">{{ t('agents.detail.backToAgents') }}</RouterLink>
      </template>
    </EmptyState>
  </div>
</template>

<script setup>
import { ref, computed, watch, nextTick } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useQuery } from '@tanstack/vue-query'
import { useI18n } from '../i18n'
import AgentStatusBadge from '../components/AgentStatusBadge.vue'
import BaseListCard from '../components/base/BaseListCard.vue'
import BaseBadge from '../components/base/BaseBadge.vue'
import BaseButton from '../components/base/BaseButton.vue'
import BaseCallout from '../components/base/BaseCallout.vue'
import BaseIconButton from '../components/base/BaseIconButton.vue'
import BaseMenu from '../components/base/BaseMenu.vue'
import BaseSelect from '../components/base/BaseSelect.vue'
import ConfirmDialog from '../components/base/ConfirmDialog.vue'
import EmptyState from '../components/base/EmptyState.vue'
import ErrorState from '../components/base/ErrorState.vue'
import FieldError from '../components/base/FieldError.vue'
import SkeletonList from '../components/base/SkeletonList.vue'
import StatusPill from '../components/base/StatusPill.vue'
import CopyButton from '../components/common/CopyButton.vue'
import AgentMetricTile from '../components/AgentMetricTile.vue'
import TrafficCollapsibleSection from '../components/traffic/TrafficCollapsibleSection.vue'
import { useDirtySnapshot, useUnsavedGuard } from '../composables/useUnsavedGuard'
import { useAllServices } from '../hooks/useServices'
import { useCertificates } from '../hooks/useCertificates'
import { useRelayListeners } from '../hooks/useRelayListeners'
import { useAgents, useDeleteAgent, useUpdateAgent } from '../hooks/useAgents'
import { applyConfig, fetchAgentStats, fetchSystemInfo } from '../api'
import { fetchAgentRuntimeLogs } from '../api/logs'
import { useCalibrateTraffic, useCleanupTraffic, useTrafficPolicy, useTrafficSummary, useTrafficTrend, useUpdateTrafficPolicy } from '../hooks/useTraffic'
import { messageStore } from '../stores/messages'
import { buildOutboundProxyPayload } from './outboundProxyURL'
import { getAgentStatus, timeAgoLong } from '../utils/agentHelpers.js'
import { barTone, bytesPair, cpuUsage } from '../utils/agentMetrics.js'
import { isAgentNeedsUpgrade, localizedDdnsStatusBadge } from '../components/agent/agentUpgrade.js'
import {
  agentTrafficBytes,
  formatBytes,
  formatQuota,
  normalizeTrafficPolicy,
  normalizeTrafficTrendPoints
} from '../utils/trafficStats.js'
import BaseModal from '../components/base/BaseModal.vue'
import TrafficTrendChart from '../components/traffic/TrafficTrendChart.vue'
import TrafficTrendModal from '../components/traffic/TrafficTrendModal.vue'
import TrafficSummaryCards from '../components/traffic/TrafficSummaryCards.vue'
import TrafficBreakdownTable from '../components/traffic/TrafficBreakdownTable.vue'
import TrafficPolicyForm from '../components/traffic/TrafficPolicyForm.vue'
import TrafficHistoryManager from '../components/traffic/TrafficHistoryManager.vue'
import TrafficCalibrateModal from '../components/traffic/TrafficCalibrateModal.vue'
import DeleteConfirmDialog from '../components/DeleteConfirmDialog.vue'
import AgentDdnsForm from '../components/agent/AgentDdnsForm.vue'
import AgentUpgradeGuideModal from '../components/agent/AgentUpgradeGuideModal.vue'
import OperationStatusList from '../components/operations/OperationStatusList.vue'

const route = useRoute()
const router = useRouter()
const { t, locale } = useI18n()
const agentId = computed(() => route.params.id)

const {
  data: agentsData,
  isLoading,
  isError: agentsIsError,
  isFetching: agentsIsFetching,
  refetch: refetchAgents
} = useAgents()
const isAgentsError = computed(() => Boolean(agentsIsError?.value))
const isAgentsFetching = computed(() => Boolean(agentsIsFetching?.value))
const agent = computed(() => agentsData.value?.find(a => a.id === agentId.value))
const agentNeedsUpgrade = computed(() => isAgentNeedsUpgrade(agent.value))
const upgradeGuideOpen = ref(false)

function retryAgents() {
  return refetchAgents?.()
}

const runningPackageSha = computed(() => String(agent.value?.runtime_package_sha256 || '').trim())
const desiredPackageSha = computed(() => String(agent.value?.desired_package_sha256 || '').trim())
const runningPackageVersion = computed(() => agent.value?.runtime_package_version || agent.value?.version || '—')
const runningPackageStatus = computed(() => {
  const running = runningPackageSha.value
  const desired = desiredPackageSha.value
  if (running && desired && running.toLowerCase() !== desired.toLowerCase()) return 'pending'
  return agent.value?.package_sync_status
})

const ddnsBadge = computed(() => localizedDdnsStatusBadge(agent.value?.ddns_status?.status, t))

const updateAgent = useUpdateAgent()
const deleteAgent = useDeleteAgent()
const outboundProxyURL = ref('')
const editModalVisible = ref(false)
const editName = ref('')
const editOutboundProxy = ref('')
const editTags = ref([])
const editTagInput = ref('')
const editErrors = ref({ name: '', outbound_proxy_url: '' })
const editNameInputRef = ref(null)
const editOutboundInputRef = ref(null)

const { isDirty: isEditDirty, markClean: markEditClean } = useDirtySnapshot(() => ({
  name: editName.value,
  outbound_proxy_url: editOutboundProxy.value,
  tags: [...editTags.value],
  tag_input: editTagInput.value,
}))

const {
  confirmOpen: editConfirmOpen,
  confirmTitle: editConfirmTitle,
  confirmMessage: editConfirmMessage,
  confirmText: editConfirmText,
  cancelText: editCancelText,
  requestLeave: requestEditLeave,
  confirmLeave: confirmEditLeave,
  cancelLeave: cancelEditLeave,
  reset: resetEditUnsavedGuard,
  guardBeforeClose: guardEditBeforeClose,
} = useUnsavedGuard({
  isDirty: () => editModalVisible.value && isEditDirty.value,
})

// Services associated with this node (entry side and service side)
const { data: agentServicesData } = useAllServices({
  agentId,
  enabled: computed(() => Boolean(agentId.value))
})
const agentServices = computed(() => Array.isArray(agentServicesData.value) ? agentServicesData.value : [])
const webServicesCount = computed(() => agentServices.value.filter((service) => service.kind === 'web').length)
const portServicesCount = computed(() => agentServices.value.filter((service) => service.kind === 'port').length)
const servicesById = computed(() => new Map(agentServices.value.map((service) => [String(service.id), service])))

const { data: certificatesData } = useCertificates(agentId)
const certificates = computed(() => certificatesData.value ?? [])
const certificatesCount = computed(() => certificates.value.length)

const { data: relayListenersData } = useRelayListeners(agentId)
const relayListeners = computed(() => relayListenersData.value ?? [])
const relayListenersCount = computed(() => relayListeners.value.length)

const LIST_PREVIEW_LIMIT = 10
const expandedLists = ref({ services: false, certificates: false, listeners: false })
const visibleServices = computed(() => expandedLists.value.services ? agentServices.value : agentServices.value.slice(0, LIST_PREVIEW_LIMIT))
const visibleCertificates = computed(() => expandedLists.value.certificates ? certificates.value : certificates.value.slice(0, LIST_PREVIEW_LIMIT))
const visibleListeners = computed(() => expandedLists.value.listeners ? relayListeners.value : relayListeners.value.slice(0, LIST_PREVIEW_LIMIT))

function toggleListExpanded(key) {
  expandedLists.value = { ...expandedLists.value, [key]: !expandedLists.value[key] }
}

function listMoreLabel(total, key) {
  return expandedLists.value[key]
    ? t('agents.detail.listFooter.collapse')
    : t('agents.detail.listFooter.viewAll', { total })
}

const { data: agentStatsData, dataUpdatedAt: agentStatsUpdatedAt, isError: agentStatsIsError, isFetched: agentStatsIsFetched, refetch: refetchAgentStats } = useQuery({
  queryKey: ['agent-stats', agentId],
  queryFn: () => fetchAgentStats(agentId.value),
  enabled: () => !!agentId.value,
  refetchInterval: 10_000
})
const { data: systemInfoData, isSuccess: isSystemInfoLoaded } = useQuery({
  queryKey: ['system-info'],
  queryFn: fetchSystemInfo
})
const agentStats = computed(() => agentStatsData.value ?? {})
const agentStatsRefreshKey = computed(() => agentStatsUpdatedAt.value || 0)
const systemInfo = computed(() => systemInfoData.value ?? {})
const trafficStatsEnabled = computed(() => isSystemInfoLoaded.value && systemInfo.value?.traffic_stats_enabled !== false)
const trafficPolicyQuery = useTrafficPolicy(computed(() => trafficStatsEnabled.value ? agentId.value : null))
const trafficSummaryQuery = useTrafficSummary(computed(() => trafficStatsEnabled.value ? agentId.value : null))
const trafficTrendGranularityOptions = computed(() => [
  { value: 'hour', label: t('agents.detail.traffic.granularityHour') },
  { value: 'day', label: t('agents.detail.traffic.granularityDay') },
  { value: 'month', label: t('agents.detail.traffic.granularityMonth') }
])
const trafficTrendGranularity = ref('day')
const trafficTrendQuery = useTrafficTrend(
  computed(() => trafficStatsEnabled.value ? agentId.value : null),
  computed(() => ({ granularity: trafficTrendGranularity.value }))
)
const updateTrafficPolicyMutation = useUpdateTrafficPolicy(computed(() => agentId.value))
const calibrateTrafficMutation = useCalibrateTraffic(computed(() => agentId.value))
const cleanupTrafficMutation = useCleanupTraffic(computed(() => agentId.value))
const quotaUnits = [
  { value: 'B', label: 'B', factor: 1 },
  { value: 'KiB', label: 'KiB', factor: 1024 },
  { value: 'MiB', label: 'MiB', factor: 1024 ** 2 },
  { value: 'GiB', label: 'GiB', factor: 1024 ** 3 },
  { value: 'TiB', label: 'TiB', factor: 1024 ** 4 }
]
const trafficPolicyForm = ref(normalizeTrafficPolicyForm())
const analysisModalVisible = ref(false)
const managementModalVisible = ref(false)
const trafficSummaryLoading = computed(() => Boolean(trafficSummaryQuery.isLoading.value))
const trafficTrendLoading = computed(() => Boolean(trafficTrendQuery.isLoading.value))
const trafficSummary = computed(() => trafficSummaryQuery.data.value ?? {})
const trafficTrendPoints = computed(() => normalizeTrafficTrendPoints(trafficTrendQuery.data.value ?? [], trafficPolicyForm.value.direction))
const trafficHealthBadge = computed(() => {
  if (trafficSummaryLoading.value) {
    return { tone: 'neutral', label: t('agents.detail.traffic.healthLoading') }
  }
  if (trafficSummary.value.blocked) {
    return { tone: 'danger', label: t('agents.detail.traffic.healthBlocked') }
  }
  return { tone: 'success', label: t('agents.detail.traffic.healthNormal') }
})
const trafficUsedDisplay = computed(() => {
  if (trafficSummaryLoading.value) return '—'
  return formatBytes(agentTrafficBytes(trafficSummary.value))
})
const trafficRemainingDisplay = computed(() => {
  if (trafficSummaryLoading.value) return '—'
  const quota = trafficSummary.value.monthly_quota_bytes
  if (quota == null || quota === '') return t('agents.detail.traffic.unlimited')
  if (trafficSummary.value.remaining_bytes != null && trafficSummary.value.remaining_bytes !== '') {
    return formatBytes(trafficSummary.value.remaining_bytes)
  }
  const used = agentTrafficBytes(trafficSummary.value)
  return formatBytes(Math.max(0, Number(quota) - used))
})
const trafficAnalysisContextHint = computed(() => {
  if (trafficSummaryLoading.value) return t('agents.detail.traffic.loadingEllipsis')
  const quota = trafficSummary.value.monthly_quota_bytes
  if (quota == null || quota === '') return t('agents.detail.traffic.noQuota')
  return t('agents.detail.traffic.quotaDisplay', { quota: formatQuota(quota, t('agents.detail.traffic.unlimited')) })
})
const trafficManagementContextHint = computed(() => {
  if (trafficSummaryLoading.value) return t('agents.detail.traffic.loadingEllipsis')
  if (trafficSummary.value.blocked) return t('agents.detail.traffic.quotaExceededBlocked')
  const quota = trafficSummary.value.monthly_quota_bytes
  if (quota == null || quota === '') return t('agents.detail.traffic.noQuota')
  return t('agents.detail.traffic.quotaDisplay', { quota: formatQuota(quota, t('agents.detail.traffic.unlimited')) })
})
const trafficManagementContextTone = computed(() => {
  if (trafficSummaryLoading.value) return 'muted'
  if (trafficSummary.value.blocked) return 'alert'
  const quota = trafficSummary.value.monthly_quota_bytes
  if (quota == null || quota === '') return 'muted'
  return 'default'
})

const trafficBreakdownTabs = computed(() => {
  const serviceRows = normalizeTrafficBreakdownRows(trafficSummary.value.services)
  const tabs = []
  if (serviceRows.length) {
    tabs.push({
      id: 'services',
      label: t('agents.detail.traffic.tabServices'),
      rows: serviceRows.map((row) => {
        const svc = servicesById.value.get(row.scope_id)
        return {
          ...row,
          label: svc?.name ? `${svc.name} (#${row.scope_id})` : t('agents.detail.traffic.serviceRowLabel', { id: row.scope_id })
        }
      })
    })
  }
  const httpRows = normalizeTrafficBreakdownRows(trafficSummary.value.http_rules)
  if (httpRows.length) {
    tabs.push({
      id: 'http',
      label: t('agents.detail.traffic.tabHttp'),
      rows: httpRows
    })
  }
  const l4Rows = normalizeTrafficBreakdownRows(trafficSummary.value.l4_rules)
  if (l4Rows.length) {
    tabs.push({
      id: 'l4',
      label: t('agents.detail.traffic.tabL4'),
      rows: l4Rows
    })
  }
  const relayRows = normalizeTrafficBreakdownRows(trafficSummary.value.relay_listeners)
  if (relayRows.length) {
    tabs.push({
      id: 'relay',
      label: t('agents.detail.traffic.tabRelay'),
      rows: relayRows
    })
  }
  const hostRows = normalizeTrafficBreakdownRows([
    ...(trafficSummary.value.host_total ? [trafficSummary.value.host_total] : []),
    ...(trafficSummary.value.host_interfaces || [])
  ])
  if (hostRows.length) {
    tabs.push({
      id: 'host',
      label: t('agents.detail.traffic.tabHost'),
      rows: hostRows
    })
  }
  return tabs
})

const agentMetricsData = computed(() => metricsFromAgentStats(agentStats.value) || agent.value?.monitor?.metrics || agent.value?.metrics || {})
const metricsLoadError = computed(() =>
  agentStatsIsError.value && !(agent.value?.monitor?.metrics || agent.value?.metrics)
)
const networkMetrics = computed(() => agentMetricsData.value.network || null)
const detailIsOffline = computed(() => getAgentStatus(agent.value) === 'offline')
function hasMetricValue(value) {
  return value !== null && value !== undefined && value !== ''
}
const detailMetricsEmpty = computed(() => {
  const m = agentMetricsData.value
  const keys = [
    'cpu_usage_percent', 'cpu_used_cores',
    'memory_usage_percent', 'memory_used_bytes',
    'disk_usage_percent', 'disk_used_bytes'
  ]
  if (keys.some((key) => hasMetricValue(m[key]))) return false
  const net = networkMetrics.value
  return !(net && (hasMetricValue(net.rx_bytes_per_second) || hasMetricValue(net.tx_bytes_per_second)))
})
const showOfflinePanel = computed(() => detailIsOffline.value
  || (detailMetricsEmpty.value && agentStatsIsFetched.value))
const offlineTitle = computed(() => (detailIsOffline.value ? t('agents.card.offlineTitle') : t('agents.card.noMetricsTitle')))
const lastSeenText = computed(() => (
  agent.value?.last_seen_at
    ? t('agents.card.lastOnline', { time: timeAgoLong(agent.value.last_seen_at) })
    : t('agents.card.neverReported')
))
const displayIPv4 = computed(() => agent.value?.last_seen_ipv4 || agent.value?.ddns_status?.last_resolved_ipv4 || '')
const identityIPv4 = computed(() => displayIPv4.value || agent.value?.last_seen_ip || '')
const displayIPv6 = computed(() => agent.value?.last_seen_ipv6 || agent.value?.ddns_status?.last_resolved_ipv6 || '')

const STATUS_TONE = {
  online: 'success',
  offline: 'neutral',
  failed: 'danger',
  pending: 'warning',
}

const statusTone = computed(() => {
  if (agentNeedsUpgrade.value && getAgentStatus(agent.value) === 'online') return 'warning'
  return STATUS_TONE[getAgentStatus(agent.value)] || 'neutral'
})

const syncStatusTone = computed(() => {
  const status = agent.value?.last_apply_status
  if (status === 'success') return 'success'
  if (status === 'failed') return 'danger'
  if (status === 'pending') return 'warning'
  return 'primary'
})
const syncStatusLabel = computed(() => {
  const status = String(agent.value?.last_apply_status || '').trim()
  if (!status) return '—'
  const key = `agents.detail.sync.statusLabel.${status}`
  const translated = t(key)
  return translated !== key ? translated : status
})

const servicesSubtitle = computed(() => {
  if (!agentServices.value.length) return t('agents.detail.services.subtitleEmpty')
  return t('agents.detail.services.subtitle', { web: webServicesCount.value, port: portServicesCount.value })
})
const certificatesSubtitle = computed(() => String(certificatesCount.value))
const relayListenersSubtitle = computed(() => String(relayListenersCount.value))

function modeLabel(mode) {
  if (mode === 'local') return t('agents.mode.local')
  if (mode === 'master') return t('agents.mode.master')
  return t('agents.mode.pull')
}

function metricsFromAgentStats(stats = {}) {
  if (stats?.metrics) return stats.metrics
  const host = stats?.host
  if (!host || typeof host !== 'object') return null

  const metrics = {}
  let hasMetric = false
  const setMetric = (key, value) => {
    if (value === undefined || value === null) return
    metrics[key] = value
    hasMetric = true
  }

  setMetric('cpu_usage_percent', host.cpu?.usage_percent)
  setMetric('cpu_used_cores', host.cpu?.used_cores)
  setMetric('cpu_total_cores', host.cpu?.total_cores)
  setMetric('memory_usage_percent', host.memory?.usage_percent)
  setMetric('memory_used_bytes', host.memory?.used_bytes)
  setMetric('memory_total_bytes', host.memory?.total_bytes)
  setMetric('disk_usage_percent', host.disk?.usage_percent)
  setMetric('disk_used_bytes', host.disk?.used_bytes)
  setMetric('disk_total_bytes', host.disk?.total_bytes)

  const networkTotal = host.network?.total
  if (networkTotal && typeof networkTotal === 'object' && Object.keys(networkTotal).length > 0) {
    metrics.network = { ...networkTotal }
    hasMetric = true
  }

  return hasMetric ? metrics : null
}

const trendModal = ref({ visible: false, scopeType: '', scopeId: '', scopeLabel: '' })
const calibrateModalVisible = ref(false)
const confirmDialog = ref({ visible: false, type: '', title: '', message: '', confirmText: '', loading: false })
const ddnsModalVisible = ref(false)
const ddnsForm = ref(normalizeDdnsForm(undefined))

const SUMMARY_COLLAPSED_STORAGE_KEY = 'nre.agent-detail.summary-collapsed'
const summaryCollapsed = ref(localStorage.getItem(SUMMARY_COLLAPSED_STORAGE_KEY) === '1')

function toggleSummaryCollapsed() {
  summaryCollapsed.value = !summaryCollapsed.value
  localStorage.setItem(SUMMARY_COLLAPSED_STORAGE_KEY, summaryCollapsed.value ? '1' : '0')
}

const refreshing = ref(false)
async function refreshDetail() {
  if (refreshing.value) return
  refreshing.value = true
  try {
    await Promise.allSettled([refetchAgents?.(), refetchAgentStats()])
  } finally {
    refreshing.value = false
  }
}

const headerMenuItems = computed(() => [
  {
    id: 'collapse',
    label: summaryCollapsed.value ? t('agents.detail.expandSummary') : t('agents.detail.collapseSummary')
  },
  { id: 'ddns', label: t('agents.ddns.configButtonTitle') },
  {
    id: 'delete',
    label: agent.value?.is_local ? t('agents.detail.localNodeProtected') : t('agents.detail.deleteAction'),
    danger: true,
    separatorBefore: true,
    disabled: !!agent.value?.is_local
  }
])

function onHeaderMenuSelect(item) {
  if (item.id === 'collapse') toggleSummaryCollapsed()
  else if (item.id === 'ddns') ddnsModalVisible.value = true
  else if (item.id === 'delete' && !agent.value?.is_local) showDeleteConfirm()
}

const metricsRetrying = ref(false)
async function retryAgentStats() {
  if (metricsRetrying.value) return
  metricsRetrying.value = true
  try {
    await refetchAgentStats()
  } finally {
    metricsRetrying.value = false
  }
}

const applyingConfig = ref(false)
async function handleApplyConfig() {
  if (!agent.value || applyingConfig.value) return
  applyingConfig.value = true
  try {
    await applyConfig(agent.value.id)
    messageStore.success(t('agents.detail.applySuccess'))
  } catch (error) {
    messageStore.error(error, t('agents.detail.applyError'))
  } finally {
    applyingConfig.value = false
  }
}

function openBreakdownTrendModal(row) {
  trendModal.value = {
    visible: true,
    scopeType: row.scope_type,
    scopeId: row.scope_id,
    scopeLabel: row.label || trafficBreakdownLabel(row)
  }
}

watch(agent, (value) => {
  outboundProxyURL.value = value?.outbound_proxy_url || ''
  if (!ddnsModalVisible.value) {
    ddnsForm.value = normalizeDdnsForm(value?.ddns_config)
  }
  if (value) {
    trafficPolicyForm.value = {
      ...trafficPolicyForm.value,
      traffic_stats_interval: value.traffic_stats_interval || ''
    }
  }
}, { immediate: true })

watch([trafficPolicyQuery.data, trafficStatsEnabled], ([policy, enabled]) => {
  if (enabled && policy) {
    trafficPolicyForm.value = normalizeTrafficPolicyForm(policy, agent.value?.traffic_stats_interval || '')
  }
}, { immediate: true })

const SUPPORTED_OUTBOUND_PROXY_SCHEMES = new Set(['socks:', 'socks4:', 'socks4a:', 'socks5:', 'socks5h:', 'http:'])

function validateOutboundProxyInput(raw) {
  const trimmed = String(raw || '').trim()
  if (!trimmed) return ''
  let parsed
  try {
    parsed = new URL(trimmed)
  } catch {
    return t('agents.edit.outboundInvalidUrl')
  }
  if (!SUPPORTED_OUTBOUND_PROXY_SCHEMES.has(parsed.protocol.toLowerCase())) {
    return t('agents.edit.outboundInvalidScheme')
  }
  if (!parsed.hostname) {
    return t('agents.edit.outboundMissingHost')
  }
  const authority = trimmed.slice(trimmed.indexOf('://') + 3).split(/[/?#]/)[0]
  const hostPort = authority.includes('@') ? authority.slice(authority.lastIndexOf('@') + 1) : authority
  const portMatch = hostPort.match(/:(\d+)$/)
  if (!portMatch) {
    return t('agents.edit.outboundMissingPort')
  }
  const portNum = Number(portMatch[1])
  if (!Number.isInteger(portNum) || portNum < 1 || portNum > 65535) {
    return t('agents.edit.outboundInvalidPort')
  }
  return ''
}

function openEditModal() {
  if (!agent.value) return
  editName.value = agent.value.name || ''
  editOutboundProxy.value = agent.value.is_local ? '' : (agent.value.outbound_proxy_url || '')
  editTags.value = Array.isArray(agent.value.tags) ? [...agent.value.tags] : []
  editTagInput.value = ''
  editErrors.value = { name: '', outbound_proxy_url: '' }
  markEditClean()
  resetEditUnsavedGuard()
  editModalVisible.value = true
}

function closeEditImmediately() {
  resetEditUnsavedGuard()
  editModalVisible.value = false
  editErrors.value = { name: '', outbound_proxy_url: '' }
}

function onEditModalUpdate(open) {
  if (open) {
    editModalVisible.value = true
    return
  }
  closeEditImmediately()
}

async function requestCloseEdit() {
  if (updateAgent.isPending.value) return
  const allowed = await requestEditLeave()
  if (allowed) closeEditImmediately()
}

function addEditTag() {
  const tag = editTagInput.value.trim()
  if (tag && !editTags.value.includes(tag)) {
    editTags.value.push(tag)
  }
  editTagInput.value = ''
}

function removeEditTag(index) {
  editTags.value.splice(index, 1)
}

async function confirmEdit() {
  if (!agent.value || updateAgent.isPending.value) return
  const nextErrors = { name: '', outbound_proxy_url: '' }
  const name = editName.value.trim()
  if (!name) {
    nextErrors.name = t('agents.edit.nameRequired')
  }

  let proxyPayload = null
  if (!agent.value.is_local) {
    const proxyFormatError = validateOutboundProxyInput(editOutboundProxy.value)
    if (proxyFormatError) {
      nextErrors.outbound_proxy_url = proxyFormatError
    } else {
      try {
        proxyPayload = buildOutboundProxyPayload(agent.value.outbound_proxy_url, editOutboundProxy.value)
      } catch {
        nextErrors.outbound_proxy_url = t('agents.edit.outboundRedacted')
      }
    }
  }

  editErrors.value = nextErrors
  if (nextErrors.name || nextErrors.outbound_proxy_url) {
    nextTick(() => {
      if (nextErrors.name) editNameInputRef.value?.focus?.()
      else if (nextErrors.outbound_proxy_url) editOutboundInputRef.value?.focus?.()
    })
    return
  }

  addEditTag()
  const payload = {}
  if (name !== agent.value.name) {
    payload.name = name
  }
  if (!agent.value.is_local && proxyPayload) {
    Object.assign(payload, proxyPayload)
  }
  const currentTags = Array.isArray(agent.value.tags) ? agent.value.tags : []
  if (JSON.stringify(editTags.value) !== JSON.stringify(currentTags)) {
    payload.tags = [...editTags.value]
  }
  if (Object.keys(payload).length === 0) {
    closeEditImmediately()
    return
  }
  try {
    await updateAgent.mutateAsync({
      agentId: agent.value.id,
      payload
    })
    closeEditImmediately()
  } catch (error) {
    messageStore.error(error)
  }
}

async function saveDdns() {
  if (!agent.value) return
  const form = normalizeDdnsForm(ddnsForm.value)
  const anyEnabled = !!(form.ipv4?.enabled || form.ipv6?.enabled)
  if (form.enabled && anyEnabled && !String(form.domain || '').trim()) {
    messageStore.warning(t('agents.ddns.domainRequired'))
    return
  }
  try {
    await updateAgent.mutateAsync({
      agentId: agent.value.id,
      payload: { ddns_config: form }
    })
    messageStore.success(t('agents.ddns.saveSuccess'))
    ddnsModalVisible.value = false
  } catch (error) {
    messageStore.error(error)
  }
}

function showDeleteConfirm() {
  if (!agent.value || agent.value.is_local) return
  confirmDialog.value = {
    visible: true,
    type: 'delete-agent',
    title: t('agents.detail.deleteTitle'),
    message: t('agents.detail.deleteMessage', { name: agent.value.name }),
    confirmText: t('agents.detail.deleteConfirm'),
    loading: false
  }
}

async function saveTrafficPolicy() {
  if (!agent.value || !trafficStatsEnabled.value) return
  if (!isIntegerInRange(trafficPolicyForm.value.cycle_start_day, 1, 28)) {
    messageStore.warning(t('agents.detail.traffic.validationCycleDay'))
    return
  }
  const monthlyQuotaBytes = quotaInputToBytes(trafficPolicyForm.value.monthly_quota_value, trafficPolicyForm.value.monthly_quota_unit)
  if (monthlyQuotaBytes === undefined) {
    messageStore.warning(t('agents.detail.traffic.validationMonthlyQuota'))
    return
  }
  if (!isPositiveInteger(trafficPolicyForm.value.hourly_retention_days)) {
    messageStore.warning(t('agents.detail.traffic.validationHourlyRetention'))
    return
  }
  if (!isPositiveInteger(trafficPolicyForm.value.daily_retention_months)) {
    messageStore.warning(t('agents.detail.traffic.validationDailyRetention'))
    return
  }
  if (!isBlankOrPositiveInteger(trafficPolicyForm.value.monthly_retention_months)) {
    messageStore.warning(t('agents.detail.traffic.validationMonthlyRetention'))
    return
  }
  const payload = normalizeTrafficPolicy({
    ...trafficPolicyForm.value,
    monthly_quota_bytes: monthlyQuotaBytes
  })
  await updateTrafficPolicyMutation.mutateAsync(payload)

  const nextInterval = String(trafficPolicyForm.value.traffic_stats_interval || '').trim()
  if (!agent.value.is_local && nextInterval !== (agent.value.traffic_stats_interval || '')) {
    await updateAgent.mutateAsync({
      agentId: agent.value.id,
      payload: { traffic_stats_interval: nextInterval }
    })
  }
}

async function onCalibrateConfirm(usedBytes) {
  if (!agent.value || !trafficStatsEnabled.value) return
  await calibrateTrafficMutation.mutateAsync({ used_bytes: usedBytes })
}

function showCalibrateZeroConfirm() {
  if (!agent.value || !trafficStatsEnabled.value) return
  confirmDialog.value = {
    visible: true,
    type: 'calibrate-zero',
    title: t('agents.detail.traffic.calibrateZeroTitle'),
    message: t('agents.detail.traffic.calibrateZeroMessage'),
    confirmText: t('agents.detail.traffic.calibrateZeroConfirm'),
    loading: false
  }
}

function showCleanupConfirm() {
  if (!agent.value || !trafficStatsEnabled.value) return
  confirmDialog.value = {
    visible: true,
    type: 'cleanup',
    title: t('agents.detail.traffic.cleanupTitle'),
    message: t('agents.detail.traffic.cleanupMessage'),
    confirmText: t('agents.detail.traffic.cleanupConfirm'),
    loading: false
  }
}

async function onConfirmDialogConfirm() {
  if (!agent.value) return
  confirmDialog.value.loading = true
  try {
    if (confirmDialog.value.type === 'calibrate-zero') {
      await calibrateTrafficMutation.mutateAsync({ used_bytes: 0 })
    } else if (confirmDialog.value.type === 'cleanup') {
      await cleanupTrafficMutation.mutateAsync()
    } else if (confirmDialog.value.type === 'delete-agent') {
      await deleteAgent.mutateAsync(agent.value.id)
      router.push('/agents')
    }
  } finally {
    confirmDialog.value.visible = false
    confirmDialog.value.loading = false
  }
}

function normalizeTrafficPolicyForm(policy = {}, trafficStatsInterval = '') {
  const normalized = normalizeTrafficPolicy(policy)
  const quota = bytesToQuotaInput(normalized.monthly_quota_bytes)
  return {
    ...normalized,
    monthly_quota_value: quota.value,
    monthly_quota_unit: quota.unit,
    traffic_stats_interval: trafficStatsInterval
  }
}

function normalizeDdnsForm(config) {
  const c = config || {}
  const ipv4 = normalizeDdnsFamily(c.ipv4)
  const ipv6 = normalizeDdnsFamily(c.ipv6)
  return {
    enabled: c.enabled === undefined || c.enabled === null ? (ipv4.enabled || ipv6.enabled) : !!c.enabled,
    domain: String(c.domain || ''),
    ipv4,
    ipv6
  }
}

function normalizeDdnsFamily(family) {
  const fam = family || {}
  return {
    enabled: !!fam.enabled,
    source: fam.source === 'interface' ? 'interface' : 'public_api',
    interface: String(fam.interface || '')
  }
}

function bytesToQuotaInput(bytes) {
  if (bytes == null) {
    return { value: '', unit: 'GiB' }
  }
  const number = Number(bytes)
  if (!Number.isFinite(number) || number < 0) {
    return { value: '', unit: 'GiB' }
  }
  let selectedUnit = quotaUnits[0]
  for (const unit of quotaUnits) {
    if (number >= unit.factor) {
      selectedUnit = unit
    }
  }
  const value = number / selectedUnit.factor
  return {
    value: Number.isInteger(value) ? String(value) : String(Number(value.toFixed(3))),
    unit: selectedUnit.value
  }
}

function quotaInputToBytes(value, unitValue) {
  const rawValue = String(value ?? '').trim()
  if (rawValue === '') return null
  const number = Number(rawValue)
  const unit = quotaUnits.find((item) => item.value === unitValue)
  if (!Number.isFinite(number) || number < 0 || !unit) return undefined
  const bytes = number * unit.factor
  if (!Number.isFinite(bytes) || bytes < 0) return undefined
  return Math.round(bytes)
}

function normalizeTrafficBreakdownRows(rows) {
  if (!Array.isArray(rows)) return []
  return rows.map((row) => ({
    scope_type: String(row?.scope_type || ''),
    scope_id: String(row?.scope_id || ''),
    rx_bytes: Number(row?.rx_bytes) || 0,
    tx_bytes: Number(row?.tx_bytes) || 0,
    accounted_bytes: Number(row?.accounted_bytes) || 0
  })).filter((row) => row.accounted_bytes > 0 || row.rx_bytes > 0 || row.tx_bytes > 0)
}

function trafficBreakdownLabel(row) {
  switch (row.scope_type) {
    case 'service': {
      const svc = servicesById.value.get(String(row.scope_id))
      return svc?.name ? `${svc.name} (#${row.scope_id})` : t('agents.detail.traffic.serviceRowLabel', { id: row.scope_id })
    }
    case 'http':
      return 'HTTP'
    case 'l4':
      return 'L4'
    case 'relay':
      return 'Relay'
    case 'http_rule':
      return t('agents.detail.traffic.httpRuleRowLabel', { id: row.scope_id })
    case 'l4_rule':
      return t('agents.detail.traffic.l4RuleRowLabel', { id: row.scope_id })
    case 'relay_listener':
      return t('agents.detail.traffic.relayRowLabel', { id: row.scope_id })
    default:
      return row.scope_id ? `${row.scope_type} #${row.scope_id}` : row.scope_type || '-'
  }
}

function isBlankOrPositiveInteger(value) {
  if (value == null || value === '') return true
  return isPositiveInteger(value)
}

function isPositiveInteger(value) {
  const number = Number(value)
  return Number.isInteger(number) && number > 0
}

function isIntegerInRange(value, min, max) {
  const number = Number(value)
  return Number.isInteger(number) && number >= min && number <= max
}

// Service row formatting helpers
function serviceEntryAddress(service) {
  if (service?.kind === 'web') {
    return String(service.entry?.frontend_url || '').trim()
  }
  const protocol = String(service?.entry?.protocol || 'tcp').toLowerCase()
  const host = String(service?.entry?.listen_host || '0.0.0.0').trim()
  const start = service?.entry?.listen_port
  const end = service?.entry?.listen_port_end
  if (!start) return ''
  const portText = end && Number(end) > Number(start) ? `${start}-${end}` : String(start)
  return `${protocol}://${host}:${portText}`
}

function servicePrimary(service) {
  const name = String(service?.name || '').trim()
  return name || serviceEntryAddress(service) || `#${service?.id}`
}

function serviceEntrySubtitle(service) {
  const entry = serviceEntryAddress(service)
  const name = String(service?.name || '').trim()
  if (!entry || entry === name) return ''
  return entry
}

function serviceBackend(service) {
  const backends = Array.isArray(service?.backends) ? service.backends : []
  if (!backends.length) return ''
  const first = backends[0]
  let addr = ''
  if (first?.url) addr = String(first.url).trim()
  else if (first?.host && first?.port) addr = `${first.host}:${first.port}`
  else if (first?.provider_id) addr = String(first.provider_id).trim()
  if (!addr) return ''
  return backends.length > 1 ? `${addr} +${backends.length - 1}` : addr
}

function serviceNodeRoles(service) {
  const id = String(agentId.value || '')
  const roles = new Set()
  if (String(service?.entry_agent_id || '') === id) roles.add('entry')
  if (String(service?.service_agent_id || '') === id) roles.add('service')
  const nodeEntry = (service?.nodes || []).find((node) => String(node?.agent_id || '') === id)
  for (const role of nodeEntry?.roles || []) {
    roles.add(String(role))
  }
  const result = []
  if (roles.has('entry')) {
    result.push({ key: 'entry', label: t('agents.detail.services.roleEntry'), tone: 'primary' })
  }
  if (roles.has('service')) {
    result.push({ key: 'service', label: t('agents.detail.services.roleService'), tone: 'success' })
  }
  if (roles.has('retiring')) {
    result.push({ key: 'retiring', label: t('agents.detail.services.roleRetiring'), tone: 'warning' })
  }
  if (roles.has('deleting')) {
    result.push({ key: 'deleting', label: t('agents.detail.services.roleDeleting'), tone: 'danger' })
  }
  return result
}

function serviceStatus(service) {
  if (service?.status) return service.status
  return service?.enabled === false ? 'disabled' : 'active'
}

function navigateToService(service) {
  router.push(`/services/${service.id}`)
}

function listTags(tags) {
  if (!Array.isArray(tags)) return []
  return tags.map((tag) => String(tag || '').trim()).filter(Boolean)
}

function formatIssuedAt(value) {
  if (value == null || value === '') return ''
  try {
    const date = typeof value === 'number'
      ? new Date(value > 1e12 ? value : value * 1000)
      : new Date(value)
    if (Number.isNaN(date.getTime())) return ''
    return date.toLocaleString(locale.value, {
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
    })
  } catch {
    return ''
  }
}

function certificatePrimary(cert) {
  return cert?.domain || cert?.name || cert?.id || '—'
}

function certificateSecondary(cert) {
  const parts = []
  const domain = String(cert?.domain || '').trim()
  const name = String(cert?.name || '').trim()
  if (domain && name && name !== domain) parts.push(name)
  const issued = formatIssuedAt(cert?.last_issue_at)
  if (issued) parts.push(`${t('agents.detail.certStatus.issuedAt')} ${issued}`)
  return parts.join(' · ')
}

const CERT_STATUS_TONES = {
  active: 'success',
  pending: 'warning',
  issuing: 'primary',
  error: 'danger'
}

function certificateStatusBadge(cert) {
  if (cert?.enabled === false) {
    return { label: t('agents.detail.certStatus.disabled'), tone: 'neutral' }
  }
  const raw = String(cert?.status || '').trim()
  if (raw && CERT_STATUS_TONES[raw]) {
    return { label: t(`agents.detail.certStatus.${raw}`), tone: CERT_STATUS_TONES[raw] }
  }
  return {
    label: raw || t('agents.detail.certStatus.unknown'),
    tone: 'neutral',
  }
}

function normalizePort(port) {
  const value = Number(port)
  return Number.isInteger(value) && value > 0 ? value : null
}

function resolveListenerBindHosts(listener) {
  if (Array.isArray(listener?.bind_hosts) && listener.bind_hosts.length) {
    return listener.bind_hosts
      .map((item) => String(item || '').trim())
      .filter(Boolean)
  }
  const legacyHost = String(listener?.listen_host || '').trim()
  return legacyHost ? [legacyHost] : []
}

function listenerEndpoint(listener) {
  const publicHost = String(listener?.public_host || '').trim()
  const bindHosts = resolveListenerBindHosts(listener)
  const host = publicHost || bindHosts[0] || ''
  const port = normalizePort(listener?.public_port) ?? normalizePort(listener?.listen_port)
  if (host && port) return `${host}:${port}`
  if (host) return host
  if (port) return `:${port}`
  return String(listener?.listen_addr || '').trim()
}

function listenerPrimary(listener) {
  return listener?.name || listenerEndpoint(listener) || listener?.id || '—'
}

function listenerListenAddr(listener) {
  const host = resolveListenerBindHosts(listener)[0] || ''
  const port = normalizePort(listener?.listen_port)
  if (host && port) return `${host}:${port}`
  if (host) return host
  if (port) return `:${port}`
  return ''
}

function listenerPublicAddr(listener) {
  const host = String(listener?.public_host || '').trim()
  const port = normalizePort(listener?.public_port)
  if (host && port) return `${host}:${port}`
  if (host) return host
  if (port) return `:${port}`
  return ''
}

function listenerTransportLabel(listener) {
  const mode = String(listener?.transport_mode || '').trim()
  if (mode === 'quic') return 'QUIC'
  if (mode === 'tls_tcp' || mode === 'tcp' || mode === 'tls') return 'TLS/TCP'
  return ''
}

function navigateToManagedList(path, id) {
  router.push({
    path,
    query: {
      agentId: agentId.value,
      search: `#id=${id}`
    }
  })
}

function navigateToCertificate(cert) {
  navigateToManagedList('/certs', cert.id)
}

function navigateToListener(listener) {
  navigateToManagedList('/relay-listeners', listener.id)
}

function shortSha(value) {
  const sha = String(value || '').trim()
  if (!sha) return '—'
  return sha.length > 12 ? `${sha.slice(0, 12)}...` : sha
}

function packageStatusLabel(status) {
  if (status === 'aligned') return t('agents.detail.system.packageAligned')
  if (status === 'pending') return t('agents.detail.system.packagePending')
  return '—'
}

const runtimeLogLevel = ref('')
const runtimeLogKeyword = ref('')
const runtimeLogEntries = ref([])
const runtimeLogsLoading = ref(false)
const runtimeLogsLoaded = ref(false)
const runtimeLogsError = ref('')
const runtimeLogsOffline = ref('')

const runtimeLogLevelOptions = computed(() => [
  { value: '', label: t('agents.detail.runtimeLogs.allLevels') },
  { value: 'error', label: 'ERROR' },
  { value: 'warn', label: 'WARN' },
  { value: 'info', label: 'INFO' },
  { value: 'debug', label: 'DEBUG' }
])

const runtimeLogsSubtitle = computed(() => {
  if (runtimeLogsOffline.value) return t('agents.detail.runtimeLogs.subtitleOffline')
  if (!runtimeLogsLoaded.value) return t('agents.detail.runtimeLogs.subtitleIdle')
  return t('agents.detail.runtimeLogs.subtitleCount', { count: runtimeLogEntries.value.length })
})

watch(agentId, () => {
  runtimeLogEntries.value = []
  runtimeLogsLoaded.value = false
  runtimeLogsError.value = ''
  runtimeLogsOffline.value = ''
})

async function loadRuntimeLogs() {
  if (!agentId.value) return
  runtimeLogsLoading.value = true
  runtimeLogsError.value = ''
  runtimeLogsOffline.value = ''
  if (agent.value && !agent.value.is_local && getAgentStatus(agent.value) !== 'online') {
    runtimeLogEntries.value = []
    runtimeLogsLoaded.value = true
    runtimeLogsOffline.value = t('agents.detail.runtimeLogs.offlineNotice')
    runtimeLogsLoading.value = false
    return
  }
  try {
    const res = await fetchAgentRuntimeLogs(agentId.value, {
      level: runtimeLogLevel.value,
      q: runtimeLogKeyword.value,
      limit: 200
    })
    runtimeLogEntries.value = res.entries || []
    runtimeLogsLoaded.value = true
  } catch (err) {
    runtimeLogEntries.value = []
    runtimeLogsLoaded.value = true
    if (err?.agent_offline || err?.code === 'agent_offline' || err?.response?.status === 503) {
      runtimeLogsOffline.value = err?.serverMessage || t('agents.detail.runtimeLogs.offlineFallback')
    } else {
      runtimeLogsError.value = err?.serverMessage || err?.message || t('agents.detail.runtimeLogs.errorFallback')
    }
  } finally {
    runtimeLogsLoading.value = false
  }
}

function formatRuntimeLogTime(raw) {
  if (!raw) return '—'
  const d = new Date(raw)
  return Number.isNaN(d.getTime()) ? String(raw) : d.toLocaleTimeString(locale.value)
}

function runtimeLogLevelTone(level) {
  switch (String(level || '').toLowerCase()) {
    case 'error':
      return 'danger'
    case 'warn':
      return 'warning'
    case 'debug':
      return 'neutral'
    default:
      return 'primary'
  }
}
</script>

<style scoped>
.agent-detail {
  max-width: 75rem;
  margin: 0 auto;
}

.agent-detail__stack {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.agent-detail__back {
  margin-bottom: 0;
}

.back-link {
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  text-decoration: none;
}

.back-link:hover {
  color: var(--color-primary);
}

.agent-detail__panel {
  border-radius: var(--radius-xl);
}

.agent-detail__panel--inset {
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-surface);
  box-shadow: none;
}

.agent-detail__summary-card {
  margin-bottom: 0;
  background: transparent;
  border: none;
  border-radius: 0;
  box-shadow: none;
  padding: 0;
  overflow: visible;
  gap: var(--space-4);
}

.agent-detail__summary-body {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.agent-detail__zone {
  display: flex;
  flex-direction: column;
  gap: var(--space-2-5, 0.625rem);
  min-width: 0;
  padding: var(--space-4) var(--space-5);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  box-shadow: var(--shadow-xs);
}

.agent-detail__zone-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  min-width: 0;
}

.agent-detail__zone-title {
  margin: 0;
  font-size: 0.75rem;
  font-weight: 650;
  letter-spacing: 0.06em;
  text-transform: uppercase;
  color: var(--color-text-muted);
  line-height: 1.3;
}

.agent-detail__metrics-span {
  grid-column: span 3;
}

.agent-detail__offline {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  padding: 0.75rem 0.875rem;
  border-radius: var(--radius-xl);
  border: 1px dashed var(--color-border-default);
  background: var(--color-bg-subtle);
  color: var(--color-text-tertiary);
  min-width: 0;
}

.agent-detail__offline-icon {
  flex-shrink: 0;
  color: var(--color-text-muted);
}

.agent-detail__offline-text {
  display: flex;
  flex-direction: column;
  gap: var(--space-0-5);
  min-width: 0;
}

.agent-detail__offline-title {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-secondary);
}

.agent-detail__offline-sub {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.agent-detail__summary-card :deep(.base-list-card__header) {
  margin-bottom: 0;
  align-items: flex-start;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  box-shadow: var(--shadow-xs);
  padding: var(--space-4) var(--space-5);
}

.agent-detail__summary-card :deep(.base-list-card__header-left) {
  flex: 1;
  min-width: 0;
}

.agent-detail__identity {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  min-width: 0;
}

.agent-detail__identity-primary {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  min-width: 0;
  flex-wrap: wrap;
}

.agent-detail__identity-meta {
  display: flex;
  align-items: center;
  gap: 0.35rem;
  min-width: 0;
  flex-wrap: wrap;
}

.agent-detail__header-meta {
  font-size: var(--text-xs);
  color: var(--color-text-muted);
  white-space: nowrap;
}

.agent-detail__identity-sep {
  color: var(--color-text-muted);
  opacity: 0.45;
  font-size: var(--text-xs);
  line-height: 1;
  user-select: none;
}

.agent-detail__ddns-domain {
  margin: 0;
  padding: 0;
  border: none;
  background: none;
  font: inherit;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  cursor: pointer;
  border-radius: var(--radius-sm, 4px);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 16rem;
}
.agent-detail__ddns-domain:hover {
  color: var(--color-primary);
  text-decoration: underline;
}

.agent-detail__status-badge { flex-shrink: 0; }

.agent-detail-actions {
  display: inline-flex;
  align-items: center;
  gap: 0.125rem;
  flex-shrink: 0;
}

.agent-detail__name {
  margin: 0;
  font-size: 1.125rem;
  font-weight: 650;
  color: var(--color-text-primary);
  line-height: 1.3;
  word-break: break-word;
  min-width: 0;
}

.agent-detail__info-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-3);
}
.agent-detail__info-item {
  display: flex;
  flex-direction: column;
  gap: var(--space-1-5, 0.375rem);
  min-width: 0;
  padding: 0.75rem 0.875rem;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}
.agent-detail__info-label {
  font-size: var(--text-xs);
  font-weight: 600;
  color: var(--color-text-tertiary);
  line-height: 1.2;
}
.agent-detail__info-item--ip { justify-content: flex-start; }
.agent-detail__info-ip-head { display: flex; align-items: center; min-height: 1rem; }
.agent-detail__info-ip-line { display: flex; align-items: center; gap: 0.25rem; min-width: 0; }
.agent-detail__info-ip-main {
  display: block;
  font-family: var(--font-mono);
  font-size: 0.9375rem;
  font-weight: 700;
  color: var(--color-text-primary);
  font-variant-numeric: tabular-nums;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  flex: 0 1 auto;
  min-width: 0;
  max-width: 100%;
  line-height: 1.3;
}
.agent-detail__info-item--ip-empty .agent-detail__info-ip-main {
  color: var(--color-text-muted);
  font-weight: 600;
}
.agent-detail__info-ip-sub {
  display: block;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  flex: 0 1 auto;
  min-width: 0;
  max-width: 100%;
  line-height: 1.3;
}

.agent-detail__info-grid :deep(.agent-metric-tile) {
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
  box-shadow: none;
  padding: 0.75rem 0.875rem;
  gap: 0.5rem;
  border-radius: var(--radius-lg);
  align-items: stretch;
}
.agent-detail__info-grid :deep(.agent-metric-tile__header) {
  border-bottom: none;
  padding-bottom: 0;
  justify-content: flex-start;
  gap: 0.375rem;
}
.agent-detail__info-grid :deep(.agent-metric-tile__label) { color: var(--color-text-tertiary); font-weight: 600; }
.agent-detail__info-grid :deep(.agent-metric-tile__icon) { color: var(--color-text-muted); }
.agent-detail__info-grid :deep(.agent-metric-tile__metric-bar) { gap: 0.5rem; }
.agent-detail__info-grid :deep(.base-metric-bar__header) { gap: 0.5rem; }
.agent-detail__info-grid :deep(.base-metric-bar__meta) { justify-content: space-between; width: 100%; }
.agent-detail__info-grid :deep(.base-metric-bar__value) { text-align: left; font-size: 0.9375rem; font-weight: 700; color: var(--color-text-primary); }
.agent-detail__info-grid :deep(.base-metric-bar__percent) { font-size: 0.75rem; font-weight: 650; color: var(--color-text-muted); }
.agent-detail__info-grid :deep(.base-metric-bar__track) { height: 0.375rem; background: color-mix(in srgb, var(--color-bg-surface) 70%, var(--color-border-default)); }
.agent-detail__info-grid :deep(.base-metric-bar__fill) { min-width: 0; }

.agent-detail__traffic-health,
.agent-detail__traffic-trend {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  min-width: 0;
  min-height: 0;
  height: auto;
  flex: none;
}
.agent-detail__traffic-health :deep(.traffic-summary-cards) {
  padding: 0.875rem 1rem;
  background: var(--color-bg-subtle);
  border-color: var(--color-border-subtle);
  height: auto;
  min-height: 0;
}
.agent-detail__traffic-health :deep(.traffic-summary-cards__grid) {
  gap: 0.625rem 1rem;
  align-items: start;
  align-content: start;
  grid-auto-rows: min-content;
  min-height: 0;
  height: auto;
}
.agent-detail__traffic-health :deep(.traffic-summary-card__metric) { min-height: 0; height: auto; }
.agent-detail__traffic-health :deep(.traffic-summary-card__metric--primary) { padding: 0.125rem 0.25rem; }
.agent-detail__traffic-health :deep(.traffic-summary-card__metric--secondary) { padding: 0.125rem 0.25rem; opacity: 1; }
@media (min-width: 721px) {
  .agent-detail__traffic-health :deep(.traffic-summary-card__metric--secondary) {
    border-left: 1px solid var(--color-border-subtle);
    padding-left: 0.75rem;
  }
}
.agent-detail__traffic-health :deep(.traffic-summary-card__metric--primary .traffic-summary-card__value) { font-size: 1.25rem; letter-spacing: -0.01em; }
.agent-detail__traffic-health :deep(.traffic-summary-card__metric--secondary .traffic-summary-card__value) { color: var(--color-text-secondary); font-weight: 600; }
.agent-detail__traffic-health :deep(.traffic-summary-card__label) { font-size: 0.75rem; }
.agent-detail__traffic-health :deep(.traffic-summary-card__sub) { margin-top: 0.15rem; }
.agent-detail__traffic-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  margin-top: 0.25rem;
}
.agent-detail__traffic-trend-chart {
  height: clamp(10rem, 36vw, 14.5rem);
  min-height: 0;
  overflow: hidden;
  border-radius: var(--radius-md);
  background: color-mix(in srgb, var(--color-bg-subtle) 88%, var(--color-bg-surface));
  border: 1px solid color-mix(in srgb, var(--color-border-subtle) 80%, transparent);
  padding: 0.25rem 0.375rem 0.125rem;
}
.agent-detail__traffic-trend-chart :deep(.traffic-trend-chart) { height: 100%; }

.traffic-trend__controls {
  display: inline-flex;
  gap: var(--space-0-5);
  padding: var(--space-0-5);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
}
.traffic-trend__controls--compact {
  padding: 1px;
  gap: 1px;
  background: transparent;
  border-color: transparent;
}
.traffic-trend__mode {
  min-width: 2.25rem;
  padding: 0.2rem 0.45rem;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-muted);
  font-size: 0.6875rem;
  font-weight: 500;
  cursor: pointer;
  font-family: inherit;
}
.traffic-trend__mode--active {
  background: var(--color-bg-subtle);
  color: var(--color-text-primary);
  font-weight: 600;
}

.error-block {
  display: flex;
  align-items: flex-start;
  gap: var(--space-3);
  padding: var(--space-4);
  background: var(--color-danger-50);
  border: 1px solid var(--color-danger);
  border-radius: var(--radius-xl);
  color: var(--color-danger);
}
.error-block svg { flex-shrink: 0; margin-top: 1px; }
.error-block__title { font-weight: 600; font-size: var(--text-sm); margin-bottom: var(--space-1); }
.error-block__text { font-size: var(--text-xs); line-height: 1.5; color: var(--color-danger); opacity: 0.95; word-break: break-word; }

.agent-detail__sections,
.agent-detail__detail-panels {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}
.agent-detail__group {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  min-width: 0;
}
.agent-detail__group-head {
  display: flex;
  align-items: baseline;
  gap: var(--space-2);
}
.agent-detail__group-title {
  margin: 0;
  font-size: 0.75rem;
  font-weight: 650;
  color: var(--color-text-muted);
  letter-spacing: 0.04em;
  text-transform: uppercase;
  line-height: 1.3;
}
.agent-detail__group-body {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  min-width: 0;
}
.agent-detail__section { min-width: 0; }

.simple-list { display: flex; flex-direction: column; gap: var(--space-2); }
.simple-list__row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-3) var(--space-4);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  font-size: var(--text-sm);
}
.simple-list__row--clickable {
  cursor: pointer;
  transition: background-color 150ms ease, border-color 150ms ease, box-shadow 150ms ease;
}
.simple-list__row--clickable:focus-visible {
  outline: none;
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}
.simple-list__row:hover { background: var(--color-bg-hover); }

.simple-list__service-identity {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}
.simple-list__service-entry {
  font-size: var(--text-2xs);
  font-family: var(--font-mono);
  color: var(--color-text-tertiary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.simple-list__primary {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-primary);
  font-weight: 600;
}
.simple-list__secondary {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-tertiary);
  font-size: 0.75rem;
}
.simple-list__side {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: 0.375rem;
  flex-shrink: 0;
}

.simple-list--services,
.simple-list--certs,
.simple-list--listeners {
  display: grid;
  gap: var(--space-2) var(--space-2);
}
.simple-list--services {
  grid-template-columns: minmax(0, 1.6fr) auto minmax(0, max-content) minmax(0, 0.9fr) auto;
}
.simple-list--certs {
  grid-template-columns: minmax(0, 1.5fr) minmax(0, max-content) minmax(0, 1fr) auto;
}
.simple-list--listeners {
  grid-template-columns: minmax(0, max-content) minmax(0, max-content) auto minmax(0, 1.5fr) minmax(0, 1fr) auto;
}
.simple-list__row--services,
.simple-list__row--certs,
.simple-list__row--listeners {
  grid-column: 1 / -1;
  display: grid;
  grid-template-columns: subgrid;
  align-items: center;
}
.simple-list--services .simple-list__empty-services,
.simple-list--certs .empty-hint,
.simple-list--listeners .empty-hint,
.simple-list__more {
  grid-column: 1 / -1;
}
.simple-list__empty-services {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-6) var(--space-4);
}
.simple-list__publish-link {
  display: inline-flex;
  align-items: center;
  padding: var(--space-1-5) var(--space-3);
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  color: var(--color-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  text-decoration: none;
}
.simple-list__publish-link:hover {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
}
.simple-list__row--compact {
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-2-5) var(--space-3);
}
.simple-list__row--compact .simple-list__primary { font-size: var(--text-xs); }
.simple-list__meta { display: contents; }
.simple-list__row--compact .simple-list__secondary { font-family: var(--font-mono); }
.simple-list__arrow { color: var(--color-text-muted); font-size: var(--text-xs); text-align: center; }
.simple-list__tags-inline {
  display: flex;
  align-items: center;
  gap: 0.25rem;
  min-width: 0;
  overflow: hidden;
  flex-wrap: nowrap;
}
.simple-list__more {
  align-self: center;
  padding: var(--space-1) var(--space-3);
  border: none;
  background: none;
  color: var(--color-primary);
  font-size: var(--text-xs);
  cursor: pointer;
  border-radius: var(--radius-md);
}
.simple-list__more:hover { background: var(--color-bg-hover); }

.empty-hint {
  text-align: center;
  color: var(--color-text-muted);
  padding: var(--space-8) var(--space-4);
  font-size: var(--text-sm);
  margin: 0;
}
.empty-hint--inline {
  padding: 0;
}

.info-sections {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
}
.info-grid { display: flex; flex-direction: column; gap: var(--space-1-5); }
.info-row,
.info-row--clean {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: var(--space-3);
  padding: 0.375rem 0.625rem;
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  font-size: var(--text-sm);
}
.info-row span:first-child,
.info-row--clean span:first-child { color: var(--color-text-secondary); flex-shrink: 0; }
.info-row span:last-child,
.info-row--clean span:last-child { color: var(--color-text-primary); font-weight: 500; min-width: 0; text-align: right; }
.info-row__value-copy { display: inline-flex; align-items: center; justify-content: flex-end; gap: 0.25rem; min-width: 0; }
.info-row__value-code { font-family: var(--font-mono); font-size: inherit; color: inherit; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; }

.agent-detail__loading { padding: var(--space-2) 0; }
.agent-detail__fetch-error,
.agent-detail__not-found { padding: var(--space-4) 0; }

.agent-detail__edit-modal { display: flex; flex-direction: column; gap: 0.875rem; }
.form-group { display: flex; flex-direction: column; gap: 0.375rem; }
.form-group label { font-size: 0.875rem; font-weight: 500; color: var(--color-text-secondary); }
.input-base {
  width: 100%;
  padding: 0.5rem 0.75rem;
  border-radius: var(--radius-lg);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  font-size: 0.875rem;
  color: var(--color-text-primary);
  outline: none;
  font-family: inherit;
  box-sizing: border-box;
}
.input-base:focus { border-color: var(--color-primary); box-shadow: var(--shadow-focus); }
.input-base.input-error { border-color: var(--color-danger); }

.agent-detail__tag-editor {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
  padding: var(--space-1-5) var(--space-2-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
}
.agent-detail__tag-editor:focus-within { border-color: var(--color-primary); box-shadow: var(--shadow-focus); }
.agent-detail__tag-remove { display: inline-flex; align-items: center; justify-content: center; border: none; background: transparent; color: inherit; padding: 0; cursor: pointer; opacity: 0.7; }
.agent-detail__tag-remove:hover { opacity: 1; }
.agent-detail__tag-input { flex: 1; min-width: 8rem; border: none; outline: none; background: transparent; padding: var(--space-1) 0; font-size: var(--text-sm); color: var(--color-text-primary); font-family: inherit; }

.agent-detail__not-found-link {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  padding: var(--space-2-5) var(--space-6);
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  text-decoration: none;
}
.agent-detail__not-found-link:hover { border-color: var(--color-primary); color: var(--color-primary); background: var(--color-primary-subtle); }

/* Traffic modals */
.traffic-scenario-modal { display: flex; flex-direction: column; gap: 1.125rem; }
.traffic-scenario-modal__context {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  justify-content: space-between;
  gap: 0.5rem 1rem;
  padding: 0.875rem 1rem;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}
.traffic-scenario-modal__context-main { display: flex; flex-direction: column; gap: 0.2rem; min-width: 0; }
.traffic-scenario-modal__context-label { color: var(--color-text-tertiary); font-size: 0.75rem; font-weight: 600; }
.traffic-scenario-modal__context-value { color: var(--color-text-primary); font-size: 1.375rem; font-weight: 700; line-height: 1.15; font-variant-numeric: tabular-nums; }
.traffic-scenario-modal__context-hint { color: var(--color-text-secondary); font-size: 0.75rem; line-height: 1.4; max-width: 18rem; text-align: right; }
.traffic-scenario-modal__section { display: flex; flex-direction: column; gap: 0.75rem; min-width: 0; }
.traffic-scenario-modal__section-header { display: flex; flex-direction: column; gap: 0.2rem; }
.traffic-scenario-modal__section-title { margin: 0; font-size: 0.9375rem; font-weight: 650; color: var(--color-text-primary); }
.traffic-scenario-modal__section-desc { margin: 0; font-size: 0.75rem; line-height: 1.45; color: var(--color-text-muted); }
.traffic-scenario-modal__panel { min-width: 0; padding: 0.75rem; border: 1px solid var(--color-border-default); border-radius: var(--radius-lg); background: var(--color-bg-surface); }
.traffic-scenario-modal__context-kicker { color: var(--color-text-tertiary); font-size: 0.6875rem; font-weight: 700; letter-spacing: 0.06em; text-transform: uppercase; }
.traffic-scenario-modal__context-meta { display: flex; flex-direction: column; align-items: flex-end; gap: 0.3rem; min-width: 0; max-width: 18.5rem; }
.traffic-scenario-modal__context-hint--alert { color: var(--color-danger); font-weight: 650; }
.traffic-scenario-modal__context-hint--muted { color: var(--color-text-tertiary); }
.traffic-scenario-modal__context-guide { color: var(--color-text-muted); font-size: 0.6875rem; line-height: 1.4; text-align: right; }

/* Runtime logs */
.runtime-logs { display: flex; flex-direction: column; gap: var(--space-2-5); }
.runtime-logs__toolbar { display: flex; flex-wrap: wrap; gap: var(--space-2); align-items: center; }
.runtime-logs__select { width: auto; min-width: 120px; }
.runtime-logs__search { flex: 1 1 200px; }
.runtime-logs__notice { margin: 0; padding: var(--space-2) var(--space-2-5); border-radius: var(--radius-md); font-size: var(--text-xs); }
.runtime-logs__notice--warn { background: var(--color-warning-50); border: 1px solid color-mix(in srgb, var(--color-warning) 35%, transparent); }
.runtime-logs__notice--error { background: var(--color-danger-50); border: 1px solid color-mix(in srgb, var(--color-danger) 35%, transparent); }
.runtime-logs__list {
  max-height: 24rem;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  padding: var(--space-2);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}
.runtime-logs__row { display: flex; align-items: flex-start; gap: var(--space-2); line-height: 1.45; word-break: break-word; }
.runtime-logs__time { color: var(--color-text-tertiary); white-space: nowrap; flex-shrink: 0; }
.runtime-logs__msg { color: var(--color-text-primary); flex: 1; }

@media (max-width: 1024px) {
  .agent-detail__info-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .agent-detail__metrics-span { grid-column: 1 / -1; }
  .info-sections { grid-template-columns: 1fr; }
}

@media (max-width: 640px) {
  .agent-detail { max-width: none; }
  .agent-detail__summary-body { gap: var(--space-3); }
  .agent-detail__zone { gap: var(--space-2); padding: var(--space-3) var(--space-4); }
  .agent-detail__info-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--space-2); }
  .agent-detail__info-item,
  .agent-detail__info-grid :deep(.agent-metric-tile) { padding: 0.625rem 0.75rem; }
  .agent-detail__info-grid :deep(.base-metric-bar__value),
  .agent-detail__info-ip-main { font-size: 0.8125rem; }
  .agent-detail__name { font-size: 0.9375rem; }
  .agent-detail__header-meta { font-size: 0.6875rem; }
  .agent-detail__ddns-domain { max-width: 9rem; font-size: 0.6875rem; }
  .agent-detail__traffic-health :deep(.traffic-summary-cards) { padding: 0.625rem 0.75rem; }
  .agent-detail__traffic-health :deep(.traffic-summary-cards__grid) { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 0.375rem 0.5rem; }
  .agent-detail__traffic-trend-chart { height: clamp(9.5rem, 48vw, 12.5rem); }

  .simple-list--services,
  .simple-list--certs,
  .simple-list--listeners {
    display: flex;
    flex-direction: column;
  }
  .simple-list__row--services,
  .simple-list__row--certs,
  .simple-list__row--listeners {
    grid-template-columns: minmax(0, 1fr) auto;
  }
  .simple-list__row--compact .simple-list__side { grid-column: 2; grid-row: 1; }
  .simple-list__row--compact .simple-list__meta { display: flex; align-items: baseline; gap: var(--space-1-5); grid-column: 1 / -1; min-width: 0; }
  .simple-list__row--compact .simple-list__tags-inline { grid-column: 1 / -1; }
}

@media (max-width: 720px) {
  .traffic-scenario-modal__context { align-items: flex-start; }
  .traffic-scenario-modal__context-meta { align-items: flex-start; max-width: none; }
  .traffic-scenario-modal__context-hint,
  .traffic-scenario-modal__context-guide { max-width: none; text-align: left; }
}

@media (min-width: 1920px) { .agent-detail { max-width: 1600px; } }
@media (min-width: 2560px) { .agent-detail { max-width: 2000px; } }
</style>
