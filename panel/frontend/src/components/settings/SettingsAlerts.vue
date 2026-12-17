<template>
  <div class="settings-alerts" :class="{ 'settings-alerts--standalone': !embedded }">
    <header class="alerts-hero" :class="{ 'alerts-hero--compact': embedded }">
      <div class="alerts-hero__text">
        <h1 v-if="!embedded" class="alerts-hero__title">{{ t('settings.alerts.pageTitle') }}</h1>
        <h2 v-else class="alerts-hero__title alerts-hero__title--embedded">{{ t('settings.alerts.title') }}</h2>
        <p class="alerts-hero__desc">{{ t('settings.alerts.desc') }}</p>
      </div>
      <div class="alerts-hero__actions">
        <button type="button" class="btn btn--primary" data-testid="alert-create-btn" @click="openCreate">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <line x1="12" y1="5" x2="12" y2="19" />
            <line x1="5" y1="12" x2="19" y2="12" />
          </svg>
          <span>{{ t('settings.alerts.addChannelBtn') }}</span>
        </button>
      </div>
    </header>

    <div
      v-if="!loadingChannels && !channelsError"
      class="alerts-stats-grid"
      :aria-label="t('settings.alerts.statsAria')"
      data-testid="alerts-stats-grid"
    >
      <div class="alerts-stat-card">
        <span class="alerts-stat-card__label">{{ t('settings.alerts.statChannels') }}</span>
        <strong class="alerts-stat-card__value">{{ channels.length }}</strong>
      </div>
      <div class="alerts-stat-card">
        <span class="alerts-stat-card__label">{{ t('settings.alerts.statEnabled') }}</span>
        <strong class="alerts-stat-card__value" :class="{ 'alerts-stat-card__value--success': enabledCount > 0 }">
          {{ enabledCount }}
        </strong>
      </div>
      <div class="alerts-stat-card">
        <span class="alerts-stat-card__label">{{ t('settings.alerts.statSent') }}</span>
        <strong class="alerts-stat-card__value alerts-stat-card__value--success">{{ recentSentCount }}</strong>
      </div>
      <div class="alerts-stat-card">
        <span class="alerts-stat-card__label">{{ t('settings.alerts.statFailed') }}</span>
        <strong class="alerts-stat-card__value" :class="{ 'alerts-stat-card__value--danger': recentFailedCount > 0 }">
          {{ recentFailedCount }}
        </strong>
      </div>
    </div>

    <div
      v-if="feedbackBanner"
      class="alerts-banner"
      :class="feedbackBanner.ok ? 'alerts-banner--ok' : 'alerts-banner--err'"
      role="status"
      data-testid="alert-feedback"
    >
      <span>{{ feedbackBanner.message }}</span>
      <button
        type="button"
        class="alerts-banner__close"
        :aria-label="t('settings.alerts.closeNoticeAria')"
        @click="feedbackBanner = null"
      >
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
          <line x1="18" y1="6" x2="6" y2="18" />
          <line x1="6" y1="6" x2="18" y2="18" />
        </svg>
      </button>
    </div>

    <!-- Channels Section -->
    <section class="settings-section alerts-panel">
      <div class="settings-section__header alerts-panel__header">
        <div class="alerts-panel__heading">
          <h3 class="settings-section__title">{{ t('settings.alerts.channelsTitle') }}</h3>
          <p class="settings-section__desc">{{ t('settings.alerts.channelsDesc') }}</p>
        </div>
      </div>

      <div class="settings-section__body">
        <SkeletonList
          v-if="loadingChannels"
          variant="rows"
          :count="2"
          :label="t('settings.alerts.loadingChannels')"
          data-testid="alerts-loading"
        />

        <ErrorState
          v-else-if="channelsError"
          compact
          :title="t('settings.alerts.loadErrorTitle')"
          :message="channelsError"
          :retrying="loadingChannels"
          data-testid="alerts-error"
          @retry="loadAll"
        />

        <div v-else-if="!channels.length" class="alerts-empty" data-testid="alerts-empty">
          <div class="alerts-empty__icon" aria-hidden="true">
            <svg width="28" height="28" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6">
              <path d="M18 8a6 6 0 0 0-12 0c0 7-3 9-3 9h18s-3-2-3-9" />
              <path d="M13.73 21a2 2 0 0 1-3.46 0" />
            </svg>
          </div>
          <p class="alerts-empty__title">{{ t('settings.alerts.emptyTitle') }}</p>
          <p class="alerts-empty__desc">{{ t('settings.alerts.emptyDesc') }}</p>
          <button type="button" class="btn btn--primary" @click="openCreate">{{ t('settings.alerts.emptyCreateBtn') }}</button>
        </div>

        <div v-else class="alerts-channel-grid">
          <article
            v-for="channel in channels"
            :key="channel.id"
            class="alert-channel-card"
            :class="[
              `alert-channel-card--${channel.type}`,
              { 'alert-channel-card--disabled': !channel.enabled }
            ]"
            data-testid="alert-channel-card"
          >
            <div class="alert-channel-card__top">
              <div class="alert-channel-card__brand">
                <span class="alert-type-icon" :class="`alert-type-icon--${channel.type}`" aria-hidden="true">
                  <svg v-if="channel.type === 'webhook'" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
                    <path d="M18 16.98h-5.99c-1.1 0-1.95.94-2.48 1.9A4 4 0 0 1 2 17c.01-.7.2-1.4.57-2" />
                    <path d="m6 17 3.13-5.78c.53-.97.1-2.18-.5-3.1a4 4 0 1 1 6.89-4.06" />
                    <path d="m12 6 3.13 5.73C15.66 12.7 16.9 13 18 13a4 4 0 0 1 0 8" />
                  </svg>
                  <svg v-else-if="channel.type === 'telegram'" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
                    <path d="m22 2-7 20-4-9-9-4Z" />
                    <path d="M22 2 11 13" />
                  </svg>
                  <svg v-else-if="channel.type === 'smtp'" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
                    <rect x="2" y="4" width="20" height="16" rx="2" />
                    <path d="m22 7-8.97 5.7a1.94 1.94 0 0 1-2.06 0L2 7" />
                  </svg>
                  <svg v-else width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
                    <path d="M18 8a6 6 0 0 0-12 0c0 7-3 9-3 9h18s-3-2-3-9" />
                    <path d="M13.73 21a2 2 0 0 1-3.46 0" />
                  </svg>
                </span>
                <div class="alert-channel-card__identity">
                  <div class="alert-channel-card__title-row">
                    <h4 class="alert-channel-card__name">{{ channel.name }}</h4>
                    <span class="alert-type-pill" :class="`alert-type-pill--${channel.type}`">
                      {{ channelTypeLabel(channel.type) }}
                    </span>
                  </div>
                  <div class="alert-channel-card__badges">
                    <BaseBadge :tone="channel.enabled ? 'success' : 'neutral'" dot size="sm">
                      {{ channel.enabled ? t('common.enabled') : t('common.disabled') }}
                    </BaseBadge>
                    <BaseBadge
                      v-if="channel.has_secret"
                      tone="primary"
                      size="sm"
                      data-testid="alert-vault-badge"
                    >
                      <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true">
                        <rect x="3" y="11" width="18" height="11" rx="2" />
                        <path d="M7 11V7a5 5 0 0 1 10 0v4" />
                      </svg>
                      <span>{{ t('settings.alerts.vaultBadge') }}</span>
                    </BaseBadge>
                  </div>
                </div>
              </div>

              <button
                type="button"
                role="switch"
                class="alert-switch"
                :class="{ 'alert-switch--on': channel.enabled }"
                :aria-checked="channel.enabled ? 'true' : 'false'"
                :aria-label="channel.enabled ? t('settings.alerts.toggleDisableAria', { name: channel.name }) : t('settings.alerts.toggleEnableAria', { name: channel.name })"
                :disabled="togglingChannelIds.has(channel.id)"
                data-testid="alert-toggle-switch"
                @click="handleToggleEnabled(channel)"
              >
                <span class="alert-switch__thumb" aria-hidden="true" />
              </button>
            </div>

            <div class="alert-channel-card__meta">
              <div class="alert-channel-card__target" :title="channelTargetSummary(channel)">
                {{ channelTargetSummary(channel) }}
              </div>
              <span class="alert-channel-card__cooldown">{{ formatCooldown(channel.cooldown_seconds) }}</span>
            </div>

            <div class="alert-channel-card__events">
              <span
                v-if="!channel.events || !channel.events.length"
                class="alert-event-chip alert-event-chip--all"
              >
                {{ t('settings.alerts.allEvents') }}
              </span>
              <span
                v-for="ev in channel.events || []"
                :key="ev"
                class="alert-event-chip"
              >
                {{ eventLabel(ev) }}
              </span>
            </div>

            <div class="alert-channel-card__footer">
              <button
                type="button"
                class="btn btn--secondary btn--sm"
                :disabled="testingChannelId === channel.id"
                data-testid="alert-test-btn"
                @click="handleTest(channel)"
              >
                {{ testingChannelId === channel.id ? t('settings.alerts.sending') : t('settings.alerts.testSend') }}
              </button>
              <button
                type="button"
                class="btn btn--secondary btn--sm"
                data-testid="alert-edit-btn"
                @click="openEdit(channel)"
              >
                {{ t('common.edit') }}
              </button>
              <button
                type="button"
                class="btn btn--danger-soft btn--sm"
                data-testid="alert-delete-btn"
                @click="confirmDelete(channel)"
              >
                {{ t('common.delete') }}
              </button>
            </div>
          </article>
        </div>
      </div>
    </section>

    <!-- Delivery History Section -->
    <section class="settings-section alerts-panel">
      <div class="settings-section__header alerts-history-header">
        <div class="alerts-panel__heading">
          <h3 class="settings-section__title">{{ t('settings.alerts.historyTitle') }}</h3>
          <p class="settings-section__desc">{{ t('settings.alerts.historyDesc') }}</p>
        </div>
        <div class="alerts-history-actions">
          <button
            type="button"
            class="btn btn--secondary btn--sm"
            :disabled="loadingDeliveries"
            data-testid="delivery-refresh-btn"
            @click="loadDeliveries"
          >
            {{ t('common.refresh') }}
          </button>
          <button
            type="button"
            class="btn btn--danger-soft btn--sm"
            :disabled="clearingDeliveries || loadingDeliveries || (!deliveries.length && !hasActiveDeliveryFilter)"
            data-testid="delivery-clear-btn"
            @click="openClearConfirm"
          >
            {{ clearingDeliveries ? t('settings.alerts.clearingHistory') : t('settings.alerts.clearHistoryBtn') }}
          </button>
        </div>
      </div>

      <div class="alerts-filter-bar">
        <div
          class="alerts-status-pills"
          role="group"
          :aria-label="t('settings.alerts.filterStatusAria')"
          data-testid="delivery-status-filter"
        >
          <button
            v-for="opt in statusFilterOptions"
            :key="opt.value || 'all'"
            type="button"
            class="alerts-pill"
            :class="{ 'alerts-pill--active': deliveryStatusFilter === opt.value }"
            :aria-pressed="deliveryStatusFilter === opt.value ? 'true' : 'false'"
            :data-status="opt.value"
            @click="selectStatusFilter(opt.value)"
          >
            {{ opt.label }}
          </button>
        </div>

        <div class="alerts-filter-selects">
          <BaseSelect
            v-if="serviceFilterOptions.length > 1 || Boolean(deliveryServiceFilter)"
            v-model="deliveryServiceFilter"
            class="alerts-filter-select"
            size="sm"
            :options="serviceFilterOptions"
            :aria-label="t('settings.alerts.filterServiceAria')"
            data-testid="delivery-service-filter"
          />
          <BaseSelect
            v-model="deliveryChannelFilter"
            class="alerts-filter-select"
            size="sm"
            :options="channelFilterOptions"
            :aria-label="t('settings.alerts.filterChannelAria')"
            data-testid="delivery-channel-filter"
            @update:model-value="loadDeliveries"
          />
          <BaseSelect
            v-model="deliveryEventFilter"
            class="alerts-filter-select"
            size="sm"
            :options="eventFilterOptions"
            :aria-label="t('settings.alerts.filterEventAria')"
            data-testid="delivery-event-filter"
            @update:model-value="loadDeliveries"
          />
        </div>
      </div>

      <div class="settings-section__body">
        <SkeletonList
          v-if="loadingDeliveries && !deliveries.length"
          variant="rows"
          :count="3"
          :label="t('settings.alerts.loadingDeliveries')"
        />
        <div v-else-if="deliveriesError" class="alerts-error-inline">{{ deliveriesError }}</div>
        <div v-else-if="!filteredDeliveries.length" class="alerts-history-empty" data-testid="deliveries-empty">
          <p class="alerts-muted">
            {{ hasActiveDeliveryFilter ? t('settings.alerts.filteredEmptyDeliveries') : t('settings.alerts.emptyDeliveries') }}
          </p>
          <button
            v-if="hasActiveDeliveryFilter"
            type="button"
            class="btn btn--secondary btn--sm"
            data-testid="delivery-reset-filters-btn"
            @click="resetDeliveryFilters"
          >
            {{ t('settings.alerts.resetFilters') }}
          </button>
        </div>
        <div v-else class="alerts-delivery-list">
          <div
            v-for="item in filteredDeliveries"
            :key="item.id"
            role="button"
            tabindex="0"
            class="alert-delivery-row"
            :class="{ 'alert-delivery-row--failed': item.status !== 'sent' }"
            :aria-label="`${item.title || eventLabel(item.event_type)} - ${t('settings.alerts.inspectDeliveryHint')}`"
            data-testid="alert-delivery-row"
            @click="openDeliveryDetail(item)"
            @keydown.enter.prevent="openDeliveryDetail(item)"
            @keydown.space.prevent="openDeliveryDetail(item)"
          >
            <div class="alert-delivery-row__main">
              <div class="alert-delivery-row__head">
                <BaseBadge :tone="item.status === 'sent' ? 'success' : 'danger'" dot size="sm">
                  {{ item.status === 'sent' ? t('common.succeeded') : t('common.failed') }}
                </BaseBadge>
                <strong class="alert-delivery-row__title">{{ item.title || eventLabel(item.event_type) }}</strong>
                <span class="alert-delivery-row__channel">
                  {{ item.channel_name }} · {{ channelTypeLabel(item.channel_type) }}
                </span>
              </div>
              <p v-if="item.summary" class="alert-delivery-row__summary">{{ item.summary }}</p>
              <div
                v-if="item.affected_services?.length"
                class="alert-delivery-row__services"
                data-testid="delivery-row-services"
              >
                <span class="alert-delivery-row__services-label">
                  {{ t('settings.alerts.affectedServicesLabel') }}:
                </span>
                <component
                  :is="hasRouter ? RouterLink : 'a'"
                  v-for="svc in item.affected_services.slice(0, 3)"
                  :key="svc.id"
                  v-bind="hasRouter ? { to: `/services/${encodeURIComponent(svc.id)}` } : { href: `/services/${encodeURIComponent(svc.id)}` }"
                  class="alert-service-chip"
                  data-testid="delivery-service-chip"
                  @click.stop
                >
                  <span class="alert-service-chip__kind">{{ serviceKindLabel(svc.kind) }}</span>
                  <span class="alert-service-chip__name">{{ svc.name || `#${svc.id}` }}</span>
                </component>
                <span v-if="item.affected_services.length > 3" class="alert-service-chip alert-service-chip--more">
                  {{ t('settings.alerts.affectedServicesMore', { count: item.affected_services.length - 3 }) }}
                </span>
              </div>
              <p v-if="item.error_message" class="alert-delivery-row__error">{{ item.error_message }}</p>
            </div>
            <div class="alert-delivery-row__side">
              <div class="alert-delivery-row__meta">
                <span class="alert-delivery-row__event">{{ eventLabel(item.event_type) }}</span>
                <span>{{ t('settings.alerts.attemptsLabel', { count: item.attempts }) }}</span>
                <span>{{ formatTime(item.created_at) }}</span>
              </div>
              <svg class="alert-delivery-row__chevron" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                <polyline points="9 18 15 12 9 6" />
              </svg>
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- Channel Create / Edit Drawer -->
    <BaseDrawer
      v-model="showDrawer"
      :title="editingChannel ? t('settings.alerts.modalEditTitle') : t('settings.alerts.modalCreateTitle')"
      :subtitle="editingChannel ? `${editingChannel.name} · ${channelTypeLabel(editingChannel.type)}` : ''"
      size="lg"
      :close-on-click-modal="false"
      :prevent-close="saving"
      data-testid="alert-channel-drawer"
    >
      <form ref="formRef" class="alert-form" @submit.prevent="submitForm">
        <div v-if="formError" class="alerts-banner alerts-banner--err" role="alert">{{ formError }}</div>

        <!-- Step 1: Channel Type Selector -->
        <div class="alert-drawer-section">
          <span class="alert-drawer-section__title">{{ t('settings.alerts.channelTypeLabel') }}</span>

          <div v-if="!editingChannel" class="alert-type-grid" role="radiogroup" :aria-label="t('settings.alerts.channelTypeLabel')">
            <button
              v-for="ct in channelTypes"
              :key="ct.id"
              type="button"
              role="radio"
              class="alert-type-card"
              :class="[
                `alert-type-card--${ct.id}`,
                { 'alert-type-card--active': form.type === ct.id }
              ]"
              :aria-checked="form.type === ct.id ? 'true' : 'false'"
              data-testid="channel-type-card"
              :data-channel-type="ct.id"
              @click="form.type = ct.id"
            >
              <span class="alert-type-icon" :class="`alert-type-icon--${ct.id}`" aria-hidden="true">
                <svg v-if="ct.id === 'webhook'" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
                  <path d="M18 16.98h-5.99c-1.1 0-1.95.94-2.48 1.9A4 4 0 0 1 2 17c.01-.7.2-1.4.57-2" />
                  <path d="m6 17 3.13-5.78c.53-.97.1-2.18-.5-3.1a4 4 0 1 1 6.89-4.06" />
                  <path d="m12 6 3.13 5.73C15.66 12.7 16.9 13 18 13a4 4 0 0 1 0 8" />
                </svg>
                <svg v-else-if="ct.id === 'telegram'" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
                  <path d="m22 2-7 20-4-9-9-4Z" />
                  <path d="M22 2 11 13" />
                </svg>
                <svg v-else-if="ct.id === 'smtp'" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
                  <rect x="2" y="4" width="20" height="16" rx="2" />
                  <path d="m22 7-8.97 5.7a1.94 1.94 0 0 1-2.06 0L2 7" />
                </svg>
                <svg v-else width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
                  <path d="M18 8a6 6 0 0 0-12 0c0 7-3 9-3 9h18s-3-2-3-9" />
                  <path d="M13.73 21a2 2 0 0 1-3.46 0" />
                </svg>
              </span>
              <span class="alert-type-card__content">
                <strong class="alert-type-card__name">{{ channelTypeLabel(ct.id) }}</strong>
                <span class="alert-type-card__desc">{{ t(`settings.alerts.typeDescriptions.${ct.id}`) }}</span>
              </span>
            </button>
          </div>

          <div v-else class="alert-type-locked" data-testid="channel-type-locked">
            <span class="alert-type-icon" :class="`alert-type-icon--${form.type}`" aria-hidden="true">
              <svg v-if="form.type === 'webhook'" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
                <path d="M18 16.98h-5.99c-1.1 0-1.95.94-2.48 1.9A4 4 0 0 1 2 17c.01-.7.2-1.4.57-2" />
                <path d="m6 17 3.13-5.78c.53-.97.1-2.18-.5-3.1a4 4 0 1 1 6.89-4.06" />
                <path d="m12 6 3.13 5.73C15.66 12.7 16.9 13 18 13a4 4 0 0 1 0 8" />
              </svg>
              <svg v-else-if="form.type === 'telegram'" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
                <path d="m22 2-7 20-4-9-9-4Z" />
                <path d="M22 2 11 13" />
              </svg>
              <svg v-else-if="form.type === 'smtp'" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
                <rect x="2" y="4" width="20" height="16" rx="2" />
                <path d="m22 7-8.97 5.7a1.94 1.94 0 0 1-2.06 0L2 7" />
              </svg>
              <svg v-else width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
                <path d="M18 8a6 6 0 0 0-12 0c0 7-3 9-3 9h18s-3-2-3-9" />
                <path d="M13.73 21a2 2 0 0 1-3.46 0" />
              </svg>
            </span>
            <div class="alert-type-locked__text">
              <strong>{{ channelTypeLabel(form.type) }}</strong>
              <p>{{ t('settings.alerts.typeLockedHint') }}</p>
            </div>
          </div>
        </div>

        <!-- Step 2: Basic Settings -->
        <div class="alert-drawer-section">
          <span class="alert-drawer-section__title">{{ t('settings.alerts.channelSectionBasic') }}</span>

          <div class="alert-form__grid">
            <label class="alert-field">
              <span class="alert-field__label">{{ t('settings.alerts.channelNameLabel') }}</span>
              <input
                v-model.trim="form.name"
                type="text"
                class="alert-input"
                required
                :placeholder="t('settings.alerts.channelNamePlaceholder')"
              />
            </label>

            <label class="alert-field alert-field--switch-box">
              <span class="alert-field__label">{{ t('settings.alerts.enableChannelLabel') }}</span>
              <span class="alert-field__switch-row">
                <input v-model="form.enabled" type="checkbox" class="alert-checkbox-input" />
                <span>{{ form.enabled ? t('common.enabled') : t('common.disabled') }}</span>
              </span>
            </label>
          </div>

          <div class="alert-cooldown-block">
            <span class="alert-field__label">{{ t('settings.alerts.cooldownPresetsLabel') }}</span>
            <div class="alert-cooldown-presets" role="group" :aria-label="t('settings.alerts.cooldownPresetsLabel')">
              <button
                v-for="preset in cooldownPresets"
                :key="preset.value"
                type="button"
                class="alerts-pill"
                :class="{ 'alerts-pill--active': !customCooldownMode && form.cooldown_seconds === preset.value }"
                data-testid="cooldown-preset-btn"
                :data-cooldown="preset.value"
                @click="selectCooldownPreset(preset.value)"
              >
                {{ preset.label }}
              </button>
              <button
                type="button"
                class="alerts-pill"
                :class="{ 'alerts-pill--active': customCooldownMode }"
                data-testid="cooldown-custom-btn"
                @click="customCooldownMode = true"
              >
                {{ t('settings.alerts.cooldownCustom') }}
              </button>
            </div>
            <label v-if="customCooldownMode" class="alert-field alert-field--compact">
              <span class="alert-field__label">{{ t('settings.alerts.cooldownSecondsLabel') }}</span>
              <input
                v-model.number="form.cooldown_seconds"
                type="number"
                min="0"
                max="86400"
                class="alert-input"
                data-testid="cooldown-custom-input"
              />
            </label>
          </div>
        </div>

        <!-- Step 3: Channel-specific Parameters -->
        <div class="alert-drawer-section">
          <span class="alert-drawer-section__title">{{ t('settings.alerts.channelSectionConfig') }}</span>

          <!-- Webhook -->
          <div v-if="form.type === 'webhook'" class="alert-form__section">
            <label class="alert-field">
              <span class="alert-field__label">{{ t('settings.alerts.webhookUrlLabel') }}</span>
              <input
                v-model.trim="form.webhook.url"
                type="url"
                class="alert-input"
                required
                placeholder="https://hooks.example.com/alerts"
              />
            </label>
            <div class="alert-form__grid">
              <label class="alert-field">
                <span class="alert-field__label">{{ t('settings.alerts.hmacSecretLabel') }}</span>
                <input
                  v-model="form.secrets.secret"
                  type="password"
                  autocomplete="new-password"
                  class="alert-input"
                  :placeholder="hasSecretField('secret') ? t('settings.alerts.vaultPlaceholderKeep') : t('settings.alerts.hmacPlaceholderEmpty')"
                />
              </label>
              <label class="alert-field">
                <span class="alert-field__label">{{ t('settings.alerts.bearerTokenLabel') }}</span>
                <input
                  v-model="form.secrets.bearer_token"
                  type="password"
                  autocomplete="new-password"
                  class="alert-input"
                  :placeholder="hasSecretField('bearer_token') ? t('settings.alerts.vaultPlaceholderKeep') : t('settings.alerts.bearerPlaceholderEmpty')"
                />
              </label>
            </div>
            <p v-if="webhookHeadersCount > 0" class="alert-inline-hint">
              {{ t('settings.alerts.customHeadersPreserved', { count: webhookHeadersCount }) }}
            </p>
          </div>

          <!-- Telegram -->
          <div v-else-if="form.type === 'telegram'" class="alert-form__section">
            <div class="alert-form__grid">
              <label class="alert-field">
                <span class="alert-field__label">{{ t('settings.alerts.chatIdLabel') }}</span>
                <input
                  v-model.trim="form.telegram.chat_id"
                  type="text"
                  class="alert-input"
                  required
                  placeholder="-1001234567890"
                />
              </label>
              <label class="alert-field">
                <span class="alert-field__label">{{ editingChannel ? t('settings.alerts.botTokenLabelEdit') : t('settings.alerts.botTokenLabelCreate') }}</span>
                <input
                  v-model="form.secrets.bot_token"
                  type="password"
                  autocomplete="new-password"
                  class="alert-input"
                  :required="!editingChannel"
                  :placeholder="hasSecretField('bot_token') ? t('settings.alerts.vaultPlaceholderKeep') : '123456:ABC-DEF...'"
                />
              </label>
            </div>
            <label class="alert-field">
              <span class="alert-field__label">{{ t('settings.alerts.apiBaseUrlLabel') }}</span>
              <input
                v-model.trim="form.telegram.api_base_url"
                type="url"
                class="alert-input"
                placeholder="https://api.telegram.org"
              />
            </label>
          </div>

          <!-- SMTP -->
          <div v-else-if="form.type === 'smtp'" class="alert-form__section">
            <div class="alert-form__grid">
              <label class="alert-field">
                <span class="alert-field__label">{{ t('settings.alerts.smtpHostLabel') }}</span>
                <input
                  v-model.trim="form.smtp.host"
                  type="text"
                  class="alert-input"
                  required
                  placeholder="smtp.example.com"
                />
              </label>
              <label class="alert-field">
                <span class="alert-field__label">{{ t('settings.alerts.smtpPortLabel') }}</span>
                <input
                  v-model.number="form.smtp.port"
                  type="number"
                  min="1"
                  max="65535"
                  class="alert-input"
                  required
                />
              </label>
              <label class="alert-field">
                <span class="alert-field__label">{{ t('settings.alerts.smtpUserLabel') }}</span>
                <input
                  v-model.trim="form.smtp.username"
                  type="text"
                  class="alert-input"
                  placeholder="alerts@example.com"
                />
              </label>
              <label class="alert-field">
                <span class="alert-field__label">{{ t('settings.alerts.smtpPasswordLabel') }}</span>
                <input
                  v-model="form.secrets.password"
                  type="password"
                  autocomplete="new-password"
                  class="alert-input"
                  :placeholder="hasSecretField('password') ? t('settings.alerts.vaultPlaceholderKeep') : t('settings.alerts.smtpPasswordPlaceholderEmpty')"
                />
              </label>
              <label class="alert-field">
                <span class="alert-field__label">{{ t('settings.alerts.smtpFromLabel') }}</span>
                <input
                  v-model.trim="form.smtp.from"
                  type="email"
                  class="alert-input"
                  required
                  placeholder="alerts@example.com"
                />
              </label>
              <label class="alert-field">
                <span class="alert-field__label">{{ t('settings.alerts.smtpToLabel') }}</span>
                <input
                  v-model.trim="form.smtp.to"
                  type="text"
                  class="alert-input"
                  required
                  placeholder="ops@example.com, admin@example.com"
                />
              </label>
            </div>
            <div class="alert-form__flags">
              <label class="alert-field alert-field--checkbox">
                <input v-model="form.smtp.use_tls" type="checkbox" />
                <span>{{ t('settings.alerts.smtpUseTlsLabel') }}</span>
              </label>
              <label class="alert-field alert-field--checkbox">
                <input v-model="form.smtp.starttls" type="checkbox" />
                <span>{{ t('settings.alerts.smtpStartTlsLabel') }}</span>
              </label>
            </div>
          </div>

          <!-- Bark -->
          <div v-else-if="form.type === 'bark'" class="alert-form__section">
            <div class="alert-form__grid">
              <label class="alert-field">
                <span class="alert-field__label">{{ editingChannel ? t('settings.alerts.deviceKeyLabelEdit') : t('settings.alerts.deviceKeyLabelCreate') }}</span>
                <input
                  v-model="form.secrets.device_key"
                  type="password"
                  autocomplete="new-password"
                  class="alert-input"
                  :required="!editingChannel"
                  :placeholder="hasSecretField('device_key') ? t('settings.alerts.vaultPlaceholderKeep') : 'Bark Device Key'"
                />
              </label>
              <label class="alert-field">
                <span class="alert-field__label">{{ t('settings.alerts.barkServerUrlLabel') }}</span>
                <input
                  v-model.trim="form.bark.server_url"
                  type="url"
                  class="alert-input"
                  placeholder="https://api.day.app"
                />
              </label>
              <label class="alert-field">
                <span class="alert-field__label">{{ t('settings.alerts.barkGroupLabel') }}</span>
                <input
                  v-model.trim="form.bark.group"
                  type="text"
                  class="alert-input"
                  placeholder="NRE"
                />
              </label>
              <label class="alert-field">
                <span class="alert-field__label">{{ t('settings.alerts.barkSoundLabel') }}</span>
                <input
                  v-model.trim="form.bark.sound"
                  type="text"
                  class="alert-input"
                  placeholder="alarm"
                />
              </label>
            </div>
          </div>
        </div>

        <!-- Step 4: Thematically Grouped Event Subscriptions -->
        <div class="alert-drawer-section">
          <span class="alert-drawer-section__title">{{ t('settings.alerts.channelSectionEvents') }}</span>

          <div class="alert-all-events-card">
            <div class="alert-all-events-card__text">
              <strong>{{ t('settings.alerts.receiveAllEvents') }}</strong>
              <span>{{ t('settings.alerts.receiveAllEventsDesc') }}</span>
            </div>
            <button
              type="button"
              role="switch"
              class="alert-switch"
              :class="{ 'alert-switch--on': receiveAllEvents }"
              :aria-checked="receiveAllEvents ? 'true' : 'false'"
              :aria-label="t('settings.alerts.receiveAllEvents')"
              data-testid="alert-receive-all-toggle"
              @click="toggleReceiveAllEvents"
            >
              <span class="alert-switch__thumb" aria-hidden="true" />
            </button>
          </div>

          <div v-if="!receiveAllEvents" class="alert-event-groups">
            <div
              v-for="group in eventGroups"
              :key="group.key"
              class="alert-event-group"
              data-testid="alert-event-group"
            >
              <div class="alert-event-group__header">
                <div class="alert-event-group__title-wrap">
                  <strong class="alert-event-group__title">{{ group.label }}</strong>
                  <span class="alert-event-group__count">
                    {{ countSelectedInGroup(group) }}/{{ group.events.length }}
                  </span>
                </div>
                <button
                  type="button"
                  class="alert-event-group__toggle"
                  data-testid="alert-event-group-toggle"
                  :data-group="group.key"
                  @click="toggleEventGroup(group)"
                >
                  {{ t('settings.alerts.selectGroupAll') }}
                </button>
              </div>

              <div class="alert-event-group__items">
                <label v-for="evId in group.events" :key="evId" class="alert-event-option">
                  <input v-model="form.events" type="checkbox" :value="evId" />
                  <span class="alert-event-option__text">
                    <span class="alert-event-option__name">{{ eventLabel(evId) }}</span>
                    <span class="alert-event-option__desc">{{ eventDescription(evId) }}</span>
                  </span>
                </label>
              </div>
            </div>
          </div>
        </div>
      </form>

      <template #footer>
        <button type="button" class="btn btn--secondary" :disabled="saving" @click="showDrawer = false">
          {{ t('common.cancel') }}
        </button>
        <button
          type="button"
          class="btn btn--primary"
          :disabled="saving"
          data-testid="alert-submit-btn"
          @click="handleDrawerSave"
        >
          {{ saving ? t('settings.alerts.savingBtn') : t('settings.alerts.saveBtn') }}
        </button>
      </template>
    </BaseDrawer>

    <!-- Delivery Detail Inspector Drawer -->
    <BaseDrawer
      :model-value="Boolean(inspectingDelivery)"
      :title="t('settings.alerts.detailDrawerTitle')"
      :subtitle="inspectingDelivery ? (inspectingDelivery.title || eventLabel(inspectingDelivery.event_type)) : ''"
      size="md"
      data-testid="delivery-detail-drawer"
      @update:model-value="handleDetailDrawerUpdate"
    >
      <div v-if="inspectingDelivery" class="delivery-detail">
        <div class="delivery-detail__status-row">
          <BaseBadge :tone="inspectingDelivery.status === 'sent' ? 'success' : 'danger'" dot size="md">
            {{ inspectingDelivery.status === 'sent' ? t('common.succeeded') : t('common.failed') }}
          </BaseBadge>
          <span class="alert-type-pill" :class="`alert-type-pill--${inspectingDelivery.channel_type}`">
            {{ channelTypeLabel(inspectingDelivery.channel_type) }}
          </span>
        </div>

        <dl class="delivery-detail__grid">
          <div class="delivery-detail__item">
            <dt>{{ t('settings.alerts.detailEvent') }}</dt>
            <dd>
              <span>{{ eventLabel(inspectingDelivery.event_type) }}</span>
              <code class="delivery-detail__code">{{ inspectingDelivery.event_type }}</code>
            </dd>
          </div>
          <div class="delivery-detail__item">
            <dt>{{ t('settings.alerts.detailChannel') }}</dt>
            <dd>{{ inspectingDelivery.channel_name }}</dd>
          </div>
          <div class="delivery-detail__item">
            <dt>{{ t('settings.alerts.detailAttempts') }}</dt>
            <dd>{{ t('settings.alerts.attemptsLabel', { count: inspectingDelivery.attempts }) }}</dd>
          </div>
          <div class="delivery-detail__item">
            <dt>{{ t('settings.alerts.detailTime') }}</dt>
            <dd>{{ formatTime(inspectingDelivery.created_at) }}</dd>
          </div>
        </dl>

        <div v-if="inspectingDelivery.title" class="delivery-detail__block">
          <span class="delivery-detail__block-label">{{ t('settings.alerts.detailTitle') }}</span>
          <p class="delivery-detail__block-text">{{ inspectingDelivery.title }}</p>
        </div>

        <div v-if="inspectingDelivery.summary" class="delivery-detail__block">
          <span class="delivery-detail__block-label">{{ t('settings.alerts.detailSummary') }}</span>
          <p class="delivery-detail__block-text">{{ inspectingDelivery.summary }}</p>
        </div>

        <div class="delivery-detail__block" data-testid="delivery-affected-services">
          <span class="delivery-detail__block-label">{{ t('settings.alerts.affectedServicesLabel') }}</span>
          <div v-if="inspectingDelivery.affected_services?.length" class="delivery-detail__services">
            <component
              :is="hasRouter ? RouterLink : 'a'"
              v-for="svc in inspectingDelivery.affected_services"
              :key="svc.id"
              v-bind="hasRouter ? { to: `/services/${encodeURIComponent(svc.id)}` } : { href: `/services/${encodeURIComponent(svc.id)}` }"
              class="delivery-detail__service-card"
              data-testid="delivery-detail-service-link"
              @click="closeDeliveryDetail"
            >
              <span class="alert-service-chip__kind">{{ serviceKindLabel(svc.kind) }}</span>
              <span class="delivery-detail__service-name">{{ svc.name || `#${svc.id}` }}</span>
              <span v-if="svc.entry_agent_id" class="delivery-detail__service-node">{{ svc.entry_agent_id }}</span>
              <span class="delivery-detail__service-arrow" aria-hidden="true">→</span>
            </component>
          </div>
          <p v-else class="delivery-detail__muted">{{ t('settings.alerts.affectedServicesEmpty') }}</p>
        </div>

        <div v-if="inspectingDelivery.error_message" class="delivery-detail__error-box">
          <div class="delivery-detail__error-head">
            <span class="delivery-detail__error-label">{{ t('settings.alerts.detailError') }}</span>
            <button
              type="button"
              class="btn btn--secondary btn--sm"
              data-testid="delivery-copy-error-btn"
              @click="copyText(inspectingDelivery.error_message, 'error')"
            >
              {{ copiedKind === 'error' ? t('settings.alerts.copied') : t('settings.alerts.copyError') }}
            </button>
          </div>
          <pre class="delivery-detail__error-pre">{{ inspectingDelivery.error_message }}</pre>
        </div>

        <BaseCallout
          v-if="inspectingTroubleshooting"
          :tone="inspectingTroubleshooting.severity === 'danger' ? 'danger' : 'warning'"
          :title="`${t('settings.alerts.troubleshootingTitle')}: ${inspectingTroubleshooting.title}`"
          data-testid="delivery-troubleshooting"
        >
          <p>{{ inspectingTroubleshooting.summary }}</p>
          <ol class="delivery-detail__troubleshoot-steps">
            <li v-for="(step, idx) in inspectingTroubleshooting.steps" :key="idx">{{ step }}</li>
          </ol>
          <template #actions>
            <component
              :is="hasRouter ? RouterLink : 'a'"
              v-if="inspectingTroubleshooting.action"
              v-bind="hasRouter ? { to: inspectingTroubleshooting.action.to } : { href: inspectingTroubleshooting.action.to }"
              class="btn btn--secondary btn--sm"
              @click="closeDeliveryDetail"
            >
              {{ inspectingTroubleshooting.action.label }}
            </component>
            <a
              :href="inspectingTroubleshooting.docUrl"
              target="_blank"
              rel="noopener"
              class="btn btn--ghost btn--sm"
            >
              {{ t('ui.field.learnMore') }} ↗
            </a>
          </template>
        </BaseCallout>
      </div>

      <template #footer>
        <button
          v-if="inspectingDelivery"
          type="button"
          class="btn btn--secondary"
          data-testid="delivery-copy-detail-btn"
          @click="copyDeliveryDetails(inspectingDelivery)"
        >
          {{ copiedKind === 'detail' ? t('settings.alerts.copied') : t('settings.alerts.copyDetail') }}
        </button>
        <button type="button" class="btn btn--primary" @click="closeDeliveryDetail">
          {{ t('common.close') }}
        </button>
      </template>
    </BaseDrawer>

    <!-- Delete Channel Confirm -->
    <DeleteConfirmDialog
      :show="!!deletingChannel"
      :title="t('settings.alerts.deleteTitle')"
      :message="t('settings.alerts.deleteMessage')"
      :name="deletingChannel?.name"
      :confirm-text="t('settings.alerts.deleteConfirm')"
      :loading="deleting"
      :error="deleteError"
      @confirm="executeDelete"
      @cancel="cancelDelete"
    />

    <!-- Clear Delivery History Confirm -->
    <ConfirmDialog
      v-model="showClearConfirm"
      :title="t('settings.alerts.clearHistoryTitle')"
      :message="t('settings.alerts.clearHistoryMessage')"
      :confirm-text="t('settings.alerts.clearHistoryConfirm')"
      tone="danger"
      :loading="clearingDeliveries"
      :error="clearDeliveriesError"
      data-test="clear-deliveries-confirm"
      @confirm="executeClearDeliveries"
      @cancel="cancelClearDeliveries"
    />
  </div>
