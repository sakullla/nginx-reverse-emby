<template>
  <form ref="formRef" class="rule-form" novalidate @submit.prevent="handleSubmit">
    <div class="rule-form__body">
      <!-- Live Traffic Path Preview -->
      <RuleFlowPreview
        :protocol="frontendProtocol"
        :frontend-host="getUrlHost(form.frontend_url)"
        :redirect-http-to-https="form.redirect_http_to_https"
        :redirect-http-status="form.redirect_http_status"
        :http3-mode="form.http3_mode"
        :enabled="form.enabled"
        :capabilities="flowCapabilities"
        :backend-mode="form.backend_mode"
        :primary-backend="primaryBackendUrl"
        :backend-count="validBackendCount"
        :lb-strategy-label="lbStrategyShortLabel"
        :provider-label="selectedProvider ? providerLabel(selectedProvider) : ''"
        @jump="jumpToSection"
      />

      <!-- Create-mode Scene Presets (non-intrusive pill strip) -->
      <div v-if="isCreateMode" class="preset-strip" data-test="rule-presets">
        <div class="preset-strip__head">
          <span class="preset-strip__label">{{ t('ruleWorkbench.presets.label') }}</span>
          <span class="preset-strip__hint">
            {{ activePresetNotice || t('ruleWorkbench.presets.hint') }}
          </span>
        </div>
        <div class="preset-strip__list" role="group" :aria-label="t('ruleWorkbench.presets.label')">
          <button
            v-for="preset in SCENE_PRESETS"
            :key="preset.id"
            type="button"
            class="preset-pill"
            :class="{ 'preset-pill--active': activePreset === preset.id }"
            :data-preset="preset.id"
            :aria-pressed="activePreset === preset.id ? 'true' : 'false'"
            @click="applyScenePreset(preset.id)"
          >
            <span class="preset-pill__name">{{ preset.name }}</span>
            <span class="preset-pill__desc">{{ preset.desc }}</span>
          </button>
        </div>
      </div>

      <!-- Minimalist Core Configuration (always expanded) -->
      <section class="core-card" data-test="rule-core-section">
        <div class="core-card__head">
          <h3 class="core-card__title">{{ t('ruleWorkbench.core.title') }}</h3>
          <p class="core-card__subtitle">{{ t('ruleWorkbench.core.subtitle') }}</p>
        </div>

        <!-- Frontend Entry -->
        <div class="form-group form-group--block">
          <label for="frontend-url" class="form-label form-label--required">
            {{ t('ruleWorkbench.core.frontendUrlLabel') }}
          </label>
          <div class="entry-input-row">
            <div
              class="protocol-segmented"
              role="group"
              :aria-label="t('ruleWorkbench.core.frontendProtocolAria')"
              data-test="frontend-protocol-toggle"
            >
              <button
                type="button"
                class="protocol-segmented__btn"
                :class="{ 'protocol-segmented__btn--active': frontendProtocol === 'https://' }"
                data-protocol="https://"
                :aria-pressed="frontendProtocol === 'https://' ? 'true' : 'false'"
                @click="handleFrontendProtocolChange('https://')"
              >
                HTTPS
              </button>
              <button
                type="button"
                class="protocol-segmented__btn"
                :class="{ 'protocol-segmented__btn--active': frontendProtocol === 'http://' }"
                data-protocol="http://"
                :aria-pressed="frontendProtocol === 'http://' ? 'true' : 'false'"
                @click="handleFrontendProtocolChange('http://')"
              >
                HTTP
              </button>
            </div>
            <input
              id="frontend-url"
              :value="getUrlHost(form.frontend_url)"
              type="text"
              class="input entry-input-row__host"
              :class="{ 'input--error': errors.frontend_url }"
              :placeholder="t('ruleWorkbench.core.frontendPlaceholder')"
              :aria-invalid="errors.frontend_url ? 'true' : undefined"
              :aria-describedby="errors.frontend_url ? 'frontend-url-error' : undefined"
              @input="handleFrontendHostInput($event.target.value)"
              @paste="handleFrontendPaste"
            >
          </div>
          <FieldError v-if="errors.frontend_url" id="frontend-url-error">{{ errors.frontend_url }}</FieldError>
        </div>

        <!-- Target Backends / Plugin Provider -->
        <div class="form-group form-group--block">
          <div class="backends-header">
            <label class="form-label form-label--required">{{ t('ruleWorkbench.core.backendsLabel') }}</label>
          </div>

          <div
            v-if="showBackendMode"
            class="backend-mode"
            role="group"
            :aria-label="t('ruleWorkbench.core.backendTypeAria')"
          >
            <button
              type="button"
              class="backend-mode__option"
              :class="{ 'backend-mode__option--active': form.backend_mode === 'url' }"
              @click="setBackendMode('url')"
            >
              {{ t('ruleWorkbench.core.backendModeUrl') }}
            </button>
            <button
              type="button"
              class="backend-mode__option"
              :class="{ 'backend-mode__option--active': form.backend_mode === 'provider' }"
              @click="setBackendMode('provider')"
            >
              {{ t('ruleWorkbench.core.backendModeProvider') }}
            </button>
          </div>

          <template v-if="form.backend_mode === 'url'">
            <div class="backends-list" :class="{ 'backends-list--multi': form.backends.length > 1 }">
              <div
                v-for="(backend, index) in form.backends"
                :key="backend.id"
                class="backend-item"
                :class="{
                  'backend-item--flat': form.backends.length === 1,
                  'backend-item--dragging': dragState.from === index,
                  'backend-item--drag-over': dragState.to === index && dragState.from !== index
                }"
                :draggable="form.backends.length > 1"
                @dragstart="onDragStart(index)"
                @dragover.prevent="onDragOver(index)"
                @drop="onDrop(index)"
                @dragend="onDragEnd"
              >
                <div
                  v-if="form.backends.length > 1"
                  class="backend-drag-handle"
                  :title="t('ruleWorkbench.core.backendDragTitle')"
                >
                  <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                    <circle cx="9" cy="5" r="1" />
                    <circle cx="9" cy="12" r="1" />
                    <circle cx="9" cy="19" r="1" />
                    <circle cx="15" cy="5" r="1" />
                    <circle cx="15" cy="12" r="1" />
                    <circle cx="15" cy="19" r="1" />
                  </svg>
                </div>
                <div class="protocol-input-group backend-item__input">
                  <BaseSelect
                    :model-value="backend._protocol"
                    variant="embedded"
                    name="backend-protocol"
                    :aria-label="t('ruleWorkbench.core.backendProtocolAria')"
                    class="protocol-input-group__select"
                    :options="URL_PROTOCOL_OPTIONS"
                    @update:model-value="handleBackendProtocolChange(backend, $event)"
                  />
                  <input
                    :id="index === 0 ? 'backend-url' : undefined"
                    :value="getUrlHost(backend.url)"
                    type="text"
                    class="input protocol-input-group__host"
                    :class="{ 'input--error': errors.backend }"
                    :placeholder="t('ruleWorkbench.core.backendPlaceholder')"
                    :aria-invalid="index === 0 && errors.backend ? 'true' : undefined"
                    :aria-describedby="index === 0 && errors.backend ? 'backend-url-error' : undefined"
                    @input="handleBackendHostInput(index, $event.target.value)"
                    @paste="handleBackendPaste(index, $event)"
                  >
                </div>
                <button
                  v-if="form.backends.length > 1"
                  type="button"
                  class="btn btn--icon btn--danger-soft backend-item__remove"
                  :title="t('ruleWorkbench.core.removeBackend')"
                  :aria-label="t('ruleWorkbench.core.removeBackend')"
                  @click="removeBackend(index)"
                >
                  <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.25" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                    <polyline points="3 6 5 6 21 6" />
                    <path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2" />
                    <line x1="10" y1="11" x2="10" y2="17" />
                    <line x1="14" y1="11" x2="14" y2="17" />
                  </svg>
                </button>
              </div>
            </div>
            <button type="button" class="btn btn--sm btn--secondary backend-add" @click="addBackend">
              {{ t('ruleWorkbench.core.addBackendBtn') }}
            </button>
          </template>

          <div v-else class="provider-picker">
            <BaseSelect
              v-model="form.provider_key"
              name="http-backend-provider"
              :aria-label="t('ruleWorkbench.core.providerAria')"
              class="rule-form__select"
              :invalid="Boolean(errors.backend)"
              :aria-describedby="errors.backend ? 'backend-url-error' : undefined"
              :disabled="!providerCatalogReady"
              :placeholder="providersLoading ? t('ruleWorkbench.core.providerLoading') : t('ruleWorkbench.core.providerPlaceholder')"
              :options="providerSelectOptions"
              @update:model-value="handleProviderSelectionChange"
            />
            <div v-if="selectedProvider && providerCatalogReady" class="provider-picker__status" role="status">
              <span class="provider-picker__dot" aria-hidden="true" />
              {{ t('ruleWorkbench.core.providerReady', { label: providerLabel(selectedProvider) }) }}
            </div>
            <div v-else-if="providerCatalogError" class="provider-picker__error" role="alert">
              <span :title="providerCatalogErrorTitle">{{ t('ruleWorkbench.core.providerLoadError') }}</span>
              <button type="button" class="btn btn--sm btn--secondary" :disabled="providersLoading" @click="retryProviderCatalog">
                {{ t('ruleWorkbench.core.providerRetry') }}
              </button>
            </div>
            <p v-else-if="providerCatalogReady && providerOptions.length === 0" class="field-hint">
              {{ t('ruleWorkbench.core.providerEmpty') }}
            </p>
          </div>
          <FieldError v-if="errors.backend" id="backend-url-error">{{ errors.backend }}</FieldError>
          <p v-if="form.backend_mode === 'url'" class="field-hint">{{ t('ruleWorkbench.core.backendHint') }}</p>
        </div>

        <!-- Contextual HTTPS Options -->
        <div
          v-if="frontendProtocol === 'https://'"
          class="https-strip"
          data-test="https-entry-card"
        >
          <div class="https-strip__head">
            <span class="https-strip__title">{{ t('ruleWorkbench.core.httpsOptions') }}</span>
            <span class="https-strip__desc">{{ t('ruleWorkbench.core.httpsOptionsDesc') }}</span>
          </div>

          <div class="https-strip__grid">
            <label class="option-row" :class="{ 'option-row--active': form.redirect_http_to_https }">
              <input
                v-model="form.redirect_http_to_https"
                name="redirect_http_to_https"
                type="checkbox"
                class="toggle__input"
                @change="errors.submit = ''"
              >
              <span class="toggle__slider" aria-hidden="true" />
              <span class="option-row__content">
                <span class="option-row__label">{{ t('ruleWorkbench.core.redirectHttps') }}</span>
                <span class="option-row__desc">{{ t('ruleWorkbench.core.redirectHttpsDesc') }}</span>
              </span>
            </label>

            <div class="form-row">
              <div v-if="form.redirect_http_to_https" class="form-group">
                <label class="form-label">{{ t('ruleWorkbench.core.redirectStatusLabel') }}</label>
                <BaseSelect
                  v-model="form.redirect_http_status"
                  name="redirect-http-status"
                  :aria-label="t('ruleWorkbench.core.redirectStatusAria')"
                  class="rule-form__select"
                  :options="REDIRECT_STATUS_OPTIONS"
                />
              </div>

              <div class="form-group">
                <label class="form-label">{{ t('ruleWorkbench.core.http3') }}</label>
                <BaseSelect
                  v-model="form.http3_mode"
                  name="http3-mode"
                  :aria-label="t('ruleWorkbench.core.http3Aria')"
                  class="rule-form__select"
                  :options="HTTP3_MODE_OPTIONS"
                />
                <p class="field-hint">{{ t('ruleWorkbench.core.http3Hint') }}</p>
              </div>
            </div>
          </div>
        </div>

        <!-- Rule Status & Tags -->
        <div class="status-tags-row">
          <div class="status-tags-row__status">
            <label class="toggle toggle--status" :class="{ 'toggle--active': form.enabled }">
              <input v-model="form.enabled" type="checkbox" class="toggle__input">
              <span class="toggle__content">
                <span class="toggle__label">{{ t('ruleWorkbench.core.enableRule') }}</span>
                <span class="toggle__desc">
                  {{ isEdit ? t('ruleWorkbench.core.enableOnEdit') : t('ruleWorkbench.core.enableOnCreate') }}
                </span>
              </span>
              <span class="toggle__slider" aria-hidden="true" />
            </label>
          </div>

          <div class="status-tags-row__tags">
            <label for="tag-input" class="form-label">{{ t('ruleWorkbench.core.tagsLabel') }}</label>
            <div class="tag-input__container">
              <span v-for="(tag, index) in form.tags" :key="tag" class="tag">
                {{ tag }}
                <button
                  type="button"
                  class="tag__remove"
                  :aria-label="t('ruleWorkbench.core.removeTag', { tag })"
                  @click="removeTag(index)"
                >
                  <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                    <line x1="18" y1="6" x2="6" y2="18" />
                    <line x1="6" y1="6" x2="18" y2="18" />
                  </svg>
                </button>
              </span>
              <input
                id="tag-input"
                v-model="tagInput"
                type="text"
                class="tag-input__field"
                :placeholder="t('ruleWorkbench.core.tagsPlaceholder')"
                @keydown.enter.prevent="addTag"
              >
            </div>
          </div>
        </div>
      </section>

      <!-- Progressive Advanced Modules -->
      <div class="advanced-divider">
        <span class="advanced-divider__title">{{ t('ruleWorkbench.advancedHeading') }}</span>
        <span class="advanced-divider__subtitle">{{ t('ruleWorkbench.advancedSubtitle') }}</span>
      </div>

      <div class="workbench-sections">
        <!-- Module 1: Access Security & Protection -->
        <WorkbenchSection
          :ref="(el) => setSectionRef('security', el)"
          v-model="openSections.security"
          section-id="security"
          data-test="workbench-section-security"
          :title="t('ruleWorkbench.sections.security.title')"
          :summary="t('ruleWorkbench.sections.security.summary')"
          :configured-count="securityConfiguredCount"
          :has-error="sectionErrors.security"
        >
          <template #icon>
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z" />
            </svg>
          </template>

          <!-- HTTP Basic Auth -->
          <div class="subcard" data-test="basic-auth-card">
            <div class="subcard__head">
              <h4 class="subcard__title">{{ t('ruleWorkbench.security.basicAuthTitle') }}</h4>
              <p class="subcard__desc">{{ t('ruleWorkbench.security.basicAuthDesc') }}</p>
            </div>

            <label class="option-row" :class="{ 'option-row--active': form.basic_auth.enabled }">
              <input
                v-model="form.basic_auth.enabled"
                name="basic_auth_enabled"
                type="checkbox"
                class="toggle__input"
                @change="clearR1Errors('basic_auth')"
              >
              <span class="toggle__slider" aria-hidden="true" />
              <span class="option-row__content">
                <span class="option-row__label">{{ t('ruleWorkbench.security.basicAuthEnable') }}</span>
                <span class="option-row__desc">{{ t('ruleWorkbench.security.basicAuthEnableDesc') }}</span>
              </span>
            </label>

            <template v-if="form.basic_auth.enabled">
              <div class="form-group form-group--block">
                <label for="basic-auth-realm" class="form-label">{{ t('ruleWorkbench.security.realmLabel') }}</label>
                <input
                  id="basic-auth-realm"
                  v-model="form.basic_auth.realm"
                  type="text"
                  class="input input--compact"
                  :placeholder="t('ruleWorkbench.security.realmPlaceholder')"
                  @input="clearR1Errors('basic_auth')"
                >
              </div>

              <div class="split-row">
                <span class="form-label">{{ t('ruleWorkbench.security.usersLabel') }}</span>
                <button
                  type="button"
                  class="btn btn--secondary btn--sm"
                  data-test="add-basic-auth-user"
                  :aria-invalid="r1Errors.basic_auth && !form.basic_auth.users.length ? 'true' : undefined"
                  @click="addBasicAuthUser"
                >
                  {{ t('ruleWorkbench.security.addUser') }}
                </button>
              </div>

              <div v-if="form.basic_auth.users.length" class="kv-table">
                <div class="kv-table__head">
                  <span>{{ t('ruleWorkbench.security.usernameCol') }}</span>
                  <span>{{ t('ruleWorkbench.security.passwordCol') }}</span>
                  <span />
                </div>
                <div
                  v-for="(user, index) in form.basic_auth.users"
                  :key="`basic-auth-user-${index}`"
                  class="kv-table__row"
                >
                  <input
                    v-model="user.username"
                    type="text"
                    class="input input--compact"
                    data-test="basic-auth-username"
                    :placeholder="t('ruleWorkbench.security.usernamePlaceholder')"
                    :aria-invalid="r1Errors.basic_auth ? 'true' : undefined"
                    @input="clearR1Errors('basic_auth')"
                  >
                  <input
                    v-model="user.password"
                    type="password"
                    autocomplete="new-password"
                    class="input input--compact"
                    data-test="basic-auth-password"
                    :placeholder="userKeepsStoredPassword(user) ? t('ruleWorkbench.security.passwordKeepPlaceholder') : t('ruleWorkbench.security.passwordSetPlaceholder')"
                    :aria-invalid="r1Errors.basic_auth ? 'true' : undefined"
                    @input="clearR1Errors('basic_auth')"
                  >
                  <button
                    type="button"
                    class="btn btn--icon btn--danger-ghost"
                    :title="t('ruleWorkbench.security.removeUser')"
                    :aria-label="t('ruleWorkbench.security.removeUser')"
                    @click="removeBasicAuthUser(index)"
                  >
                    <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                      <polyline points="3 6 5 6 21 6" />
                      <path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2" />
                    </svg>
                  </button>
                </div>
              </div>

              <FieldError v-if="r1Errors.basic_auth">{{ r1Errors.basic_auth }}</FieldError>
            </template>
          </div>

          <!-- Official Security Plugins (WAF / IP Policy / Rate Limit) -->
          <InlinePluginCapabilityCard
            v-if="securitySectionEverOpened"
            v-model="form.policy_ref"
            data-test="rule-plugin-capabilities"
            :title="t('ruleWorkbench.security.pluginTitle')"
            :description="t('ruleWorkbench.security.pluginDesc')"
            :plugin-ids="RULE_SECURITY_PLUGIN_IDS"
            :agent-id="resolvedAgentId"
            extension-point="http.request"
            bindable
          />
        </WorkbenchSection>

        <!-- Module 2: Security Headers, CORS & Response Headers -->
        <WorkbenchSection
          :ref="(el) => setSectionRef('headers', el)"
          v-model="openSections.headers"
          section-id="headers"
          data-test="workbench-section-headers"
          :title="t('ruleWorkbench.sections.headers.title')"
          :summary="t('ruleWorkbench.sections.headers.summary')"
          :configured-count="headersConfiguredCount"
          :has-error="sectionErrors.headers"
        >
          <template #icon>
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <polyline points="16 18 22 12 16 6" />
              <polyline points="8 6 2 12 8 18" />
            </svg>
          </template>

          <div class="subcard" data-test="response-security-cors-card">
            <div class="subcard__head">
              <h4 class="subcard__title">{{ t('ruleWorkbench.headers.securityHeadersTitle') }}</h4>
            </div>

            <label class="option-row" :class="{ 'option-row--active': form.security_headers.hsts }">
              <input
                v-model="form.security_headers.hsts"
                name="security_hsts"
                type="checkbox"
                class="toggle__input"
                @change="clearR1Errors('security_headers')"
              >
              <span class="toggle__slider" aria-hidden="true" />
              <span class="option-row__content">
                <span class="option-row__label">{{ t('ruleWorkbench.headers.hstsEnable') }}</span>
                <span class="option-row__desc">{{ t('ruleWorkbench.headers.hstsDesc') }}</span>
              </span>
            </label>

            <div v-if="form.security_headers.hsts" class="form-row">
              <div class="form-group">
                <label for="hsts-max-age" class="form-label">{{ t('ruleWorkbench.headers.hstsMaxAge') }}</label>
                <input
                  id="hsts-max-age"
                  v-model.number="form.security_headers.hsts_max_age"
                  type="number"
                  min="0"
                  class="input input--compact"
                  :class="{ 'input--error': r1Errors.security_headers }"
                  placeholder="31536000"
                  :aria-invalid="r1Errors.security_headers ? 'true' : undefined"
                  @input="clearR1Errors('security_headers')"
                >
              </div>
              <div class="form-group inline-checks">
                <label class="inline-check">
                  <input v-model="form.security_headers.hsts_include_subdomains" name="hsts_include_subdomains" type="checkbox">
                  <span>includeSubDomains</span>
                </label>
                <label class="inline-check">
                  <input v-model="form.security_headers.hsts_preload" name="hsts_preload" type="checkbox">
                  <span>preload</span>
                </label>
              </div>
            </div>
            <FieldError v-if="r1Errors.security_headers">{{ r1Errors.security_headers }}</FieldError>

            <div class="form-row">
              <div class="form-group">
                <label class="form-label">{{ t('ruleWorkbench.headers.xFrameLabel') }}</label>
                <BaseSelect
                  v-model="form.security_headers.x_frame_options"
                  name="security-x-frame-options"
                  aria-label="X-Frame-Options"
                  class="rule-form__select"
                  :options="X_FRAME_OPTIONS"
                />
              </div>

              <div class="form-group">
                <label class="form-label">{{ t('ruleWorkbench.headers.referrerLabel') }}</label>
                <BaseSelect
                  v-model="form.security_headers.referrer_policy"
                  name="security-referrer-policy"
                  aria-label="Referrer-Policy"
                  class="rule-form__select"
                  :options="REFERRER_POLICY_OPTIONS"
                />
              </div>
            </div>
          </div>

          <!-- CORS -->
          <div class="subcard">
            <div class="subcard__head">
              <h4 class="subcard__title">{{ t('ruleWorkbench.headers.corsTitle') }}</h4>
            </div>

            <label class="option-row" :class="{ 'option-row--active': form.cors.enabled }">
              <input
                v-model="form.cors.enabled"
                name="cors_enabled"
                type="checkbox"
                class="toggle__input"
                @change="clearCorsErrors"
              >
              <span class="toggle__slider" aria-hidden="true" />
              <span class="option-row__content">
                <span class="option-row__label">{{ t('ruleWorkbench.headers.corsEnable') }}</span>
                <span class="option-row__desc">{{ t('ruleWorkbench.headers.corsEnableDesc') }}</span>
              </span>
            </label>

            <template v-if="form.cors.enabled">
              <div class="form-row">
                <div class="form-group">
                  <label for="cors-allow-origins" class="form-label">{{ t('ruleWorkbench.headers.corsOrigins') }}</label>
                  <input
                    id="cors-allow-origins"
                    v-model="form.cors.allow_origins_text"
                    type="text"
                    class="input input--compact"
                    :placeholder="t('ruleWorkbench.headers.corsOriginsPlaceholder')"
                    :aria-invalid="r1Errors.cors ? 'true' : undefined"
                    @input="clearR1Errors('cors')"
                  >
                </div>
                <div class="form-group">
                  <label for="cors-allow-methods" class="form-label">{{ t('ruleWorkbench.headers.corsMethods') }}</label>
                  <input
                    id="cors-allow-methods"
                    v-model="form.cors.allow_methods_text"
                    type="text"
                    class="input input--compact"
                    placeholder="GET, POST, PUT, PATCH, DELETE, OPTIONS"
                    @input="clearR1Errors('cors')"
                  >
                </div>
              </div>
              <div class="form-row">
                <div class="form-group">
                  <label for="cors-allow-headers" class="form-label">{{ t('ruleWorkbench.headers.corsHeaders') }}</label>
                  <input
                    id="cors-allow-headers"
                    v-model="form.cors.allow_headers_text"
                    type="text"
                    class="input input--compact"
                    placeholder="Authorization, Content-Type"
                    @input="clearR1Errors('cors')"
                  >
                </div>
                <div class="form-group">
                  <label for="cors-expose-headers" class="form-label">{{ t('ruleWorkbench.headers.corsExposeHeaders') }}</label>
                  <input
                    id="cors-expose-headers"
                    v-model="form.cors.expose_headers_text"
                    type="text"
                    class="input input--compact"
                    placeholder="X-Request-Id"
                    @input="clearR1Errors('cors')"
                  >
                </div>
              </div>
              <div class="form-row">
                <div class="form-group">
                  <label for="cors-max-age" class="form-label">{{ t('ruleWorkbench.headers.corsMaxAge') }}</label>
                  <input
                    id="cors-max-age"
                    v-model.number="form.cors.max_age"
                    type="number"
                    min="0"
                    class="input input--compact"
                    :class="{ 'input--error': r1Errors.cors_max_age }"
                    placeholder="600"
                    :aria-invalid="r1Errors.cors_max_age ? 'true' : undefined"
                    @input="clearR1Errors('cors_max_age')"
                  >
                </div>
                <div class="form-group inline-checks">
                  <label class="inline-check">
                    <input
                      v-model="form.cors.allow_credentials"
                      name="cors_allow_credentials"
                      type="checkbox"
                      @change="clearR1Errors('cors')"
                    >
                    <span>{{ t('ruleWorkbench.headers.corsAllowCredentials') }}</span>
                  </label>
                </div>
              </div>
              <FieldError v-if="r1Errors.cors">{{ r1Errors.cors }}</FieldError>
              <FieldError v-if="r1Errors.cors_max_age">{{ r1Errors.cors_max_age }}</FieldError>
            </template>
          </div>

          <!-- Custom Response Headers -->
          <div class="subcard">
            <div class="split-row">
              <h4 class="subcard__title">{{ t('ruleWorkbench.headers.responseHeadersTitle') }}</h4>
              <button
                type="button"
                class="btn btn--secondary btn--sm"
                data-test="add-response-header"
                @click="addResponseHeader"
              >
                {{ t('ruleWorkbench.headers.addResponseHeader') }}
              </button>
            </div>

            <div v-if="form.response_headers.length" class="kv-table kv-table--response">
              <div class="kv-table__head kv-table__head--response">
                <span>{{ t('ruleWorkbench.headers.opCol') }}</span>
                <span>{{ t('ruleWorkbench.headers.nameCol') }}</span>
                <span>{{ t('ruleWorkbench.headers.valueCol') }}</span>
                <span />
              </div>
              <div
                v-for="(header, index) in form.response_headers"
                :key="`resp-header-${index}`"
                class="kv-table__row kv-table__row--response"
              >
                <BaseSelect
                  v-model="header.operation"
                  :name="`response-header-op-${index}`"
                  :aria-label="t('ruleWorkbench.headers.opAria')"
                  class="rule-form__select"
                  :options="RESPONSE_HEADER_OP_OPTIONS"
                />
                <input
                  v-model="header.name"
                  type="text"
                  class="input input--compact"
                  data-test="response-header-name"
                  placeholder="X-Response-Header"
                  :aria-invalid="r1Errors.response_headers ? 'true' : undefined"
                  @input="clearR1Errors('response_headers')"
                >
                <input
                  v-model="header.value"
                  type="text"
                  class="input input--compact"
                  data-test="response-header-value"
                  :disabled="header.operation === 'delete'"
                  :placeholder="header.operation === 'delete' ? t('ruleWorkbench.headers.deleteNoValuePlaceholder') : t('ruleWorkbench.headers.valuePlaceholder')"
                  @input="clearR1Errors('response_headers')"
                >
                <button
                  type="button"
                  class="btn btn--icon btn--danger-ghost"
                  :title="t('ruleWorkbench.headers.removeResponseHeader')"
                  :aria-label="t('ruleWorkbench.headers.removeResponseHeader')"
                  @click="removeResponseHeader(index)"
                >
                  <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                    <polyline points="3 6 5 6 21 6" />
                    <path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2" />
                  </svg>
                </button>
              </div>
            </div>
            <FieldError v-if="r1Errors.response_headers">{{ r1Errors.response_headers }}</FieldError>
          </div>
        </WorkbenchSection>

        <!-- Module 3: Upstream & Proxy Tuning -->
        <WorkbenchSection
          :ref="(el) => setSectionRef('upstream', el)"
          v-model="openSections.upstream"
          section-id="upstream"
          data-test="workbench-section-upstream"
          :title="t('ruleWorkbench.sections.upstream.title')"
          :summary="t('ruleWorkbench.sections.upstream.summary')"
          :configured-count="upstreamConfiguredCount"
          :has-error="sectionErrors.upstream"
        >
          <template #icon>
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <circle cx="12" cy="12" r="3" />
              <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z" />
            </svg>
          </template>

          <!-- Proxy Behavior -->
          <div class="subcard">
            <div class="subcard__head">
              <h4 class="subcard__title">{{ t('ruleWorkbench.upstream.proxyBehaviorTitle') }}</h4>
            </div>

            <div class="option-list">
              <label class="option-row" :class="{ 'option-row--active': form.rillight_acceleration }">
                <input v-model="form.rillight_acceleration" name="rillight_acceleration" type="checkbox" class="toggle__input">
                <span class="toggle__slider" aria-hidden="true" />
                <span class="option-row__content">
                  <span class="option-row__label">{{ t('ruleWorkbench.upstream.rillightLabel') }}</span>
                  <span class="option-row__desc">{{ t('ruleWorkbench.upstream.rillightDesc') }}</span>
                </span>
              </label>

              <label class="option-row" :class="{ 'option-row--active': form.proxy_redirect }">
                <input v-model="form.proxy_redirect" type="checkbox" class="toggle__input">
                <span class="toggle__slider" aria-hidden="true" />
                <span class="option-row__content">
                  <span class="option-row__label">{{ t('ruleWorkbench.upstream.proxyRedirectLabel') }}</span>
                  <span class="option-row__desc">{{ t('ruleWorkbench.upstream.proxyRedirectDesc') }}</span>
                </span>
              </label>

              <label
                class="option-row"
                :class="{
                  'option-row--active': form.pass_proxy_headers,
                  'option-row--disabled': proxyHeadersGloballyDisabled
                }"
              >
                <input
                  v-model="form.pass_proxy_headers"
                  type="checkbox"
                  class="toggle__input"
                  :disabled="proxyHeadersGloballyDisabled"
                >
                <span class="toggle__slider" aria-hidden="true" />
                <span class="option-row__content">
                  <span class="option-row__label">{{ t('ruleWorkbench.upstream.passProxyHeadersLabel') }}</span>
                  <span class="option-row__desc">{{ t('ruleWorkbench.upstream.passProxyHeadersDesc') }}</span>
                </span>
              </label>
            </div>

            <div v-if="proxyHeadersGloballyDisabled" class="inline-notice inline-notice--warn">
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                <circle cx="12" cy="12" r="10" />
                <line x1="12" y1="8" x2="12" y2="12" />
                <line x1="12" y1="16" x2="12.01" y2="16" />
              </svg>
              <span>{{ t('ruleWorkbench.upstream.passProxyHeadersGlobalDisabled') }}</span>
            </div>

            <div class="form-group form-group--block">
              <label class="form-label">{{ t('ruleWorkbench.upstream.lbLabel') }}</label>
              <BaseSelect
                v-model="form.load_balancing.strategy"
                name="load-balancing-strategy"
                :aria-label="t('ruleWorkbench.upstream.lbLabel')"
                class="rule-form__select"
                :options="LB_STRATEGY_OPTIONS"
              />
              <p class="field-hint">{{ t('ruleWorkbench.upstream.lbHint') }}</p>
            </div>
          </div>

          <!-- Upstream TLS & Timeouts -->
          <div class="subcard" data-test="upstream-tls-timeouts-card">
            <div class="subcard__head">
              <h4 class="subcard__title">{{ t('ruleWorkbench.upstream.tlsTimeoutsTitle') }}</h4>
              <p class="subcard__desc">{{ t('ruleWorkbench.upstream.tlsTimeoutsDesc') }}</p>
            </div>

            <label class="option-row" :class="{ 'option-row--active': form.upstream_tls.insecure_skip_verify }">
              <input
                v-model="form.upstream_tls.insecure_skip_verify"
                name="upstream_tls_insecure"
                type="checkbox"
                class="toggle__input"
                @change="clearR1Errors('upstream')"
              >
              <span class="toggle__slider" aria-hidden="true" />
              <span class="option-row__content">
                <span class="option-row__label">{{ t('ruleWorkbench.upstream.tlsInsecureLabel') }}</span>
                <span class="option-row__desc">{{ t('ruleWorkbench.upstream.tlsInsecureDesc') }}</span>
              </span>
            </label>

            <div class="form-group form-group--block">
              <label for="upstream-tls-server-name" class="form-label">{{ t('ruleWorkbench.upstream.tlsSniLabel') }}</label>
              <input
                id="upstream-tls-server-name"
                v-model="form.upstream_tls.server_name"
                type="text"
                class="input input--compact"
                :placeholder="t('ruleWorkbench.upstream.tlsSniPlaceholder')"
                :aria-invalid="r1Errors.upstream ? 'true' : undefined"
                @input="clearR1Errors('upstream')"
              >
            </div>

            <div class="form-row form-row--three">
              <div class="form-group">
                <label for="timeout-dial-ms" class="form-label">{{ t('ruleWorkbench.upstream.timeoutDial') }}</label>
                <input
                  id="timeout-dial-ms"
                  v-model="form.timeouts.dial_ms"
                  type="number"
                  min="0"
                  max="3600000"
                  class="input input--compact"
                  :placeholder="t('ruleWorkbench.upstream.timeoutDefaultPlaceholder')"
                  :aria-invalid="r1Errors.upstream ? 'true' : undefined"
                  @input="clearR1Errors('upstream')"
                >
              </div>
              <div class="form-group">
                <label for="timeout-tls-ms" class="form-label">{{ t('ruleWorkbench.upstream.timeoutTls') }}</label>
                <input
                  id="timeout-tls-ms"
                  v-model="form.timeouts.tls_handshake_ms"
                  type="number"
                  min="0"
                  max="3600000"
                  class="input input--compact"
                  :placeholder="t('ruleWorkbench.upstream.timeoutDefaultPlaceholder')"
                  :aria-invalid="r1Errors.upstream ? 'true' : undefined"
                  @input="clearR1Errors('upstream')"
                >
              </div>
              <div class="form-group">
                <label for="timeout-response-header-ms" class="form-label">{{ t('ruleWorkbench.upstream.timeoutRespHeader') }}</label>
                <input
                  id="timeout-response-header-ms"
                  v-model="form.timeouts.response_header_ms"
                  type="number"
                  min="0"
                  max="3600000"
                  class="input input--compact"
                  :placeholder="t('ruleWorkbench.upstream.timeoutDefaultPlaceholder')"
                  :aria-invalid="r1Errors.upstream ? 'true' : undefined"
                  @input="clearR1Errors('upstream')"
                >
              </div>
            </div>
            <FieldError v-if="r1Errors.upstream">{{ r1Errors.upstream }}</FieldError>
          </div>

          <!-- User-Agent -->
          <div class="subcard">
            <div class="subcard__head">
              <h4 class="subcard__title">{{ t('ruleWorkbench.upstream.uaTitle') }}</h4>
              <p class="subcard__desc">{{ t('ruleWorkbench.upstream.uaDesc') }}</p>
            </div>

            <div class="form-row">
              <div class="form-group">
                <label for="ua-preset" class="form-label">{{ t('ruleWorkbench.upstream.uaPresetLabel') }}</label>
                <BaseSelect
                  id="ua-preset"
                  v-model="selectedUserAgentPreset"
                  name="ua-preset"
                  :aria-label="t('ruleWorkbench.upstream.uaPresetAria')"
                  class="rule-form__select"
                  :options="UA_PRESET_OPTIONS"
                />
              </div>

              <div class="form-group">
                <label for="user-agent" class="form-label">{{ t('ruleWorkbench.upstream.uaCustomLabel') }}</label>
                <input
                  id="user-agent"
                  v-model="form.user_agent"
                  type="text"
                  class="input input--compact"
                  :placeholder="t('ruleWorkbench.upstream.uaCustomPlaceholder')"
                  @input="errors.submit = ''"
                >
              </div>
            </div>
          </div>

          <!-- Custom Request Headers -->
          <div class="subcard" data-test="custom-request-headers-card">
            <div class="split-row">
              <div class="subcard__head">
                <h4 class="subcard__title">{{ t('ruleWorkbench.upstream.customHeadersTitle') }}</h4>
                <p class="subcard__desc">{{ t('ruleWorkbench.upstream.customHeadersDesc') }}</p>
              </div>
              <button
                type="button"
                class="btn btn--secondary btn--sm"
                data-test="add-custom-header"
                @click="addCustomHeader"
              >
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                  <line x1="12" y1="5" x2="12" y2="19" />
                  <line x1="5" y1="12" x2="19" y2="12" />
                </svg>
                {{ t('ruleWorkbench.upstream.addCustomHeader') }}
              </button>
            </div>

            <div v-if="form.custom_headers.length" class="kv-table">
              <div class="kv-table__head">
                <span>{{ t('ruleWorkbench.headers.nameCol') }}</span>
                <span>{{ t('ruleWorkbench.headers.valueCol') }}</span>
                <span />
              </div>
              <div
                v-for="(header, index) in form.custom_headers"
                :key="`header-${index}`"
                class="kv-table__row"
              >
                <div class="kv-table__cell">
                  <input
                    v-model="header.name"
                    type="text"
                    class="input input--compact"
                    :class="{ 'input--error': headerErrors[index]?.name }"
                    placeholder="X-Custom-Header"
                    :aria-invalid="headerErrors[index]?.name ? 'true' : undefined"
                    @input="handleCustomHeaderNameInput(index)"
                  >
                  <FieldError v-if="headerErrors[index]?.name">{{ headerErrors[index].name }}</FieldError>
                </div>
                <div class="kv-table__cell">
                  <input
                    v-model="header.value"
                    type="text"
                    class="input input--compact"
                    :class="{ 'input--error': headerErrors[index]?.value }"
                    placeholder="value"
                    :aria-invalid="headerErrors[index]?.value ? 'true' : undefined"
                    @input="clearHeaderFieldError(index, 'value')"
                  >
                  <FieldError v-if="headerErrors[index]?.value">{{ headerErrors[index].value }}</FieldError>
                </div>
                <button
                  type="button"
                  class="btn btn--icon btn--danger-ghost"
                  :title="t('ruleWorkbench.upstream.removeCustomHeader')"
                  :aria-label="t('ruleWorkbench.upstream.removeCustomHeader')"
                  @click="removeCustomHeader(index)"
                >
                  <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                    <polyline points="3 6 5 6 21 6" />
                    <path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2" />
                  </svg>
                </button>
              </div>
            </div>
            <p v-else class="empty-inline">{{ t('ruleWorkbench.upstream.customHeadersEmpty') }}</p>
          </div>
        </WorkbenchSection>

        <!-- Module 4: Relay Chain, Egress & Logging -->
        <WorkbenchSection
          :ref="(el) => setSectionRef('routing', el)"
          v-model="openSections.routing"
          section-id="routing"
          data-test="workbench-section-routing"
          :title="t('ruleWorkbench.sections.routing.title')"
          :summary="t('ruleWorkbench.sections.routing.summary')"
          :configured-count="routingConfiguredCount"
          :has-error="sectionErrors.routing"
        >
          <template #icon>
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <circle cx="18" cy="5" r="3" />
              <circle cx="6" cy="12" r="3" />
              <circle cx="18" cy="19" r="3" />
              <line x1="8.59" y1="13.51" x2="15.42" y2="17.49" />
              <line x1="15.41" y1="6.51" x2="8.59" y2="10.49" />
            </svg>
          </template>

          <div v-if="!relayListeners.length" class="inline-notice inline-notice--warn">
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
              <path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z" />
              <line x1="12" y1="9" x2="12" y2="13" />
              <line x1="12" y1="17" x2="12.01" y2="17" />
            </svg>
            <span>{{ t('ruleWorkbench.routing.noRelayWarning') }}</span>
          </div>
          <div v-else-if="!hasRelayConfig" class="inline-notice inline-notice--info">
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
              <circle cx="12" cy="12" r="10" />
              <line x1="12" y1="16" x2="12" y2="12" />
              <line x1="12" y1="8" x2="12.01" y2="8" />
            </svg>
            <span>{{ t('ruleWorkbench.routing.directInfo') }}</span>
          </div>

          <!-- Relay Chain -->
          <div class="subcard">
            <div class="split-row">
              <div class="subcard__head">
                <h4 class="subcard__title">{{ t('ruleWorkbench.routing.relayTitle') }}</h4>
                <p class="subcard__desc">{{ t('ruleWorkbench.routing.relayDesc') }}</p>
              </div>
              <a
                v-if="relayListeners.length"
                :href="relayListenersHref"
                class="relay-link"
                data-test="manage-relay-listeners"
                @click="handleManageListenersClick"
              >
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                  <path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6" />
                  <polyline points="15 3 21 3 21 9" />
                  <line x1="10" y1="14" x2="21" y2="3" />
                </svg>
                {{ t('ruleWorkbench.routing.manageListeners') }}
              </a>
            </div>

            <RelayChainInput v-model="form.relay_layers" :listeners="relayListeners" />

            <div class="obfs-row">
              <div class="subcard__head">
                <span class="form-label">{{ t('ruleWorkbench.routing.obfsTitle') }}</span>
                <p class="subcard__desc">{{ t('ruleWorkbench.routing.obfsDesc') }}</p>
              </div>
              <label class="toggle toggle--inline" :class="{ 'toggle--active': form.relay_obfs, 'toggle--disabled': relayObfsDisabled }">
                <input
                  v-model="form.relay_obfs"
                  type="checkbox"
                  class="toggle__input"
                  :disabled="relayObfsDisabled"
                >
                <span class="toggle__slider" aria-hidden="true" />
                <span class="toggle__label">{{ t('ruleWorkbench.routing.obfsEnable') }}</span>
              </label>
            </div>
            <p class="field-hint">
              {{ relayObfsDisabled ? relayObfsUnsupportedReason : t('ruleWorkbench.routing.obfsLatencyHint') }}
            </p>
          </div>

          <!-- Egress Profile & Access Log -->
          <div class="subcard">
            <div class="form-row">
              <div class="form-group">
                <label class="form-label">{{ t('ruleWorkbench.routing.egressLabel') }}</label>
                <BaseSelect
                  v-model="egressProfileModel"
                  name="egress-profile"
                  :aria-label="t('ruleWorkbench.routing.egressLabel')"
                  class="rule-form__select"
                  :options="egressProfileOptions"
                />
                <p class="field-hint">{{ t('ruleWorkbench.routing.egressHint') }}</p>
              </div>

              <div class="form-group">
                <label class="form-label">{{ t('ruleWorkbench.routing.accessLogLabel') }}</label>
                <BaseSelect
                  v-model="form.access_log_mode"
                  name="access-log-mode"
                  :aria-label="t('ruleWorkbench.routing.accessLogLabel')"
                  class="rule-form__select"
                  :options="ACCESS_LOG_MODE_OPTIONS"
                />
                <p class="field-hint">{{ t('ruleWorkbench.routing.accessLogHint') }}</p>
              </div>
            </div>
          </div>
        </WorkbenchSection>
      </div>
    </div>

    <!-- Sticky Footer -->
    <div class="rule-form__footer">
      <FieldError v-if="errors.submit" block class="rule-form__submit-error">{{ errors.submit }}</FieldError>
      <div class="rule-form__footer-actions">
        <button
          type="button"
          class="btn btn--secondary"
          :disabled="isLoading"
          @click="emit('cancel')"
        >
          {{ t('ruleWorkbench.footer.cancel') }}
        </button>
        <button
          type="submit"
          class="btn btn--primary rule-form__submit"
          :disabled="isLoading"
        >
          <span v-if="isLoading" class="spinner spinner--sm" />
          <span v-else>{{ isEdit ? t('ruleWorkbench.footer.saveAndPublish') : t('ruleWorkbench.footer.publishRule') }}</span>
        </button>
      </div>
    </div>

    <ConfirmDialog
      v-model="relayLinkGuard.confirmOpen.value"
      :title="relayLinkGuard.confirmTitle.value"
      :message="relayLinkGuard.confirmMessage.value"
      :confirm-text="relayLinkGuard.confirmText.value"
      :cancel-text="relayLinkGuard.cancelText.value"
      tone="danger"
      data-test="rule-form-leave-confirm"
      @confirm="relayLinkGuard.confirmLeave()"
      @cancel="relayLinkGuard.cancelLeave()"
    />
  </form>
