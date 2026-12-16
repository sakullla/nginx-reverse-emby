<template>
  <form ref="formRef" @submit.prevent="handleSubmit" class="rule-form">
    <span id="rule-form-tab-error-hint" class="visually-hidden">此分区有需要修正的字段</span>
    <div class="form-tabs rule-form__tabs" role="tablist" aria-label="规则配置分区">
      <button
        :id="tabId('basic')"
        type="button"
        role="tab"
        class="form-tabs__btn"
        data-tab="basic"
        :class="{ 'form-tabs__btn--active': activeTab === 'basic', 'form-tabs__btn--error': tabErrors.basic }"
        :aria-selected="activeTab === 'basic' ? 'true' : 'false'"
        :aria-controls="panelId('basic')"
        :tabindex="activeTab === 'basic' ? 0 : -1"
        :aria-describedby="tabErrors.basic ? 'rule-form-tab-error-hint' : undefined"
        @click="activeTab = 'basic'"
        @keydown="onTabKeydown($event, 'basic')"
      >
        基础配置
        <span v-if="tabErrors.basic" class="form-tabs__dot form-tabs__dot--error" title="有错误" aria-hidden="true"></span>
      </button>
      <button
        :id="tabId('headers')"
        type="button"
        role="tab"
        class="form-tabs__btn"
        data-tab="headers"
        :class="{ 'form-tabs__btn--active': activeTab === 'headers', 'form-tabs__btn--error': tabErrors.headers }"
        :aria-selected="activeTab === 'headers' ? 'true' : 'false'"
        :aria-controls="panelId('headers')"
        :tabindex="activeTab === 'headers' ? 0 : -1"
        :aria-describedby="tabErrors.headers ? 'rule-form-tab-error-hint' : undefined"
        @click="activeTab = 'headers'"
        @keydown="onTabKeydown($event, 'headers')"
      >
        高级配置
        <span v-if="tabErrors.headers" class="form-tabs__dot form-tabs__dot--error" title="有错误" aria-hidden="true"></span>
        <span v-else-if="hasRequestHeaderConfig" class="form-tabs__dot" title="已配置"></span>
      </button>
      <button
        :id="tabId('relay')"
        type="button"
        role="tab"
        class="form-tabs__btn"
        data-tab="relay"
        :class="{ 'form-tabs__btn--active': activeTab === 'relay' }"
        :aria-selected="activeTab === 'relay' ? 'true' : 'false'"
        :aria-controls="panelId('relay')"
        :tabindex="activeTab === 'relay' ? 0 : -1"
        @click="activeTab = 'relay'"
        @keydown="onTabKeydown($event, 'relay')"
      >
        Relay 配置
        <span v-if="hasRelayConfig" class="form-tabs__dot" title="已配置"></span>
      </button>
    </div>

    <div class="rule-form__body">
    <div v-if="activeTab === 'basic'" :id="panelId('basic')" class="form-tab-panel" role="tabpanel" :aria-labelledby="tabId('basic')">
      <!-- 访问地址 -->
      <div class="settings-card">
        <div class="section-header">
          <div>
            <h3 class="section-title">访问地址</h3>
            <p class="section-description">用户从哪访问，流量转到哪台服务</p>
          </div>
        </div>

        <!-- 前端地址 -->
        <div class="form-group form-group--block">
          <label for="frontend-url" class="form-label form-label--required">前端访问地址</label>
          <div class="protocol-input-group">
            <BaseSelect
              :model-value="frontendProtocol"
              variant="embedded"
              name="frontend-protocol"
              aria-label="前端协议"
              class="protocol-input-group__select"
              :options="URL_PROTOCOL_OPTIONS"
              @update:model-value="handleFrontendProtocolChange"
            />
            <input
              id="frontend-url"
              :value="getUrlHost(form.frontend_url)"
              type="text"
              class="input protocol-input-group__host"
              :class="{ 'input--error': errors.frontend_url }"
              placeholder="例如：emby.yourdomain.com"
              :aria-invalid="errors.frontend_url ? 'true' : undefined"
              :aria-describedby="errors.frontend_url ? 'frontend-url-error' : undefined"
              @input="handleFrontendHostInput($event.target.value)"
              @paste="handleFrontendPaste"
            >
          </div>
          <FieldError v-if="errors.frontend_url" id="frontend-url-error">{{ errors.frontend_url }}</FieldError>
        </div>

        <div class="form-group form-group--block">
          <div class="backends-header">
            <label class="form-label form-label--required">后端</label>
          </div>
          <div v-if="showBackendMode" class="backend-mode" role="group" aria-label="后端类型">
            <button
              type="button"
              class="backend-mode__option"
              :class="{ 'backend-mode__option--active': form.backend_mode === 'url' }"
              @click="setBackendMode('url')"
            >
              后端地址
            </button>
            <button
              type="button"
              class="backend-mode__option"
              :class="{ 'backend-mode__option--active': form.backend_mode === 'provider' }"
              @click="setBackendMode('provider')"
            >
              插件提供商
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
              <div v-if="form.backends.length > 1" class="backend-drag-handle" title="拖动排序">
                <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                  <circle cx="9" cy="5" r="1"/>
                  <circle cx="9" cy="12" r="1"/>
                  <circle cx="9" cy="19" r="1"/>
                  <circle cx="15" cy="5" r="1"/>
                  <circle cx="15" cy="12" r="1"/>
                  <circle cx="15" cy="19" r="1"/>
                </svg>
              </div>
              <div class="protocol-input-group backend-item__input">
                <BaseSelect
                  :model-value="backend._protocol"
                  variant="embedded"
                  name="backend-protocol"
                  aria-label="后端协议"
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
                  placeholder="例如：192.168.1.100:8096"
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
                title="删除后端"
                aria-label="删除后端"
                @click="removeBackend(index)"
              >
                <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.25" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                  <polyline points="3 6 5 6 21 6"/>
                  <path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>
                  <line x1="10" y1="11" x2="10" y2="17"/>
                  <line x1="14" y1="11" x2="14" y2="17"/>
                </svg>
              </button>
            </div>
          </div>
          <button type="button" class="btn btn--sm btn--secondary backend-add" @click="addBackend">
            + 添加后端
          </button>
          </template>
          <div v-else class="provider-picker">
            <BaseSelect
              v-model="form.provider_key"
              name="http-backend-provider"
              aria-label="插件提供商"
              class="rule-form__select"
              :invalid="Boolean(errors.backend)"
              :aria-describedby="errors.backend ? 'backend-url-error' : undefined"
              :disabled="!providerCatalogReady"
              :placeholder="providersLoading ? '正在加载...' : '选择当前节点的后端'"
              :options="providerSelectOptions"
              @update:model-value="handleProviderSelectionChange"
            />
            <div v-if="selectedProvider && providerCatalogReady" class="provider-picker__status" role="status">
              <span class="provider-picker__dot" aria-hidden="true"></span>
              已就绪 · {{ providerLabel(selectedProvider) }}
            </div>
            <div v-else-if="providerCatalogError" class="provider-picker__error" role="alert">
              <span :title="providerCatalogErrorTitle">插件列表加载失败</span>
              <button type="button" class="btn btn--sm btn--secondary" :disabled="providersLoading" @click="retryProviderCatalog">
                重试
              </button>
            </div>
            <p v-else-if="providerCatalogReady && providerOptions.length === 0" class="field-hint">
              当前节点没有可用的插件提供商
            </p>
          </div>
          <FieldError v-if="errors.backend" id="backend-url-error">{{ errors.backend }}</FieldError>
          <p v-if="form.backend_mode === 'url'" class="field-hint">可填多台后端，多后端时按负载策略分发</p>
        </div>
      </div>

      <!-- 标签 -->
      <div class="settings-card settings-card--compact">
        <div class="section-header">
          <div>
            <h3 class="section-title">标签</h3>
            <p class="section-description">可选，回车添加；用来筛选和分组</p>
          </div>
        </div>

        <div class="tag-input">
          <div class="tag-input__container">
            <span
              v-for="(tag, index) in form.tags"
              :key="tag"
              class="tag"
            >
              {{ tag }}
              <button
                type="button"
                class="tag__remove"
                :aria-label="`移除标签 ${tag}`"
                @click="removeTag(index)"
              >
                <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                  <line x1="18" y1="6" x2="6" y2="18"/>
                  <line x1="6" y1="6" x2="18" y2="18"/>
                </svg>
              </button>
            </span>
            <input
              id="tag-input"
              v-model="tagInput"
              type="text"
              class="tag-input__field"
              placeholder="例如 media / jellyfin"
              @keydown.enter.prevent="addTag"
            >
          </div>
        </div>
      </div>

      <!-- HTTPS 入口选项 -->
      <div v-if="frontendProtocol === 'https://'" class="settings-card settings-card--compact" data-test="https-entry-card">
        <div class="section-header">
          <div>
            <h3 class="section-title">HTTPS 入口选项</h3>
            <p class="section-description">HTTP 自动跳转与 HTTP/3 (QUIC) 协议设置</p>
          </div>
        </div>

        <div class="option-list">
          <label class="option-row" :class="{ 'option-row--active': form.redirect_http_to_https }">
            <input
              v-model="form.redirect_http_to_https"
              name="redirect_http_to_https"
              type="checkbox"
              class="toggle__input"
              @change="errors.submit = ''"
            >
            <span class="toggle__slider"></span>
            <span class="option-row__content">
              <span class="option-row__label">HTTP 自动跳转 HTTPS</span>
              <span class="option-row__desc">自动在 :80 合成跳转路由，将同域名 HTTP 访问重定向到当前 HTTPS 地址</span>
            </span>
          </label>
        </div>

        <div class="form-row">
          <div v-if="form.redirect_http_to_https" class="form-group">
            <label class="form-label">跳转状态码</label>
            <div class="select-wrapper">
              <BaseSelect
                v-model="form.redirect_http_status"
                name="redirect-http-status"
                aria-label="HTTP 跳转状态码"
                class="rule-form__select"
                :options="REDIRECT_STATUS_OPTIONS"
              />
            </div>
          </div>

          <div class="form-group">
            <label class="form-label">HTTP/3 (QUIC)</label>
            <div class="select-wrapper">
              <BaseSelect
                v-model="form.http3_mode"
                name="http3-mode"
                aria-label="HTTP/3 开关"
                class="rule-form__select"
                :options="HTTP3_MODE_OPTIONS"
              />
            </div>
            <p class="field-hint">启用时将在 HTTPS 响应中自动下发 Alt-Svc 协议头</p>
          </div>
        </div>
      </div>

      <!-- 启用：左侧文案，右侧开关，避免整行右侧空白 -->
      <div class="settings-card settings-card--compact settings-card--status">
        <div class="form-group">
          <label class="form-label">代理访问日志</label>
          <div class="select-wrapper">
            <BaseSelect
              v-model="form.access_log_mode"
              name="access-log-mode"
              aria-label="代理访问日志"
              class="rule-form__select"
              :options="ACCESS_LOG_MODE_OPTIONS"
            />
          </div>
          <p class="field-hint">默认继承节点全局访问日志设置，可按规则单独开启或关闭</p>
        </div>

        <label class="toggle toggle--status" :class="{ 'toggle--active': form.enabled }">
          <input
            v-model="form.enabled"
            type="checkbox"
            class="toggle__input"
          >
          <span class="toggle__content">
            <span class="toggle__label">启用此规则</span>
            <span class="toggle__desc">{{ isEdit ? '保存后立即生效' : '创建后立即生效' }}</span>
          </span>
          <span class="toggle__slider" aria-hidden="true"></span>
        </label>
      </div>
    </div>

    <div v-else-if="activeTab === 'headers'" :id="panelId('headers')" class="form-tab-panel" role="tabpanel" :aria-labelledby="tabId('headers')">
      <!-- 代理行为配置 -->
      <div class="settings-card">
        <div class="section-header">
          <div>
            <h3 class="section-title">代理行为</h3>
            <p class="section-description">重定向怎么处理、要不要带上真实 IP、多后端怎么选</p>
          </div>
        </div>

        <div class="option-list">
          <label class="option-row" :class="{ 'option-row--active': form.rillight_acceleration }">
            <input v-model="form.rillight_acceleration" name="rillight_acceleration" type="checkbox" class="toggle__input">
            <span class="toggle__slider"></span>
            <span class="option-row__content">
              <span class="option-row__label">Rillight 播放加速</span>
              <span class="option-row__desc">允许播放器通过多条连接接收同一路回源视频</span>
            </span>
          </label>

          <label class="option-row" :class="{ 'option-row--active': form.proxy_redirect }">
            <input
              v-model="form.proxy_redirect"
              type="checkbox"
              class="toggle__input"
            >
            <span class="toggle__slider"></span>
            <span class="option-row__content">
              <span class="option-row__label">代理 302/307 重定向</span>
              <span class="option-row__desc">开启时重写后端重定向地址为前端地址；关闭则透传</span>
            </span>
          </label>

          <label class="option-row" :class="{ 'option-row--active': form.pass_proxy_headers, 'option-row--disabled': proxyHeadersGloballyDisabled }">
            <input
              v-model="form.pass_proxy_headers"
              type="checkbox"
              class="toggle__input"
              :disabled="proxyHeadersGloballyDisabled"
            >
            <span class="toggle__slider"></span>
            <span class="option-row__content">
              <span class="option-row__label">透传客户端 IP</span>
              <span class="option-row__desc">X-Real-IP / X-Forwarded-*</span>
            </span>
          </label>
        </div>

        <div v-if="proxyHeadersGloballyDisabled" class="global-disabled-notice">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <circle cx="12" cy="12" r="10"/>
            <line x1="12" y1="8" x2="12" y2="12"/>
            <line x1="12" y1="16" x2="12.01" y2="16"/>
          </svg>
          <span>全局已禁用透传客户端 IP，此开关仅展示保存值</span>
        </div>

        <div class="form-row">
          <div class="form-group">
            <label class="form-label">负载均衡策略</label>
            <div class="select-wrapper">
              <BaseSelect
                v-model="form.load_balancing.strategy"
                name="load-balancing-strategy"
                aria-label="负载均衡策略"
                class="rule-form__select"
                :options="LB_STRATEGY_OPTIONS"
              />
            </div>
            <p class="field-hint">多后端时生效</p>
          </div>

          <div class="form-group">
            <label class="form-label">出口 Profile</label>
            <div class="select-wrapper">
              <BaseSelect
                v-model="egressProfileModel"
                name="egress-profile"
                aria-label="出口 Profile"
                class="rule-form__select"
                :options="egressProfileOptions"
              />
            </div>
            <p class="field-hint">只影响这台 Agent 去连后端时怎么出站，不影响用户入口</p>
          </div>
        </div>
      </div>

      <!-- 安全防护插件 (WAF / IP 策略 / 限流) -->
      <InlinePluginCapabilityCard
        v-model="form.policy_ref"
        data-test="rule-plugin-capabilities"
        title="安全防护插件 (WAF / IP 策略 / 限流)"
        description="查看官方安全插件状态，支持一键安装/启用、直接绑定策略或打开插件页（插件未安装或市场不可用不影响保存规则）"
        :plugin-ids="RULE_SECURITY_PLUGIN_IDS"
        :agent-id="resolvedAgentId"
        extension-point="http.request"
        bindable
      />

      <!-- 站点访问认证 (HTTP Basic Auth) -->
      <div class="settings-card settings-card--compact" data-test="basic-auth-card">
        <div class="section-header">
          <div>
            <h3 class="section-title">站点访问认证 (Basic Auth)</h3>
            <p class="section-description">在 WASM 策略插件之后执行基础认证，密码经 bcrypt 加密保存且永不回显</p>
          </div>
        </div>

        <div class="option-list">
          <label class="option-row" :class="{ 'option-row--active': form.basic_auth.enabled }">
            <input
              v-model="form.basic_auth.enabled"
              name="basic_auth_enabled"
              type="checkbox"
              class="toggle__input"
              @change="clearR1Errors('basic_auth')"
            >
            <span class="toggle__slider"></span>
            <span class="option-row__content">
              <span class="option-row__label">启用 HTTP Basic Auth</span>
              <span class="option-row__desc">未通过认证的访问返回 401；开启 CORS 时 OPTIONS 预检自动放行</span>
            </span>
          </label>
        </div>

        <template v-if="form.basic_auth.enabled">
          <div class="form-group form-group--block">
            <label for="basic-auth-realm" class="form-label">认证域 (Realm)</label>
            <input
              id="basic-auth-realm"
              v-model="form.basic_auth.realm"
              type="text"
              class="input input--compact"
              placeholder="Restricted"
              @input="clearR1Errors('basic_auth')"
            >
          </div>

          <div class="section-header section-header--split">
            <span class="form-label">认证用户</span>
            <button
              type="button"
              class="btn btn--secondary btn--sm"
              data-test="add-basic-auth-user"
              @click="addBasicAuthUser"
            >
              + 添加用户
            </button>
          </div>

          <div v-if="form.basic_auth.users.length" class="headers-table">
            <div class="headers-table__head">
              <span class="headers-table__th">用户名</span>
              <span class="headers-table__th">密码</span>
              <span class="headers-table__th--action"></span>
            </div>
            <div class="headers-table__body">
              <div
                v-for="(user, index) in form.basic_auth.users"
                :key="`basic-auth-user-${index}`"
                class="headers-table__row"
              >
                <div class="headers-table__cell">
                  <input
                    v-model="user.username"
                    type="text"
                    class="input input--compact"
                    data-test="basic-auth-username"
                    placeholder="用户名"
                    :aria-invalid="r1Errors.basic_auth ? 'true' : undefined"
                    @input="clearR1Errors('basic_auth')"
                  >
                </div>
                <div class="headers-table__cell">
                  <input
                    v-model="user.password"
                    type="password"
                    autocomplete="new-password"
                    class="input input--compact"
                    data-test="basic-auth-password"
                    :placeholder="userKeepsStoredPassword(user) ? '留空保持原密码' : '设置密码'"
                    :aria-invalid="r1Errors.basic_auth ? 'true' : undefined"
                    @input="clearR1Errors('basic_auth')"
                  >
                </div>
                <div class="headers-table__cell--action">
                  <button
                    type="button"
                    class="btn btn--icon btn--danger-ghost"
                    title="删除用户"
                    @click="removeBasicAuthUser(index)"
                  >
                    <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                      <polyline points="3 6 5 6 21 6"/>
                      <path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>
                    </svg>
                  </button>
                </div>
              </div>
            </div>
          </div>

          <FieldError v-if="r1Errors.basic_auth">{{ r1Errors.basic_auth }}</FieldError>
        </template>
      </div>

      <!-- 安全头、CORS 与自定义响应头 -->
      <div class="settings-card settings-card--compact" data-test="response-security-cors-card">
        <div class="section-header">
          <div>
            <h3 class="section-title">安全头、CORS 与响应头</h3>
            <p class="section-description">配置常用安全响应头、跨域预检策略以及自定义响应头覆写/删除</p>
          </div>
        </div>

        <div class="option-list">
          <label class="option-row" :class="{ 'option-row--active': form.security_headers.hsts }">
            <input
              v-model="form.security_headers.hsts"
              name="security_hsts"
              type="checkbox"
              class="toggle__input"
              @change="errors.submit = ''"
            >
            <span class="toggle__slider"></span>
            <span class="option-row__content">
              <span class="option-row__label">启用 HSTS (Strict-Transport-Security)</span>
              <span class="option-row__desc">仅在 HTTPS 响应中下发</span>
            </span>
          </label>
        </div>

        <div v-if="form.security_headers.hsts" class="form-row">
          <div class="form-group">
            <label for="hsts-max-age" class="form-label">HSTS Max-Age (秒)</label>
            <input
              id="hsts-max-age"
              v-model.number="form.security_headers.hsts_max_age"
              type="number"
              min="0"
              class="input input--compact"
              placeholder="31536000"
            >
          </div>
          <div class="form-group r1-inline-checks">
            <label class="r1-check">
              <input v-model="form.security_headers.hsts_include_subdomains" name="hsts_include_subdomains" type="checkbox">
              <span>includeSubDomains</span>
            </label>
            <label class="r1-check">
              <input v-model="form.security_headers.hsts_preload" name="hsts_preload" type="checkbox">
              <span>preload</span>
            </label>
          </div>
        </div>

        <div class="form-row">
          <div class="form-group">
            <label class="form-label">X-Frame-Options</label>
            <div class="select-wrapper">
              <BaseSelect
                v-model="form.security_headers.x_frame_options"
                name="security-x-frame-options"
                aria-label="X-Frame-Options"
                class="rule-form__select"
                :options="X_FRAME_OPTIONS"
              />
            </div>
          </div>

          <div class="form-group">
            <label class="form-label">Referrer-Policy</label>
            <div class="select-wrapper">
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

        <div class="option-list">
          <label class="option-row" :class="{ 'option-row--active': form.cors.enabled }">
            <input
              v-model="form.cors.enabled"
              name="cors_enabled"
              type="checkbox"
              class="toggle__input"
              @change="clearR1Errors('cors')"
            >
            <span class="toggle__slider"></span>
            <span class="option-row__content">
              <span class="option-row__label">启用 CORS 跨域支持</span>
              <span class="option-row__desc">自动处理 OPTIONS 预检请求（返回 204）并注入 CORS 响应头</span>
            </span>
          </label>
        </div>

        <template v-if="form.cors.enabled">
          <div class="form-row">
            <div class="form-group">
              <label for="cors-allow-origins" class="form-label">Allow Origins (逗号分隔)</label>
              <input
                id="cors-allow-origins"
                v-model="form.cors.allow_origins_text"
                type="text"
                class="input input--compact"
                placeholder="https://app.example.com 或 *"
                :aria-invalid="r1Errors.cors ? 'true' : undefined"
                @input="clearR1Errors('cors')"
              >
            </div>
            <div class="form-group">
              <label for="cors-allow-methods" class="form-label">Allow Methods</label>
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
              <label for="cors-allow-headers" class="form-label">Allow Headers</label>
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
              <label for="cors-expose-headers" class="form-label">Expose Headers</label>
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
              <label for="cors-max-age" class="form-label">Preflight Max-Age (秒)</label>
              <input
                id="cors-max-age"
                v-model.number="form.cors.max_age"
                type="number"
                min="0"
                class="input input--compact"
                placeholder="600"
              >
            </div>
            <div class="form-group r1-inline-checks">
              <label class="r1-check">
                <input
                  v-model="form.cors.allow_credentials"
                  name="cors_allow_credentials"
                  type="checkbox"
                  @change="clearR1Errors('cors')"
                >
                <span>Allow Credentials</span>
              </label>
            </div>
          </div>
          <FieldError v-if="r1Errors.cors">{{ r1Errors.cors }}</FieldError>
        </template>

        <div class="section-header section-header--split">
          <span class="form-label">自定义响应头</span>
          <button
            type="button"
            class="btn btn--secondary btn--sm"
            data-test="add-response-header"
            @click="addResponseHeader"
          >
            + 添加响应头
          </button>
        </div>

        <div v-if="form.response_headers.length" class="headers-table">
          <div class="headers-table__head headers-table__head--response">
            <span class="headers-table__th">操作</span>
            <span class="headers-table__th">名称</span>
            <span class="headers-table__th">值</span>
            <span class="headers-table__th--action"></span>
          </div>
          <div class="headers-table__body">
            <div
              v-for="(header, index) in form.response_headers"
              :key="`resp-header-${index}`"
              class="headers-table__row headers-table__row--response"
            >
              <div class="headers-table__cell">
                <BaseSelect
                  v-model="header.operation"
                  :name="`response-header-op-${index}`"
                  aria-label="响应头操作"
                  class="rule-form__select"
                  :options="RESPONSE_HEADER_OP_OPTIONS"
                />
              </div>
              <div class="headers-table__cell">
                <input
                  v-model="header.name"
                  type="text"
                  class="input input--compact"
                  data-test="response-header-name"
                  placeholder="X-Response-Header"
                  :aria-invalid="r1Errors.response_headers ? 'true' : undefined"
                  @input="clearR1Errors('response_headers')"
                >
              </div>
              <div class="headers-table__cell">
                <input
                  v-model="header.value"
                  type="text"
                  class="input input--compact"
                  data-test="response-header-value"
                  :disabled="header.operation === 'delete'"
                  :placeholder="header.operation === 'delete' ? '删除操作无需填值' : 'value'"
                  @input="clearR1Errors('response_headers')"
                >
              </div>
              <div class="headers-table__cell--action">
                <button
                  type="button"
                  class="btn btn--icon btn--danger-ghost"
                  title="删除响应头"
                  @click="removeResponseHeader(index)"
                >
                  <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                    <polyline points="3 6 5 6 21 6"/>
                    <path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>
                  </svg>
                </button>
              </div>
            </div>
          </div>
        </div>
        <FieldError v-if="r1Errors.response_headers">{{ r1Errors.response_headers }}</FieldError>
      </div>

      <!-- 上游 TLS 与超时 -->
      <div class="settings-card settings-card--compact" data-test="upstream-tls-timeouts-card">
        <div class="section-header">
          <div>
            <h3 class="section-title">上游 TLS 与超时</h3>
            <p class="section-description">按规则定制回源 TLS 校验、SNI 覆写与连接/响应超时（留空沿用节点默认值）</p>
          </div>
        </div>

        <div class="option-list">
          <label class="option-row" :class="{ 'option-row--active': form.upstream_tls.insecure_skip_verify }">
            <input
              v-model="form.upstream_tls.insecure_skip_verify"
              name="upstream_tls_insecure"
              type="checkbox"
              class="toggle__input"
              @change="clearR1Errors('upstream')"
            >
            <span class="toggle__slider"></span>
            <span class="option-row__content">
              <span class="option-row__label">跳过上游 TLS 证书校验</span>
              <span class="option-row__desc">仅用于内网自签证书回源场景</span>
            </span>
          </label>
        </div>

        <div class="form-group form-group--block">
          <label for="upstream-tls-server-name" class="form-label">上游 TLS SNI 覆写</label>
          <input
            id="upstream-tls-server-name"
            v-model="form.upstream_tls.server_name"
            type="text"
            class="input input--compact"
            placeholder="留空默认使用后端主机名，例如 origin.internal"
            :aria-invalid="r1Errors.upstream ? 'true' : undefined"
            @input="clearR1Errors('upstream')"
          >
        </div>

        <div class="form-row r1-timeouts-row">
          <div class="form-group">
            <label for="timeout-dial-ms" class="form-label">连接超时 (ms)</label>
            <input
              id="timeout-dial-ms"
              v-model="form.timeouts.dial_ms"
              type="number"
              min="0"
              max="3600000"
              class="input input--compact"
              placeholder="默认"
              :aria-invalid="r1Errors.upstream ? 'true' : undefined"
              @input="clearR1Errors('upstream')"
            >
          </div>
          <div class="form-group">
            <label for="timeout-tls-ms" class="form-label">TLS 握手超时 (ms)</label>
            <input
              id="timeout-tls-ms"
              v-model="form.timeouts.tls_handshake_ms"
              type="number"
              min="0"
              max="3600000"
              class="input input--compact"
              placeholder="默认"
              :aria-invalid="r1Errors.upstream ? 'true' : undefined"
              @input="clearR1Errors('upstream')"
            >
          </div>
          <div class="form-group">
            <label for="timeout-response-header-ms" class="form-label">响应头超时 (ms)</label>
            <input
              id="timeout-response-header-ms"
              v-model="form.timeouts.response_header_ms"
              type="number"
              min="0"
              max="3600000"
              class="input input--compact"
              placeholder="默认"
              :aria-invalid="r1Errors.upstream ? 'true' : undefined"
              @input="clearR1Errors('upstream')"
            >
          </div>
        </div>
        <FieldError v-if="r1Errors.upstream">{{ r1Errors.upstream }}</FieldError>
      </div>

      <!-- User-Agent -->
      <div class="settings-card settings-card--compact">
        <div class="section-header">
          <div>
            <h3 class="section-title">User-Agent</h3>
            <p class="section-description">需要时再改写请求 UA，留空不改</p>
          </div>
        </div>

        <div class="form-row">
          <div class="form-group">
            <label for="ua-preset" class="form-label">预设</label>
            <div class="select-wrapper">
              <BaseSelect
                id="ua-preset"
                v-model="selectedUserAgentPreset"
                name="ua-preset"
                aria-label="User-Agent 预设"
                class="rule-form__select"
                :options="UA_PRESET_OPTIONS"
              />
            </div>
          </div>

          <div class="form-group">
            <label for="user-agent" class="form-label">自定义值</label>
            <input
              id="user-agent"
              v-model="form.user_agent"
              type="text"
              class="input"
              placeholder="留空表示不覆盖"
              @input="errors.submit = ''"
            >
          </div>
        </div>
      </div>

      <!-- 更多：出口 Profile / 自定义请求头，默认折叠 -->
      <div class="settings-card settings-card--more" :class="{ 'settings-card--more-open': advancedMoreOpen }">
        <button
          type="button"
          class="more-toggle"
          :aria-expanded="advancedMoreOpen ? 'true' : 'false'"
          @click="advancedMoreOpen = !advancedMoreOpen"
        >
          <span class="more-toggle__main">
            <span class="more-toggle__title">更多</span>
            <span class="more-toggle__summary">{{ advancedMoreSummary }}</span>
          </span>
          <svg
            class="more-toggle__chevron"
            width="14"
            height="14"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
          >
            <polyline points="6 9 12 15 18 9"/>
          </svg>
        </button>

        <div v-if="advancedMoreOpen" class="more-panel">
          <div class="more-panel__section">
            <div class="section-header section-header--split">
              <div>
                <h3 class="section-title">自定义请求头</h3>
                <p class="section-description">认证或业务标识用的额外 Header</p>
              </div>

              <button type="button" class="btn btn--secondary btn--sm" @click="addCustomHeader">
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                  <line x1="12" y1="5" x2="12" y2="19"/>
                  <line x1="5" y1="12" x2="19" y2="12"/>
                </svg>
                添加
              </button>
            </div>

            <div v-if="form.custom_headers.length" class="headers-table">
              <div class="headers-table__head">
                <span class="headers-table__th">名称</span>
                <span class="headers-table__th">值</span>
                <span class="headers-table__th--action"></span>
              </div>
              <div class="headers-table__body">
                <div
                  v-for="(header, index) in form.custom_headers"
                  :key="`header-${index}`"
                  class="headers-table__row"
                >
                  <div class="headers-table__cell">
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
                  <div class="headers-table__cell">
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
                  <div class="headers-table__cell--action">
                    <button
                      type="button"
                      class="btn btn--icon btn--danger-ghost"
                      title="删除 Header"
                      @click="removeCustomHeader(index)"
                    >
                      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                        <polyline points="3 6 5 6 21 6"/>
                        <path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>
                      </svg>
                    </button>
                  </div>
                </div>
              </div>
            </div>

            <div v-else class="empty-state empty-state--inline">
              <p class="empty-state__desc">暂无自定义 Header</p>
            </div>
          </div>
        </div>
      </div>
    </div>

    <div v-else-if="activeTab === 'relay'" :id="panelId('relay')" class="form-tab-panel" role="tabpanel" :aria-labelledby="tabId('relay')">
      <!-- 提示信息 -->
      <div v-if="!relayListeners.length" class="relay-alert relay-alert--warning">
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/>
          <line x1="12" y1="9" x2="12" y2="13"/>
          <line x1="12" y1="17" x2="12.01" y2="17"/>
        </svg>
        <span>还没有可用的 Relay 监听器，先去创建后再配链路</span>
      </div>

      <div v-else-if="!hasRelayConfig" class="relay-alert relay-alert--info">
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <circle cx="12" cy="12" r="10"/>
          <line x1="12" y1="16" x2="12" y2="12"/>
          <line x1="12" y1="8" x2="12.01" y2="8"/>
        </svg>
        <span>现在是直连，流量不经过 Relay，直接到后端</span>
      </div>

      <!-- Relay 链路配置 -->
      <div class="settings-card">
        <div class="section-header section-header--split">
          <div>
            <h3 class="section-title">转发链路</h3>
            <p class="section-description">按顺序加监听器，流量一层层往下走</p>
          </div>
          <a
            v-if="relayListeners.length"
            :href="relayListenersHref"
            class="relay-link"
            data-test="manage-relay-listeners"
            @click="handleManageListenersClick"
          >
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
              <path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/>
              <polyline points="15 3 21 3 21 9"/>
              <line x1="10" y1="14" x2="21" y2="3"/>
            </svg>
            管理监听器
          </a>
        </div>

        <RelayChainInput
          v-model="form.relay_layers"
          :listeners="relayListeners"
        />
      </div>

      <div class="settings-card settings-card--compact">
        <div class="section-header section-header--split">
          <div>
            <h3 class="section-title">隐私增强</h3>
            <p class="section-description">仅首跳 TLS/TCP 可用，用来弱化握手特征</p>
          </div>
          <label class="toggle toggle--inline" :class="{ 'toggle--active': form.relay_obfs, 'toggle--disabled': relayObfsDisabled }">
            <input
              v-model="form.relay_obfs"
              type="checkbox"
              class="toggle__input"
              :disabled="relayObfsDisabled"
            >
            <span class="toggle__slider"></span>
            <span class="toggle__content">
              <span class="toggle__label">启用</span>
            </span>
          </label>
        </div>
        <p v-if="relayObfsDisabled" class="form-help-text">{{ relayObfsUnsupportedReason }}</p>
        <p v-else class="field-hint">链路越长延迟通常越高</p>
      </div>
    </div>

    </div>

    <div class="rule-form__footer">
      <FieldError v-if="errors.submit" block class="rule-form__submit-error">{{ errors.submit }}</FieldError>
      <button
        type="button"
        class="btn btn--secondary"
        :disabled="isLoading"
        @click="emit('cancel')"
      >
        取消
      </button>
      <button
        type="submit"
        class="btn btn--primary rule-form__submit"
        :disabled="isLoading"
      >
        <span v-if="isLoading" class="spinner spinner--sm"></span>
        <span v-else>{{ isEdit ? '保存并发布' : '发布规则' }}</span>
      </button>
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
import { computed, inject, nextTick, ref, useId, watch } from 'vue'
import { routerKey } from 'vue-router'
import { useQuery } from '@tanstack/vue-query'
import { formatRuleMutationError, useCreateRule, useUpdateRule } from '../hooks/useRules'
import { useAllRelayListeners } from '../hooks/useRelayListeners'
import { useEgressProfiles } from '../hooks/useEgressProfiles'
import { useAgent } from '../context/AgentContext'
import { fetchHTTPBackendProviders } from '../api'
import { useDirtySnapshot, useUnsavedGuard } from '../composables/useUnsavedGuard'
import { locale } from '../i18n'
import { useAutoI18n } from '../i18n/domTranslator'
import RelayChainInput from './RelayChainInput.vue'
import BaseSelect from './base/BaseSelect.vue'
import ConfirmDialog from './base/ConfirmDialog.vue'
import FieldError from './base/FieldError.vue'
import InlinePluginCapabilityCard from './plugins/InlinePluginCapabilityCard.vue'