</template>

<script setup>
import { computed, inject, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { RouterLink, routerKey } from 'vue-router'
import {
  ALERT_CHANNEL_TYPES,
  ALERT_EVENT_TYPES,
  clearAlertDeliveries,
  createAlertChannel,
  deleteAlertChannel,
  fetchAlertChannels,
  fetchAlertDeliveries,
  testAlertChannel,
  updateAlertChannel
} from '../../api/alerts'
import BaseBadge from '../base/BaseBadge.vue'
import BaseCallout from '../base/BaseCallout.vue'
import BaseDrawer from '../base/BaseDrawer.vue'
import BaseSelect from '../base/BaseSelect.vue'
import ConfirmDialog from '../base/ConfirmDialog.vue'
import ErrorState from '../base/ErrorState.vue'
import SkeletonList from '../base/SkeletonList.vue'
import DeleteConfirmDialog from '../DeleteConfirmDialog.vue'
import { getTroubleshootingGuide } from '../../utils/troubleshooting'
import { useI18n } from '../../i18n'

const props = defineProps({
  embedded: { type: Boolean, default: true },
  initialServiceId: { type: [String, Number], default: '' }
})

const emit = defineEmits(['update:serviceFilter'])

function normalizeServiceId(raw) {
  return String(raw ?? '').trim()
}

const { locale, t } = useI18n()
const injectedRouter = inject(routerKey, null)
const hasRouter = Boolean(injectedRouter && typeof injectedRouter.resolve === 'function')
const channelTypes = ALERT_CHANNEL_TYPES
const eventTypes = ALERT_EVENT_TYPES

const COOLDOWN_PRESET_VALUES = [0, 60, 300, 900, 3600]

const channels = ref([])
const loadingChannels = ref(false)
const channelsError = ref('')
const togglingChannelIds = ref(new Set())

const deliveries = ref([])
const loadingDeliveries = ref(false)
const deliveriesError = ref('')
const deliveryStatusFilter = ref('')
const deliveryChannelFilter = ref('')
const deliveryEventFilter = ref('')
const deliveryServiceFilter = ref(normalizeServiceId(props.initialServiceId))
const knownServiceNames = reactive({})

watch(
  () => props.initialServiceId,
  (next) => {
    const normalized = normalizeServiceId(next)
    if (deliveryServiceFilter.value !== normalized) {
      deliveryServiceFilter.value = normalized
    }
  }
)

watch(deliveryServiceFilter, (next) => {
  emit('update:serviceFilter', normalizeServiceId(next))
})

const overviewSentCount = ref(0)
const overviewFailedCount = ref(0)

const feedbackBanner = ref(null)
const testingChannelId = ref('')

const showDrawer = ref(false)
const formRef = ref(null)
const editingChannel = ref(null)
const saving = ref(false)
const formError = ref('')
const customCooldownMode = ref(false)
const receiveAllEvents = ref(true)

const inspectingDelivery = ref(null)
const copiedKind = ref('')
let copiedResetTimer = null

const deletingChannel = ref(null)
const deleting = ref(false)
const deleteError = ref('')

const showClearConfirm = ref(false)
const clearingDeliveries = ref(false)
const clearDeliveriesError = ref('')

const form = reactive({
  name: '',
  type: 'webhook',
  enabled: true,
  cooldown_seconds: 300,
  events: [],
  webhook: { url: '', method: 'POST', headers: null },
  telegram: { chat_id: '', api_base_url: 'https://api.telegram.org' },
  smtp: { host: '', port: 587, username: '', from: '', to: '', use_tls: false, starttls: true },
  bark: { server_url: 'https://api.day.app', group: 'NRE', sound: '' },
  secrets: {
    secret: '',
    bearer_token: '',
    bot_token: '',
    password: '',
    device_key: ''
  }
})

const enabledCount = computed(() => channels.value.filter((ch) => ch.enabled).length)
const recentSentCount = computed(() => overviewSentCount.value)
const recentFailedCount = computed(() => overviewFailedCount.value)

const hasActiveDeliveryFilter = computed(() =>
  Boolean(deliveryStatusFilter.value || deliveryChannelFilter.value || deliveryEventFilter.value || deliveryServiceFilter.value)
)

function recordKnownServiceNames(list) {
  for (const item of list || []) {
    for (const svc of item?.affected_services || []) {
      const id = normalizeServiceId(svc?.id)
      const name = String(svc?.name || '').trim()
      if (id && name) {
        knownServiceNames[id] = name
      }
    }
  }
}

const serviceFilterOptions = computed(() => {
  const seen = new Map()
  for (const item of deliveries.value) {
    for (const svc of item.affected_services || []) {
      const id = normalizeServiceId(svc?.id)
      if (id && !seen.has(id)) {
        seen.set(id, String(svc?.name || '').trim() || knownServiceNames[id] || `#${id}`)
      }
    }
  }
  const activeId = normalizeServiceId(deliveryServiceFilter.value)
  if (activeId && !seen.has(activeId)) {
    seen.set(activeId, knownServiceNames[activeId] || `#${activeId}`)
  }
  return [
    { value: '', label: t('settings.alerts.allServicesFilter') },
    ...[...seen.entries()].map(([value, label]) => ({ value, label }))
  ]
})

const filteredDeliveries = computed(() => {
  const svcId = String(deliveryServiceFilter.value || '').trim()
  if (!svcId) return deliveries.value
  return deliveries.value.filter((item) =>
    (item.affected_services || []).some((svc) => String(svc?.id) === svcId)
  )
})

const inspectingTroubleshooting = computed(() => {
  if (!inspectingDelivery.value) return null
  return getTroubleshootingGuide(inspectingDelivery.value, { t, locale: locale.value })
})

function serviceKindLabel(kind) {
  return kind === 'port' ? t('settings.alerts.serviceKindPort') : t('settings.alerts.serviceKindWeb')
}

const webhookHeadersCount = computed(() => {
  const headers = form.webhook.headers
  return headers && typeof headers === 'object' ? Object.keys(headers).length : 0
})

const cooldownPresets = computed(() => [
  { value: 0, label: t('settings.alerts.cooldownNone') },
  { value: 60, label: t('settings.alerts.cooldown1m') },
  { value: 300, label: t('settings.alerts.cooldown5m') },
  { value: 900, label: t('settings.alerts.cooldown15m') },
  { value: 3600, label: t('settings.alerts.cooldown1h') }
])

const eventGroups = computed(() => [
  {
    key: 'node',
    label: t('settings.alerts.eventGroups.node'),
    events: ['node.offline', 'node.recovered']
  },
  {
    key: 'traffic',
    label: t('settings.alerts.eventGroups.traffic'),
    events: ['traffic.quota_warning', 'traffic.quota_blocked', 'traffic.quota_recovered']
  },
  {
    key: 'certPki',
    label: t('settings.alerts.eventGroups.certPki'),
    events: ['cert.expiring', 'cert.renewal_failed', 'pki.alert']
  }
])

const statusFilterOptions = computed(() => [
  { value: '', label: t('common.allStatus') },
  { value: 'sent', label: t('common.succeeded') },
  { value: 'failed', label: t('common.failed') }
])

const channelFilterOptions = computed(() => [
  { value: '', label: t('settings.alerts.allChannels') },
  ...channels.value.map((ch) => ({
    value: ch.id,
    label: `${ch.name} (${channelTypeLabel(ch.type)})`
  }))
])

const eventFilterOptions = computed(() => [
  { value: '', label: t('settings.alerts.allEventsFilter') },
  ...eventTypes.map((ev) => ({
    value: ev.id,
    label: eventLabel(ev.id)
  })),
  { value: 'alert.test', label: t('settings.alerts.manualTest') }
])

function channelTypeLabel(type) {
  const key = `settings.alerts.types.${type}`
  const localized = t(key)
  return localized !== key ? localized : (channelTypes.find((item) => item.id === type)?.label || type)
}

function eventLabel(eventType) {
  if (eventType === 'alert.test') return t('settings.alerts.manualTest')
  const key = `settings.alerts.events.${eventType}`
  const localized = t(key)
  return localized !== key ? localized : (eventTypes.find((e) => e.id === eventType)?.label || eventType)
}

function eventDescription(eventType) {
  const key = `settings.alerts.eventDescriptions.${eventType}`
  const localized = t(key)
  return localized !== key ? localized : ''
}

function formatCooldown(seconds) {
  const num = Number(seconds) || 0
  if (num <= 0) return t('settings.alerts.cooldownNoCooldown')
  if (num % 3600 === 0) return t('settings.alerts.cooldownHours', { hours: num / 3600 })
  if (num % 60 === 0) return t('settings.alerts.cooldownMinutes', { minutes: num / 60 })
  return t('settings.alerts.cooldownLabel', { seconds: num })
}

function channelTargetSummary(channel) {
  const cfg = channel.config || {}
  switch (channel.type) {
    case 'webhook':
      return cfg.url || '-'
    case 'telegram':
      return `Chat ${cfg.chat_id || '-'}`
    case 'smtp':
      return `${cfg.host || '-'}:${cfg.port || 587} → ${(cfg.to || []).join(', ')}`
    case 'bark':
      return `${cfg.server_url || 'https://api.day.app'} (${cfg.group || 'NRE'})`
    default:
      return '-'
  }
}

function formatTime(raw) {
  if (!raw) return '-'
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return raw
  return date.toLocaleString(locale.value)
}

function hasSecretField(field) {
  return Boolean(editingChannel.value?.secret_fields?.includes(field))
}

function selectCooldownPreset(seconds) {
  customCooldownMode.value = false
  form.cooldown_seconds = seconds
}

function toggleReceiveAllEvents() {
  if (receiveAllEvents.value) {
    receiveAllEvents.value = false
    if (!form.events.length) {
      form.events = eventTypes.map((ev) => ev.id)
    }
  } else {
    receiveAllEvents.value = true
    form.events = []
  }
}

function countSelectedInGroup(group) {
  return group.events.filter((evId) => form.events.includes(evId)).length
}

function toggleEventGroup(group) {
  const allSelected = group.events.every((evId) => form.events.includes(evId))
  if (allSelected) {
    form.events = form.events.filter((evId) => !group.events.includes(evId))
  } else {
    const next = new Set(form.events)
    for (const evId of group.events) next.add(evId)
    form.events = [...next]
  }
}

function resetForm(channel = null) {
  formError.value = ''
  form.name = channel?.name || ''
  form.type = channel?.type || 'webhook'
  form.enabled = channel ? channel.enabled !== false : true
  form.cooldown_seconds = channel?.cooldown_seconds ?? 300
  customCooldownMode.value = !COOLDOWN_PRESET_VALUES.includes(form.cooldown_seconds)
  form.events = Array.isArray(channel?.events) ? [...channel.events] : []
  receiveAllEvents.value = form.events.length === 0

  const cfg = channel?.config || {}
  form.webhook = {
    url: channel?.type === 'webhook' ? (cfg.url || '') : '',
    method: channel?.type === 'webhook' ? (cfg.method || 'POST') : 'POST',
    headers:
      channel?.type === 'webhook' && cfg.headers && typeof cfg.headers === 'object'
        ? { ...cfg.headers }
        : null
  }
  form.telegram = {
    chat_id: channel?.type === 'telegram' ? (cfg.chat_id || '') : '',
    api_base_url: channel?.type === 'telegram' ? (cfg.api_base_url || 'https://api.telegram.org') : 'https://api.telegram.org'
  }
  form.smtp = {
    host: channel?.type === 'smtp' ? (cfg.host || '') : '',
    port: channel?.type === 'smtp' ? (cfg.port || 587) : 587,
    username: channel?.type === 'smtp' ? (cfg.username || '') : '',
    from: channel?.type === 'smtp' ? (cfg.from || '') : '',
    to: channel?.type === 'smtp' && Array.isArray(cfg.to) ? cfg.to.join(', ') : '',
    use_tls: channel?.type === 'smtp' ? Boolean(cfg.use_tls) : false,
    starttls: channel?.type === 'smtp' ? cfg.starttls !== false : true
  }
  form.bark = {
    server_url: channel?.type === 'bark' ? (cfg.server_url || 'https://api.day.app') : 'https://api.day.app',
    group: channel?.type === 'bark' ? (cfg.group || 'NRE') : 'NRE',
    sound: channel?.type === 'bark' ? (cfg.sound || '') : ''
  }
  form.secrets = {
    secret: '',
    bearer_token: '',
    bot_token: '',
    password: '',
    device_key: ''
  }
}

function openCreate() {
  editingChannel.value = null
  resetForm(null)
  showDrawer.value = true
}

function openEdit(channel) {
  editingChannel.value = channel
  resetForm(channel)
  showDrawer.value = true
}

function buildPayload() {
  const payload = {
    name: form.name,
    type: form.type,
    enabled: form.enabled,
    cooldown_seconds: Number(form.cooldown_seconds) || 0,
    events: receiveAllEvents.value ? [] : [...form.events],
    config: {},
    secrets: {}
  }
  if (form.type === 'webhook') {
    payload.config = { url: form.webhook.url, method: form.webhook.method || 'POST' }
    if (form.webhook.headers && Object.keys(form.webhook.headers).length > 0) {
      payload.config.headers = { ...form.webhook.headers }
    }
    if (form.secrets.secret.trim()) payload.secrets.secret = form.secrets.secret.trim()
    if (form.secrets.bearer_token.trim()) payload.secrets.bearer_token = form.secrets.bearer_token.trim()
  } else if (form.type === 'telegram') {
    payload.config = {
      chat_id: form.telegram.chat_id,
      api_base_url: form.telegram.api_base_url || 'https://api.telegram.org'
    }
    if (form.secrets.bot_token.trim()) payload.secrets.bot_token = form.secrets.bot_token.trim()
  } else if (form.type === 'smtp') {
    payload.config = {
      host: form.smtp.host,
      port: Number(form.smtp.port) || 587,
      username: form.smtp.username,
      from: form.smtp.from,
      to: form.smtp.to
        .split(',')
        .map((item) => item.trim())
        .filter(Boolean),
      use_tls: form.smtp.use_tls,
      starttls: form.smtp.starttls
    }
    if (form.secrets.password.trim()) payload.secrets.password = form.secrets.password.trim()
  } else if (form.type === 'bark') {
    payload.config = {
      server_url: form.bark.server_url || 'https://api.day.app',
      group: form.bark.group || 'NRE',
      sound: form.bark.sound
    }
    if (form.secrets.device_key.trim()) payload.secrets.device_key = form.secrets.device_key.trim()
  }
  if (!Object.keys(payload.secrets).length) {
    delete payload.secrets
  }
  return payload
}

function handleDrawerSave() {
  if (saving.value) return
  if (formRef.value && typeof formRef.value.reportValidity === 'function' && !formRef.value.reportValidity()) {
    return
  }
  submitForm()
}

async function submitForm() {
  if (saving.value) return
  saving.value = true
  formError.value = ''
  try {
    const payload = buildPayload()
    if (editingChannel.value) {
      await updateAlertChannel(editingChannel.value.id, payload)
      feedbackBanner.value = { ok: true, message: t('settings.alerts.feedbackUpdated', { name: payload.name }) }
    } else {
      await createAlertChannel(payload)
      feedbackBanner.value = { ok: true, message: t('settings.alerts.feedbackCreated', { name: payload.name }) }
    }
    showDrawer.value = false
    await loadChannels()
  } catch (err) {
    formError.value = err?.message || t('settings.alerts.feedbackSaveFailed')
  } finally {
    saving.value = false
  }
}

function buildSafeTogglePayload(channel, nextEnabled) {
  const rawConfig = channel?.config && typeof channel.config === 'object'
    ? JSON.parse(JSON.stringify(channel.config))
    : {}
  return {
    name: channel.name,
    type: channel.type,
    enabled: nextEnabled,
    cooldown_seconds: Number(channel.cooldown_seconds) || 0,
    events: Array.isArray(channel.events) ? [...channel.events] : [],
    config: rawConfig
  }
}

async function handleToggleEnabled(channel) {
  if (!channel?.id || togglingChannelIds.value.has(channel.id)) return
  const previousEnabled = Boolean(channel.enabled)
  const nextEnabled = !previousEnabled
  const nextSet = new Set(togglingChannelIds.value)
  nextSet.add(channel.id)
  togglingChannelIds.value = nextSet

  channel.enabled = nextEnabled
  feedbackBanner.value = null
  try {
    const payload = buildSafeTogglePayload(channel, nextEnabled)
    const updated = await updateAlertChannel(channel.id, payload)
    if (updated && typeof updated === 'object') {
      const idx = channels.value.findIndex((item) => item.id === channel.id)
      if (idx >= 0) {
        channels.value[idx] = { ...channels.value[idx], ...updated }
      }
    }
    feedbackBanner.value = {
      ok: true,
      message: nextEnabled
        ? t('settings.alerts.feedbackEnabled', { name: channel.name })
        : t('settings.alerts.feedbackDisabled', { name: channel.name })
    }
  } catch (err) {
    channel.enabled = previousEnabled
    feedbackBanner.value = {
      ok: false,
      message: err?.message || t('settings.alerts.feedbackToggleFailed')
    }
  } finally {
    const cleaned = new Set(togglingChannelIds.value)
    cleaned.delete(channel.id)
    togglingChannelIds.value = cleaned
  }
}

async function handleTest(channel) {
  testingChannelId.value = channel.id
  feedbackBanner.value = null
  try {
    const delivery = await testAlertChannel(channel.id)
    if (delivery?.status === 'sent') {
      feedbackBanner.value = { ok: true, message: t('settings.alerts.feedbackTestSent', { name: channel.name }) }
    } else {
      feedbackBanner.value = {
        ok: false,
        message: t('settings.alerts.feedbackTestFailed', {
          name: channel.name,
          error: delivery?.error_message || t('settings.alerts.feedbackTestCheckConfig')
        })
      }
    }
    await loadDeliveries()
  } catch (err) {
    feedbackBanner.value = { ok: false, message: err?.message || t('settings.alerts.feedbackTestError') }
  } finally {
    testingChannelId.value = ''
  }
}

function confirmDelete(channel) {
  deletingChannel.value = channel
  deleteError.value = ''
}

function cancelDelete() {
  deletingChannel.value = null
  deleteError.value = ''
}

async function executeDelete() {
  if (!deletingChannel.value) return
  deleting.value = true
  deleteError.value = ''
  try {
    const name = deletingChannel.value.name
    const deletedId = deletingChannel.value.id
    await deleteAlertChannel(deletedId)
    deletingChannel.value = null
    const filterCleared = deliveryChannelFilter.value === deletedId
    if (filterCleared) {
      deliveryChannelFilter.value = ''
    }
    feedbackBanner.value = { ok: true, message: t('settings.alerts.feedbackDeleted', { name }) }
    if (filterCleared) {
      await Promise.all([loadChannels(), loadDeliveries()])
    } else {
      await loadChannels()
    }
  } catch (err) {
    deleteError.value = err?.message || t('settings.alerts.feedbackDeleteFailed')
  } finally {
    deleting.value = false
  }
}

function selectStatusFilter(value) {
  if (deliveryStatusFilter.value === value) return
  deliveryStatusFilter.value = value
  loadDeliveries()
}

function resetDeliveryFilters() {
  deliveryStatusFilter.value = ''
  deliveryChannelFilter.value = ''
  deliveryEventFilter.value = ''
  deliveryServiceFilter.value = ''
  loadDeliveries()
}

function openClearConfirm() {
  clearDeliveriesError.value = ''
  showClearConfirm.value = true
}

function cancelClearDeliveries() {
  clearDeliveriesError.value = ''
  showClearConfirm.value = false
}

async function executeClearDeliveries() {
  clearingDeliveries.value = true
  clearDeliveriesError.value = ''
  try {
    const result = await clearAlertDeliveries()
    showClearConfirm.value = false
    inspectingDelivery.value = null
    deliveries.value = []
    overviewSentCount.value = 0
    overviewFailedCount.value = 0
    feedbackBanner.value = {
      ok: true,
      message: t('settings.alerts.clearHistorySuccess', { deleted: result?.deleted ?? 0 })
    }
    await loadDeliveries()
  } catch (err) {
    clearDeliveriesError.value = err?.message || t('settings.alerts.clearHistoryFailed')
  } finally {
    clearingDeliveries.value = false
  }
}

function openDeliveryDetail(item) {
  copiedKind.value = ''
  inspectingDelivery.value = item
}

function closeDeliveryDetail() {
  inspectingDelivery.value = null
  copiedKind.value = ''
}

function handleDetailDrawerUpdate(open) {
  if (!open) closeDeliveryDetail()
}

async function copyText(text, kind) {
  const value = String(text ?? '')
  if (!value) return
  try {
    if (navigator.clipboard && typeof navigator.clipboard.writeText === 'function') {
      await navigator.clipboard.writeText(value)
    } else {
      const textarea = document.createElement('textarea')
      textarea.value = value
      textarea.style.position = 'fixed'
      textarea.style.opacity = '0'
      document.body.appendChild(textarea)
      textarea.select()
      document.execCommand('copy')
      document.body.removeChild(textarea)
    }
    copiedKind.value = kind
    if (copiedResetTimer) clearTimeout(copiedResetTimer)
    copiedResetTimer = setTimeout(() => {
      copiedKind.value = ''
      copiedResetTimer = null
    }, 1800)
  } catch {
    feedbackBanner.value = { ok: false, message: t('settings.alerts.copyFailed') }
  }
}

function copyDeliveryDetails(item) {
  const detailPayload = {
    id: item.id,
    status: item.status,
    event_type: item.event_type,
    channel_id: item.channel_id,
    channel_name: item.channel_name,
    channel_type: item.channel_type,
    title: item.title || '',
    summary: item.summary || '',
    attempts: item.attempts,
    created_at: item.created_at,
    ...(item.affected_services?.length ? { affected_services: item.affected_services } : {}),
    ...(item.error_message ? { error_message: item.error_message } : {})
  }
  return copyText(JSON.stringify(detailPayload, null, 2), 'detail')
}

async function loadChannels() {
  loadingChannels.value = true
  channelsError.value = ''
  try {
    channels.value = await fetchAlertChannels()
  } catch (err) {
    channelsError.value = err?.message || t('settings.alerts.errorLoadChannels')
  } finally {
    loadingChannels.value = false
  }
}

async function loadDeliveries() {
  loadingDeliveries.value = true
  deliveriesError.value = ''
  try {
    const query = {
      status: deliveryStatusFilter.value,
      channel_id: deliveryChannelFilter.value,
      event_type: deliveryEventFilter.value,
      limit: 50
    }
    const list = await fetchAlertDeliveries(query)
    recordKnownServiceNames(list)
    deliveries.value = list
    if (!deliveryStatusFilter.value && !deliveryChannelFilter.value && !deliveryEventFilter.value) {
      overviewSentCount.value = list.filter((item) => item.status === 'sent').length
      overviewFailedCount.value = list.filter((item) => item.status !== 'sent').length
    }
  } catch (err) {
    deliveriesError.value = err?.message || t('settings.alerts.errorLoadDeliveries')
  } finally {
    loadingDeliveries.value = false
  }
}

async function loadAll() {
  await Promise.all([loadChannels(), loadDeliveries()])
}

onMounted(() => {
  loadAll()
})

onUnmounted(() => {
  if (copiedResetTimer) {
    clearTimeout(copiedResetTimer)
    copiedResetTimer = null
  }
})
</script>

<style scoped>
.settings-alerts {
  display: flex;
  flex-direction: column;
  gap: var(--space-5);
  min-width: 0;
}

/* Header */
.alerts-hero {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-4);
  flex-wrap: wrap;
}