</template>

<script setup>
import { computed, inject, nextTick, reactive, ref, watch } from 'vue'
import { routerKey } from 'vue-router'
import { useQuery } from '@tanstack/vue-query'
import { formatRuleMutationError, useCreateRule, useUpdateRule } from '../hooks/useRules'
import { useAllRelayListeners } from '../hooks/useRelayListeners'
import { useEgressProfiles } from '../hooks/useEgressProfiles'
import { useAgent } from '../context/AgentContext'
import { fetchHTTPBackendProviders } from '../api'
import { useDirtySnapshot, useUnsavedGuard } from '../composables/useUnsavedGuard'
import { useI18n } from '../i18n'
import { useAutoI18n } from '../i18n/domTranslator'
import RelayChainInput from './RelayChainInput.vue'
import BaseSelect from './base/BaseSelect.vue'
import ConfirmDialog from './base/ConfirmDialog.vue'
import FieldError from './base/FieldError.vue'
import WorkbenchSection from './base/WorkbenchSection.vue'
import InlinePluginCapabilityCard from './plugins/InlinePluginCapabilityCard.vue'
import RuleFlowPreview from './rules/RuleFlowPreview.vue'

const { t } = useI18n()

const RULE_SECURITY_PLUGIN_IDS = ['waf', 'ip-policy', 'rate-limit']