const RULE_SECURITY_PLUGIN_IDS = ['waf', 'ip-policy', 'rate-limit']

const URL_PROTOCOL_OPTIONS = [
  { value: 'https://', label: 'https://' },
  { value: 'http://', label: 'http://' }
]

const LB_STRATEGY_OPTIONS = [
  { value: 'adaptive', label: '自适应 (Adaptive)' },
  { value: 'round_robin', label: '轮询 (Round Robin)' },
  { value: 'random', label: '随机 (Random)' }
]

const REDIRECT_STATUS_OPTIONS = [
  { value: '301', label: '301 永久重定向' },
  { value: '308', label: '308 保留方法永久重定向' }
]

const HTTP3_MODE_OPTIONS = [
  { value: 'inherit', label: '继承节点全局设置' },
  { value: 'enabled', label: '强制开启 (HTTP/3 + Alt-Svc)' },
  { value: 'disabled', label: '强制关闭' }
]

const ACCESS_LOG_MODE_OPTIONS = computed(() => [
  { value: 'inherit', label: locale.value === 'en-US' ? 'Follow Global Default' : '跟随全局默认' },
  { value: 'enabled', label: locale.value === 'en-US' ? 'On' : '开启' },
  { value: 'disabled', label: locale.value === 'en-US' ? 'Off' : '关闭' }
])