.settings-alerts--standalone .alerts-hero {
  padding-bottom: var(--space-4);
  border-bottom: 1px solid var(--color-border-subtle);
}

.alerts-hero__text {
  min-width: 0;
  flex: 1 1 16rem;
}

.alerts-hero__title {
  margin: 0 0 var(--space-1);
  font-size: var(--text-2xl);
  font-weight: var(--font-bold);
  color: var(--color-text-primary);
  letter-spacing: -0.03em;
  line-height: 1.25;
}

.alerts-hero__title--embedded {
  font-size: var(--text-xl);
  letter-spacing: -0.02em;
}

.alerts-hero__desc {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
  line-height: 1.5;
}

.alerts-hero__actions {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-shrink: 0;
}

/* Stats Overview Strip */
.alerts-stats-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-3);
}

.alerts-stat-card {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  padding: var(--space-3-5, 0.875rem) var(--space-4);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-xs);
  min-width: 0;
}

.alerts-stat-card__label {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  font-weight: var(--font-medium);
}

.alerts-stat-card__value {
  font-size: var(--text-2xl);
  font-weight: var(--font-bold);
  color: var(--color-text-primary);
  letter-spacing: -0.02em;
  line-height: 1.15;
  font-variant-numeric: tabular-nums;
}

.alerts-stat-card__value--success {
  color: var(--color-success);
}