const URL_PROTOCOL_OPTIONS = [
  { value: 'https://', label: 'https://' },
  { value: 'http://', label: 'http://' }
]

const LB_STRATEGY_OPTIONS = computed(() => [
  { value: 'adaptive', label: t('ruleWorkbench.upstream.lbAdaptive') },
  { value: 'round_robin', label: t('ruleWorkbench.upstream.lbRoundRobin') },
  { value: 'random', label: t('ruleWorkbench.upstream.lbRandom') }
])

const REDIRECT_STATUS_OPTIONS = computed(() => [
  { value: '301', label: t('ruleWorkbench.core.redirect301') },
  { value: '308', label: t('ruleWorkbench.core.redirect308') }
])

const HTTP3_MODE_OPTIONS = computed(() => [
  { value: 'inherit', label: t('ruleWorkbench.core.http3Inherit') },
  { value: 'enabled', label: t('ruleWorkbench.core.http3Enabled') },
  { value: 'disabled', label: t('ruleWorkbench.core.http3Disabled') }
])

const ACCESS_LOG_MODE_OPTIONS = computed(() => [
  { value: 'inherit', label: t('ruleWorkbench.routing.accessLogInherit') },
  { value: 'enabled', label: t('ruleWorkbench.routing.accessLogEnabled') },
  { value: 'disabled', label: t('ruleWorkbench.routing.accessLogDisabled') }
])

