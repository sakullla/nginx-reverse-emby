<template>
  <BaseDrawer
    :model-value="modelValue"
    :title="drawerTitle"
    :subtitle="drawerSubtitle"
    size="lg"
    :close-on-click-modal="false"
    :prevent-close="saving || testingDraft"
    data-testid="alert-channel-drawer"
    @update:model-value="handleOpenUpdate"
  >
    <form ref="formRef" class="alert-form" @submit.prevent="submitForm">
      <BaseCallout v-if="formError" tone="danger" compact live data-testid="alert-form-error">
        {{ formError }}
      </BaseCallout>

      <!-- Step 1: Channel Type -->
      <section class="alert-drawer-section">
        <h4 class="alert-drawer-section__title">{{ t('settings.alerts.channelTypeLabel') }}</h4>

        <div
          v-if="!editingChannel"
          class="alert-type-grid"
          role="radiogroup"
          :aria-label="t('settings.alerts.channelTypeLabel')"
        >
          <button
            v-for="ct in channelTypes"
            :key="ct.id"
            type="button"
            role="radio"
            class="alert-type-card"
            :class="{ 'alert-type-card--active': form.type === ct.id }"
            :aria-checked="form.type === ct.id ? 'true' : 'false'"
            data-testid="channel-type-card"
            :data-channel-type="ct.id"
            @click="selectChannelType(ct.id)"
          >
            <span class="alert-type-card__icon" aria-hidden="true">
              <AlertChannelIcon :type="ct.id" />
            </span>
            <span class="alert-type-card__content">
              <strong class="alert-type-card__name">{{ channelTypeLabel(ct.id, t) }}</strong>
              <span class="alert-type-card__desc">{{ t(`settings.alerts.typeDescriptions.${ct.id}`) }}</span>
            </span>
          </button>
        </div>

        <div v-else class="alert-type-locked" data-testid="channel-type-locked">
          <span class="alert-type-card__icon" aria-hidden="true">
            <AlertChannelIcon :type="form.type" />
          </span>
          <div class="alert-type-locked__text">
            <strong>{{ channelTypeLabel(form.type, t) }}</strong>
            <p>{{ t('settings.alerts.typeLockedHint') }}</p>
          </div>
        </div>
      </section>

      <!-- Step 2: Basic Settings -->
      <section class="alert-drawer-section">
        <h4 class="alert-drawer-section__title">{{ t('settings.alerts.channelSectionBasic') }}</h4>

        <div class="alert-form__grid">
          <BaseField :label="t('settings.alerts.channelNameLabel')" required>
            <BaseInput
              v-model="form.name"
              required
              :placeholder="t('settings.alerts.channelNamePlaceholder')"
              data-testid="channel-name-input"
            />
          </BaseField>

          <BaseField :label="t('settings.alerts.enableChannelLabel')">
            <div class="alert-switch-box">
              <BaseSwitch
                v-model="form.enabled"
                :label="form.enabled ? t('common.enabled') : t('common.disabled')"
                data-testid="channel-enabled-switch"
              />
            </div>
          </BaseField>
        </div>

        <BaseField :label="t('settings.alerts.cooldownPresetsLabel')">
          <div class="alert-cooldown-presets" role="group" :aria-label="t('settings.alerts.cooldownPresetsLabel')">
            <button
              v-for="preset in cooldownPresets"
              :key="preset.value"
              type="button"
              class="alert-pill-btn"
              :class="{ 'alert-pill-btn--active': !form.customCooldownMode && Number(form.cooldown_seconds) === preset.value }"
              data-testid="cooldown-preset-btn"
              :data-cooldown="preset.value"
              @click="selectCooldownPreset(preset.value)"
            >
              {{ preset.label }}
            </button>
            <button
              type="button"
              class="alert-pill-btn"
              :class="{ 'alert-pill-btn--active': form.customCooldownMode }"
              data-testid="cooldown-custom-btn"
              @click="form.customCooldownMode = true"
            >
              {{ t('settings.alerts.cooldownCustom') }}
            </button>
          </div>
        </BaseField>

        <BaseField
          v-if="form.customCooldownMode"
          :label="t('settings.alerts.cooldownSecondsLabel')"
          class="alert-field-narrow"
        >
          <BaseInput
            v-model="form.cooldown_seconds"
            input-type="number"
            data-testid="cooldown-custom-input"
          />
        </BaseField>
      </section>

      <!-- Step 3: Channel-specific Parameters -->
      <section class="alert-drawer-section">
        <h4 class="alert-drawer-section__title">{{ t('settings.alerts.channelSectionConfig') }}</h4>

        <!-- Webhook -->
        <div v-if="form.type === 'webhook'" class="alert-form__stack">
          <BaseField :label="t('settings.alerts.webhookPresetLabel')">
            <div class="webhook-preset-grid" role="radiogroup" :aria-label="t('settings.alerts.webhookPresetLabel')">
              <button
                v-for="presetId in webhookPresets"
                :key="presetId"
                type="button"
                role="radio"
                class="webhook-preset-card"
                :class="{ 'webhook-preset-card--active': form.webhook.preset === presetId }"
                :aria-checked="form.webhook.preset === presetId ? 'true' : 'false'"
                data-testid="webhook-preset-card"
                :data-preset="presetId"
                @click="selectWebhookPreset(presetId)"
              >
                <span class="webhook-preset-card__head">
                  <AlertChannelIcon :preset="presetId" class="webhook-preset-card__icon" />
                  <span class="webhook-preset-card__name">{{ t(`settings.alerts.webhookPresets.${presetId}.name`) }}</span>
                </span>
                <span class="webhook-preset-card__desc">{{ t(`settings.alerts.webhookPresets.${presetId}.desc`) }}</span>
              </button>
            </div>
          </BaseField>

          <BaseCallout
            tone="info"
            compact
            :title="t('settings.alerts.webhookPresetHintTitle')"
            data-testid="webhook-preset-hint"
          >
            {{ t(`settings.alerts.webhookPresets.${form.webhook.preset}.hint`) }}
          </BaseCallout>

          <div class="alert-form__url-row">
            <BaseField :label="t('settings.alerts.webhookUrlLabel')" required class="alert-form__url-field">
              <BaseInput
                v-model="form.webhook.url"
                input-type="url"
                required
                mono
                :placeholder="presetMeta(form.webhook.preset).urlPlaceholder"
                data-testid="webhook-url-input"
              />
            </BaseField>

            <BaseField :label="t('settings.alerts.webhookMethodLabel')" class="alert-form__method-field">
              <BaseSelect
                v-model="form.webhook.method"
                :options="webhookMethodOptions"
                data-testid="webhook-method-select"
              />
            </BaseField>
          </div>

          <div class="alert-form__grid">
            <BaseField
              :label="t(`settings.alerts.webhookPresets.${form.webhook.preset}.secretLabel`)"
              :description="isSecretMarkedForClear('secret') ? t('settings.alerts.secretWillBeClearedHint') : ''"
            >
              <template #label-extra>
                <div v-if="hasStoredSecret('secret')" class="alert-secret-controls">
                  <BaseBadge :tone="isSecretMarkedForClear('secret') ? 'warning' : 'primary'" size="sm">
                    {{ isSecretMarkedForClear('secret') ? t('settings.alerts.secretClearMarked') : t('settings.alerts.secretStoredInVault') }}
                  </BaseBadge>
                  <button
                    type="button"
                    class="alert-secret-clear-link"
                    data-testid="alert-clear-secret-btn"
                    data-secret-field="secret"
                    @click="toggleClearSecret('secret')"
                  >
                    {{ isSecretMarkedForClear('secret') ? t('settings.alerts.secretUndoClearBtn') : t('settings.alerts.secretClearBtn') }}
                  </button>
                </div>
              </template>
              <BaseInput
                :model-value="form.secrets.secret"
                input-type="password"
                autocomplete="new-password"
                :placeholder="secretPlaceholder('secret', t('settings.alerts.hmacPlaceholderEmpty'))"
                data-testid="webhook-secret-input"
                @update:model-value="updateSecretField('secret', $event)"
              />
            </BaseField>

            <BaseField
              :label="t('settings.alerts.bearerTokenLabel')"
              :description="isSecretMarkedForClear('bearer_token') ? t('settings.alerts.secretWillBeClearedHint') : ''"
            >
              <template #label-extra>
                <div v-if="hasStoredSecret('bearer_token')" class="alert-secret-controls">
                  <BaseBadge :tone="isSecretMarkedForClear('bearer_token') ? 'warning' : 'primary'" size="sm">
                    {{ isSecretMarkedForClear('bearer_token') ? t('settings.alerts.secretClearMarked') : t('settings.alerts.secretStoredInVault') }}
                  </BaseBadge>
                  <button
                    type="button"
                    class="alert-secret-clear-link"
                    data-testid="alert-clear-secret-btn"
                    data-secret-field="bearer_token"
                    @click="toggleClearSecret('bearer_token')"
                  >
                    {{ isSecretMarkedForClear('bearer_token') ? t('settings.alerts.secretUndoClearBtn') : t('settings.alerts.secretClearBtn') }}
                  </button>
                </div>
              </template>
              <BaseInput
                :model-value="form.secrets.bearer_token"
                input-type="password"
                autocomplete="new-password"
                :placeholder="secretPlaceholder('bearer_token', t('settings.alerts.bearerPlaceholderEmpty'))"
                data-testid="webhook-bearer-input"
                @update:model-value="updateSecretField('bearer_token', $event)"
              />
            </BaseField>
          </div>

          <!-- Custom HTTP Headers Key-Value Editor -->
          <div class="webhook-headers" data-testid="webhook-headers-editor">
            <div class="webhook-headers__head">
              <span class="webhook-headers__label">{{ t('settings.alerts.webhookHeadersLabel') }}</span>
              <BaseButton
                variant="secondary"
                size="sm"
                data-testid="webhook-header-add-btn"
                @click="addWebhookHeader"
              >
                <span class="i-ph-plus" aria-hidden="true"></span>
                <span>{{ t('settings.alerts.webhookHeadersAdd') }}</span>
              </BaseButton>
            </div>

            <p v-if="!form.webhook.headers.length" class="webhook-headers__empty">
              {{ t('settings.alerts.webhookHeadersEmpty') }}
            </p>

            <div v-else class="webhook-headers__list">
              <div
                v-for="(row, idx) in form.webhook.headers"
                :key="row.id"
                class="webhook-headers__row"
                data-testid="webhook-header-row"
              >
                <BaseInput
                  v-model="row.key"
                  size="sm"
                  mono
                  :placeholder="t('settings.alerts.webhookHeaderKeyPlaceholder')"
                  data-testid="webhook-header-key-input"
                />
                <BaseInput
                  v-model="row.value"
                  size="sm"
                  mono
                  :placeholder="t('settings.alerts.webhookHeaderValuePlaceholder')"
                  data-testid="webhook-header-value-input"
                />
                <BaseButton
                  variant="ghost"
                  size="sm"
                  :aria-label="t('settings.alerts.webhookHeaderRemoveAria')"
                  data-testid="webhook-header-remove-btn"
                  @click="removeWebhookHeader(idx)"
                >
                  <span class="i-ph-x" aria-hidden="true"></span>
                </BaseButton>
              </div>
            </div>

            <p v-if="headersValidationError" class="webhook-headers__error" data-testid="webhook-headers-error">
              {{ headersValidationError }}
            </p>
          </div>
        </div>

        <!-- Telegram -->
        <div v-else-if="form.type === 'telegram'" class="alert-form__stack">
          <BaseField :label="t('settings.alerts.telegram.credentialSourceLabel')">
            <div class="alert-tg-source-grid" role="radiogroup" :aria-label="t('settings.alerts.telegram.credentialSourceLabel')">
              <button
                type="button"
                role="radio"
                class="alert-tg-source-card"
                :class="{ 'alert-tg-source-card--active': form.telegram.credential_mode === 'managed' }"
                :aria-checked="form.telegram.credential_mode === 'managed' ? 'true' : 'false'"
                data-testid="telegram-source-managed"
                @click="selectTelegramCredentialMode('managed')"
              >
                <strong class="alert-tg-source-card__title">{{ t('settings.alerts.telegram.sourceManagedTitle') }}</strong>
                <span class="alert-tg-source-card__desc">{{ t('settings.alerts.telegram.sourceManagedDesc') }}</span>
              </button>
              <button
                type="button"
                role="radio"
                class="alert-tg-source-card"
                :class="{ 'alert-tg-source-card--active': form.telegram.credential_mode === 'standalone' }"
                :aria-checked="form.telegram.credential_mode === 'standalone' ? 'true' : 'false'"
                data-testid="telegram-source-standalone"
                @click="selectTelegramCredentialMode('standalone')"
              >
                <strong class="alert-tg-source-card__title">{{ t('settings.alerts.telegram.sourceStandaloneTitle') }}</strong>
                <span class="alert-tg-source-card__desc">{{ t('settings.alerts.telegram.sourceStandaloneDesc') }}</span>
              </button>
            </div>
          </BaseField>

          <template v-if="form.telegram.credential_mode === 'managed'">
            <div class="alert-tg-managed-row">
              <BaseField :label="t('settings.alerts.telegram.managedBotLabel')" required class="alert-tg-managed-row__select">
                <BaseSelect
                  v-model="form.telegram.bot_id"
                  :options="managedBotOptions"
                  :placeholder="t('settings.alerts.telegram.managedBotPlaceholder')"
                  data-testid="telegram-managed-bot-select"
                />
              </BaseField>
              <BaseButton
                variant="secondary"
                size="sm"
                class="alert-tg-managed-row__link"
                :to="hasRouter ? '/settings?tab=telegram' : null"
                :href="!hasRouter ? '/settings?tab=telegram' : ''"
                data-testid="telegram-manage-bots-link"
                @click="handleOpenUpdate(false)"
              >
                <span class="i-ph-paper-plane-tilt" aria-hidden="true"></span>
                <span>{{ t('settings.alerts.telegram.managedBotManageLink') }}</span>
              </BaseButton>
            </div>

            <BaseCallout v-if="!managedBots.length" tone="info" compact data-testid="telegram-no-managed-bots">
              {{ t('settings.alerts.telegram.managedBotEmptyHint') }}
            </BaseCallout>
            <BaseCallout v-else-if="selectedManagedBot && !selectedManagedBot.enabled" tone="warning" compact>
              {{ t('settings.alerts.telegram.managedBotDisabledHint') }}
            </BaseCallout>
          </template>

          <template v-else>
            <div class="alert-form__grid">
              <BaseField
                :label="editingChannel ? t('settings.alerts.botTokenLabelEdit') : t('settings.alerts.botTokenLabelCreate')"
                :required="!editingChannel || !hasStoredSecret('bot_token')"
              >
                <template #label-extra>
                  <BaseBadge v-if="hasStoredSecret('bot_token')" tone="primary" size="sm">
                    {{ t('settings.alerts.secretStoredInVault') }}
                  </BaseBadge>
                </template>
                <BaseInput
                  v-model="form.secrets.bot_token"
                  input-type="password"
                  autocomplete="new-password"
                  :required="!editingChannel || !hasStoredSecret('bot_token')"
                  :placeholder="hasStoredSecret('bot_token') ? t('settings.alerts.vaultPlaceholderKeep') : '123456:ABC-DEF...'"
                  data-testid="telegram-bot-token-input"
                />
              </BaseField>

              <BaseField :label="t('settings.alerts.apiBaseUrlLabel')" optional>
                <BaseInput
                  v-model="form.telegram.api_base_url"
                  input-type="url"
                  mono
                  placeholder="https://api.telegram.org"
                  data-testid="telegram-api-base-input"
                />
              </BaseField>
            </div>
          </template>

          <div class="alert-form__grid">
            <BaseField :label="t('settings.alerts.chatIdLabel')" required>
              <BaseInput
                v-model="form.telegram.chat_id"
                required
                mono
                placeholder="-1001234567890"
                data-testid="telegram-chat-id-input"
              />
            </BaseField>

            <BaseField
              :label="t('settings.alerts.telegram.threadIdLabel')"
              :description="t('settings.alerts.telegram.threadIdHint')"
              :error="telegramThreadIdError"
              optional
            >
              <BaseInput
                v-model="form.telegram.message_thread_id"
                mono
                :placeholder="t('settings.alerts.telegram.threadIdPlaceholder')"
                data-testid="telegram-thread-id-input"
              />
            </BaseField>
          </div>

          <BaseField
            :label="t('settings.alerts.telegram.parseModeLabel')"
            :description="t('settings.alerts.telegram.parseModeHint')"
          >
            <BaseSegmented
              v-model="form.telegram.parse_mode"
              :options="telegramParseModeOptions"
              :aria-label="t('settings.alerts.telegram.parseModeLabel')"
              size="sm"
              data-testid="telegram-parse-mode"
            />
          </BaseField>

          <div class="alert-tg-options">
            <span class="alert-tg-options__title">{{ t('settings.alerts.telegram.optionsTitle') }}</span>
            <BaseSwitch
              v-model="form.telegram.disable_notification"
              size="sm"
              :label="t('settings.alerts.telegram.disableNotificationLabel')"
              :description="t('settings.alerts.telegram.disableNotificationDesc')"
              data-testid="telegram-disable-notification-switch"
            />
            <BaseSwitch
              v-model="form.telegram.mute_low_severity"
              size="sm"
              :disabled="form.telegram.disable_notification"
              :label="t('settings.alerts.telegram.muteLowSeverityLabel')"
              :description="t('settings.alerts.telegram.muteLowSeverityDesc')"
              data-testid="telegram-mute-low-severity-switch"
            />
            <BaseSwitch
              v-model="form.telegram.disable_web_page_preview"
              size="sm"
              :label="t('settings.alerts.telegram.disablePreviewLabel')"
              :description="t('settings.alerts.telegram.disablePreviewDesc')"
              data-testid="telegram-disable-preview-switch"
            />
            <BaseSwitch
              v-model="form.telegram.inline_actions"
              size="sm"
              :disabled="form.telegram.credential_mode !== 'managed'"
              :label="t('settings.alerts.telegram.inlineActionsLabel')"
              :description="form.telegram.credential_mode === 'managed' ? t('settings.alerts.telegram.inlineActionsDesc') : t('settings.alerts.telegram.inlineActionsRequiresManaged')"
              data-testid="telegram-inline-actions-switch"
            />
          </div>
        </div>

        <!-- SMTP -->
        <div v-else-if="form.type === 'smtp'" class="alert-form__stack">
          <div class="alert-form__grid">
            <BaseField :label="t('settings.alerts.smtpHostLabel')" required>
              <BaseInput
                v-model="form.smtp.host"
                required
                mono
                placeholder="smtp.example.com"
                data-testid="smtp-host-input"
              />
            </BaseField>

            <BaseField :label="t('settings.alerts.smtpPortLabel')" required>
              <BaseInput
                v-model="form.smtp.port"
                input-type="number"
                required
                data-testid="smtp-port-input"
              />
            </BaseField>

            <BaseField :label="t('settings.alerts.smtpUserLabel')" optional>
              <BaseInput
                v-model="form.smtp.username"
                placeholder="alerts@example.com"
                data-testid="smtp-user-input"
              />
            </BaseField>

            <BaseField
              :label="t('settings.alerts.smtpPasswordLabel')"
              :description="isSecretMarkedForClear('password') ? t('settings.alerts.secretWillBeClearedHint') : ''"
            >
              <template #label-extra>
                <div v-if="hasStoredSecret('password')" class="alert-secret-controls">
                  <BaseBadge :tone="isSecretMarkedForClear('password') ? 'warning' : 'primary'" size="sm">
                    {{ isSecretMarkedForClear('password') ? t('settings.alerts.secretClearMarked') : t('settings.alerts.secretStoredInVault') }}
                  </BaseBadge>
                  <button
                    type="button"
                    class="alert-secret-clear-link"
                    data-testid="alert-clear-secret-btn"
                    data-secret-field="password"
                    @click="toggleClearSecret('password')"
                  >
                    {{ isSecretMarkedForClear('password') ? t('settings.alerts.secretUndoClearBtn') : t('settings.alerts.secretClearBtn') }}
                  </button>
                </div>
              </template>
              <BaseInput
                :model-value="form.secrets.password"
                input-type="password"
                autocomplete="new-password"
                :placeholder="secretPlaceholder('password', t('settings.alerts.smtpPasswordPlaceholderEmpty'))"
                data-testid="smtp-password-input"
                @update:model-value="updateSecretField('password', $event)"
              />
            </BaseField>

            <BaseField :label="t('settings.alerts.smtpFromLabel')" required>
              <BaseInput
                v-model="form.smtp.from"
                input-type="email"
                required
                placeholder="alerts@example.com"
                data-testid="smtp-from-input"
              />
            </BaseField>

            <BaseField :label="t('settings.alerts.smtpToLabel')" required>
              <BaseInput
                v-model="form.smtp.to"
                required
                placeholder="ops@example.com, admin@example.com"
                data-testid="smtp-to-input"
              />
            </BaseField>
          </div>

          <div class="alert-form__switches">
            <BaseSwitch
              v-model="form.smtp.use_tls"
              size="sm"
              :label="t('settings.alerts.smtpUseTlsLabel')"
              data-testid="smtp-use-tls-switch"
            />
            <BaseSwitch
              v-model="form.smtp.starttls"
              size="sm"
              :label="t('settings.alerts.smtpStartTlsLabel')"
              data-testid="smtp-starttls-switch"
            />
          </div>
        </div>

        <!-- Bark -->
        <div v-else-if="form.type === 'bark'" class="alert-form__stack">
          <div class="alert-form__grid">
            <BaseField
              :label="editingChannel ? t('settings.alerts.deviceKeyLabelEdit') : t('settings.alerts.deviceKeyLabelCreate')"
              :required="!editingChannel"
            >
              <template #label-extra>
                <BaseBadge v-if="hasStoredSecret('device_key')" tone="primary" size="sm">
                  {{ t('settings.alerts.secretStoredInVault') }}
                </BaseBadge>
              </template>
              <BaseInput
                v-model="form.secrets.device_key"
                input-type="password"
                autocomplete="new-password"
                :required="!editingChannel"
                :placeholder="hasStoredSecret('device_key') ? t('settings.alerts.vaultPlaceholderKeep') : 'Bark Device Key'"
                data-testid="bark-device-key-input"
              />
            </BaseField>

            <BaseField :label="t('settings.alerts.barkServerUrlLabel')" optional>
              <BaseInput
                v-model="form.bark.server_url"
                input-type="url"
                mono
                placeholder="https://api.day.app"
                data-testid="bark-server-url-input"
              />
            </BaseField>

            <BaseField :label="t('settings.alerts.barkGroupLabel')" optional>
              <BaseInput
                v-model="form.bark.group"
                placeholder="NRE"
                data-testid="bark-group-input"
              />
            </BaseField>

            <BaseField :label="t('settings.alerts.barkSoundLabel')" optional>
              <BaseInput
                v-model="form.bark.sound"
                placeholder="alarm"
                data-testid="bark-sound-input"
              />
            </BaseField>
          </div>
        </div>
      </section>

      <!-- Step 4: Event Subscriptions -->
      <section class="alert-drawer-section">
        <h4 class="alert-drawer-section__title">{{ t('settings.alerts.channelSectionEvents') }}</h4>

        <div class="alert-all-events-card">
          <BaseSwitch
            :model-value="form.receiveAllEvents"
            :label="t('settings.alerts.receiveAllEvents')"
            :description="t('settings.alerts.receiveAllEventsDesc')"
            data-testid="alert-receive-all-toggle"
            @update:model-value="toggleReceiveAllEvents"
          />
        </div>

        <div v-if="!form.receiveAllEvents" class="alert-event-groups">
          <div
            v-for="group in eventGroups"
            :key="group.key"
            class="alert-event-group"
            data-testid="alert-event-group"
          >
            <div class="alert-event-group__header">
              <div class="alert-event-group__title-wrap">
                <strong class="alert-event-group__title">{{ group.label }}</strong>
                <BaseBadge tone="neutral" size="sm">
                  {{ countSelectedInGroup(group) }}/{{ group.events.length }}
                </BaseBadge>
              </div>
              <BaseButton
                variant="ghost"
                size="sm"
                data-testid="alert-event-group-toggle"
                :data-group="group.key"
                @click="toggleEventGroup(group)"
              >
                {{ t('settings.alerts.selectGroupAll') }}
              </BaseButton>
            </div>

            <div class="alert-event-group__items">
              <label v-for="evId in group.events" :key="evId" class="alert-event-option">
                <input v-model="form.events" type="checkbox" :value="evId" class="alert-event-option__check" />
                <span class="alert-event-option__text">
                  <span class="alert-event-option__name">{{ eventLabel(evId, t) }}</span>
                  <span class="alert-event-option__desc">{{ eventDescription(evId, t) }}</span>
                </span>
              </label>
            </div>
          </div>
        </div>
      </section>

      <!-- Inline Pre-save Draft Test Feedback -->
      <BaseCallout
        v-if="draftTestResult"
        :tone="draftTestResult.ok ? 'success' : 'danger'"
        :title="draftTestResult.title"
        live
        dismissible
        data-testid="alert-draft-test-result"
        @dismiss="draftTestResult = null"
      >
        <p>{{ draftTestResult.message }}</p>
        <pre v-if="draftTestResult.errorDetail" class="alert-draft-error-pre">{{ draftTestResult.errorDetail }}</pre>
      </BaseCallout>
    </form>

    <template #footer>
      <div class="alert-drawer-footer">
        <BaseButton
          variant="secondary"
          :loading="testingDraft"
          :disabled="saving"
          data-testid="alert-draft-test-btn"
          @click="handleDraftTest"
        >
          <span class="i-ph-paper-plane-tilt" aria-hidden="true"></span>
          <span>{{ testingDraft ? t('settings.alerts.draftTestingBtn') : t('settings.alerts.draftTestBtn') }}</span>
        </BaseButton>
        <div class="alert-drawer-footer__right">
          <BaseButton variant="ghost" :disabled="saving || testingDraft" @click="handleOpenUpdate(false)">
            {{ t('common.cancel') }}
          </BaseButton>
          <BaseButton
            variant="primary"
            :loading="saving"
            :disabled="testingDraft"
            data-testid="alert-submit-btn"
            @click="handleDrawerSave"
          >
            {{ saving ? t('settings.alerts.savingBtn') : t('settings.alerts.saveBtn') }}
          </BaseButton>
        </div>
      </div>
    </template>
  </BaseDrawer>