.alerts-stat-card__value--danger {
  color: var(--color-danger);
}

/* Feedback Banner */
.alerts-banner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-3) var(--space-4);
  border-radius: var(--radius-lg);
  font-size: var(--text-sm);
  border: 1px solid transparent;
}

.alerts-banner--ok {
  background: var(--color-success-50);
  border-color: color-mix(in srgb, var(--color-success) 28%, transparent);
  color: var(--color-text-primary);
}

.alerts-banner--err {
  background: var(--color-danger-50);
  border-color: color-mix(in srgb, var(--color-danger) 28%, transparent);
  color: var(--color-danger);
}

.alerts-banner__close {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  padding: 0;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: inherit;
  cursor: pointer;
  flex-shrink: 0;
}

.alerts-banner__close:hover {
  background: color-mix(in srgb, currentColor 12%, transparent);
}

/* Section Card (self-contained fallback if design-language.css is not loaded) */
.alerts-panel {
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-xs);
  overflow: hidden;
}

.alerts-panel__heading {
  min-width: 0;
  flex: 1 1 14rem;
}

/* Empty state */
.alerts-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  text-align: center;
  padding: var(--space-8) var(--space-4);
  background: var(--color-bg-subtle);
  border: 1px dashed var(--color-border-default);
  border-radius: var(--radius-xl);
}