const X_FRAME_OPTIONS = computed(() => [
  { value: '', label: t('ruleWorkbench.headers.notSet') },
  { value: 'DENY', label: 'DENY' },
  { value: 'SAMEORIGIN', label: 'SAMEORIGIN' }
])

const REFERRER_POLICY_OPTIONS = computed(() => [
  { value: '', label: t('ruleWorkbench.headers.notSet') },
  { value: 'strict-origin-when-cross-origin', label: 'strict-origin-when-cross-origin' },
  { value: 'no-referrer', label: 'no-referrer' },
  { value: 'same-origin', label: 'same-origin' },
  { value: 'no-referrer-when-downgrade', label: 'no-referrer-when-downgrade' }
])

const RESPONSE_HEADER_OP_OPTIONS = computed(() => [
  { value: 'set', label: t('ruleWorkbench.headers.opSet') },
  { value: 'add', label: t('ruleWorkbench.headers.opAdd') },
  { value: 'delete', label: t('ruleWorkbench.headers.opDelete') }
])

const UA_PRESETS = computed(() => [
  { id: 'custom', label: t('ruleWorkbench.upstream.uaPresetCustom'), value: '' },
  { id: 'chrome', label: 'Chrome', value: 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Safari/537.36' },
  { id: 'rodel', label: t('ruleWorkbench.upstream.uaPresetRodel'), value: 'RodelPlayer' },
  { id: 'hills', label: 'Hills', value: 'Hills' },
  { id: 'senplayer', label: 'SenPlayer', value: 'SenPlayer' }
])
const UA_PRESET_OPTIONS = computed(() => UA_PRESETS.value.map((preset) => ({ value: preset.id, label: preset.label })))

const SCENE_PRESETS = computed(() => [
  {
    id: 'https-site',
    name: t('ruleWorkbench.presets.httpsSite'),
    desc: t('ruleWorkbench.presets.httpsSiteDesc')
  },
  {
    id: 'media-server',
    name: t('ruleWorkbench.presets.mediaServer'),
    desc: t('ruleWorkbench.presets.mediaServerDesc')
  },
  {
    id: 'intranet-http',
    name: t('ruleWorkbench.presets.intranetHttp'),
    desc: t('ruleWorkbench.presets.intranetHttpDesc')
  }
])

const HEADER_NAME_PATTERN = /^[!#$%&'*+.^_`|~0-9A-Za-z-]+$/
const SUPPORTED_HTTP_STRATEGIES = new Set(['adaptive', 'round_robin', 'random'])

const props = defineProps({
  initialData: { type: Object, default: null },
  agentId: { type: [String, Object], required: true }
})

const emit = defineEmits(['success', 'cancel', 'dirty-change', 'navigate-listeners'])

const router = inject(routerKey, null)

const relayListenersHref = computed(() => {
  try {
    return router?.resolve?.('/relay-listeners')?.href || '/relay-listeners'
  } catch {
    return '/relay-listeners'
  }
})

const { systemInfo } = useAgent()

const resolvedAgentId = computed(() => String(props.agentId?.value ?? props.agentId ?? '').trim())
const createRule = useCreateRule(resolvedAgentId)
const updateRule = useUpdateRule(resolvedAgentId)
const { data: relayListenersData } = useAllRelayListeners()
const { data: egressProfilesData } = useEgressProfiles()
const {
  data: providerCatalogResult,
  isLoading: providerQueryLoading,
  isFetching: providerQueryFetching,
  isError: providerQueryError,
  isSuccess: providerQuerySuccess,
  error: providerQueryFailure,
  refetch: refetchProviderCatalog
} = useQuery({
  queryKey: computed(() => ['rule-form-http-backend-providers', resolvedAgentId.value]),
  enabled: computed(() => Boolean(resolvedAgentId.value)),
  queryFn: async () => {
    const agentId = resolvedAgentId.value
    return { agentId, providers: await fetchHTTPBackendProviders(agentId) }
  }
})

const isEdit = computed(() => !!props.initialData?.id)
const isCreateMode = computed(() => !props.initialData)
const isLoading = computed(() => createRule.isPending.value || updateRule.isPending.value)
const proxyHeadersGloballyDisabled = computed(() => systemInfo.value?.proxy_headers_globally_disabled === true)
const relayListeners = computed(() => relayListenersData.value ?? [])
const egressProfiles = computed(() => egressProfilesData.value ?? [])
const enabledEgressProfiles = computed(() => egressProfiles.value.filter((profile) => {
  const id = Number(profile.id)
  return Number.isInteger(id) && id > 0 && profile.enabled !== false
}))

const providerCatalogCurrent = computed(() => (
  providerQuerySuccess.value === true
  && String(providerCatalogResult.value?.agentId || '') === resolvedAgentId.value
))
const providerCatalogReady = computed(() => (
  providerCatalogCurrent.value
  && providerQueryFetching.value !== true
  && providerQueryError.value !== true
))
const providersLoading = computed(() => Boolean(resolvedAgentId.value) && (
  providerQueryLoading.value === true
  || providerQueryFetching.value === true
  || (!providerCatalogCurrent.value && providerQueryError.value !== true)
))
const providerCatalogError = computed(() => (
  providerQueryError.value === true
  && !providersLoading.value
))
const providerCatalogErrorTitle = computed(() => String(providerQueryFailure.value?.message || '').trim())
const providerOptions = computed(() => {
  if (!providerCatalogReady.value) return []
  const providers = Array.isArray(providerCatalogResult.value?.providers) ? providerCatalogResult.value.providers : []
  const current = form.value.provider_ref
  if (!current || providers.some((provider) => providerKey(provider) === form.value.provider_key)) return providers
  return [...providers, {
    instance_id: current.instance_id,
    provider_id: current.provider_id,
    display_name: `${current.instance_id} / ${current.provider_id}`,
    state: 'unavailable'
  }]
})
const showBackendMode = computed(() => (
  !providerCatalogReady.value
  || providerOptions.value.length > 0
  || form.value.backend_mode === 'provider'
))
const selectedProvider = computed(() => {
  if (!providerCatalogReady.value) return null
  const selected = providerOptions.value.find((provider) => providerKey(provider) === form.value.provider_key)
  return selected?.state === 'active' ? selected : null
})
const providerSelectOptions = computed(() => [
  {
    value: '',
    label: providersLoading.value
      ? t('ruleWorkbench.core.providerLoading')
      : t('ruleWorkbench.core.providerPlaceholder')
  },
  ...providerOptions.value.map((provider) => ({
    value: providerKey(provider),
    label: `${providerLabel(provider)}${provider.state === 'active' ? '' : t('ruleWorkbench.core.providerUnavailableSuffix')}`,
    disabled: provider.state !== 'active'
  }))
])

const egressProfileOptions = computed(() => [
  { value: '0', label: t('ruleWorkbench.routing.egressDirect') },
  ...enabledEgressProfiles.value.map((profile) => ({
    value: String(Number(profile.id)),
    label: `${profile.name || profile.id} (${profile.type})`
  }))
])
const egressProfileModel = computed({
  get() {
    return String(Number(form.value.egress_profile_id) || 0)
  },
  set(value) {
    form.value.egress_profile_id = Number(value) || 0
    errors.value.submit = ''
  }
})
const selectedEgressProfileID = computed(() => {
  const id = Number(form.value.egress_profile_id)
  if (!Number.isInteger(id) || id <= 0) return null
  return enabledEgressProfiles.value.some((profile) => Number(profile.id) === id) ? id : null
})

let backendIdCounter = 0

const form = ref(createDefaultForm())
const tagInput = ref('')
const headerErrors = ref([])
const shouldValidateCustomHeaders = ref(false)
const activePreset = ref('')
const openSections = reactive({
  security: false,
  headers: false,
  upstream: false,
  routing: false
})
const securitySectionEverOpened = ref(false)
const sectionRefs = {}

function setSectionRef(key, el) {
  if (el) sectionRefs[key] = el
  else delete sectionRefs[key]
}

watch(
  () => openSections.security,
  (isOpen) => {
    if (isOpen) securitySectionEverOpened.value = true
  }
)

const errors = ref({
  frontend_url: '',
  backend: '',
  submit: ''
})
const r1Errors = ref({
  basic_auth: '',
  security_headers: '',
  cors: '',
  cors_max_age: '',
  response_headers: '',
  upstream: ''
})
const dragState = ref({ from: -1, to: -1 })
const frontendProtocol = ref('https://')
const formRef = ref(null)
useAutoI18n(formRef)

const activePresetNotice = computed(() => {
  if (!activePreset.value) return ''
  const matched = SCENE_PRESETS.value.find((item) => item.id === activePreset.value)
  return matched ? t('ruleWorkbench.presets.applied', { name: matched.name }) : ''
})

function applyScenePreset(presetId) {
  activePreset.value = presetId
  errors.value.submit = ''
  if (presetId === 'https-site') {
    handleFrontendProtocolChange('https://')
    form.value.redirect_http_to_https = true
    form.value.redirect_http_status = '301'
    form.value.security_headers.x_frame_options = 'SAMEORIGIN'
    form.value.rillight_acceleration = false
  } else if (presetId === 'media-server') {
    handleFrontendProtocolChange('https://')
    form.value.redirect_http_to_https = true
    form.value.redirect_http_status = '301'
    form.value.rillight_acceleration = true
    if (!proxyHeadersGloballyDisabled.value) {
      form.value.pass_proxy_headers = true
    }
  } else if (presetId === 'intranet-http') {
    handleFrontendProtocolChange('http://')
    form.value.redirect_http_to_https = false
    form.value.http3_mode = 'inherit'
    form.value.rillight_acceleration = false
    form.value.security_headers.x_frame_options = ''
  }
}

async function jumpToSection(sectionKey) {
  if (!(sectionKey in openSections)) return
  openSections[sectionKey] = true
  await nextTick()
  sectionRefs[sectionKey]?.scrollIntoView?.({ behavior: 'smooth', block: 'nearest' })
}

const configuredCustomHeaderCount = computed(() => {
  return form.value.custom_headers.reduce((count, item) => {
    const name = String(item?.name || '').trim()
    const value = item?.value == null ? '' : String(item.value).trim()
    return count + (name || value ? 1 : 0)
  }, 0)
})

const hasRelayConfig = computed(() => {
  return Array.isArray(form.value.relay_layers) && form.value.relay_layers.length > 0
})

const relayHopCount = computed(() => {
  if (!Array.isArray(form.value.relay_layers)) return 0
  return form.value.relay_layers.filter((layer) => Array.isArray(layer) && layer.length > 0).length
})

const securityConfiguredCount = computed(() => (
  (form.value.basic_auth.enabled ? 1 : 0)
  + (form.value.policy_ref?.id ? 1 : 0)
))

const hasSecurityHeadersConfig = computed(() => (
  form.value.security_headers.hsts
  || Boolean(form.value.security_headers.x_frame_options)
  || Boolean(form.value.security_headers.referrer_policy)
))

const headersConfiguredCount = computed(() => (
  (hasSecurityHeadersConfig.value ? 1 : 0)
  + (form.value.cors.enabled ? 1 : 0)
  + (form.value.response_headers.length > 0 ? 1 : 0)
))

const hasUpstreamTlsConfig = computed(() => (
  form.value.upstream_tls.insecure_skip_verify
  || Boolean(form.value.upstream_tls.server_name.trim())
))

const hasTimeoutConfig = computed(() => (
  Number(form.value.timeouts.dial_ms) > 0
  || Number(form.value.timeouts.tls_handshake_ms) > 0
  || Number(form.value.timeouts.response_header_ms) > 0
))

const upstreamConfiguredCount = computed(() => (
  (form.value.rillight_acceleration ? 1 : 0)
  + (form.value.proxy_redirect === false ? 1 : 0)
  + (form.value.pass_proxy_headers === true ? 1 : 0)
  + (form.value.load_balancing?.strategy && form.value.load_balancing.strategy !== 'adaptive' ? 1 : 0)
  + (hasUpstreamTlsConfig.value ? 1 : 0)
  + (hasTimeoutConfig.value ? 1 : 0)
  + (form.value.user_agent.trim() ? 1 : 0)
  + (configuredCustomHeaderCount.value > 0 ? 1 : 0)
))

const routingConfiguredCount = computed(() => (
  (hasRelayConfig.value ? 1 : 0)
  + ((Number(form.value.egress_profile_id) || 0) > 0 ? 1 : 0)
  + (form.value.access_log_mode !== 'inherit' ? 1 : 0)
))

const sectionErrors = computed(() => ({
  security: Boolean(r1Errors.value.basic_auth),
  headers: Boolean(r1Errors.value.security_headers || r1Errors.value.cors || r1Errors.value.cors_max_age || r1Errors.value.response_headers),
  upstream: Boolean(r1Errors.value.upstream) || headerErrors.value.some((item) => Boolean(item?.name || item?.value)),
  routing: false
}))

const validBackendUrls = computed(() => (
  form.value.backends
    .map((backend) => String(backend?.url || '').trim())
    .filter(Boolean)
))
const primaryBackendUrl = computed(() => validBackendUrls.value[0] || '')
const validBackendCount = computed(() => validBackendUrls.value.length)
const lbStrategyShortLabel = computed(() => {
  const strategy = form.value.load_balancing?.strategy || 'adaptive'
  return LB_STRATEGY_OPTIONS.value.find((item) => item.value === strategy)?.label || strategy
})

const flowCapabilities = computed(() => {
  const items = []
  if (form.value.basic_auth.enabled) {
    items.push({
      id: 'basic-auth',
      label: t('ruleWorkbench.flow.basicAuth'),
      section: 'security',
      sectionTitle: t('ruleWorkbench.sections.security.title'),
      tone: 'primary'
    })
  }
  if (form.value.policy_ref?.id) {
    items.push({
      id: 'security-plugin',
      label: t('ruleWorkbench.flow.securityPlugin'),
      section: 'security',
      sectionTitle: t('ruleWorkbench.sections.security.title'),
      tone: 'primary'
    })
  }
  if (hasSecurityHeadersConfig.value) {
    items.push({
      id: 'security-headers',
      label: t('ruleWorkbench.flow.securityHeaders'),
      section: 'headers',
      sectionTitle: t('ruleWorkbench.sections.headers.title'),
      tone: 'info'
    })
  }
  if (form.value.cors.enabled) {
    items.push({
      id: 'cors',
      label: t('ruleWorkbench.flow.cors'),
      section: 'headers',
      sectionTitle: t('ruleWorkbench.sections.headers.title'),
      tone: 'info'
    })
  }
  if (form.value.response_headers.length > 0) {
    items.push({
      id: 'response-headers',
      label: t('ruleWorkbench.flow.responseHeaders'),
      section: 'headers',
      sectionTitle: t('ruleWorkbench.sections.headers.title'),
      tone: 'info'
    })
  }
  if (upstreamConfiguredCount.value > 0) {
    items.push({
      id: 'upstream-tuning',
      label: t('ruleWorkbench.flow.upstreamTuning'),
      section: 'upstream',
      sectionTitle: t('ruleWorkbench.sections.upstream.title'),
      tone: 'info'
    })
  }
  if (relayHopCount.value > 0) {
    items.push({
      id: 'relay',
      label: t('ruleWorkbench.flow.relayHops', { count: relayHopCount.value }),
      section: 'routing',
      sectionTitle: t('ruleWorkbench.sections.routing.title'),
      tone: 'success'
    })
  }
  if ((Number(form.value.egress_profile_id) || 0) > 0) {
    items.push({
      id: 'egress',
      label: t('ruleWorkbench.flow.egress'),
      section: 'routing',
      sectionTitle: t('ruleWorkbench.sections.routing.title'),
      tone: 'success'
    })
  }
  return items
})

const { isDirty, markClean } = useDirtySnapshot(() => ({
  frontend_url: form.value.frontend_url,
  frontendProtocol: frontendProtocol.value,
  backend_mode: form.value.backend_mode,
  backends: form.value.backends.map((b) => ({ url: b.url, _protocol: b._protocol })),
  provider_key: form.value.provider_key,
  strategy: form.value.load_balancing?.strategy,
  tags: form.value.tags,
  enabled: form.value.enabled,
  rillight_acceleration: form.value.rillight_acceleration,
  proxy_redirect: form.value.proxy_redirect,
  pass_proxy_headers: form.value.pass_proxy_headers,
  user_agent: form.value.user_agent,
  custom_headers: form.value.custom_headers,
  egress_profile_id: Number(form.value.egress_profile_id) || 0,
  redirect_http_to_https: form.value.redirect_http_to_https,
  redirect_http_status: form.value.redirect_http_status,
  http3_mode: form.value.http3_mode,
  access_log_mode: form.value.access_log_mode,
  basic_auth: form.value.basic_auth,
  response_headers: form.value.response_headers,
  security_headers: form.value.security_headers,
  cors: form.value.cors,
  upstream_tls: form.value.upstream_tls,
  timeouts: form.value.timeouts,
  policy_ref: form.value.policy_ref?.id || '',
  relay_layers: form.value.relay_layers,
  relay_obfs: form.value.relay_obfs
}))

const relayLinkGuard = useUnsavedGuard({ isDirty })

watch(isDirty, (dirty) => {
  emit('dirty-change', dirty)
}, { immediate: true })

defineExpose({
  isDirty,
  markClean
})

function handleManageListenersClick(event) {
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) {
    return
  }
  event.preventDefault()
  relayLinkGuard.requestLeave(() => {
    markClean()
    emit('navigate-listeners')
    router?.push?.('/relay-listeners')
  })
}

async function focusFirstInvalidField() {
  await nextTick()
  const field = formRef.value?.querySelector?.('[aria-invalid="true"]')
  if (!field) return
  if (typeof field.scrollIntoView === 'function') {
    field.scrollIntoView({ block: 'center', behavior: 'smooth' })
  }
  field.focus?.({ preventScroll: true })
}

function describeSubmitError(error) {
  const formatted = formatRuleMutationError(error)
  const message = formatted?.response?.data?.message || formatted?.message || ''
  return String(message || '').trim() || t('ruleWorkbench.validation.saveFailed')
}

function onDragStart(index) {
  dragState.value = { from: index, to: index }
}

function onDragOver(index) {
  if (dragState.value.from === -1) return
  dragState.value.to = index
}

function onDrop(index) {
  const from = dragState.value.from
  if (from === -1 || from === index) return
  const item = form.value.backends.splice(from, 1)[0]
  form.value.backends.splice(index, 0, item)
  dragState.value = { from: -1, to: -1 }
}

function onDragEnd() {
  dragState.value = { from: -1, to: -1 }
}

function getRelayLayers(value) {
  if (Array.isArray(value?.relay_layers) && value.relay_layers.length > 0) {
    return value.relay_layers
  }
  return []
}

const firstRelayListener = computed(() => {
  const layers = getRelayLayers(form.value)
  if (!layers.length || !layers[0]?.length) return null
  const listenerMap = new Map(relayListeners.value.map((listener) => [Number(listener.id), listener]))
  return listenerMap.get(Number(layers[0][0])) || null
})

const relayObfsUnsupportedReason = computed(() => {
  const layers = getRelayLayers(form.value)
  if (!layers.length || !layers[0]?.length) {
    return t('ruleWorkbench.routing.obfsReasonDirect')
  }
  if (!firstRelayListener.value) {
    return t('ruleWorkbench.routing.obfsReasonMissingFirst')
  }
  if (firstRelayListener.value.transport_mode !== 'tls_tcp') {
    return t('ruleWorkbench.routing.obfsReasonQuic')
  }
  return ''
})
const relayObfsDisabled = computed(() => Boolean(relayObfsUnsupportedReason.value))

const selectedUserAgentPreset = computed({
  get() {
    const matchedPreset = UA_PRESETS.value.find((preset) => (
      preset.id !== 'custom' && preset.value === form.value.user_agent
    ))
    return matchedPreset?.id || 'custom'
  },
  set(presetId) {
    const preset = UA_PRESETS.value.find((item) => item.id === presetId)
    if (!preset) return
    form.value.user_agent = preset.value
    errors.value.submit = ''
  }
})

watch(
  () => props.initialData,
  (value) => {
    form.value = createFormState(value)
    tagInput.value = ''
    headerErrors.value = form.value.custom_headers.map(() => ({ name: '', value: '' }))
    shouldValidateCustomHeaders.value = false
    activePreset.value = ''
    openSections.security = false
    openSections.headers = false
    openSections.upstream = false
    openSections.routing = false
    errors.value.frontend_url = ''
    errors.value.backend = ''
    errors.value.submit = ''
    r1Errors.value = { basic_auth: '', security_headers: '', cors: '', cors_max_age: '', response_headers: '', upstream: '' }
    const parsed = parseUrl(form.value.frontend_url)
    frontendProtocol.value = parsed.protocol
    markClean()
  },
  { immediate: true }
)

function handleFrontendProtocolChange(protocol) {
  frontendProtocol.value = protocol
  form.value.frontend_url = buildUrl(protocol, getUrlHost(form.value.frontend_url))
  updateAutoTags()
}

watch([() => form.value.relay_layers, firstRelayListener], ([relayLayers]) => {
  if (
    !Array.isArray(relayLayers)
    || relayLayers.length === 0
    || firstRelayListener.value?.transport_mode !== 'tls_tcp'
  ) {
    form.value.relay_obfs = false
  }
})

function createDefaultForm() {
  return {
    frontend_url: '',
    backend_mode: 'url',
    backends: [createBackend()],
    provider_key: '',
    provider_ref: null,
    initial_backends: [],
    initial_backend_mode: 'url',
    initial_provider_key: '',
    load_balancing: { strategy: 'adaptive' },
    tags: [],
    enabled: true,
    rillight_acceleration: false,
    proxy_redirect: true,
    pass_proxy_headers: false,
    user_agent: '',
    custom_headers: [],
    egress_profile_id: 0,
    redirect_http_to_https: false,
    redirect_http_status: '301',
    http3_mode: 'inherit',
    access_log_mode: 'inherit',
    basic_auth: {
      enabled: false,
      realm: '',
      users: []
    },
    response_headers: [],
    security_headers: {
      hsts: false,
      hsts_max_age: 31536000,
      hsts_include_subdomains: false,
      hsts_preload: false,
      x_frame_options: '',
      referrer_policy: ''
    },
    cors: {
      enabled: false,
      allow_origins_text: '',
      allow_methods_text: '',
      allow_headers_text: '',
      expose_headers_text: '',
      allow_credentials: false,
      max_age: 0
    },
    upstream_tls: {
      insecure_skip_verify: false,
      server_name: ''
    },
    timeouts: {
      dial_ms: '',
      tls_handshake_ms: '',
      response_header_ms: ''
    },
    policy_ref: null,
    relay_layers: [],
    relay_obfs: false
  }
}

function createBackend(data = {}) {
  const url = String(data?.url || '').trim()
  const parsed = parseUrl(url)
  const hasProtocol = /^https?:\/\//i.test(url)
  return {
    id: `http-backend-${Date.now()}-${backendIdCounter++}`,
    url,
    _protocol: hasProtocol ? parsed.protocol : 'https://'
  }
}

function normalizeHttpStrategy(value) {
  const strategy = String(value || '').trim().toLowerCase()
  return SUPPORTED_HTTP_STRATEGIES.has(strategy) ? strategy : 'adaptive'
}

function normalizeHttpBackends(initialData) {
  if (Array.isArray(initialData?.backends) && initialData.backends.length > 0) {
    const backends = initialData.backends
      .map((backend) => createBackend(backend))
      .filter((backend) => backend.url)
    if (backends.length > 0) return backends
  }
  return [createBackend()]
}

function normalizeProviderRef(initialData) {
  const backend = Array.isArray(initialData?.backends)
    ? initialData.backends.find((item) => item?.kind === 'plugin_provider')
    : null
  const instanceId = String(backend?.plugin_provider?.instance_id || '').trim()
  const providerId = String(backend?.plugin_provider?.provider_id || '').trim()
  return instanceId && providerId ? { instance_id: instanceId, provider_id: providerId } : null
}

function normalizeCanonicalHTTPBackends(initialData) {
  if (!Array.isArray(initialData?.backends)) return []
  return initialData.backends.map((backend) => {
    if (backend?.kind === 'plugin_provider') {
      const instanceId = String(backend?.plugin_provider?.instance_id || '').trim()
      const providerId = String(backend?.plugin_provider?.provider_id || '').trim()
      if (!instanceId || !providerId) return null
      return {
        kind: 'plugin_provider',
        plugin_provider: { instance_id: instanceId, provider_id: providerId }
      }
    }
    const url = String(backend?.url || '').trim()
    return url ? { url } : null
  }).filter(Boolean)
}

function normalizePolicyRef(value) {
  if (!value || typeof value !== 'object') return null
  const id = String(value.id || '').trim()
  if (!id) return null
  return value.overlay !== undefined ? { id, overlay: value.overlay } : { id }
}

function createFormState(initialData) {
  if (!initialData) {
    return createDefaultForm()
  }

  const providerRef = normalizeProviderRef(initialData)
  const initialBackends = normalizeCanonicalHTTPBackends(initialData)
  return {
    frontend_url: initialData.frontend_url || '',
    backend_mode: providerRef ? 'provider' : 'url',
    backends: normalizeHttpBackends(initialData),
    provider_key: providerRef ? providerKey(providerRef) : '',
    provider_ref: providerRef,
    initial_backends: initialBackends,
    initial_backend_mode: providerRef ? 'provider' : 'url',
    initial_provider_key: providerRef ? providerKey(providerRef) : '',
    load_balancing: {
      strategy: normalizeHttpStrategy(initialData.load_balancing?.strategy)
    },
    tags: Array.isArray(initialData.tags) ? [...initialData.tags] : [],
    enabled: initialData.enabled !== false,
    rillight_acceleration: initialData.rillight_acceleration === true,
    proxy_redirect: initialData.proxy_redirect !== false,
    pass_proxy_headers: initialData.pass_proxy_headers !== false,
    user_agent: String(initialData.user_agent || ''),
    custom_headers: normalizeCustomHeaders(initialData.custom_headers),
    egress_profile_id: initialData.egress_profile_id == null ? 0 : Number(initialData.egress_profile_id),
    redirect_http_to_https: initialData.redirect_http_to_https === true,
    redirect_http_status: Number(initialData.redirect_http_status) === 308 ? '308' : '301',
    http3_mode: initialData.http3_enabled === true ? 'enabled' : (initialData.http3_enabled === false ? 'disabled' : 'inherit'),
    access_log_mode: initialData.access_log_enabled === true ? 'enabled' : (initialData.access_log_enabled === false ? 'disabled' : 'inherit'),
    basic_auth: {
      enabled: initialData.basic_auth?.enabled === true,
      realm: String(initialData.basic_auth?.realm || ''),
      users: Array.isArray(initialData.basic_auth?.users)
        ? initialData.basic_auth.users.map((u) => {
            const username = String(u?.username || '')
            const hasStoredPassword = Boolean(initialData.id) && u?.has_password === true
            return {
              username,
              password: '',
              has_password: hasStoredPassword,
              original_username: hasStoredPassword ? username.trim() : ''
            }
          })
        : []
    },
    response_headers: Array.isArray(initialData.response_headers)
      ? initialData.response_headers.map((h) => ({
          name: String(h?.name || ''),
          value: h?.value == null ? '' : String(h.value),
          operation: ['set', 'add', 'delete'].includes(String(h?.operation || '').toLowerCase())
            ? String(h.operation).toLowerCase()
            : 'set'
        }))
      : [],
    security_headers: {
      hsts: initialData.security_headers?.hsts === true,
      hsts_max_age: Number(initialData.security_headers?.hsts_max_age) || 31536000,
      hsts_include_subdomains: initialData.security_headers?.hsts_include_subdomains === true,
      hsts_preload: initialData.security_headers?.hsts_preload === true,
      x_frame_options: String(initialData.security_headers?.x_frame_options || ''),
      referrer_policy: String(initialData.security_headers?.referrer_policy || '')
    },
    cors: {
      enabled: initialData.cors?.enabled === true,
      allow_origins_text: Array.isArray(initialData.cors?.allow_origins) ? initialData.cors.allow_origins.join(', ') : '',
      allow_methods_text: Array.isArray(initialData.cors?.allow_methods) ? initialData.cors.allow_methods.join(', ') : '',
      allow_headers_text: Array.isArray(initialData.cors?.allow_headers) ? initialData.cors.allow_headers.join(', ') : '',
      expose_headers_text: Array.isArray(initialData.cors?.expose_headers) ? initialData.cors.expose_headers.join(', ') : '',
      allow_credentials: initialData.cors?.allow_credentials === true,
      max_age: Number(initialData.cors?.max_age) || 0
    },
    upstream_tls: {
      insecure_skip_verify: initialData.upstream_tls?.insecure_skip_verify === true,
      server_name: String(initialData.upstream_tls?.server_name || '')
    },
    timeouts: {
      dial_ms: initialData.timeouts?.dial_ms > 0 ? String(initialData.timeouts.dial_ms) : '',
      tls_handshake_ms: initialData.timeouts?.tls_handshake_ms > 0 ? String(initialData.timeouts.tls_handshake_ms) : '',
      response_header_ms: initialData.timeouts?.response_header_ms > 0 ? String(initialData.timeouts.response_header_ms) : ''
    },
    policy_ref: normalizePolicyRef(initialData.policy_ref),
    relay_layers: getRelayLayers(initialData),
    relay_obfs: initialData.relay_obfs === true
  }
}

function isPublishedPortOffer(provider) {
  return String(provider?.kind || '').trim() === 'published_port'
}

function publishedPortBackendURL(provider) {
  const port = Number(provider?.port)
  if (!Number.isInteger(port) || port <= 0 || port > 65535) return ''
  return `http://127.0.0.1:${port}`
}

function providerKey(provider) {
  if (isPublishedPortOffer(provider)) {
    const instanceId = String(provider?.instance_id || '').trim()
    const resourceId = String(provider?.resource_id || '').trim()
    const port = Number(provider?.port) || 0
    return `port:${encodeURIComponent(instanceId)}:${encodeURIComponent(resourceId)}:${port}`
  }
  const instanceId = String(provider?.instance_id || '').trim()
  const providerId = String(provider?.provider_id || '').trim()
  return `${encodeURIComponent(instanceId)}:${encodeURIComponent(providerId)}`
}

function providerLabel(provider) {
  if (isPublishedPortOffer(provider)) {
    const displayName = String(provider?.display_name || provider?.resource_id || '').trim()
    const port = Number(provider?.port)
    return Number.isInteger(port) && port > 0 ? `${displayName} · ${port}` : displayName
  }
  const displayName = String(provider?.display_name || provider?.provider_id || '').trim()
  const instanceId = String(provider?.instance_id || '').trim()
  return instanceId ? `${displayName} · ${instanceId}` : displayName
}

function setBackendMode(mode) {
  form.value.backend_mode = mode
  clearBackendError()
}

function handleProviderSelectionChange() {
  clearBackendError()
}

function shouldPreserveInitialBackends() {
  if (form.value.initial_backends.length === 0) return false
  if (form.value.backend_mode !== form.value.initial_backend_mode) return false
  return form.value.backend_mode !== 'provider'
    || form.value.provider_key === form.value.initial_provider_key
}

function clearBackendError() {
  errors.value.backend = ''
  errors.value.submit = ''
}

async function retryProviderCatalog() {
  clearBackendError()
  await refetchProviderCatalog()
}

function normalizeCustomHeaders(value) {
  if (!Array.isArray(value)) return []
  return value.map((item) => ({
    name: String(item?.name || ''),
    value: item?.value == null ? '' : String(item.value)
  }))
}

function handleFrontendHostInput(host) {
  const h = String(host || '').trim()
  if (!h) {
    form.value.frontend_url = ''
  } else if (/^https?:\/\/.+/i.test(h)) {
    const parsed = parseUrl(h)
    frontendProtocol.value = parsed.protocol
    form.value.frontend_url = h
  } else {
    form.value.frontend_url = buildUrl(frontendProtocol.value, h)
  }
  errors.value.frontend_url = ''
  errors.value.submit = ''
  updateAutoTags()
}

function handleBackendHostInput(index, host) {
  const backend = form.value.backends[index]
  const h = String(host || '').trim()
  if (!h) {
    backend.url = ''
  } else if (/^https?:\/\/.+/i.test(h)) {
    const parsed = parseUrl(h)
    backend._protocol = parsed.protocol
    backend.url = h
  } else {
    backend.url = buildUrl(backend._protocol, h)
  }
  errors.value.backend = ''
  errors.value.submit = ''
}

function handleBackendProtocolChange(backend, protocol) {
  backend._protocol = protocol
  backend.url = buildUrl(protocol, getUrlHost(backend.url))
}

function handleFrontendPaste(event) {
  const pasted = (event.clipboardData || window.clipboardData).getData('text').trim()
  const parsed = parseUrl(pasted)
  if (parsed.protocol !== 'https://' || pasted.startsWith('https://')) {
    event.preventDefault()
    frontendProtocol.value = parsed.protocol
    form.value.frontend_url = pasted
    errors.value.frontend_url = ''
    errors.value.submit = ''
    updateAutoTags()
  }
}

function handleBackendPaste(index, event) {
  const pasted = (event.clipboardData || window.clipboardData).getData('text').trim()
  const parsed = parseUrl(pasted)
  if (parsed.protocol !== 'https://' || pasted.startsWith('https://')) {
    event.preventDefault()
    const backend = form.value.backends[index]
    backend._protocol = parsed.protocol
    backend.url = pasted
    errors.value.backend = ''
    errors.value.submit = ''
  }
}

function parseUrl(url, defaultProtocol = 'https://') {
  const s = String(url || '').trim()
  const lower = s.toLowerCase()
  if (lower.startsWith('https://')) {
    return { protocol: 'https://', host: s.slice(8) }
  }
  if (lower.startsWith('http://')) {
    return { protocol: 'http://', host: s.slice(7) }
  }
  return { protocol: defaultProtocol, host: s }
}

function getUrlHost(url) {
  return parseUrl(url).host
}

function buildUrl(protocol, host) {
  const h = String(host || '').trim()
  return h ? protocol + h : ''
}

function addBackend() {
  form.value.backends.push(createBackend())
}

function removeBackend(index) {
  if (form.value.backends.length > 1) {
    form.value.backends.splice(index, 1)
  }
  errors.value.backend = ''
  errors.value.submit = ''
}

function addTag() {
  const tag = tagInput.value.trim()
  if (tag && !form.value.tags.includes(tag)) {
    form.value.tags.push(tag)
  }
  tagInput.value = ''
}

function removeTag(index) {
  form.value.tags.splice(index, 1)
}

function addCustomHeader() {
  form.value.custom_headers.push({ name: '', value: '' })
  headerErrors.value.push({ name: '', value: '' })
  errors.value.submit = ''
}

function removeCustomHeader(index) {
  form.value.custom_headers.splice(index, 1)
  headerErrors.value.splice(index, 1)
  if (shouldValidateCustomHeaders.value) {
    validateCustomHeaderRows()
  }
}

function clearHeaderFieldError(index, field) {
  errors.value.submit = ''
  if (!headerErrors.value[index]) return
  headerErrors.value[index][field] = ''
}

function clearR1Errors(field) {
  errors.value.submit = ''
  if (field && field in r1Errors.value) {
    r1Errors.value[field] = ''
  }
}

function clearCorsErrors() {
  clearR1Errors('cors')
  clearR1Errors('cors_max_age')
}

function addBasicAuthUser() {
  form.value.basic_auth.users.push({ username: '', password: '', has_password: false, original_username: '' })
  clearR1Errors('basic_auth')
}

function userKeepsStoredPassword(user) {
  return Boolean(
    user?.has_password
    && user?.original_username
    && String(user?.username || '').trim() === user.original_username
  )
}

function removeBasicAuthUser(index) {
  form.value.basic_auth.users.splice(index, 1)
  clearR1Errors('basic_auth')
}

function addResponseHeader() {
  form.value.response_headers.push({ operation: 'set', name: '', value: '' })
  clearR1Errors('response_headers')
}

function removeResponseHeader(index) {
  form.value.response_headers.splice(index, 1)
  clearR1Errors('response_headers')
}

function parseCommaList(text) {
  return String(text || '')
    .split(',')
    .map((item) => item.trim())
    .filter(Boolean)
}

function parseOptionalNonNegInt(raw) {
  const s = String(raw ?? '').trim()
  if (!s) return 0
  const n = Number(s)
  return Number.isInteger(n) ? n : NaN
}

function validateR1Fields() {
  r1Errors.value = { basic_auth: '', security_headers: '', cors: '', cors_max_age: '', response_headers: '', upstream: '' }

  if (form.value.basic_auth.enabled) {
    const users = form.value.basic_auth.users
    if (!users.length) {
      r1Errors.value.basic_auth = t('ruleWorkbench.validation.basicAuthNeedUser')
    } else {
      const seen = new Set()
      for (const user of users) {
        const username = String(user.username || '').trim()
        if (!username) {
          r1Errors.value.basic_auth = t('ruleWorkbench.validation.basicAuthEmptyUsername')
          break
        }
        if (/[:\r\n]/.test(username)) {
          r1Errors.value.basic_auth = t('ruleWorkbench.validation.basicAuthInvalidUsername')
          break
        }
        if (seen.has(username)) {
          r1Errors.value.basic_auth = t('ruleWorkbench.validation.basicAuthDuplicateUsername', { username })
          break
        }
        seen.add(username)
        if (!user.password && !userKeepsStoredPassword(user)) {
          r1Errors.value.basic_auth = t('ruleWorkbench.validation.basicAuthNeedPassword', { username })
          break
        }
      }
    }
  }

  if (form.value.security_headers.hsts) {
    const hstsMaxAge = parseOptionalNonNegInt(form.value.security_headers.hsts_max_age)
    if (Number.isNaN(hstsMaxAge) || hstsMaxAge < 0) {
      r1Errors.value.security_headers = t('ruleWorkbench.validation.hstsMaxAgeInvalid')
    }
  }

  if (form.value.cors.enabled) {
    const origins = parseCommaList(form.value.cors.allow_origins_text)
    if (form.value.cors.allow_credentials && origins.includes('*')) {
      r1Errors.value.cors = t('ruleWorkbench.validation.corsWildcardCredentials')
    }
    const corsMaxAge = parseOptionalNonNegInt(form.value.cors.max_age)
    if (Number.isNaN(corsMaxAge) || corsMaxAge < 0) {
      r1Errors.value.cors_max_age = t('ruleWorkbench.validation.corsMaxAgeInvalid')
    }
  }

  for (const h of form.value.response_headers) {
    const name = String(h?.name || '').trim()
    const val = h?.value == null ? '' : String(h.value)
    if (!name || !HEADER_NAME_PATTERN.test(name)) {
      r1Errors.value.response_headers = t('ruleWorkbench.validation.responseHeaderInvalidName')
      break
    }
    if (/[\r\n]/.test(val)) {
      r1Errors.value.response_headers = t('ruleWorkbench.validation.responseHeaderInvalidValue')
      break
    }
  }

  const serverName = String(form.value.upstream_tls.server_name || '').trim()
  if (serverName && /[\s/:]/.test(serverName)) {
    r1Errors.value.upstream = t('ruleWorkbench.validation.upstreamSniInvalid')
  } else {
    for (const raw of [form.value.timeouts.dial_ms, form.value.timeouts.tls_handshake_ms, form.value.timeouts.response_header_ms]) {
      const n = parseOptionalNonNegInt(raw)
      if (Number.isNaN(n) || n < 0 || n > 3600000) {
        r1Errors.value.upstream = t('ruleWorkbench.validation.timeoutInvalid')
        break
      }
    }
  }

  return !r1Errors.value.basic_auth
    && !r1Errors.value.security_headers
    && !r1Errors.value.cors
    && !r1Errors.value.cors_max_age
    && !r1Errors.value.response_headers
    && !r1Errors.value.upstream
}

function handleCustomHeaderNameInput(index) {
  if (shouldValidateCustomHeaders.value) {
    validateCustomHeaderRows()
    errors.value.submit = ''
    return
  }
  clearHeaderFieldError(index, 'name')
}

function isHttpAutoTag(tag) {
  return tag === 'HTTP' || tag === 'HTTPS' || /^:\d+$/.test(tag)
}

function updateAutoTags() {
  if (isEdit.value) return
  const autoTags = computeHttpAutoTags(form.value.frontend_url)
  const userTags = form.value.tags.filter((tag) => !isHttpAutoTag(tag))
  form.value.tags = [...autoTags, ...userTags]
}

function computeHttpAutoTags(urlStr) {
  try {
    const url = new URL(urlStr)
    const protocolTag = url.protocol === 'https:' ? 'HTTPS' : 'HTTP'
    const port = url.port ? parseInt(url.port, 10) : (url.protocol === 'https:' ? 443 : 80)
    return [protocolTag, `:${port}`]
  } catch {
    return []
  }
}

function validateBasicFields() {
  errors.value.frontend_url = ''
  errors.value.backend = ''

  if (!form.value.frontend_url.trim()) {
    errors.value.frontend_url = t('ruleWorkbench.validation.frontendRequired')
  }

  if (form.value.backend_mode === 'provider') {
    if (providerCatalogError.value) {
      errors.value.backend = t('ruleWorkbench.validation.providerLoadError')
    } else if (!providerCatalogReady.value) {
      errors.value.backend = t('ruleWorkbench.validation.providerNotReady')
    } else if (!selectedProvider.value) {
      errors.value.backend = t('ruleWorkbench.validation.providerUnavailable')
    } else if (isPublishedPortOffer(selectedProvider.value) && !publishedPortBackendURL(selectedProvider.value)) {
      errors.value.backend = t('ruleWorkbench.validation.publishedPortUnavailable')
    }
  } else {
    const validBackends = form.value.backends
      .map((backend) => ({ url: String(backend?.url || '').trim() }))
      .filter((backend) => backend.url)
    if (validBackends.length === 0) {
      errors.value.backend = t('ruleWorkbench.validation.backendRequired')
    }
  }

  return !errors.value.frontend_url && !errors.value.backend
}

function validateCustomHeaderRows() {
  const nextErrors = form.value.custom_headers.map(() => ({ name: '', value: '' }))
  const seenHeaders = new Map()

  form.value.custom_headers.forEach((item, index) => {
    const name = String(item?.name || '').trim()
    const value = item?.value == null ? '' : String(item.value)

    if (!name) {
      nextErrors[index].name = t('ruleWorkbench.validation.headerNameRequired')
      return
    }

    if (!HEADER_NAME_PATTERN.test(name)) {
      nextErrors[index].name = t('ruleWorkbench.validation.headerNameInvalid')
      return
    }

    if (name.toLowerCase() === 'user-agent') {
      nextErrors[index].name = t('ruleWorkbench.validation.headerUserAgentConflict')
      return
    }

    if (/[\u0000-\u001F\u007F]/.test(value)) {
      nextErrors[index].value = t('ruleWorkbench.validation.headerValueControlChar')
      return
    }

    const loweredName = name.toLowerCase()
    if (seenHeaders.has(loweredName)) {
      nextErrors[index].name = t('ruleWorkbench.validation.headerNameDuplicate')
      const firstIndex = seenHeaders.get(loweredName)
      if (!nextErrors[firstIndex].name) {
        nextErrors[firstIndex].name = t('ruleWorkbench.validation.headerNameDuplicate')
      }
      return
    }

    seenHeaders.set(loweredName, index)
  })

  headerErrors.value = nextErrors
  return nextErrors.every((item) => !item.name && !item.value)
}

function validate() {
  errors.value.submit = ''
  shouldValidateCustomHeaders.value = true

  const basicValid = validateBasicFields()
  const headersValid = validateCustomHeaderRows()
  const r1Valid = validateR1Fields()

  if (r1Errors.value.basic_auth) {
    openSections.security = true
  }
  if (r1Errors.value.security_headers || r1Errors.value.cors || r1Errors.value.cors_max_age || r1Errors.value.response_headers) {
    openSections.headers = true
  }
  if (r1Errors.value.upstream || !headersValid) {
    openSections.upstream = true
  }

  return basicValid && headersValid && r1Valid
}

async function handleSubmit() {
  if (!validate()) {
    await focusFirstInvalidField()
    return
  }

  try {
    const validBackends = form.value.backend_mode === 'provider'
      ? (shouldPreserveInitialBackends()
          ? form.value.initial_backends.map((backend) => (
              backend.kind === 'plugin_provider'
                ? { kind: 'plugin_provider', plugin_provider: { ...backend.plugin_provider } }
                : { url: backend.url }
            ))
          : (isPublishedPortOffer(selectedProvider.value)
              ? [{ url: publishedPortBackendURL(selectedProvider.value) }]
              : [{
                  kind: 'plugin_provider',
                  plugin_provider: {
                    instance_id: selectedProvider.value.instance_id,
                    provider_id: selectedProvider.value.provider_id
                  }
                }]))
      : form.value.backends
          .map((backend) => ({ url: String(backend?.url || '').trim() }))
          .filter((backend) => backend.url)

    const payload = {
      frontend_url: form.value.frontend_url.trim(),
      backends: validBackends,
      load_balancing: {
        strategy: normalizeHttpStrategy(form.value.load_balancing.strategy)
      },
      tags: [...form.value.tags],
      enabled: form.value.enabled,
      rillight_acceleration: form.value.rillight_acceleration,
      proxy_redirect: form.value.proxy_redirect,
      pass_proxy_headers: form.value.pass_proxy_headers,
      user_agent: form.value.user_agent.trim(),
      custom_headers: form.value.custom_headers.map((item) => ({
        name: String(item.name || '').trim(),
        value: item.value ?? ''
      })),
      relay_layers: Array.isArray(form.value.relay_layers) ? form.value.relay_layers.map((l) => [...l]) : [],
      relay_obfs: firstRelayListener.value?.transport_mode === 'tls_tcp'
        && Array.isArray(form.value.relay_layers)
        && form.value.relay_layers.length > 0
        && form.value.relay_obfs === true
    }

    if (selectedEgressProfileID.value != null) {
      payload.egress_profile_id = selectedEgressProfileID.value
    } else if (isEdit.value && Number(form.value.egress_profile_id) === 0) {
      payload.egress_profile_id = 0
    }

    const isHttpsFrontend = frontendProtocol.value === 'https://'
    if (isHttpsFrontend && form.value.redirect_http_to_https) {
      payload.redirect_http_to_https = true
      payload.redirect_http_status = Number(form.value.redirect_http_status) === 308 ? 308 : 301
    } else if (isEdit.value || props.initialData?.redirect_http_to_https) {
      payload.redirect_http_to_https = false
      payload.redirect_http_status = 0
    }

    if (isHttpsFrontend) {
      if (form.value.http3_mode === 'enabled') {
        payload.http3_enabled = true
      } else if (form.value.http3_mode === 'disabled') {
        payload.http3_enabled = false
      } else if (isEdit.value) {
        payload.http3_enabled = null
      }
    } else if (isEdit.value) {
      payload.http3_enabled = null
    }

    if (form.value.access_log_mode === 'enabled') {
      payload.access_log_enabled = true
    } else if (form.value.access_log_mode === 'disabled') {
      payload.access_log_enabled = false
    } else if (isEdit.value) {
      payload.access_log_enabled = null
    }

    if (form.value.basic_auth.enabled) {
      payload.basic_auth = {
        enabled: true,
        realm: form.value.basic_auth.realm.trim(),
        users: form.value.basic_auth.users.map((u) => {
          const entry = { username: String(u.username || '').trim() }
          if (u.password) entry.password = u.password
          return entry
        })
      }
    } else if (isEdit.value && props.initialData?.basic_auth) {
      payload.basic_auth = { enabled: false, realm: '', users: [] }
    }

    if (form.value.response_headers.length > 0) {
      payload.response_headers = form.value.response_headers.map((h) => ({
        operation: h.operation || 'set',
        name: String(h.name || '').trim(),
        value: h.operation === 'delete' ? '' : String(h.value ?? '')
      }))
    } else if (isEdit.value && Array.isArray(props.initialData?.response_headers) && props.initialData.response_headers.length > 0) {
      payload.response_headers = []
    }

    const hasSecHeaders = form.value.security_headers.hsts
      || Boolean(form.value.security_headers.x_frame_options)
      || Boolean(form.value.security_headers.referrer_policy)
    if (hasSecHeaders) {
      payload.security_headers = {
        hsts: form.value.security_headers.hsts,
        hsts_max_age: form.value.security_headers.hsts ? (Number(form.value.security_headers.hsts_max_age) || 31536000) : 0,
        hsts_include_subdomains: form.value.security_headers.hsts && form.value.security_headers.hsts_include_subdomains,
        hsts_preload: form.value.security_headers.hsts && form.value.security_headers.hsts_preload,
        x_frame_options: form.value.security_headers.x_frame_options,
        referrer_policy: form.value.security_headers.referrer_policy
      }
    } else if (isEdit.value && props.initialData?.security_headers) {
      payload.security_headers = { hsts: false, x_frame_options: '', referrer_policy: '' }
    }

    if (form.value.cors.enabled) {
      payload.cors = {
        enabled: true,
        allow_origins: parseCommaList(form.value.cors.allow_origins_text),
        allow_methods: parseCommaList(form.value.cors.allow_methods_text),
        allow_headers: parseCommaList(form.value.cors.allow_headers_text),
        expose_headers: parseCommaList(form.value.cors.expose_headers_text),
        allow_credentials: form.value.cors.allow_credentials,
        max_age: Number(form.value.cors.max_age) || 0
      }
    } else if (isEdit.value && props.initialData?.cors) {
      payload.cors = { enabled: false }
    }

    const serverName = form.value.upstream_tls.server_name.trim()
    if (form.value.upstream_tls.insecure_skip_verify || serverName) {
      payload.upstream_tls = {
        insecure_skip_verify: form.value.upstream_tls.insecure_skip_verify,
        server_name: serverName
      }
    } else if (isEdit.value && props.initialData?.upstream_tls) {
      payload.upstream_tls = { insecure_skip_verify: false, server_name: '' }
    }

    const dialMs = parseOptionalNonNegInt(form.value.timeouts.dial_ms)
    const tlsMs = parseOptionalNonNegInt(form.value.timeouts.tls_handshake_ms)
    const respMs = parseOptionalNonNegInt(form.value.timeouts.response_header_ms)
    if (dialMs > 0 || tlsMs > 0 || respMs > 0) {
      payload.timeouts = {
        dial_ms: dialMs,
        tls_handshake_ms: tlsMs,
        response_header_ms: respMs
      }
    } else if (isEdit.value && props.initialData?.timeouts) {
      payload.timeouts = { dial_ms: 0, tls_handshake_ms: 0, response_header_ms: 0 }
    }

    const initialPolicyId = String(props.initialData?.policy_ref?.id || '').trim()
    const nextPolicyId = String(form.value.policy_ref?.id || '').trim()
    if (!isEdit.value) {
      if (nextPolicyId) {
        payload.policy_ref = nextPolicyId === initialPolicyId && form.value.policy_ref?.overlay !== undefined
          ? { id: nextPolicyId, overlay: form.value.policy_ref.overlay }
          : { id: nextPolicyId }
      }
    } else if (nextPolicyId !== initialPolicyId) {
      payload.policy_ref = nextPolicyId ? { id: nextPolicyId } : { id: '' }
    }

    if (isEdit.value) {
      await updateRule.mutateAsync({ id: props.initialData.id, ...payload })
    } else {
      await createRule.mutateAsync(payload)
    }

    markClean()
    emit('success')
  } catch (error) {
    errors.value.submit = describeSubmitError(error)
  }
}
</script>

<style scoped>
.rule-form {
  display: flex;
  flex-direction: column;
  flex: 1 1 auto;
  min-height: 0;
  height: 100%;
  width: 100%;
  box-sizing: border-box;
}

.rule-form__body {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
  flex: 1 1 auto;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
  overscroll-behavior: contain;
  padding: var(--space-5);
  box-sizing: border-box;
}

/* Scene Presets */
.preset-strip {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.preset-strip__head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: var(--space-2);
  flex-wrap: wrap;
}

.preset-strip__label {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-secondary);
}