</template>

<script setup>
import { computed, getCurrentInstance, reactive, ref, watch } from 'vue'
import {
  ALERT_CHANNEL_TYPES,
  ALERT_EVENT_TYPES,
  WEBHOOK_PRESETS,
  testAlertChannelDraft
} from '../../api/alerts'
import {
  BaseBadge,
  BaseButton,
  BaseCallout,
  BaseDrawer,
  BaseField,
  BaseInput,
  BaseSegmented,
  BaseSelect,
  BaseSwitch
} from '../base'
import AlertChannelIcon from './AlertChannelIcon.vue'
import {
  EVENT_GROUP_DEFINITIONS,
  WEBHOOK_PRESET_META,
  buildChannelPayload,
  channelTypeLabel,
  createChannelFormState,
  eventDescription,
  eventLabel,
  nextHeaderRowId,
  validateTelegramThreadId,
  validateWebhookHeaders
} from './alertModel'
import { useI18n } from '../../i18n'

const props = defineProps({
  modelValue: { type: Boolean, default: false },
  editingChannel: { type: Object, default: null },
  cloningFrom: { type: Object, default: null },
  initialType: { type: String, default: 'webhook' },
  managedBots: { type: Array, default: () => [] },
  saving: { type: Boolean, default: false },
  serverError: { type: String, default: '' }
})