.alerts-empty__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 52px;
  height: 52px;
  margin-bottom: var(--space-3);
  border-radius: var(--radius-full);
  background: var(--color-primary-50);
  color: var(--color-primary);
}

.alerts-empty__title {
  margin: 0 0 var(--space-1);
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.alerts-empty__desc {
  margin: 0 0 var(--space-4);
  max-width: 30rem;
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
}

/* Channel Cards Grid */
.alerts-channel-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 330px), 1fr));
  gap: var(--space-3-5, 0.875rem);
}

.alert-channel-card {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  padding: var(--space-4);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-xl);
  background: var(--color-bg-subtle);
  min-width: 0;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default),
    opacity var(--duration-fast) var(--ease-default);
}

.alert-channel-card:hover {
  border-color: var(--color-border-default);
  box-shadow: var(--shadow-xs);
}

.alert-channel-card--disabled {
  opacity: 0.72;
}

.alert-channel-card__top {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
}

.alert-channel-card__brand {
  display: flex;
  align-items: flex-start;
  gap: var(--space-3);
  min-width: 0;
  flex: 1;
}

.alert-type-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 38px;
  height: 38px;
  border-radius: var(--radius-lg);
  flex-shrink: 0;
  border: 1px solid transparent;
}

.alert-type-icon--webhook {
  background: var(--color-primary-50);
  color: var(--color-primary);
  border-color: color-mix(in srgb, var(--color-primary) 20%, transparent);
}