.preset-strip__hint {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.preset-strip__list {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-2);
}

.preset-pill {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 0.15rem;
  padding: var(--space-2-5, 0.625rem) var(--space-3);
  border-radius: var(--radius-lg);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  text-align: left;
  cursor: pointer;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.preset-pill:hover {
  border-color: var(--color-border-strong);
  background: var(--color-bg-hover);
}

.preset-pill:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.preset-pill--active {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
  box-shadow: 0 0 0 1px color-mix(in srgb, var(--color-primary) 24%, transparent);
}

.preset-pill__name {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.preset-pill--active .preset-pill__name {
  color: var(--color-primary);
}

.preset-pill__desc {
  font-size: 0.7rem;
  color: var(--color-text-tertiary);
  line-height: 1.35;
}

/* Core Card */
.core-card {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
  padding: var(--space-4);
  border-radius: var(--radius-xl);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-xs);
}

.core-card__head {
  display: flex;
  flex-direction: column;
  gap: 0.15rem;
}

.core-card__title {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  line-height: 1.3;
}

.core-card__subtitle {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.4;
}

/* Entry Protocol Segmented Control + Host Input */
.entry-input-row {
  display: flex;
  align-items: stretch;
  gap: var(--space-2);
  min-width: 0;
}

.protocol-segmented {
  display: inline-flex;
  align-items: center;
  padding: 0.2rem;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  flex-shrink: 0;
  gap: 0.15rem;
}

.protocol-segmented__btn {
  padding: 0 0.65rem;
  min-height: 1.95rem;
  border: 1px solid transparent;
  border-radius: calc(var(--radius-md) - 2px);
  background: transparent;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  letter-spacing: 0.02em;
  cursor: pointer;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default);
}