const emit = defineEmits(['update:modelValue', 'submit'])

const { t } = useI18n()
const hasRouter = Boolean(getCurrentInstance()?.appContext.config.globalProperties.$router)
const channelTypes = ALERT_CHANNEL_TYPES
const eventTypes = ALERT_EVENT_TYPES
const webhookPresets = WEBHOOK_PRESETS

const webhookMethodOptions = [
  { value: 'POST', label: 'POST' },
  { value: 'PUT', label: 'PUT' }
]

const formRef = ref(null)
const localError = ref('')
const testingDraft = ref(false)
const draftTestResult = ref(null)

const form = reactive(createChannelFormState(null, { initialType: 'webhook' }))

const formError = computed(() => localError.value || props.serverError)

const drawerTitle = computed(() => {
  if (props.editingChannel) return t('settings.alerts.modalEditTitle')
  if (props.cloningFrom) return t('settings.alerts.modalCloneTitle')
  return t('settings.alerts.modalCreateTitle')
})

const drawerSubtitle = computed(() => {
  if (props.editingChannel) {
    return `${props.editingChannel.name} · ${channelTypeLabel(props.editingChannel.type, t)}`
  }
  if (props.cloningFrom) {
    return `${props.cloningFrom.name} · ${channelTypeLabel(props.cloningFrom.type, t)}`
  }
  return ''
})