.alert-type-icon--telegram {
  background: color-mix(in srgb, var(--color-chart-2, #0ea5e9) 14%, transparent);
  color: var(--color-chart-2, #0284c7);
  border-color: color-mix(in srgb, var(--color-chart-2, #0ea5e9) 24%, transparent);
}

.alert-type-icon--smtp {
  background: var(--color-warning-50);
  color: var(--color-warning);
  border-color: color-mix(in srgb, var(--color-warning) 24%, transparent);
}

.alert-type-icon--bark {
  background: var(--color-success-50);
  color: var(--color-success);
  border-color: color-mix(in srgb, var(--color-success) 22%, transparent);
}

.alert-channel-card__identity {
  min-width: 0;
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: var(--space-1-5);
}

.alert-channel-card__title-row {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-wrap: wrap;
}

.alert-channel-card__name {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  line-height: 1.3;
  word-break: break-word;
}

.alert-channel-card__badges {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  flex-wrap: wrap;
}

.alert-type-pill {
  display: inline-flex;
  align-items: center;
  padding: 0.1rem 0.45rem;
  border-radius: var(--radius-xs);
  font-size: var(--text-2xs);
  font-weight: var(--font-semibold);
  letter-spacing: 0.01em;
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
}

.alert-type-pill--webhook {
  color: var(--color-primary);
  border-color: color-mix(in srgb, var(--color-primary) 24%, transparent);
  background: var(--color-primary-50);
}

.alert-type-pill--telegram {
  color: var(--color-chart-2, #0284c7);
  border-color: color-mix(in srgb, var(--color-chart-2, #0ea5e9) 24%, transparent);
  background: color-mix(in srgb, var(--color-chart-2, #0ea5e9) 12%, transparent);
}

.alert-type-pill--smtp {
  color: var(--color-warning);
  border-color: color-mix(in srgb, var(--color-warning) 24%, transparent);
  background: var(--color-warning-50);
}

.alert-type-pill--bark {
  color: var(--color-success);
  border-color: color-mix(in srgb, var(--color-success) 22%, transparent);
  background: var(--color-success-50);
}

/* Inline Switch */
.alert-switch {
  position: relative;
  display: inline-flex;
  align-items: center;
  width: 40px;
  height: 22px;
  padding: 2px;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-full);
  background: var(--color-bg-canvas);
  cursor: pointer;
  flex-shrink: 0;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default);
}

.alert-switch--on {
  background: var(--color-primary);
  border-color: var(--color-primary);
}

.alert-switch:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.alert-switch:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.alert-switch__thumb {
  width: 16px;
  height: 16px;
  border-radius: 50%;
  background: var(--color-bg-surface-raised, #fff);
  box-shadow: var(--shadow-xs);
  transform: translateX(0);
  transition: transform var(--duration-fast) var(--ease-default);
}

.alert-switch--on .alert-switch__thumb {
  transform: translateX(18px);
}

.alert-channel-card__meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  flex-wrap: wrap;
  padding: var(--space-2) var(--space-2-5);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
  font-size: var(--text-xs);
}

.alert-channel-card__target {
  min-width: 0;
  flex: 1 1 10rem;
  font-family: var(--font-mono);
  color: var(--color-text-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.alert-channel-card__cooldown {
  color: var(--color-text-tertiary);
  white-space: nowrap;
  flex-shrink: 0;
}

.alert-channel-card__events {
  display: flex;
  gap: var(--space-1-5);
  flex-wrap: wrap;
}

.alert-event-chip {
  font-size: var(--text-2xs);
  padding: 0.15rem 0.5rem;
  border-radius: var(--radius-full);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
  color: var(--color-text-secondary);
}

.alert-event-chip--all {
  background: var(--color-primary-50);
  border-color: color-mix(in srgb, var(--color-primary) 20%, transparent);
  color: var(--color-primary);
  font-weight: var(--font-medium);
}

.alert-channel-card__footer {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: var(--space-2);
  flex-wrap: wrap;
  margin-top: auto;
  padding-top: var(--space-2-5);
  border-top: 1px solid var(--color-border-subtle);
}

/* Delivery History Controls */
.alerts-history-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
  flex-wrap: wrap;
}

.alerts-history-actions {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-wrap: wrap;
}

.alerts-filter-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  flex-wrap: wrap;
  padding: var(--space-3) var(--space-5);
  background: var(--color-bg-subtle);
  border-bottom: 1px solid var(--color-border-subtle);
}

.alerts-status-pills {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  flex-wrap: wrap;
}

.alerts-pill {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-height: 30px;
  padding: 0 var(--space-3);
  border-radius: var(--radius-full);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font-family: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.alerts-pill:hover {
  border-color: var(--color-primary);
  color: var(--color-text-primary);
}

.alerts-pill:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.alerts-pill--active {
  background: var(--color-primary-50);
  border-color: var(--color-primary);
  color: var(--color-primary);
  font-weight: var(--font-semibold);
}

.alerts-filter-selects {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-wrap: wrap;
  min-width: 0;
}

.alerts-filter-select {
  min-width: 10.5rem;
}

.alerts-history-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--space-3);
  padding: var(--space-6) var(--space-4);
  text-align: center;
}

.alerts-muted {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
}

.alerts-error-inline {
  font-size: var(--text-sm);
  color: var(--color-danger);
}

/* Delivery List */
.alerts-delivery-list {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.alert-delivery-row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-3) var(--space-3-5, 0.875rem);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  cursor: pointer;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default);
}

.alert-delivery-row:hover,
.alert-delivery-row:focus-visible {
  outline: none;
  border-color: var(--color-primary);
  background: var(--color-bg-hover);
}

.alert-delivery-row--failed {
  border-left: 3px solid var(--color-danger);
}

.alert-delivery-row__main {
  flex: 1 1 14rem;
  min-width: 0;
}

.alert-delivery-row__head {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-wrap: wrap;
}

.alert-delivery-row__title {
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  word-break: break-word;
}

.alert-delivery-row__channel {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.alert-delivery-row__summary {
  margin: var(--space-1) 0 0;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.alert-delivery-row__error {
  margin: var(--space-1) 0 0;
  font-size: var(--text-xs);
  color: var(--color-danger);
  font-family: var(--font-mono);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  word-break: break-word;
}

.alert-delivery-row__services {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1-5);
  margin-top: var(--space-2);
}

.alert-delivery-row__services-label {
  font-size: var(--text-2xs);
  color: var(--color-text-tertiary);
  font-weight: var(--font-medium);
}

.alert-service-chip {
  display: inline-flex;
  align-items: center;
  gap: 0.3rem;
  padding: 0.125rem 0.45rem;
  border-radius: var(--radius-sm);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font-size: var(--text-2xs);
  font-weight: var(--font-medium);
  text-decoration: none;
  max-width: 100%;
  transition: border-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.alert-service-chip:hover {
  border-color: var(--color-primary);
  color: var(--color-primary);
}

.alert-service-chip__kind {
  display: inline-flex;
  align-items: center;
  padding: 0 0.25rem;
  border-radius: var(--radius-xs);
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-size: 0.625rem;
  font-weight: var(--font-semibold);
  text-transform: uppercase;
}

.alert-service-chip__name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.alert-service-chip--more {
  color: var(--color-text-tertiary);
}

.alert-delivery-row__side {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  flex-shrink: 0;
}

.alert-delivery-row__meta {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 0.2rem;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  text-align: right;
}

.alert-delivery-row__event {
  color: var(--color-text-secondary);
  font-weight: var(--font-medium);
}

.alert-delivery-row__chevron {
  color: var(--color-text-muted);
  flex-shrink: 0;
}

/* Channel Form in Drawer */
.alert-form {
  display: flex;
  flex-direction: column;
  gap: var(--space-5);
}

.alert-drawer-section {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}

.alert-drawer-section__title {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  text-transform: uppercase;
  letter-spacing: 0.04em;
  color: var(--color-text-tertiary);
}

.alert-type-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-2-5);
}

.alert-type-card {
  display: flex;
  align-items: flex-start;
  gap: var(--space-3);
  padding: var(--space-3);
  border-radius: var(--radius-xl);
  border: 1.5px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
  text-align: left;
  font-family: inherit;
  cursor: pointer;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.alert-type-card:hover {
  border-color: var(--color-border-strong);
  background: var(--color-bg-hover);
}

.alert-type-card:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.alert-type-card--active {
  border-color: var(--color-primary);
  background: color-mix(in srgb, var(--color-primary) 7%, var(--color-bg-surface));
  box-shadow: 0 0 0 1px color-mix(in srgb, var(--color-primary) 30%, transparent);
}

.alert-type-card__content {
  display: flex;
  flex-direction: column;
  gap: 0.2rem;
  min-width: 0;
}

.alert-type-card__name {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.alert-type-card__desc {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.4;
}

.alert-type-locked {
  display: flex;
  align-items: flex-start;
  gap: var(--space-3);
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
}

.alert-type-locked__text strong {
  display: block;
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  margin-bottom: 0.2rem;
}

.alert-type-locked__text p {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.45;
}

.alert-form__grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(13rem, 1fr));
  gap: var(--space-3);
}

.alert-form__section {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}

.alert-form__flags {
  display: flex;
  gap: var(--space-4);
  flex-wrap: wrap;
}

.alert-field {
  display: flex;
  flex-direction: column;
  gap: var(--space-1-5);
  min-width: 0;
}

.alert-field--compact {
  max-width: 14rem;
}

.alert-field__label {
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
}

.alert-field__switch-row {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  min-height: 38px;
  padding: 0 var(--space-3);
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  font-size: var(--text-sm);
  color: var(--color-text-primary);
}

.alert-checkbox-input {
  width: 15px;
  height: 15px;
  accent-color: var(--color-primary);
}

.alert-input {
  width: 100%;
  min-height: 38px;
  padding: 0.45rem 0.7rem;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font-family: inherit;
  font-size: var(--text-sm);
  box-sizing: border-box;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.alert-input:focus {
  outline: none;
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.alert-field--checkbox {
  flex-direction: row;
  align-items: center;
  gap: var(--space-2);
  font-size: var(--text-sm);
  color: var(--color-text-primary);
}

.alert-cooldown-block {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.alert-cooldown-presets {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  flex-wrap: wrap;
}

.alert-inline-hint {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

/* Grouped Event Subscriptions */
.alert-all-events-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-3) var(--space-3-5, 0.875rem);
  border-radius: var(--radius-lg);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
}

.alert-all-events-card__text {
  display: flex;
  flex-direction: column;
  gap: 0.15rem;
  min-width: 0;
}

.alert-all-events-card__text strong {
  font-size: var(--text-sm);
  color: var(--color-text-primary);
}

.alert-all-events-card__text span {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.alert-event-groups {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}

.alert-event-group {
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  overflow: hidden;
}

.alert-event-group__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: var(--space-2-5) var(--space-3);
  border-bottom: 1px solid var(--color-border-subtle);
  background: var(--color-bg-surface);
}

.alert-event-group__title-wrap {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
}

.alert-event-group__title {
  font-size: var(--text-sm);
  color: var(--color-text-primary);
}

.alert-event-group__count {
  font-size: var(--text-2xs);
  padding: 0.1rem 0.45rem;
  border-radius: var(--radius-full);
  background: var(--color-bg-subtle);
  color: var(--color-text-tertiary);
  font-variant-numeric: tabular-nums;
}

.alert-event-group__toggle {
  padding: var(--space-1) var(--space-2);
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-primary);
  font-family: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
}

.alert-event-group__toggle:hover {
  background: var(--color-primary-50);
}

.alert-event-group__items {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(13rem, 1fr));
  gap: var(--space-2);
  padding: var(--space-3);
}

.alert-event-option {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2);
  padding: var(--space-2-5);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  cursor: pointer;
}

.alert-event-option input {
  margin-top: 2px;
  accent-color: var(--color-primary);
}

.alert-event-option__text {
  display: flex;
  flex-direction: column;
  gap: 0.15rem;
  min-width: 0;
}

.alert-event-option__name {
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-primary);
}

.alert-event-option__desc {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.35;
}

/* Delivery Detail Drawer */
.delivery-detail {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.delivery-detail__status-row {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-wrap: wrap;
}

.delivery-detail__grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
  margin: 0;
  padding: var(--space-3-5, 0.875rem);
  border-radius: var(--radius-lg);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
}

.delivery-detail__item {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  min-width: 0;
}

.delivery-detail__item dt {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.delivery-detail__item dd {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-primary);
  display: flex;
  flex-direction: column;
  gap: 0.15rem;
  word-break: break-word;
}

.delivery-detail__code {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.delivery-detail__block {
  display: flex;
  flex-direction: column;
  gap: var(--space-1-5);
}

.delivery-detail__block-label {
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-tertiary);
}

.delivery-detail__block-text {
  margin: 0;
  padding: var(--space-3);
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  line-height: 1.5;
  word-break: break-word;
}

.delivery-detail__services {
  display: flex;
  flex-direction: column;
  gap: var(--space-1-5);
}

.delivery-detail__service-card {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-2) var(--space-3);
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  color: var(--color-text-primary);
  text-decoration: none;
  font-size: var(--text-xs);
  transition: border-color var(--duration-fast) var(--ease-default), background var(--duration-fast) var(--ease-default);
}

.delivery-detail__service-card:hover {
  border-color: var(--color-primary);
  background: var(--color-bg-surface);
}

.delivery-detail__service-name {
  flex: 1;
  min-width: 0;
  font-weight: var(--font-semibold);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.delivery-detail__service-node {
  font-family: var(--font-mono);
  color: var(--color-text-tertiary);
  font-size: var(--text-2xs);
}

.delivery-detail__service-arrow {
  color: var(--color-text-muted);
}

.delivery-detail__muted {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.delivery-detail__troubleshoot-steps {
  margin: var(--space-1-5) 0 0;
  padding-left: 1.15rem;
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  font-size: var(--text-xs);
}

.delivery-detail__error-box {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  border: 1px solid color-mix(in srgb, var(--color-danger) 28%, transparent);
  background: var(--color-danger-50);
}

.delivery-detail__error-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  flex-wrap: wrap;
}

.delivery-detail__error-label {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-danger);
}

.delivery-detail__error-pre {
  margin: 0;
  padding: var(--space-2-5);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  border: 1px solid color-mix(in srgb, var(--color-danger) 18%, transparent);
  color: var(--color-danger);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  line-height: 1.55;
  white-space: pre-wrap;
  word-break: break-word;
  overflow-x: auto;
}

/* Responsive */
@media (max-width: 767px) {
  .alerts-stats-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .alerts-filter-bar {
    padding: var(--space-3) var(--space-4);
  }

  .alerts-filter-selects {
    width: 100%;
  }

  .alerts-filter-select {
    flex: 1 1 8rem;
    min-width: 0;
  }

  .alert-delivery-row {
    flex-direction: column;
  }

  .alert-delivery-row__side {
    width: 100%;
    justify-content: space-between;
  }

  .alert-delivery-row__meta {
    flex-direction: row;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-2);
    text-align: left;
  }

  .alert-type-grid,
  .delivery-detail__grid {
    grid-template-columns: 1fr;
  }
}
</style>