.protocol-segmented__btn:hover:not(.protocol-segmented__btn--active) {
  color: var(--color-text-primary);
}

.protocol-segmented__btn--active {
  background: var(--color-bg-surface-raised);
  color: var(--color-primary);
  border-color: color-mix(in srgb, var(--color-primary) 26%, transparent);
  box-shadow: var(--shadow-xs);
}

.protocol-segmented__btn:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.entry-input-row__host {
  flex: 1 1 auto;
  min-width: 0;
}

/* Form Groups & Inputs */
.form-group {
  display: flex;
  flex-direction: column;
  gap: var(--space-1-5, 0.375rem);
  min-width: 0;
}

.form-group--block {
  width: 100%;
}

.form-row {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
  align-items: start;
}

.form-row--three {
  grid-template-columns: repeat(3, minmax(0, 1fr));
}

.form-label {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-secondary);
  line-height: 1.35;
}

.form-label--required::after {
  content: ' *';
  color: var(--color-danger);
}

.field-hint {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.4;
}

.input {
  width: 100%;
  min-height: 2.35rem;
  padding: 0.45rem 0.75rem;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface-raised);
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  line-height: 1.4;
  box-sizing: border-box;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.input--compact {
  min-height: 2.1rem;
  padding: 0.35rem 0.65rem;
  font-size: var(--text-xs);
}