const cooldownPresets = computed(() => [
  { value: 0, label: t('settings.alerts.cooldownNone') },
  { value: 60, label: t('settings.alerts.cooldown1m') },
  { value: 300, label: t('settings.alerts.cooldown5m') },
  { value: 900, label: t('settings.alerts.cooldown15m') },
  { value: 3600, label: t('settings.alerts.cooldown1h') }
])

const eventGroups = computed(() =>
  EVENT_GROUP_DEFINITIONS.map((def) => ({
    ...def,
    label: t(`settings.alerts.eventGroups.${def.key}`)
  }))
)

const headersValidationError = computed(() => {
  if (form.type !== 'webhook') return ''
  return validateWebhookHeaders(form.webhook.headers, t).error
})

const telegramThreadIdError = computed(() => {
  if (form.type !== 'telegram') return ''
  return validateTelegramThreadId(form.telegram.message_thread_id, t).error
})

const managedBotOptions = computed(() => [
  { value: '', label: t('settings.alerts.telegram.managedBotPlaceholder') },
  ...(props.managedBots || []).map((bot) => {
    const handle = bot.bot_username ? ` (@${bot.bot_username})` : ''
    const disabledTag = bot.enabled === false ? ` · ${t('common.disabled')}` : ''
    return {
      value: bot.id,
      label: `${bot.name}${handle}${disabledTag}`
    }
  })
])