const X_FRAME_OPTIONS = [
  { value: '', label: '不设置' },
  { value: 'DENY', label: 'DENY' },
  { value: 'SAMEORIGIN', label: 'SAMEORIGIN' }
]

const REFERRER_POLICY_OPTIONS = [
  { value: '', label: '不设置' },
  { value: 'strict-origin-when-cross-origin', label: 'strict-origin-when-cross-origin' },
  { value: 'no-referrer', label: 'no-referrer' },
  { value: 'same-origin', label: 'same-origin' },
  { value: 'no-referrer-when-downgrade', label: 'no-referrer-when-downgrade' }
]

const RESPONSE_HEADER_OP_OPTIONS = [
  { value: 'set', label: '设置 (set)' },
  { value: 'add', label: '追加 (add)' },
  { value: 'delete', label: '删除 (delete)' }
]

const TAB_ORDER = ['basic', 'headers', 'relay']

const UA_PRESETS = [
  { id: 'custom', label: '自定义', value: '' },
  { id: 'chrome', label: 'Chrome', value: 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Safari/537.36' },
  { id: 'rodel', label: '小幻影视', value: 'RodelPlayer' },
  { id: 'hills', label: 'Hills', value: 'Hills' },
  { id: 'senplayer', label: 'SenPlayer', value: 'SenPlayer' }
]
const UA_PRESET_OPTIONS = UA_PRESETS.map((preset) => ({ value: preset.id, label: preset.label }))

const HEADER_NAME_PATTERN = /^[!#$%&'*+.^_`|~0-9A-Za-z-]+$/

const props = defineProps({
  initialData: { type: Object, default: null },
  agentId: { type: [String, Object], required: true }
})

const emit = defineEmits(['success', 'cancel', 'dirty-change', 'navigate-listeners'])

const router = inject(routerKey, null)
const tabIdPrefix = `rule-form-${useId()}`
function tabId(tab) {
  return `${tabIdPrefix}-tab-${tab}`
}
function panelId(tab) {
  return `${tabIdPrefix}-panel-${tab}`
}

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
  { value: '', label: providersLoading.value ? '正在加载...' : '选择当前节点的后端' },
  ...providerOptions.value.map((provider) => ({
    value: providerKey(provider),
    label: `${providerLabel(provider)}${provider.state === 'active' ? '' : '（当前不可用）'}`,
    disabled: provider.state !== 'active'
  }))
])
const egressProfileOptions = computed(() => [
  { value: '0', label: 'Direct' },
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
const SUPPORTED_HTTP_STRATEGIES = new Set(['adaptive', 'round_robin', 'random'])
let backendIdCounter = 0

const activeTab = ref('basic')
const form = ref(createDefaultForm())
const tagInput = ref('')
const headerErrors = ref([])
const shouldValidateCustomHeaders = ref(false)
const advancedMoreOpen = ref(false)
const errors = ref({
  frontend_url: '',
  backend: '',
  submit: ''
})
const r1Errors = ref({
  basic_auth: '',
  cors: '',
  response_headers: '',
  upstream: ''
})
const dragState = ref({ from: -1, to: -1 })
const frontendProtocol = ref('https://')
const formRef = ref(null)
useAutoI18n(formRef)

const tabErrors = computed(() => ({
  basic: Boolean(errors.value.frontend_url || errors.value.backend),
  headers: headerErrors.value.some((item) => Boolean(item?.name || item?.value))
    || Boolean(r1Errors.value.basic_auth || r1Errors.value.cors || r1Errors.value.response_headers || r1Errors.value.upstream),
  relay: false
}))

async function onTabKeydown(event, currentTab) {
  const idx = TAB_ORDER.indexOf(currentTab)
  if (idx < 0) return
  let nextIdx = -1
  if (event.key === 'ArrowRight') nextIdx = (idx + 1) % TAB_ORDER.length
  else if (event.key === 'ArrowLeft') nextIdx = (idx - 1 + TAB_ORDER.length) % TAB_ORDER.length
  else if (event.key === 'Home') nextIdx = 0
  else if (event.key === 'End') nextIdx = TAB_ORDER.length - 1
  if (nextIdx < 0) return
  event.preventDefault()
  const nextTab = TAB_ORDER[nextIdx]
  activeTab.value = nextTab
  await nextTick()
  formRef.value?.querySelector?.(`.form-tabs__btn[data-tab="${nextTab}"]`)?.focus?.()
}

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
  return String(message || '').trim() || '保存失败，请稍后重试'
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

const hasRequestHeaderConfig = computed(() => {
  const hasCustomHeaderConfig = form.value.custom_headers.some((item) => {
    const name = String(item?.name || '').trim()
    const value = item?.value == null ? '' : String(item.value).trim()
    return Boolean(name || value)
  })

  return Boolean(
    form.value.user_agent.trim()
    || hasCustomHeaderConfig
    || form.value.pass_proxy_headers === true
    || form.value.rillight_acceleration
    || form.value.proxy_redirect === false
    || (Number(form.value.egress_profile_id) || 0) > 0
    || form.value.basic_auth.enabled
    || form.value.response_headers.length > 0
    || form.value.security_headers.hsts
    || Boolean(form.value.security_headers.x_frame_options)
    || Boolean(form.value.security_headers.referrer_policy)
    || form.value.cors.enabled
    || form.value.upstream_tls.insecure_skip_verify
    || Boolean(form.value.upstream_tls.server_name.trim())
    || Number(form.value.timeouts.dial_ms) > 0
    || Number(form.value.timeouts.tls_handshake_ms) > 0
    || Number(form.value.timeouts.response_header_ms) > 0
    || Boolean(form.value.policy_ref?.id)
  )
})

const configuredCustomHeaderCount = computed(() => {
  return form.value.custom_headers.reduce((count, item) => {
    const name = String(item?.name || '').trim()
    const value = item?.value == null ? '' : String(item.value).trim()
    return count + (name || value ? 1 : 0)
  }, 0)
})

const advancedMoreSummary = computed(() => {
  if (configuredCustomHeaderCount.value > 0) {
    return `自定义 Header ${configuredCustomHeaderCount.value} 项`
  }
  return '自定义请求头'
})

function getRelayLayers(value) {
  if (Array.isArray(value?.relay_layers) && value.relay_layers.length > 0) {
    return value.relay_layers
  }
  return []
}

const hasRelayConfig = computed(() => {
  return Array.isArray(form.value.relay_layers) && form.value.relay_layers.length > 0
})
const selectedRelayListeners = computed(() => {
  const listenerMap = new Map(relayListeners.value.map((listener) => [Number(listener.id), listener]))
  const layers = getRelayLayers(form.value)
  if (!layers.length) return []
  return (layers[0] || [])
    .map((id) => listenerMap.get(Number(id)) || null)
    .filter(Boolean)
})
const firstRelayListener = computed(() => {
  const layers = getRelayLayers(form.value)
  if (!layers.length || !layers[0]?.length) return null
  const listenerMap = new Map(relayListeners.value.map((listener) => [Number(listener.id), listener]))
  return listenerMap.get(Number(layers[0][0])) || null
})
const relayObfsUnsupportedReason = computed(() => {
  const layers = getRelayLayers(form.value)
  if (!layers.length || !layers[0]?.length) {
    return '当前为直连模式，此选项不会生效'
  }
  if (!firstRelayListener.value) {
    return '首跳 Relay 监听器不存在，无法启用隐私增强'
  }
  if (firstRelayListener.value.transport_mode !== 'tls_tcp') {
    return '首跳 Relay 使用 QUIC 传输，隐私增强仅适用于 TLS/TCP'
  }
  return ''
})
const relayObfsDisabled = computed(() => Boolean(relayObfsUnsupportedReason.value))

const selectedUserAgentPreset = computed({
  get() {
    const matchedPreset = UA_PRESETS.find((preset) => {
      return preset.id !== 'custom' && preset.value === form.value.user_agent
    })

    return matchedPreset?.id || 'custom'
  },
  set(presetId) {
    const preset = UA_PRESETS.find((item) => item.id === presetId)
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
    const hasConfiguredHeaders = form.value.custom_headers.some((item) => {
      const name = String(item?.name || '').trim()
      const value = item?.value == null ? '' : String(item.value).trim()
      return Boolean(name || value)
    })
    advancedMoreOpen.value = hasConfiguredHeaders || (Number(form.value.egress_profile_id) || 0) > 0
    errors.value.frontend_url = ''
    errors.value.backend = ''
    errors.value.submit = ''
    r1Errors.value = { basic_auth: '', cors: '', response_headers: '', upstream: '' }
    activeTab.value = 'basic'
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

// URL 工具函数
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

function getUrlProtocol(url, defaultProtocol = 'https://') {
  return parseUrl(url, defaultProtocol).protocol
}

function getUrlHost(url) {
  return parseUrl(url).host
}

function setUrlProtocol(url, protocol, defaultProtocol = 'https://') {
  const host = getUrlHost(url)
  return buildUrl(protocol, host)
}

function setUrlHost(url, host, defaultProtocol = 'https://') {
  const protocol = getUrlProtocol(url, defaultProtocol)
  return buildUrl(protocol, host)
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
  advancedMoreOpen.value = true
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
  r1Errors.value = { basic_auth: '', cors: '', response_headers: '', upstream: '' }

  if (form.value.basic_auth.enabled) {
    const users = form.value.basic_auth.users
    if (!users.length) {
      r1Errors.value.basic_auth = '启用 Basic Auth 时至少需要一个用户'
    } else {
      const seen = new Set()
      for (const user of users) {
        const username = String(user.username || '').trim()
        if (!username) {
          r1Errors.value.basic_auth = '用户名不能为空'
          break
        }
        if (/[:\r\n]/.test(username)) {
          r1Errors.value.basic_auth = '用户名不能包含冒号或换行符'
          break
        }
        if (seen.has(username)) {
          r1Errors.value.basic_auth = `用户名 ${username} 重复`
          break
        }
        seen.add(username)
        if (!user.password && !userKeepsStoredPassword(user)) {
          r1Errors.value.basic_auth = `用户 ${username} 需要设置密码`
          break
        }
      }
    }
  }

  if (form.value.cors.enabled) {
    const origins = parseCommaList(form.value.cors.allow_origins_text)
    if (form.value.cors.allow_credentials && origins.includes('*')) {
      r1Errors.value.cors = '启用 Allow Credentials 时不能使用通配符 * 来源'
    }
  }

  for (const h of form.value.response_headers) {
    const name = String(h?.name || '').trim()
    const val = h?.value == null ? '' : String(h.value)
    if (!name || !HEADER_NAME_PATTERN.test(name)) {
      r1Errors.value.response_headers = '响应头名称不能为空且须为合法 HTTP Header 名称'
      break
    }
    if (/[\r\n]/.test(val)) {
      r1Errors.value.response_headers = '响应头值不能包含换行符'
      break
    }
  }

  const serverName = String(form.value.upstream_tls.server_name || '').trim()
  if (serverName && /[\s/:]/.test(serverName)) {
    r1Errors.value.upstream = '上游 TLS SNI 仅填写主机名，不要包含协议、路径或端口'
  } else {
    for (const raw of [form.value.timeouts.dial_ms, form.value.timeouts.tls_handshake_ms, form.value.timeouts.response_header_ms]) {
      const n = parseOptionalNonNegInt(raw)
      if (Number.isNaN(n) || n < 0 || n > 3600000) {
        r1Errors.value.upstream = '超时必须为 0 ~ 3600000 之间的整数毫秒'
        break
      }
    }
  }

  return !r1Errors.value.basic_auth && !r1Errors.value.cors && !r1Errors.value.response_headers && !r1Errors.value.upstream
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
    errors.value.frontend_url = '请输入前端访问地址'
  }

  if (form.value.backend_mode === 'provider') {
    if (providerCatalogError.value) {
      errors.value.backend = '插件列表加载失败，请重试'
    } else if (!providerCatalogReady.value) {
      errors.value.backend = '插件列表尚未加载完成'
    } else if (!selectedProvider.value) {
      errors.value.backend = '请选择当前可用的后端'
    } else if (isPublishedPortOffer(selectedProvider.value) && !publishedPortBackendURL(selectedProvider.value)) {
      errors.value.backend = '所选发布端口不可用'
    }
  } else {
    const validBackends = form.value.backends
      .map((backend) => ({ url: String(backend?.url || '').trim() }))
      .filter((backend) => backend.url)
    if (validBackends.length === 0) {
      errors.value.backend = '至少需要一个后端服务器'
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
      nextErrors[index].name = '请输入 Header 名称'
      return
    }

    if (!HEADER_NAME_PATTERN.test(name)) {
      nextErrors[index].name = 'Header 名称格式无效'
      return
    }

    if (name.toLowerCase() === 'user-agent') {
      nextErrors[index].name = 'User-Agent 请使用上方独立字段'
      return
    }

    if (/[\u0000-\u001F\u007F]/.test(value)) {
      nextErrors[index].value = 'Header 值不能包含控制字符'
      return
    }

    const loweredName = name.toLowerCase()
    if (seenHeaders.has(loweredName)) {
      nextErrors[index].name = 'Header 名称重复'
      const firstIndex = seenHeaders.get(loweredName)
      if (!nextErrors[firstIndex].name) {
        nextErrors[firstIndex].name = 'Header 名称重复'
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

  if (!basicValid) {
    activeTab.value = 'basic'
  } else if (!headersValid || !r1Valid) {
    activeTab.value = 'headers'
    if (!headersValid) {
      advancedMoreOpen.value = true
    }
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
    // API failures are also toasted by useRules; keep the form open and show the reason inline.
    errors.value.submit = describeSubmitError(error)
  }
}
</script>

<style scoped>
.rule-form {
  display: flex;
  flex-direction: column;
  gap: 0;
  min-height: 0;
  flex: 1 1 auto;
  width: 100%;
  max-height: 100%;
  margin: -0.1rem 0 0;
}

.rule-form__tabs.form-tabs,
.form-tabs {
  display: flex;
  gap: 0.2rem;
  margin: 0;
  flex: 0 0 auto;
  padding: 0.25rem;
  background:
    linear-gradient(
      180deg,
      color-mix(in srgb, var(--color-bg-subtle) 88%, var(--color-primary-subtle)) 0%,
      var(--color-bg-subtle) 100%
    );
  border: 1px solid color-mix(in srgb, var(--color-border-default) 92%, var(--color-primary) 8%);
  border-radius: var(--radius-lg);
  z-index: 2;
  box-shadow: 0 1px 0 color-mix(in srgb, var(--color-bg-surface-raised) 70%, transparent);
}

.form-tabs__btn {
  padding: 0.48rem 0.8rem;
  border: 1px solid transparent;
  background: transparent;
  cursor: pointer;
  font-size: 0.8125rem;
  font-weight: 600;
  color: var(--color-text-muted);
  border-radius: var(--radius-md);
  transition:
    color var(--duration-fast) var(--ease-default),
    background var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
  display: flex;
  align-items: center;
  gap: 0.35rem;
  flex: 1;
  justify-content: center;
  white-space: nowrap;
  line-height: 1.3;
  min-height: 2.15rem;
}

.form-tabs__btn:hover {
  color: var(--color-text-secondary);
  background: color-mix(in srgb, var(--color-bg-hover) 70%, transparent);
}

.form-tabs__btn:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.form-tabs__btn--active {
  color: var(--color-primary);
  background: var(--color-bg-surface-raised);
  border-color: color-mix(in srgb, var(--color-primary) 16%, transparent);
  font-weight: 700;
  box-shadow: var(--shadow-xs);
}

.form-tabs__dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--color-success);
  flex-shrink: 0;
  box-shadow: 0 0 0 2px color-mix(in srgb, var(--color-success) 18%, transparent);
}

.form-tabs__dot--error {
  background: var(--color-danger);
  box-shadow: 0 0 0 2px color-mix(in srgb, var(--color-danger) 18%, transparent);
}

.form-tabs__btn--error:not(.form-tabs__btn--active) {
  color: var(--color-danger);
}

.rule-form__body {
  display: flex;
  flex-direction: column;
  gap: 0.55rem;
  flex: 1 1 auto;
  min-height: 0;
  overflow-x: hidden;
  overflow-y: auto;
  overscroll-behavior: contain;
  padding: 0.45rem 0.05rem 0.1rem;
}

.form-tab-panel {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  padding-top: 0;
  min-width: 0;
}

.rule-form__footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: 0.65rem 0.85rem;
  flex: 0 0 auto;
  margin-top: 0.35rem;
  padding: 0.75rem 0.05rem 0.05rem;
  border-top: 1px solid color-mix(in srgb, var(--color-border-default) 88%, transparent);
  background: var(--color-bg-surface-raised);
  z-index: 2;
}

.rule-form__submit-error {
  margin: 0;
  margin-right: auto;
  max-width: min(100%, 28rem);
}

.rule-form__submit {
  min-width: 8.5rem;
  min-height: 2.35rem;
  padding: 0.55rem 1.15rem;
  border-radius: var(--radius-lg);
  font-weight: 700;
  letter-spacing: -0.01em;
}

.form-row {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.5rem;
}

.form-group {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  min-width: 0;
}

.form-label {
  font-size: 0.8125rem;
  font-weight: 600;
  color: var(--color-text-secondary);
  line-height: 1.35;
}

.form-label--required::after {
  content: ' *';
  color: var(--color-danger);
}

.form-hint,
.field-hint {
  margin: 0.25rem 0 0;
  font-size: 0.75rem;
  color: var(--color-text-muted);
  line-height: 1.45;
}

.form-help-text {
  margin: 0.2rem 0 0 0;
  font-size: 0.75rem;
  color: var(--color-text-tertiary);
  line-height: 1.45;
}

.form-group--block {
  display: block;
  width: 100%;
}

.form-group--block + .form-group--block {
  margin-top: 0.55rem;
}

.form-label__hint {
  display: block;
  margin-top: 0.15rem;
  font-size: 0.75rem;
  font-weight: var(--font-normal);
  color: var(--color-text-muted);
}

.section-header {
  display: flex;
  flex-direction: column;
  gap: 0.15rem;
}

.section-header--split {
  flex-direction: row;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
}

.section-header--inline {
  flex-direction: row;
  align-items: baseline;
  justify-content: space-between;
  gap: 0.5rem;
}

.section-title {
  margin: 0;
  font-size: 0.9375rem;
  font-weight: 700;
  color: var(--color-text-primary);
  line-height: 1.3;
  letter-spacing: -0.015em;
}

.section-description {
  margin: 0;
  font-size: 0.75rem;
  color: var(--color-text-muted);
  line-height: 1.45;
}

.settings-card {
  display: flex;
  flex-direction: column;
  gap: 0.55rem;
  padding: 0.8rem 0.9rem;
  background: var(--color-bg-surface);
  border: 1px solid color-mix(in srgb, var(--color-border-default) 82%, transparent);
  border-radius: var(--radius-xl);
  box-shadow: none;
}

.settings-card--compact {
  gap: 0.4rem;
  padding: 0.65rem 0.8rem;
  justify-content: flex-start;
  background: color-mix(in srgb, var(--color-bg-surface) 94%, var(--color-bg-subtle));
  border-color: color-mix(in srgb, var(--color-border-default) 70%, transparent);
}

.settings-card--status {
  min-height: 0;
  justify-content: center;
  padding: 0.55rem 0.8rem;
  border-style: solid;
  border-color: color-mix(in srgb, var(--color-primary) 18%, var(--color-border-default));
  background:
    linear-gradient(
      180deg,
      color-mix(in srgb, var(--color-primary-subtle) 45%, var(--color-bg-surface)) 0%,
      var(--color-bg-surface) 100%
    );
}

/* 启用行：左文案右开关，不占满宽留空白 */
.settings-card--status .toggle--status {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  width: 100%;
  min-height: 2.5rem;
  padding: 0.1rem 0;
  cursor: pointer;
}

.settings-card--status .toggle--status .toggle__content {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  justify-content: center;
  gap: 0.12rem;
  flex: 1 1 auto;
  min-width: 0;
}

.settings-card--status .toggle--status .toggle__label {
  font-size: 0.9375rem;
  font-weight: 700;
  line-height: 1.3;
  color: var(--color-text-primary);
  letter-spacing: -0.01em;
}

.settings-card--status .toggle--status .toggle__desc {
  font-size: 0.75rem;
  color: var(--color-text-muted);
  line-height: 1.35;
  white-space: normal;
}

.settings-card--status .toggle--status .toggle__desc::before {
  content: none;
}

.settings-card--status .toggle--status .toggle__slider {
  order: 2;
  flex-shrink: 0;
  margin: 0;
}

.form-tab-panel > .settings-card {
  gap: 0.5rem;
}

.form-tab-panel > .settings-card .section-header {
  margin-bottom: 0;
}

.form-tab-panel > .settings-card .section-title {
  font-size: 0.9375rem;
  font-weight: 700;
}

.form-tab-panel > .settings-card .section-description {
  font-size: 0.75rem;
  color: var(--color-text-muted);
}

.option-list {
  display: flex;
  flex-direction: column;
  border: 1px solid color-mix(in srgb, var(--color-border-subtle) 55%, transparent);
  border-radius: var(--radius-md);
  overflow: hidden;
  background: color-mix(in srgb, var(--color-bg-subtle) 28%, var(--color-bg-surface));
}

.option-row {
  display: flex;
  align-items: flex-start;
  gap: 0.65rem;
  padding: 0.65rem 0.75rem;
  cursor: pointer;
  border-bottom: 1px solid var(--color-border-subtle);
  transition: background var(--duration-fast) var(--ease-default);
}

.option-row:last-child {
  border-bottom: none;
}

.option-row:hover {
  background: color-mix(in srgb, var(--color-bg-subtle) 55%, transparent);
}

.option-row--disabled {
  cursor: not-allowed;
  opacity: 0.72;
}

.option-row__content {
  display: flex;
  flex-direction: column;
  gap: 0.15rem;
  min-width: 0;
}

.option-row__label {
  font-size: 0.875rem;
  font-weight: 600;
  color: var(--color-text-primary);
  line-height: 1.35;
}

.option-row__desc {
  font-size: 0.75rem;
  color: var(--color-text-tertiary);
  line-height: 1.45;
}

.field-block {
  display: flex;
  flex-direction: column;
  gap: 0.3rem;
  min-width: 0;
}

.behavior-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.45rem;
}

.behavior-item {
  display: flex;
  flex-direction: column;
  gap: 0.3rem;
  min-width: 0;
}

.behavior-item__label {
  font-size: 0.75rem;
  font-weight: 600;
  color: var(--color-text-secondary);
}

.behavior-item__help {
  margin: 0;
  font-size: 0.6875rem;
  color: var(--color-text-tertiary);
  line-height: 1.35;
}

.toggle--inline {
  display: flex;
  align-items: center;
  gap: 0.7rem;
  min-width: 0;
  white-space: nowrap;
  cursor: pointer;
}

.toggle--inline .toggle__content {
  display: inline-flex;
  flex-direction: row;
  align-items: center;
  flex-wrap: wrap;
  gap: 0.35rem 0.55rem;
  min-width: 0;
}

.toggle--inline .toggle__label {
  font-size: 0.9375rem;
  font-weight: 700;
  line-height: 1.3;
  color: var(--color-text-primary);
  white-space: nowrap;
  letter-spacing: -0.01em;
}

.toggle--inline .toggle__desc {
  font-size: 0.75rem;
  color: var(--color-text-muted);
  line-height: 1.35;
  white-space: nowrap;
}

.toggle--inline .toggle__desc::before {
  content: '·';
  margin-right: 0.45rem;
  color: var(--color-text-tertiary);
}

.toggle--inline .toggle__slider {
  margin-top: 0;
  flex-shrink: 0;
}

.settings-card--status .toggle--inline .toggle__content {
  overflow: hidden;
}

.settings-card--status .toggle--inline .toggle__desc {
  overflow: hidden;
  text-overflow: ellipsis;
}

/* 全局禁用状态的卡片 */
.settings-card--disabled {
  opacity: 0.75;
}

.global-disabled-notice {
  display: flex;
  align-items: center;
  gap: 0.4rem;
  padding: 0.4rem 0.55rem;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-warning);
  border-radius: var(--radius-md);
  font-size: 0.6875rem;
  color: var(--color-warning);
  line-height: 1.35;
}

.form-warning {
  display: flex;
  align-items: center;
  gap: 0.4rem;
  padding: 0.4rem 0.55rem;
  border-radius: var(--radius-md);
  font-size: 0.75rem;
}

.form-warning {
  background: var(--color-warning-50);
  color: var(--color-warning);
}

.input {
  width: 100%;
  min-width: 0;
  padding: 0.5rem 0.7rem;
  font-size: 0.875rem;
  color: var(--color-text-primary);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  transition: all var(--duration-fast) var(--ease-default);
  font-family: inherit;
  box-sizing: border-box;
  min-height: 2.5rem;
  height: auto;
}

.input:focus {
  outline: none;
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.input::placeholder {
  color: var(--color-text-muted);
}

.input--error {
  border-color: var(--color-danger);
}

/* 协议前缀 + 地址输入：一体控件，与弹窗内容区对齐拉满 */
.protocol-input-group {
  display: flex;
  align-items: stretch;
  width: 100%;
  min-width: 0;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  overflow: hidden;
  transition: border-color var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default);
}

.protocol-input-group:focus-within {
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.rule-form__select {
  width: 100%;
}

.protocol-input-group__select {
  width: auto;
  min-width: 5.5rem;
  flex-shrink: 0;
  background: color-mix(in srgb, var(--color-bg-subtle) 70%, transparent);
}

.input--protocol {
  width: auto;
  min-width: 5.5rem;
  flex-shrink: 0;
  min-height: 2.5rem;
  height: auto;
  padding: 0 0.65rem;
  border: none;
  border-right: 1px solid var(--color-border-subtle);
  border-radius: 0;
  background: color-mix(in srgb, var(--color-bg-subtle) 70%, transparent);
  box-shadow: none;
  cursor: pointer;
  font-size: 0.8125rem;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  color: var(--color-text-secondary);
}

.input--protocol:focus {
  border-color: transparent;
  box-shadow: none;
  background: color-mix(in srgb, var(--color-primary-subtle) 55%, transparent);
  color: var(--color-primary);
}

.protocol-input-group__host {
  flex: 1;
  min-width: 0;
  min-height: 2.5rem;
  height: auto;
  border: none;
  border-radius: 0;
  box-shadow: none;
  background: transparent;
}

.protocol-input-group__host:focus {
  border-color: transparent;
  box-shadow: none;
}

.protocol-input-group__host.input--error {
  box-shadow: inset 0 0 0 1px var(--color-danger);
}

.backends-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  margin-bottom: 0.4rem;
  width: 100%;
}

.backend-add {
  width: 100%;
  margin-top: 0.5rem;
  justify-content: center;
  border-style: dashed;
}

.backend-mode {
  display: inline-grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  width: min(100%, 22rem);
  padding: var(--space-1);
  margin-bottom: 0.65rem;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.backend-mode__option {
  min-height: 34px;
  padding: 0.35rem 0.75rem;
  border: 0;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: 0.8125rem;
  font-weight: 600;
  cursor: pointer;
}

.backend-mode__option--active {
  background: var(--color-bg-surface);
  color: var(--color-primary);
  box-shadow: var(--shadow-xs);
}

.provider-picker {
  display: grid;
  gap: 0.5rem;
}

.provider-picker__status {
  display: flex;
  align-items: center;
  gap: 0.4rem;
  color: var(--color-success);
  font-size: 0.75rem;
  font-weight: 600;
}

.provider-picker__error {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  color: var(--color-danger);
  font-size: 0.75rem;
  font-weight: 600;
}

.provider-picker__dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: currentColor;
}

.backends-list {
  display: flex;
  flex-direction: column;
  gap: 0.4rem;
  width: 100%;
}

.backends-list--multi {
  gap: 0.35rem;
}

.backend-item {
  display: flex;
  align-items: center;
  gap: 0.4rem;
  padding: 0.35rem 0.45rem;
  background: color-mix(in srgb, var(--color-bg-subtle) 45%, transparent);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  transition: all var(--duration-fast);
  cursor: grab;
}

.backend-item--flat {
  padding: 0;
  background: transparent;
  border: none;
  border-radius: 0;
  cursor: default;
}

.backend-item:active {
  cursor: grabbing;
}

.backend-item--flat:active {
  cursor: default;
}

.backend-item--dragging {
  opacity: 0.5;
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.backend-item--drag-over {
  border-top: 2px solid var(--color-primary);
}

.backend-drag-handle {
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 0.15rem;
  color: var(--color-text-muted);
  cursor: grab;
  border-radius: var(--radius-sm);
  flex-shrink: 0;
}

.backend-drag-handle:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-secondary);
}

.backend-drag-handle:active {
  cursor: grabbing;
}

.backend-item__input {
  flex: 1;
  min-width: 0;
}

/* 后端删除：常显 soft danger，避免 ghost 默认 muted */
.backend-item__remove {
  flex-shrink: 0;
  overflow: visible;
}

.backend-item__remove svg {
  display: block;
  flex-shrink: 0;
}

.tag-input {
  width: 100%;
  box-sizing: border-box;
  min-height: 2.5rem;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  transition: all var(--duration-fast) var(--ease-default);
  overflow: hidden;
}

.tag-input:focus-within {
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.tag-input__container {
  display: flex;
  flex-wrap: wrap;
  gap: 0.25rem;
  padding: 0.25rem 0.55rem;
  align-items: center;
  /* 与 .input 的 2.5rem 外高对齐：扣除 .tag-input 的上下边框 */
  min-height: calc(2.5rem - 2px);
  box-sizing: border-box;
}

.tag-input__field {
  flex: 1;
  min-width: 80px;
  border: none;
  background: transparent;
  padding: 0.15rem;
  font-size: 0.8125rem;
  color: var(--color-text-primary);
  outline: none;
  max-width: 100%;
}

.tag-input__field::placeholder {
  color: var(--color-text-muted);
}

.tag {
  display: inline-flex;
  align-items: center;
  gap: 0.2rem;
  padding: var(--space-0-5) var(--space-2);
  background: var(--color-primary-subtle);
  border: none;
  border-radius: var(--radius-full);
  font-size: 0.6875rem;
  font-weight: 600;
  font-family: var(--font-mono);
  color: var(--color-primary);
  line-height: 1.35;
}

.tag__remove {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 14px;
  height: 14px;
  border: none;
  background: transparent;
  color: var(--color-text-muted);
  cursor: pointer;
  padding: 0;
  border-radius: 50%;
  transition: all var(--duration-fast);
}

.tag__remove:hover {
  background: var(--color-danger-50);
  color: var(--color-danger);
}

.toggle-row {
  padding: 0.35rem 0;
  border-bottom: 1px solid var(--color-border-subtle);
}

.toggle-row:last-child {
  border-bottom: none;
}

.toggle {
  display: flex;
  align-items: flex-start;
  gap: 0.55rem;
  cursor: pointer;
}

.toggle--disabled {
  cursor: not-allowed;
}

.toggle__input {
  position: absolute;
  opacity: 0;
  width: 0;
  height: 0;
}

.toggle__slider {
  position: relative;
  width: 44px;
  height: 24px;
  background: var(--color-border-strong);
  border-radius: var(--radius-full);
  transition: background var(--duration-fast) var(--ease-default);
  flex-shrink: 0;
  margin-top: 0;
}

.toggle__slider::after {
  content: '';
  position: absolute;
  top: 3px;
  left: 3px;
  width: 18px;
  height: 18px;
  background: white;
  border-radius: var(--radius-full);
  transition: transform var(--duration-fast) var(--ease-bounce);
  box-shadow: var(--shadow-sm);
}

.toggle__input:checked + .toggle__slider,
.toggle__input:checked ~ .toggle__slider {
  background: var(--color-primary);
}

.toggle__input:checked + .toggle__slider::after,
.toggle__input:checked ~ .toggle__slider::after {
  transform: translateX(20px);
}

.toggle__input:focus-visible + .toggle__slider,
.toggle__input:focus-visible ~ .toggle__slider {
  box-shadow: var(--shadow-focus);
}

.toggle__input:disabled + .toggle__slider,
.toggle__input:disabled ~ .toggle__slider {
  opacity: 0.75;
}

.toggle__label {
  font-size: 0.875rem;
  color: var(--color-text-primary);
  display: flex;
  flex-direction: column;
  gap: 0.1rem;
}

/* 简化版 Toggle - 用于规则状态 */
.toggle-list--simple {
  display: flex;
  flex-direction: column;
  gap: 0.35rem;
}

.toggle--simple {
  display: flex;
  align-items: flex-start;
  gap: 0.55rem;
  padding: 0.15rem 0;
  border-bottom: none;
}

.toggle--simple:last-child {
  border-bottom: none;
}

.toggle--simple .toggle__content {
  display: flex;
  flex-direction: column;
  gap: 0.1rem;
}

.toggle--simple .toggle__label {
  font-weight: 600;
  font-size: 0.875rem;
}

.toggle--simple .toggle__desc {
  font-size: 0.75rem;
  color: var(--color-text-muted);
  line-height: 1.4;
}

.headers-list {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}

.header-row {
  display: flex;
  gap: 0.5rem;
  align-items: flex-start;
  padding: 0.55rem;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
}

.header-row__fields {
  flex: 1;
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.5rem;
  min-width: 0;
}

/* 表格样式请求头列表 - 简化设计 */
.headers-table {
  display: flex;
  flex-direction: column;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  overflow: hidden;
  background: var(--color-bg-surface);
}

.headers-table__head {
  display: grid;
  grid-template-columns: 1fr 1fr auto;
  gap: 0.5rem;
  padding: 0.4rem 0.55rem;
  background: color-mix(in srgb, var(--color-bg-subtle) 70%, transparent);
  border-bottom: 1px solid var(--color-border-subtle);
  font-size: 0.6875rem;
  font-weight: 650;
  letter-spacing: 0.02em;
  color: var(--color-text-muted);
}

.headers-table__th {
  padding-left: 0.25rem;
}

.headers-table__th--action {
  width: 32px;
  text-align: center;
}

.headers-table__body {
  display: flex;
  flex-direction: column;
}

.headers-table__row {
  display: grid;
  grid-template-columns: 1fr 1fr auto;
  gap: 0.5rem;
  align-items: center;
  padding: 0.35rem 0.55rem;
  background: var(--color-bg-surface);
  border-bottom: 1px solid var(--color-border-subtle);
}

.headers-table__row:last-child {
  border-bottom: none;
}

.headers-table__cell {
  min-width: 0;
}

.headers-table__cell .input {
  border-color: transparent;
  background: var(--color-bg-subtle);
  border-radius: var(--radius-md);
}

.headers-table__cell .input:focus {
  border-color: var(--color-primary);
  background: var(--color-bg-surface);
}

.headers-table__cell--action {
  width: 32px;
  display: flex;
  justify-content: center;
}

.input--compact {
  padding: 0.3rem 0.5rem;
  font-size: 0.8125rem;
}

.empty-state {
  padding: 0.7rem 0.8rem;
  border: 1px dashed var(--color-border-default);
  border-radius: var(--radius-md);
  text-align: center;
  font-size: 0.75rem;
  color: var(--color-text-muted);
  background: color-mix(in srgb, var(--color-bg-subtle) 45%, transparent);
}

.empty-state--inline {
  display: block;
  min-height: 0;
  padding: 0.1rem 0 0.15rem;
  border: none;
  border-radius: 0;
  text-align: left;
  background: transparent;
  color: var(--color-text-muted);
}

.empty-state__title {
  margin: 0;
  font-size: 0.75rem;
  font-weight: 600;
  color: var(--color-text-primary);
}

.empty-state__desc {
  margin: 0.15rem 0 0;
  font-size: 0.6875rem;
  color: var(--color-text-muted);
}

.empty-state--inline .empty-state__desc {
  margin: 0;
}

.more-toggle {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  width: 100%;
  padding: 0;
  border: none;
  background: transparent;
  color: inherit;
  cursor: pointer;
  font: inherit;
  text-align: left;
}

.more-toggle:hover .more-toggle__title {
  color: var(--color-primary);
}

.more-toggle__main {
  display: flex;
  flex-direction: column;
  gap: 0.15rem;
  min-width: 0;
}

.more-toggle__title {
  font-size: 0.8125rem;
  font-weight: 650;
  color: var(--color-text-primary);
  line-height: 1.3;
  transition: color var(--duration-fast) var(--ease-default);
}

.more-toggle__summary {
  font-size: 0.6875rem;
  color: var(--color-text-muted);
  line-height: 1.35;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.more-toggle__chevron {
  flex-shrink: 0;
  color: var(--color-text-tertiary);
  transition: transform var(--duration-fast) var(--ease-default);
}

.settings-card--more-open .more-toggle__chevron {
  transform: rotate(180deg);
}

.more-panel {
  display: flex;
  flex-direction: column;
  gap: 0.9rem;
  margin-top: 0.7rem;
  padding-top: 0.7rem;
  border-top: 1px solid var(--color-border-subtle);
}

.more-panel__section {
  display: flex;
  flex-direction: column;
  gap: 0.55rem;
  padding-top: 0.75rem;
  border-top: 1px solid color-mix(in srgb, var(--color-border-subtle) 80%, transparent);
}

.settings-card--more {
  gap: 0;
  padding: 0.7rem 0.8rem;
}

.btn--full {
  width: 100%;
  margin-top: 0.15rem;
}

.rule-form__submit.btn--primary {
  box-shadow: var(--shadow-lg);
}

/* 请求头配置样式 */

.relay-intro {
  display: flex;
  align-items: center;
  gap: 0.65rem;
  padding: 0.7rem 0.8rem;
  background: color-mix(in srgb, var(--color-primary-subtle) 55%, var(--color-bg-surface));
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
}

.relay-intro__icon {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  background: var(--color-primary);
  border-radius: var(--radius-md);
  color: var(--color-text-inverse);
  flex-shrink: 0;
}

.relay-intro__content {
  display: flex;
  flex-direction: column;
  gap: 0.1rem;
}

.relay-intro__title {
  margin: 0;
  font-size: 0.8125rem;
  font-weight: 650;
  color: var(--color-text-primary);
}

.relay-intro__desc {
  margin: 0;
  font-size: 0.75rem;
  color: var(--color-text-secondary);
}

.relay-alert {
  display: flex;
  align-items: flex-start;
  gap: 0.55rem;
  padding: 0.7rem 0.8rem;
  border-radius: var(--radius-md);
  font-size: 0.75rem;
  line-height: 1.45;
}

.relay-alert svg {
  flex-shrink: 0;
  margin-top: 0.05rem;
}

.relay-alert--warning {
  background: color-mix(in srgb, var(--color-warning-50) 80%, transparent);
  border: 1px solid color-mix(in srgb, var(--color-warning) 35%, transparent);
  color: var(--color-text-secondary);
}

.relay-alert--warning svg {
  color: var(--color-warning);
}

.relay-alert--info {
  background: color-mix(in srgb, var(--color-primary-subtle) 55%, transparent);
  border: 1px solid color-mix(in srgb, var(--color-primary) 25%, transparent);
  color: var(--color-text-secondary);
}

.relay-alert--info svg {
  color: var(--color-primary);
}

.relay-link {
  display: inline-flex;
  align-items: center;
  gap: 0.3rem;
  padding: 0.25rem 0.5rem;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font-size: 0.6875rem;
  font-weight: 600;
  text-decoration: none;
  transition: all var(--duration-fast);
}

.relay-link:hover {
  border-color: var(--color-primary);
  color: var(--color-primary);
  background: var(--color-primary-subtle);
}

@media (max-width: 720px) {
  .form-row,
  .header-row__fields,
  .behavior-grid {
    grid-template-columns: 1fr;
  }

  .section-header--split,
  .header-row {
    flex-direction: column;
    align-items: flex-start;
  }

  /* 标题行保持左右对齐，避免「后端服务器 / 添加后端」上下居中空白 */
  .backends-header {
    flex-direction: row;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
  }

  .backend-item:not(.backend-item--flat) {
    flex-direction: row;
    align-items: center;
  }

  .header-row .btn--icon {
    align-self: flex-end;
  }

  .form-tab-panel {
    gap: 0.55rem;
  }

  .settings-card {
    padding: 0.65rem 0.7rem;
  }

  .empty-state:not(.empty-state--inline) {
    padding: 0.65rem 0.7rem;
  }

  .headers-table__head {
    display: none;
  }

  .headers-table__row {
    grid-template-columns: 1fr 1fr auto;
    gap: 0.4rem;
    padding: 0.35rem 0.5rem;
  }

  .protocol-input-group__select,
  .input--protocol {
    min-width: 4.75rem;
    font-size: 0.75rem;
  }
}

/* iPhone 优化 */
@media (max-width: 414px) {
  .rule-form {
    gap: 0.5rem;
  }

  .form-tabs__btn {
    padding: 0.35rem 0.45rem;
    font-size: 0.75rem;
  }

  .settings-card {
    padding: 0.6rem 0.65rem;
    gap: 0.45rem;
  }

  .section-title {
    font-size: 0.8125rem;
  }

  .section-description {
    font-size: 0.6875rem;
  }

  .input {
    font-size: 0.8125rem;
  }

  .form-group--block + .form-group--block {
    margin-top: 0.5rem;
  }

  .form-tab-panel > .settings-card {
    padding: 0.6rem 0.65rem;
    gap: 0.45rem;
  }

  .empty-state:not(.empty-state--inline) {
    padding: 0.6rem 0.65rem;
  }

  .headers-table__head {
    display: none;
  }

  .headers-table__row {
    grid-template-columns: 1fr 1fr auto;
    gap: 0.35rem;
    padding: 0.3rem 0.45rem;
  }

  .btn--full {
    height: 2.15rem;
    font-size: 0.8125rem;
  }

  .protocol-input-group__select,
  .input--protocol {
    min-width: 4.5rem;
    font-size: 0.75rem;
  }
}

/* iPhone SE 等小屏幕 */
@media (max-width: 375px) and (max-height: 812px) {
  .form-tabs__btn {
    padding: 0.3rem 0.35rem;
    font-size: 0.6875rem;
  }

  .settings-card {
    padding: 0.5rem 0.55rem;
  }

  .section-header {
    gap: 0.1rem;
  }

  .section-title {
    font-size: 0.75rem;
  }

  .section-description {
    font-size: 0.6875rem;
  }
}

.r1-inline-checks {
  display: flex;
  flex-direction: row;
  align-items: center;
  gap: 0.9rem;
  padding-top: 1.35rem;
}

.r1-check {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  font-size: 0.8125rem;
  color: var(--color-text-secondary);
  cursor: pointer;
}

.r1-timeouts-row {
  grid-template-columns: repeat(3, minmax(0, 1fr));
}

.headers-table__head--response,
.headers-table__row--response {
  grid-template-columns: 7.5rem 1fr 1fr auto;
}

</style>