.input:focus {
  outline: none;
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.input--error {
  border-color: var(--color-danger);
}

.input:disabled {
  opacity: 0.55;
  cursor: not-allowed;
  background: var(--color-bg-subtle);
}

/* Backend Mode & List */
.backends-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.backend-mode {
  display: inline-flex;
  align-self: flex-start;
  padding: 0.2rem;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  gap: 0.15rem;
}

.backend-mode__option {
  padding: 0.3rem 0.75rem;
  border: 1px solid transparent;
  border-radius: calc(var(--radius-md) - 2px);
  background: transparent;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  cursor: pointer;
}

.backend-mode__option--active {
  background: var(--color-bg-surface-raised);
  color: var(--color-primary);
  border-color: color-mix(in srgb, var(--color-primary) 24%, transparent);
  box-shadow: var(--shadow-xs);
}

.backends-list {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.backend-item {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.backend-item--dragging {
  opacity: 0.5;
}

.backend-item--drag-over {
  outline: 2px dashed var(--color-primary);
  border-radius: var(--radius-md);
}

.backend-drag-handle {
  display: inline-flex;
  align-items: center;
  color: var(--color-text-muted);
  cursor: grab;
  flex-shrink: 0;
}

.protocol-input-group {
  display: flex;
  align-items: stretch;
  flex: 1 1 auto;
  min-width: 0;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface-raised);
  overflow: hidden;
  transition: border-color var(--duration-fast) var(--ease-default), box-shadow var(--duration-fast) var(--ease-default);
}

.protocol-input-group:focus-within {
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.protocol-input-group__select {
  flex: 0 0 auto;
  width: 6.2rem;
  border-right: 1px solid var(--color-border-subtle);
}

.protocol-input-group__host {
  border: none;
  border-radius: 0;
  box-shadow: none;
  flex: 1 1 auto;
  min-width: 0;
}

.protocol-input-group__host:focus {
  box-shadow: none;
}

.backend-add {
  align-self: flex-start;
}

.provider-picker {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.provider-picker__status {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5, 0.375rem);
  font-size: var(--text-xs);
  color: var(--color-success);
  font-weight: var(--font-medium);
}

.provider-picker__dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--color-success);
}

.provider-picker__error {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: var(--space-2) var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-danger-50);
  border: 1px solid color-mix(in srgb, var(--color-danger) 28%, transparent);
  color: var(--color-danger);
  font-size: var(--text-xs);
}