const selectedManagedBot = computed(() =>
  (props.managedBots || []).find((bot) => bot?.id === form.telegram.bot_id) || null
)

const telegramParseModeOptions = computed(() => [
  { value: 'html', label: t('settings.alerts.telegram.parseModeHtml') },
  { value: 'plain', label: t('settings.alerts.telegram.parseModePlain') }
])

function syncFormFromProps() {
  localError.value = ''
  draftTestResult.value = null
  const source = props.editingChannel || props.cloningFrom || null
  const next = createChannelFormState(source, {
    initialType: props.initialType,
    clone: Boolean(!props.editingChannel && props.cloningFrom),
    cloneSuffix: t('settings.alerts.cloneNameSuffix'),
    managedBots: props.managedBots
  })
  Object.assign(form, next)
}

watch(
  () => [props.modelValue, props.editingChannel, props.cloningFrom, props.initialType],
  ([open]) => {
    if (open) {
      syncFormFromProps()
    }
  },
  { immediate: true }
)

function presetMeta(presetId) {
  return WEBHOOK_PRESET_META[presetId] || WEBHOOK_PRESET_META.generic
}

function selectChannelType(typeId) {
  form.type = typeId
  form.clear_secrets = []
  localError.value = ''
  draftTestResult.value = null
  if (typeId === 'telegram' && !props.editingChannel) {
    const defaultBot = (props.managedBots || []).find((b) => b?.enabled) || props.managedBots?.[0] || null
    form.telegram.credential_mode = defaultBot ? 'managed' : 'standalone'
    form.telegram.bot_id = defaultBot ? defaultBot.id : ''
  }
}

function selectTelegramCredentialMode(mode) {
  form.telegram.credential_mode = mode
  localError.value = ''
  draftTestResult.value = null
  if (mode === 'managed') {
    if (!form.telegram.bot_id && props.managedBots?.length) {
      const defaultBot = props.managedBots.find((b) => b?.enabled) || props.managedBots[0]
      form.telegram.bot_id = defaultBot?.id || ''
    }
  } else {
    form.telegram.inline_actions = false
  }
}

function selectWebhookPreset(presetId) {
  form.webhook.preset = presetId
  draftTestResult.value = null
}

function selectCooldownPreset(seconds) {
  form.customCooldownMode = false
  form.cooldown_seconds = seconds
}

function hasStoredSecret(field) {
  return Boolean(props.editingChannel?.secret_fields?.includes(field))
}

function isSecretMarkedForClear(field) {
  return form.clear_secrets.includes(field)
}

function toggleClearSecret(field) {
  if (isSecretMarkedForClear(field)) {
    form.clear_secrets = form.clear_secrets.filter((item) => item !== field)
  } else {
    form.clear_secrets = [...form.clear_secrets, field]
    form.secrets[field] = ''
  }
}

function updateSecretField(field, value) {
  form.secrets[field] = value
  if (String(value || '').trim() && isSecretMarkedForClear(field)) {
    form.clear_secrets = form.clear_secrets.filter((item) => item !== field)
  }
}