/* Contextual HTTPS Strip */
.https-strip {
  display: flex;
  flex-direction: column;
  gap: var(--space-2-5, 0.625rem);
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
}

.https-strip__head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: var(--space-2);
  flex-wrap: wrap;
}

.https-strip__title {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.https-strip__desc {
  font-size: 0.72rem;
  color: var(--color-text-tertiary);
}

.https-strip__grid {
  display: flex;
  flex-direction: column;
  gap: var(--space-2-5, 0.625rem);
}

/* Status & Tags Row */
.status-tags-row {
  display: grid;
  grid-template-columns: minmax(0, 0.95fr) minmax(0, 1.35fr);
  gap: var(--space-3);
  align-items: start;
  padding-top: var(--space-2);
  border-top: 1px solid var(--color-border-subtle);
}

.status-tags-row__tags {
  display: flex;
  flex-direction: column;
  gap: var(--space-1-5, 0.375rem);
  min-width: 0;
}

.tag-input__container {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.35rem;
  min-height: 2.35rem;
  padding: 0.28rem 0.5rem;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface-raised);
  box-sizing: border-box;
}

.tag-input__container:focus-within {
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.tag {
  display: inline-flex;
  align-items: center;
  gap: 0.25rem;
  padding: 0.14rem 0.45rem;
  border-radius: var(--radius-full);
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.tag__remove {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  padding: 0;
  border: none;
  background: transparent;
  color: inherit;
  cursor: pointer;
  opacity: 0.75;
}

.tag__remove:hover {
  opacity: 1;
}

.tag-input__field {
  flex: 1 1 7rem;
  min-width: 5rem;
  border: none;
  background: transparent;
  color: var(--color-text-primary);
  font-size: var(--text-xs);
  padding: 0.2rem;
  outline: none;
}

/* Toggle & Option Rows */
.option-list {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.option-row,
.toggle {
  display: flex;
  align-items: center;
  gap: var(--space-2-5, 0.625rem);
  padding: var(--space-2-5, 0.625rem) var(--space-3);
  border-radius: var(--radius-lg);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-surface);
  cursor: pointer;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default);
}

.option-row--active,
.toggle--active {
  border-color: color-mix(in srgb, var(--color-primary) 28%, var(--color-border-default));
  background: color-mix(in srgb, var(--color-primary-50) 45%, var(--color-bg-surface));
}

.option-row--disabled,
.toggle--disabled {
  opacity: 0.6;
  cursor: not-allowed;
}

.toggle--status {
  justify-content: space-between;
}

.toggle--inline {
  padding: 0.35rem 0.65rem;
  flex-shrink: 0;
}

.toggle__input {
  position: absolute;
  opacity: 0;
  width: 1px;
  height: 1px;
  pointer-events: none;
}

.toggle__slider {
  position: relative;
  width: 2.15rem;
  height: 1.2rem;
  border-radius: var(--radius-full);
  background: var(--color-border-strong);
  flex-shrink: 0;
  transition: background-color var(--duration-fast) var(--ease-default);
}

.toggle__slider::after {
  content: '';
  position: absolute;
  top: 2px;
  left: 2px;
  width: calc(1.2rem - 4px);
  height: calc(1.2rem - 4px);
  border-radius: 50%;
  background: #fff;
  box-shadow: var(--shadow-xs);
  transition: transform var(--duration-fast) var(--ease-default);
}

.toggle__input:checked + .toggle__slider,
.toggle--active .toggle__slider {
  background: var(--color-primary);
}

.toggle__input:checked + .toggle__slider::after,
.toggle--active .toggle__slider::after {
  transform: translateX(0.95rem);
}

.toggle__input:focus-visible ~ .toggle__slider {
  box-shadow: var(--shadow-focus);
}

.option-row__content,
.toggle__content {
  display: flex;
  flex-direction: column;
  gap: 0.1rem;
  min-width: 0;
}

.option-row__label,
.toggle__label {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  line-height: 1.35;
}

.option-row__desc,
.toggle__desc {
  font-size: 0.72rem;
  color: var(--color-text-tertiary);
  line-height: 1.35;
}

/* Advanced Modules Divider & Subcards */
.advanced-divider {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: var(--space-2);
  flex-wrap: wrap;
  padding-top: var(--space-1);
}

.advanced-divider__title {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-secondary);
  text-transform: uppercase;
  letter-spacing: 0.03em;
}

.advanced-divider__subtitle {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.workbench-sections {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}

.subcard {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  padding: var(--space-3-5, 0.875rem);
  border-radius: var(--radius-lg);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-surface);
}

.subcard__head {
  display: flex;
  flex-direction: column;
  gap: 0.15rem;
}

.subcard__title {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.subcard__desc {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.4;
}

.split-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  flex-wrap: wrap;
}

.obfs-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding-top: var(--space-2);
  border-top: 1px solid var(--color-border-subtle);
}

.inline-checks {
  display: flex;
  flex-direction: row;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-3);
  padding-top: 1.4rem;
}

.inline-check {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5, 0.375rem);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  cursor: pointer;
}

/* Key-Value Tables */
.kv-table {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.kv-table__head,
.kv-table__row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) auto;
  gap: var(--space-2);
  align-items: start;
}

.kv-table__head--response,
.kv-table__row--response {
  grid-template-columns: minmax(6.5rem, 0.7fr) minmax(0, 1fr) minmax(0, 1fr) auto;
}

.kv-table__head {
  font-size: 0.72rem;
  font-weight: var(--font-semibold);
  color: var(--color-text-tertiary);
  padding: 0 0.15rem;
}

.kv-table__cell {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  min-width: 0;
}

.empty-inline {
  margin: 0;
  padding: var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  text-align: center;
}

/* Inline Notices & Relay Link */
.inline-notice {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-2-5, 0.625rem) var(--space-3);
  border-radius: var(--radius-md);
  font-size: var(--text-xs);
  line-height: 1.4;
}

.inline-notice--warn {
  background: var(--color-warning-50);
  border: 1px solid color-mix(in srgb, var(--color-warning) 28%, transparent);
  color: var(--color-warning);
}

.inline-notice--info {
  background: var(--color-primary-50);
  border: 1px solid color-mix(in srgb, var(--color-primary) 24%, transparent);
  color: var(--color-primary);
}

.relay-link {
  display: inline-flex;
  align-items: center;
  gap: 0.3rem;
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-primary);
  text-decoration: none;
}

.relay-link:hover {
  text-decoration: underline;
}

/* Sticky Footer */
.rule-form__footer {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  flex: 0 0 auto;
  padding: var(--space-3) var(--space-5);
  padding-bottom: max(var(--space-3), env(safe-area-inset-bottom, 0px));
  border-top: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
}

.rule-form__footer-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: var(--space-2);
}

.rule-form__submit-error {
  width: 100%;
}

.rule-form__select {
  width: 100%;
}

/* Responsive */
@media (max-width: 640px) {
  .rule-form__body {
    padding: var(--space-4);
    gap: var(--space-3);
  }

  .preset-strip__list,
  .status-tags-row,
  .form-row,
  .form-row--three {
    grid-template-columns: minmax(0, 1fr);
  }

  .entry-input-row {
    flex-direction: column;
  }

  .protocol-segmented {
    align-self: flex-start;
  }

  .inline-checks {
    padding-top: 0;
  }

  .kv-table__head {
    display: none;
  }

  .kv-table__row,
  .kv-table__row--response {
    grid-template-columns: minmax(0, 1fr);
    padding: var(--space-2-5, 0.625rem);
    border-radius: var(--radius-md);
    background: var(--color-bg-subtle);
  }

  .rule-form__footer {
    padding: var(--space-3) var(--space-4);
    padding-bottom: max(var(--space-3), env(safe-area-inset-bottom, 0px));
  }

  .rule-form__footer-actions > .btn {
    flex: 1 1 auto;
    justify-content: center;
  }
}

@media (prefers-reduced-motion: reduce) {
  .preset-pill,
  .protocol-segmented__btn,
  .option-row,
  .toggle,
  .toggle__slider,
  .toggle__slider::after {
    transition: none;
  }
}
</style>