function secretPlaceholder(field, emptyPlaceholder) {
  if (isSecretMarkedForClear(field)) return emptyPlaceholder
  if (hasStoredSecret(field)) return t('settings.alerts.vaultPlaceholderKeep')
  return emptyPlaceholder
}

function addWebhookHeader() {
  form.webhook.headers.push({ id: nextHeaderRowId(), key: '', value: '' })
}

function removeWebhookHeader(index) {
  form.webhook.headers.splice(index, 1)
}

function toggleReceiveAllEvents(next) {
  form.receiveAllEvents = Boolean(next)
  if (!form.receiveAllEvents && !form.events.length) {
    form.events = eventTypes.map((ev) => ev.id)
  } else if (form.receiveAllEvents) {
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

function handleOpenUpdate(open) {
  if (!open && (props.saving || testingDraft.value)) return
  emit('update:modelValue', open)
}

function validateFormValidity() {
  localError.value = ''
  if (formRef.value && typeof formRef.value.reportValidity === 'function' && !formRef.value.reportValidity()) {
    return false
  }
  if (headersValidationError.value) {
    localError.value = headersValidationError.value
    return false
  }
  if (telegramThreadIdError.value) {
    localError.value = telegramThreadIdError.value
    return false
  }
  return true
}

function handleDrawerSave() {
  if (props.saving || testingDraft.value) return
  if (!validateFormValidity()) return
  submitForm()
}

function submitForm() {
  if (props.saving || testingDraft.value) return
  localError.value = ''
  const { error, payload } = buildChannelPayload(form, { t })
  if (error) {
    localError.value = error
    return
  }
  emit('submit', payload)
}

async function handleDraftTest() {
  if (testingDraft.value || props.saving) return
  if (!validateFormValidity()) return

  const { error, payload } = buildChannelPayload(form, {
    channelId: props.editingChannel?.id || '',
    t
  })
  if (error) {
    localError.value = error
    return
  }

  testingDraft.value = true
  draftTestResult.value = null
  try {
    const delivery = await testAlertChannelDraft(payload)
    if (delivery?.status === 'sent') {
      draftTestResult.value = {
        ok: true,
        title: t('settings.alerts.draftTestSentTitle'),
        message: t('settings.alerts.draftTestSentDesc'),
        errorDetail: ''
      }
    } else {
      draftTestResult.value = {
        ok: false,
        title: t('settings.alerts.draftTestFailedTitle'),
        message: t('settings.alerts.feedbackTestCheckConfig'),
        errorDetail: delivery?.error_message || ''
      }
    }
  } catch (err) {
    draftTestResult.value = {
      ok: false,
      title: t('settings.alerts.draftTestFailedTitle'),
      message: err?.message || t('settings.alerts.draftTestError'),
      errorDetail: ''
    }
  } finally {
    testingDraft.value = false
  }
}
</script>

<style scoped>
.alert-form {
  display: grid;
  gap: var(--space-5);
}

.alert-drawer-section {
  display: grid;
  gap: var(--space-3);
  padding-bottom: var(--space-4);
  border-bottom: 1px solid var(--color-border-subtle);
}

.alert-drawer-section:last-of-type {
  padding-bottom: 0;
  border-bottom: 0;
}

.alert-drawer-section__title {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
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
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  text-align: left;
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default),
    background var(--duration-fast) var(--ease-default);
}

.alert-type-card:hover {
  border-color: var(--color-border-strong);
  background: var(--color-bg-hover);
}

.alert-type-card--active {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
}

.alert-type-card:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.alert-type-card__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2rem;
  height: 2rem;
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: 1.05rem;
  flex-shrink: 0;
}

.alert-type-card--active .alert-type-card__icon {
  background: var(--color-primary-subtle);
  color: var(--color-primary);
}

.alert-type-card__content {
  display: grid;
  gap: 2px;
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
  line-height: 1.45;
}

.alert-type-locked {
  display: flex;
  align-items: flex-start;
  gap: var(--space-3);
  padding: var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.alert-type-locked__text {
  display: grid;
  gap: var(--space-0-5);
}

.alert-type-locked__text strong {
  font-size: var(--text-sm);
  color: var(--color-text-primary);
}

.alert-type-locked__text p {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.45;
}

.alert-form__grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
}

.alert-form__stack {
  display: grid;
  gap: var(--space-3-5);
}

.alert-form__url-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 7.5rem;
  gap: var(--space-3);
}

.alert-form__switches {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-4);
  padding: var(--space-2-5) var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
}

.alert-switch-box {
  display: flex;
  align-items: center;
  min-height: var(--control-height-md);
}

.alert-cooldown-presets {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}

.alert-pill-btn {
  min-height: var(--control-height-sm);
  padding: 0 var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-pill);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default),
    background var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.alert-pill-btn:hover {
  border-color: var(--color-border-strong);
  color: var(--color-text-primary);
}

.alert-pill-btn--active {
  border-color: var(--color-primary);
  background: var(--color-primary-subtle);
  color: var(--color-primary);
}

.alert-pill-btn:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.alert-field-narrow {
  max-width: 14rem;
}

.webhook-preset-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(11.5rem, 1fr));
  gap: var(--space-2);
}

.webhook-preset-card {
  display: grid;
  gap: var(--space-1);
  padding: var(--space-2-5) var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  text-align: left;
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default),
    background var(--duration-fast) var(--ease-default);
}

.webhook-preset-card:hover {
  border-color: var(--color-border-strong);
  background: var(--color-bg-hover);
}

.webhook-preset-card--active {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
}

.webhook-preset-card:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.webhook-preset-card__head {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
}

.webhook-preset-card__icon {
  color: var(--color-text-secondary);
  font-size: 0.95rem;
}

.webhook-preset-card--active .webhook-preset-card__icon {
  color: var(--color-primary);
}

.webhook-preset-card__name {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.webhook-preset-card__desc {
  font-size: 0.72rem;
  color: var(--color-text-tertiary);
  line-height: 1.4;
}

.alert-secret-controls {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  margin-left: auto;
  flex-wrap: wrap;
}

.alert-secret-clear-link {
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--color-danger-text);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
  text-decoration: underline;
  text-underline-offset: 2px;
}

.alert-secret-clear-link:hover {
  opacity: 0.8;
}

.webhook-headers {
  display: grid;
  gap: var(--space-2);
  padding: var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.webhook-headers__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.webhook-headers__label {
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-primary);
}

.webhook-headers__empty {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.5;
}

.webhook-headers__list {
  display: grid;
  gap: var(--space-2);
}

.webhook-headers__row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.3fr) auto;
  gap: var(--space-2);
  align-items: center;
}

.webhook-headers__error {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-danger-text);
}

.alert-all-events-card {
  padding: var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.alert-event-groups {
  display: grid;
  gap: var(--space-2-5);
}

.alert-event-group {
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  overflow: hidden;
  background: var(--color-bg-surface);
}

.alert-event-group__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: var(--space-2) var(--space-3);
  background: var(--color-bg-subtle);
  border-bottom: 1px solid var(--color-border-subtle);
}

.alert-event-group__title-wrap {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
}

.alert-event-group__title {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.alert-event-group__items {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-2);
  padding: var(--space-3);
}

.alert-event-option {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2);
  padding: var(--space-2);
  border-radius: var(--radius-md);
  cursor: pointer;
  transition: background var(--duration-fast) var(--ease-default);
}

.alert-event-option:hover {
  background: var(--color-bg-hover);
}

.alert-event-option__check {
  margin-top: 2px;
  accent-color: var(--color-primary);
  flex-shrink: 0;
}

.alert-event-option__text {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.alert-event-option__name {
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-primary);
}

.alert-event-option__desc {
  font-size: 0.72rem;
  color: var(--color-text-tertiary);
  line-height: 1.4;
}

.alert-draft-error-pre {
  margin: var(--space-1-5) 0 0;
  padding: var(--space-2);
  border-radius: var(--radius-sm);
  background: var(--color-bg-surface);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  white-space: pre-wrap;
  word-break: break-word;
  overflow-x: auto;
}

.alert-drawer-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  width: 100%;
  flex-wrap: wrap;
}

.alert-drawer-footer__right {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  margin-left: auto;
}

.alert-tg-source-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-2);
}

.alert-tg-source-card {
  display: grid;
  gap: var(--space-1);
  padding: var(--space-2-5) var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  text-align: left;
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default),
    background var(--duration-fast) var(--ease-default);
}

.alert-tg-source-card:hover {
  border-color: var(--color-border-strong);
  background: var(--color-bg-hover);
}

.alert-tg-source-card--active {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
}

.alert-tg-source-card__title {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.alert-tg-source-card__desc {
  font-size: 0.72rem;
  color: var(--color-text-tertiary);
  line-height: 1.45;
}

.alert-tg-managed-row {
  display: flex;
  align-items: flex-end;
  gap: var(--space-2-5);
  flex-wrap: wrap;
}

.alert-tg-managed-row__select {
  flex: 1;
  min-width: 14rem;
}

.alert-tg-managed-row__link {
  flex-shrink: 0;
}

.alert-tg-options {
  display: grid;
  gap: var(--space-2-5);
  padding: var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.alert-tg-options__title {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-secondary);
}

@media (max-width: 640px) {
  .alert-type-grid,
  .alert-form__grid,
  .alert-form__url-row,
  .alert-event-group__items,
  .alert-tg-source-grid {
    grid-template-columns: minmax(0, 1fr);
  }

  .alert-tg-managed-row {
    align-items: stretch;
    flex-direction: column;
  }

  .alert-tg-managed-row__select {
    min-width: 0;
  }

  .webhook-headers__row {
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) auto;
  }
}
</style>
