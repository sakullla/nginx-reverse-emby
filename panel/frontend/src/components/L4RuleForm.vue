<template>
  <form ref="formRef" class="rule-form" novalidate @submit.prevent="handleSubmit">
    <div class="rule-form__body">
      <!-- Live Forwarding Path Preview -->
      <L4FlowPreview
        :protocol="form.protocol"
        :listen-mode="form.listen_mode"
        :listen-host="form.listen_host"
        :listen-port="form.listen_port"
        :listen-port-end="portRangeEnabled ? form.listen_port_end : ''"
        :backend-port-mode="form.backend_port_mode"
        :backends="previewBackends"
        :load-balancing-strategy="form.load_balancing.strategy"
        :sni-hosts="parsedSniHosts"
        :sni-default="form.sni_default"
        :proxy-auth-enabled="form.proxy_entry_auth.enabled"
        :proxy-protocol-decode="form.tuning.proxy_protocol.decode"
        :proxy-protocol-send="form.tuning.proxy_protocol.send"
        :policy-id="form.policy_ref?.id || ''"
        :relay-hop-count="relayHopCount"
        :egress-label="selectedEgressProfileLabel"
        :access-log-mode="form.access_log_mode"
        :enabled="form.enabled"
        @jump="handleFlowJump"
      />

      <!-- Step 1: Operating Mode Visual Cards (Mode-First) -->
      <section class="workbench-card workbench-card--mode" data-test="l4-mode-selector">
        <div class="section-header">
          <h3 class="section-title">{{ t('l4Workbench.mode.label') }}</h3>
          <p class="section-description">{{ t('l4Workbench.mode.hint') }}</p>
        </div>

        <div
          class="mode-grid"
          role="radiogroup"
          :aria-label="t('l4Workbench.mode.ariaGroup')"
        >
          <button
            v-for="card in modeCards"
            :key="card.value"
            type="button"
            role="radio"
            class="mode-card"
            :class="{
              'mode-card--active': form.listen_mode === card.value,
              'mode-card--error': Boolean(fieldErrors.listen_mode) && form.listen_mode === card.value,
              'mode-card--tcp-hint': card.value === 'tls_sni' && form.protocol === 'udp',
            }"
            :data-test="`l4-mode-card-${card.value}`"
            :data-mode="card.value"
            :aria-checked="form.listen_mode === card.value ? 'true' : 'false'"
            :tabindex="form.listen_mode === card.value ? 0 : -1"
            :aria-invalid="fieldErrors.listen_mode && form.listen_mode === card.value ? 'true' : undefined"
            :aria-describedby="fieldErrors.listen_mode && form.listen_mode === card.value ? 'l4-listen-mode-error' : undefined"
            @click="selectListenMode(card.value)"
            @keydown="onModeCardKeydown($event, card.value)"
          >
            <span class="mode-card__top">
              <span class="mode-card__icon" aria-hidden="true">
                <!-- Port Forward icon -->
                <svg v-if="card.value === 'tcp'" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                  <polyline points="17 1 21 5 17 9" />
                  <path d="M3 11V9a4 4 0 0 1 4-4h14" />
                  <polyline points="7 23 3 19 7 15" />
                  <path d="M21 13v2a4 4 0 0 1-4 4H3" />
                </svg>
                <!-- TLS SNI icon -->
                <svg v-else-if="card.value === 'tls_sni'" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                  <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z" />
                  <path d="M9 12l2 2 4-4" />
                </svg>
                <!-- Proxy Entry icon -->
                <svg v-else width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                  <circle cx="12" cy="12" r="10" />
                  <line x1="2" y1="12" x2="22" y2="12" />
                  <path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z" />
                </svg>
              </span>

              <span class="mode-card__badges">
                <BaseBadge
                  v-if="card.badge"
                  :tone="form.protocol === 'udp' ? 'warning' : 'neutral'"
                  size="sm"
                >
                  {{ card.badge }}
                </BaseBadge>
                <span class="mode-card__radio" aria-hidden="true" />
              </span>
            </span>

            <span class="mode-card__title">{{ card.title }}</span>
            <span class="mode-card__desc">{{ card.desc }}</span>
            <span
              v-if="card.value === 'tls_sni' && form.protocol === 'udp'"
              class="mode-card__note"
            >
              {{ t('l4Workbench.mode.tlsSni.udpSwitchHint') }}
            </span>
          </button>
        </div>

        <FieldError v-if="fieldErrors.listen_mode" id="l4-listen-mode-error">
          {{ fieldErrors.listen_mode }}
        </FieldError>
      </section>

      <!-- Step 2: Adaptive Core Configuration -->
      <section class="workbench-card workbench-card--core" data-test="l4-core-section">
        <div class="section-header">
          <h3 class="section-title">{{ t('l4Workbench.core.listenTitle') }}</h3>
          <p class="section-description">{{ t('l4Workbench.core.listenDesc') }}</p>
        </div>

        <!-- Protocol segmented toggle + Listen Host + Listen Port -->
        <div class="form-group form-group--block">
          <label class="form-label form-label--required">{{ t('l4Workbench.core.listenAddressLabel') }}</label>
          <div class="listen-entry-row">
            <div
              class="protocol-segment"
              role="radiogroup"
              :aria-label="t('l4Workbench.core.protocolLabel')"
              data-test="l4-protocol-group"
            >
              <button
                v-for="proto in L4_PROTOCOL_OPTIONS"
                :key="proto.value"
                type="button"
                role="radio"
                class="protocol-segment__btn"
                :class="{ 'protocol-segment__btn--active': form.protocol === proto.value }"
                :data-test="`l4-protocol-${proto.value}`"
                :aria-checked="form.protocol === proto.value ? 'true' : 'false'"
                @click="selectProtocol(proto.value)"
              >
                {{ proto.label }}
              </button>
            </div>

            <div class="protocol-input-group protocol-input-group--listen">
              <input
                v-model="form.listen_host"
                data-test="listen-host"
                class="input protocol-input-group__host"
                :placeholder="t('l4Workbench.core.listenHostPlaceholder')"
              >
              <span class="protocol-input-group__colon" aria-hidden="true">:</span>
              <input
                v-model.number="form.listen_port"
                data-test="listen-port"
                class="input protocol-input-group__port"
                :class="{ 'input--error': fieldErrors.listen_port }"
                type="number"
                min="1"
                max="65535"
                :placeholder="t('l4Workbench.core.listenPortPlaceholder')"
                :aria-invalid="fieldErrors.listen_port ? 'true' : undefined"
                :aria-describedby="fieldErrors.listen_port ? 'l4-listen-port-error' : undefined"
                @input="onListenPortInput"
              >
            </div>
          </div>
          <FieldError v-if="fieldErrors.listen_port" id="l4-listen-port-error">{{ fieldErrors.listen_port }}</FieldError>
          <p v-else class="field-hint">{{ t('l4Workbench.core.listenHostHint') }}</p>
        </div>

        <!-- Optional Port Range Toggle (only in Port Forward mode) -->
        <div v-if="supportsPortRange" class="sub-panel sub-panel--compact" data-test="l4-port-range-panel">
          <label class="inline-switch" :class="{ 'inline-switch--active': portRangeEnabled }">
            <input
              :checked="portRangeEnabled"
              data-test="port-range-toggle"
              type="checkbox"
              class="toggle__input"
              @change="togglePortRange($event.target.checked)"
            >
            <span class="toggle__slider" aria-hidden="true" />
            <span class="inline-switch__content">
              <span class="inline-switch__label">{{ t('l4Workbench.core.portRangeToggle') }}</span>
              <span class="inline-switch__desc">{{ t('l4Workbench.core.portRangeDesc') }}</span>
            </span>
          </label>

          <div v-if="portRangeEnabled" class="form-row sub-panel__fields">
            <div class="form-group">
              <label class="form-label" for="l4-listen-port-end">{{ t('l4Workbench.core.listenPortEndLabel') }}</label>
              <input
                id="l4-listen-port-end"
                v-model="form.listen_port_end"
                data-test="listen-port-end"
                class="input"
                :class="{ 'input--error': fieldErrors.listen_port_end }"
                type="number"
                min="1"
                max="65535"
                :placeholder="t('l4Workbench.core.listenPortEndPlaceholder')"
                :aria-invalid="fieldErrors.listen_port_end ? 'true' : undefined"
                :aria-describedby="fieldErrors.listen_port_end ? 'l4-listen-port-end-error' : undefined"
                @input="onListenPortEndInput"
              >
              <FieldError v-if="fieldErrors.listen_port_end" id="l4-listen-port-end-error">{{ fieldErrors.listen_port_end }}</FieldError>
              <p v-else class="field-hint">{{ t('l4Workbench.core.listenPortEndHint') }}</p>
            </div>

            <div class="form-group">
              <label class="form-label">{{ t('l4Workbench.core.backendPortModeLabel') }}</label>
              <BaseSelect
                v-model="form.backend_port_mode"
                name="backend-port-mode"
                :aria-label="t('l4Workbench.core.backendPortModeLabel')"
                class="rule-form__select"
                :options="backendPortModeOptions"
              />
              <p class="field-hint">{{ t('l4Workbench.core.backendPortModeHint') }}</p>
            </div>
          </div>
        </div>

        <!-- Inline Mode Block: TLS SNI Routing -->
        <div v-if="isTLSSNIMode" class="sub-panel sub-panel--accent" data-test="l4-sni-panel">
          <div class="section-header">
            <h4 class="sub-panel__title">{{ t('l4Workbench.core.sniTitle') }}</h4>
            <p class="section-description">{{ t('l4Workbench.core.sniDesc') }}</p>
          </div>

          <div class="form-group">
            <label class="form-label" for="l4-sni-hosts">{{ t('l4Workbench.core.sniHostsLabel') }}</label>
            <textarea
              id="l4-sni-hosts"
              v-model="form.sni_hosts_text"
              data-test="sni-hosts"
              class="input input--textarea"
              :class="{ 'input--error': fieldErrors.sni_hosts }"
              rows="3"
              :placeholder="t('l4Workbench.core.sniHostsPlaceholder')"
              :aria-invalid="fieldErrors.sni_hosts ? 'true' : undefined"
              :aria-describedby="fieldErrors.sni_hosts ? 'l4-sni-hosts-error' : undefined"
              @input="fieldErrors.sni_hosts = ''"
            ></textarea>
            <FieldError v-if="fieldErrors.sni_hosts" id="l4-sni-hosts-error">{{ fieldErrors.sni_hosts }}</FieldError>
            <p v-else class="field-hint">{{ t('l4Workbench.core.sniHostsHint') }}</p>
          </div>

          <div class="option-list">
            <label class="option-row" :class="{ 'option-row--active': form.sni_default }">
              <input
                v-model="form.sni_default"
                data-test="sni-default"
                type="checkbox"
                class="toggle__input"
                @change="fieldErrors.sni_hosts = ''"
              >
              <span class="toggle__slider" aria-hidden="true" />
              <span class="option-row__content">
                <span class="option-row__label">{{ t('l4Workbench.core.sniDefaultLabel') }}</span>
                <span class="option-row__desc">{{ t('l4Workbench.core.sniDefaultDesc') }}</span>
              </span>
            </label>
          </div>
        </div>

        <!-- Inline Mode Block: Proxy Entry (UDP Hint + Auth) -->
        <div
          v-if="isProxyEntry"
          ref="proxyAuthPanelRef"
          class="sub-panel sub-panel--accent"
          data-test="l4-proxy-panel"
        >
          <div class="section-header">
            <h4 class="sub-panel__title">{{ t('l4Workbench.core.proxyAuthTitle') }}</h4>
            <p class="section-description">{{ t('l4Workbench.core.proxyAuthDesc') }}</p>
          </div>

          <div
            v-if="form.protocol === 'udp'"
            class="relay-alert relay-alert--warning"
            data-test="l4-udp-proxy-hint"
          >
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
              <path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/>
              <line x1="12" y1="9" x2="12" y2="13"/>
              <line x1="12" y1="17" x2="12.01" y2="17"/>
            </svg>
            <span>{{ t('l4Workbench.core.udpProxyHint') }}</span>
          </div>

          <div class="option-list">
            <label class="option-row" :class="{ 'option-row--active': form.proxy_entry_auth.enabled }">
              <input
                v-model="form.proxy_entry_auth.enabled"
                data-test="proxy-auth-toggle"
                type="checkbox"
                class="toggle__input"
                @change="fieldErrors.proxy_auth_password = ''"
              >
              <span class="toggle__slider" aria-hidden="true" />
              <span class="option-row__content">
                <span class="option-row__label">{{ t('l4Workbench.core.proxyAuthEnable') }}</span>
                <span class="option-row__desc">{{ t('l4Workbench.core.proxyAuthDesc') }}</span>
              </span>
            </label>
          </div>

          <div v-if="form.proxy_entry_auth.enabled" class="form-row">
            <div class="form-group">
              <label class="form-label" for="l4-proxy-auth-user">{{ t('l4Workbench.core.proxyAuthUsername') }}</label>
              <input
                id="l4-proxy-auth-user"
                v-model="form.proxy_entry_auth.username"
                data-test="proxy-auth-username"
                class="input"
                autocomplete="off"
                @input="fieldErrors.proxy_auth_password = ''"
              >
            </div>
            <div class="form-group">
              <label class="form-label" for="l4-proxy-auth-pass">{{ t('l4Workbench.core.proxyAuthPassword') }}</label>
              <input
                id="l4-proxy-auth-pass"
                v-model="form.proxy_entry_auth.password"
                data-test="proxy-auth-password"
                class="input"
                :class="{ 'input--error': fieldErrors.proxy_auth_password }"
                type="password"
                autocomplete="new-password"
                :placeholder="hasRedactedProxyPassword ? t('l4Workbench.core.proxyAuthKeepPlaceholder') : t('l4Workbench.core.proxyAuthPasswordPlaceholder')"
                :aria-invalid="fieldErrors.proxy_auth_password ? 'true' : undefined"
                :aria-describedby="fieldErrors.proxy_auth_password ? 'l4-proxy-auth-password-error' : undefined"
                @input="fieldErrors.proxy_auth_password = ''"
              >
              <FieldError v-if="fieldErrors.proxy_auth_password" id="l4-proxy-auth-password-error">
                {{ fieldErrors.proxy_auth_password }}
              </FieldError>
            </div>
          </div>
        </div>

        <!-- Target Backends (hidden in Proxy Entry mode) -->
        <div v-if="requiresBackends" class="form-group form-group--block" data-test="l4-backends-section">
          <div class="backends-header">
            <label class="form-label form-label--required">{{ t('l4Workbench.core.backendsTitle') }}</label>
          </div>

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
              <div v-if="form.backends.length > 1" class="backend-drag-handle" :title="t('l4Workbench.core.dragBackend')">
                <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                  <circle cx="9" cy="5" r="1"/>
                  <circle cx="9" cy="12" r="1"/>
                  <circle cx="9" cy="19" r="1"/>
                  <circle cx="15" cy="5" r="1"/>
                  <circle cx="15" cy="12" r="1"/>
                  <circle cx="15" cy="19" r="1"/>
                </svg>
              </div>

              <div class="backend-item__main">
                <input
                  v-model="backend.address"
                  data-test="backend-address"
                  class="input backend-address-input"
                  :class="{ 'backend-address-input--flat': form.backends.length === 1, 'input--error': backendErrors[index] }"
                  :aria-invalid="backendErrors[index] ? 'true' : undefined"
                  :aria-describedby="backendErrors[index] ? `l4-backend-${index}-error` : undefined"
                  :placeholder="t('l4Workbench.core.backendPlaceholder')"
                  @input="backendErrors[index] = ''"
                  @blur="parseBackendAddress(index)"
                >
                <FieldError v-if="backendErrors[index]" :id="`l4-backend-${index}-error`">{{ backendErrors[index] }}</FieldError>
              </div>

              <button
                v-if="form.backends.length > 1"
                type="button"
                class="btn btn--icon btn--danger-soft backend-item__remove"
                :title="t('l4Workbench.core.removeBackend')"
                :aria-label="t('l4Workbench.core.removeBackend')"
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

          <button
            type="button"
            class="btn btn--sm btn--secondary backend-add"
            data-test="add-backend"
            @click="addBackend"
          >
            {{ t('l4Workbench.core.addBackend') }}
          </button>
          <p class="field-hint">{{ t('l4Workbench.core.backendsDesc') }}</p>
        </div>

        <!-- Status & Tags Compact Row -->
        <div class="core-footer-grid">
          <div class="status-tile">
            <label class="toggle toggle--status" :class="{ 'toggle--active': form.enabled }">
              <input
                v-model="form.enabled"
                data-test="rule-enabled"
                type="checkbox"
                class="toggle__input"
              >
              <span class="toggle__content">
                <span class="toggle__label">{{ t('l4Workbench.core.enabledLabel') }}</span>
                <span class="toggle__desc">
                  {{ isEdit ? t('l4Workbench.core.enabledDescEdit') : t('l4Workbench.core.enabledDescCreate') }}
                </span>
              </span>
              <span class="toggle__slider" aria-hidden="true" />
            </label>
          </div>

          <div class="form-group">
            <label class="form-label" for="l4-tag-input">{{ t('l4Workbench.core.tagsLabel') }}</label>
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
                    :aria-label="t('l4Workbench.core.removeTagAria', { tag })"
                    @click="removeTag(index)"
                  >
                    <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                      <line x1="18" y1="6" x2="6" y2="18"/>
                      <line x1="6" y1="6" x2="18" y2="18"/>
                    </svg>
                  </button>
                </span>
                <input
                  id="l4-tag-input"
                  v-model="tagInput"
                  data-test="tag-input"
                  type="text"
                  class="tag-input__field"
                  :placeholder="t('l4Workbench.core.tagsPlaceholder')"
                  @keydown.enter.prevent="addTag"
                >
              </div>
            </div>
            <p class="field-hint">{{ t('l4Workbench.core.tagsHint') }}</p>
          </div>
        </div>
      </section>

      <!-- Step 3: Progressive Advanced Capability Modules -->
      <div class="workbench-sections" data-test="l4-advanced-sections">
        <!-- Module 1: PROXY Protocol (TCP only) -->
        <WorkbenchSection
          v-if="form.protocol === 'tcp'"
          ref="proxyProtocolSectionRef"
          v-model="sectionsOpen.proxy_protocol"
          section-id="proxy_protocol"
          data-test="section-proxy-protocol"
          :title="t('l4Workbench.sections.proxyProtocol.title')"
          :summary="t('l4Workbench.sections.proxyProtocol.summary')"
          :configured-count="proxyProtocolConfiguredCount"
          :has-error="Boolean(fieldErrors.trusted_peers)"
        >
          <template #icon>
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M4 12h16" />
              <path d="M10 6l-6 6 6 6" />
              <path d="M14 6l6 6-6 6" />
            </svg>
          </template>

          <div class="option-list">
            <label class="option-row" :class="{ 'option-row--active': form.tuning.proxy_protocol.decode }">
              <input
                v-model="form.tuning.proxy_protocol.decode"
                data-test="proxy-protocol-decode"
                type="checkbox"
                class="toggle__input"
              >
              <span class="toggle__slider" aria-hidden="true" />
              <span class="option-row__content">
                <span class="option-row__label">{{ t('l4Workbench.sections.proxyProtocol.decodeLabel') }}</span>
                <span class="option-row__desc">{{ t('l4Workbench.sections.proxyProtocol.decodeDesc') }}</span>
              </span>
            </label>

            <label class="option-row" :class="{ 'option-row--active': form.tuning.proxy_protocol.send }">
              <input
                v-model="form.tuning.proxy_protocol.send"
                data-test="proxy-protocol-send"
                type="checkbox"
                class="toggle__input"
              >
              <span class="toggle__slider" aria-hidden="true" />
              <span class="option-row__content">
                <span class="option-row__label">{{ t('l4Workbench.sections.proxyProtocol.sendLabel') }}</span>
                <span class="option-row__desc">{{ t('l4Workbench.sections.proxyProtocol.sendDesc') }}</span>
              </span>
            </label>
          </div>

          <div v-if="form.tuning.proxy_protocol.decode || form.trusted_peers_text" class="form-group">
            <label class="form-label" for="l4-proxy-trusted-peers">
              {{ t('l4Workbench.sections.proxyProtocol.trustedPeersLabel') }}
            </label>
            <textarea
              id="l4-proxy-trusted-peers"
              v-model="form.trusted_peers_text"
              data-test="proxy-protocol-trusted-peers"
              class="input input--textarea"
              :class="{ 'input--error': fieldErrors.trusted_peers }"
              rows="2"
              :placeholder="t('l4Workbench.sections.proxyProtocol.trustedPeersPlaceholder')"
              :aria-invalid="fieldErrors.trusted_peers ? 'true' : undefined"
              :aria-describedby="fieldErrors.trusted_peers ? 'l4-trusted-peers-error' : undefined"
              @input="fieldErrors.trusted_peers = ''"
            ></textarea>
            <FieldError v-if="fieldErrors.trusted_peers" id="l4-trusted-peers-error">
              {{ fieldErrors.trusted_peers }}
            </FieldError>
            <p v-else class="field-hint">{{ t('l4Workbench.sections.proxyProtocol.trustedPeersHint') }}</p>
          </div>
        </WorkbenchSection>

        <!-- Module 2: Security Protection Plugins -->
        <WorkbenchSection
          ref="securitySectionRef"
          v-model="sectionsOpen.security"
          section-id="security"
          data-test="section-security"
          :title="t('l4Workbench.sections.security.title')"
          :summary="t('l4Workbench.sections.security.summary')"
          :configured-count="securityConfiguredCount"
        >
          <template #icon>
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z" />
            </svg>
          </template>

          <InlinePluginCapabilityCard
            v-model="form.policy_ref"
            data-test="l4-plugin-capabilities"
            :title="t('l4Workbench.sections.security.cardTitle')"
            :description="t('l4Workbench.sections.security.cardDesc')"
            :plugin-ids="L4_SECURITY_PLUGIN_IDS"
            :agent-id="resolvedAgentId"
            extension-point="l4.accept"
            bindable
          />
        </WorkbenchSection>

        <!-- Module 3: Relay Chain, Egress & Access Logging -->
        <WorkbenchSection
          ref="routingSectionRef"
          v-model="sectionsOpen.routing"
          section-id="routing"
          data-test="section-routing"
          :title="t('l4Workbench.sections.routing.title')"
          :summary="t('l4Workbench.sections.routing.summary')"
          :configured-count="routingConfiguredCount"
        >
          <template #icon>
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <circle cx="6" cy="6" r="3" />
              <circle cx="18" cy="18" r="3" />
              <path d="M8.6 7.4l6.8 9.2" />
              <circle cx="18" cy="6" r="3" />
            </svg>
          </template>

          <!-- Relay Chain -->
          <div class="module-block">
            <div v-if="!relayListeners.length" class="relay-alert relay-alert--warning">
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                <path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/>
                <line x1="12" y1="9" x2="12" y2="13"/>
                <line x1="12" y1="17" x2="12.01" y2="17"/>
              </svg>
              <span>{{ t('l4Workbench.sections.routing.noRelayListeners') }}</span>
            </div>

            <div v-else-if="!hasRelayConfig" class="relay-alert relay-alert--info">
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                <circle cx="12" cy="12" r="10"/>
                <line x1="12" y1="16" x2="12" y2="12"/>
                <line x1="12" y1="8" x2="12.01" y2="8"/>
              </svg>
              <span>{{ t('l4Workbench.sections.routing.directRelayHint', { protocol: form.protocol === 'udp' ? 'UDP' : 'TCP' }) }}</span>
            </div>

            <div class="section-header section-header--split">
              <div>
                <h4 class="sub-panel__title">{{ t('l4Workbench.sections.routing.relayChainTitle') }}</h4>
                <p class="section-description">{{ t('l4Workbench.sections.routing.relayChainDesc') }}</p>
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
                {{ t('l4Workbench.sections.routing.manageListeners') }}
              </a>
            </div>

            <RelayChainInput
              v-model="form.relay_layers"
              :listeners="relayListeners"
            />

            <div class="obfs-box">
              <div class="section-header section-header--split">
                <div>
                  <h4 class="sub-panel__title">{{ t('l4Workbench.sections.routing.relayObfsTitle') }}</h4>
                  <p class="section-description">{{ t('l4Workbench.sections.routing.relayObfsDesc') }}</p>
                </div>
                <label class="toggle toggle--inline" :class="{ 'toggle--active': form.relay_obfs, 'toggle--disabled': relayObfsDisabled }">
                  <input
                    v-model="form.relay_obfs"
                    data-test="relay-obfs"
                    type="checkbox"
                    class="toggle__input"
                    :disabled="relayObfsDisabled"
                  >
                  <span class="toggle__slider" aria-hidden="true" />
                  <span class="toggle__content">
                    <span class="toggle__label">{{ t('common.enable') }}</span>
                  </span>
                </label>
              </div>
              <p v-if="relayObfsDisabled" class="form-help-text">{{ relayObfsUnsupportedReason }}</p>
              <p v-else class="field-hint">{{ t('l4Workbench.sections.routing.relayObfsHint') }}</p>
            </div>
          </div>

          <!-- Load Balancing & Egress Profile -->
          <div class="form-row">
            <div class="form-group">
              <label class="form-label">{{ t('l4Workbench.sections.routing.lbStrategyLabel') }}</label>
              <BaseSelect
                v-model="form.load_balancing.strategy"
                name="load-balancing-strategy"
                :aria-label="t('l4Workbench.sections.routing.lbStrategyLabel')"
                class="rule-form__select"
                :options="lbStrategyOptions"
                @update:model-value="handleStrategyChange"
              />
              <p class="field-hint">{{ t('l4Workbench.sections.routing.lbStrategyHint') }}</p>
            </div>

            <div class="form-group">
              <label class="form-label">{{ t('l4Workbench.sections.routing.egressProfileLabel') }}</label>
              <BaseSelect
                v-model="egressProfileModel"
                name="egress-profile"
                :aria-label="t('l4Workbench.sections.routing.egressProfileLabel')"
                class="rule-form__select"
                :options="egressProfileOptions"
              />
              <p class="field-hint">{{ t('l4Workbench.sections.routing.egressProfileHint') }}</p>
            </div>
          </div>

          <!-- Access Log Mode -->
          <div class="form-group">
            <label class="form-label">{{ t('l4Workbench.sections.routing.accessLogLabel') }}</label>
            <BaseSelect
              v-model="form.access_log_mode"
              name="l4-access-log-mode"
              :aria-label="t('l4Workbench.sections.routing.accessLogLabel')"
              class="rule-form__select"
              :options="accessLogModeOptions"
            />
            <p class="field-hint">{{ t('l4Workbench.sections.routing.accessLogHint') }}</p>
          </div>
        </WorkbenchSection>
      </div>
    </div>

    <!-- Sticky Workbench Footer -->
    <div class="rule-form__footer">
      <FieldError v-if="error" block class="rule-form__submit-error">{{ error }}</FieldError>
      <button
        type="button"
        class="btn btn--secondary"
        :disabled="isSubmitting"
        @click="emit('cancel')"
      >
        {{ t('l4Workbench.actions.cancel') }}
      </button>
      <button
        type="submit"
        class="btn btn--primary rule-form__submit"
        :disabled="isSubmitting"
        :aria-busy="isSubmitting ? 'true' : undefined"
      >
        <span v-if="isSubmitting" class="spinner spinner--sm" aria-hidden="true"></span>
        <span>{{ isEdit ? t('l4Workbench.actions.save') : t('l4Workbench.actions.create') }}</span>
      </button>
    </div>

    <ConfirmDialog
      v-model="relayLinkGuard.confirmOpen.value"
      :title="relayLinkGuard.confirmTitle.value"
      :message="relayLinkGuard.confirmMessage.value"
      :confirm-text="relayLinkGuard.confirmText.value"
      :cancel-text="relayLinkGuard.cancelText.value"
      tone="danger"
      data-test="l4-rule-form-leave-confirm"
      @confirm="relayLinkGuard.confirmLeave()"
      @cancel="relayLinkGuard.cancelLeave()"
    />
  </form>
</template>

<script setup>
import { computed, inject, nextTick, ref, watch } from 'vue'
import { routerKey } from 'vue-router'
import { useCreateL4Rule, useUpdateL4Rule } from '../hooks/useL4Rules'
import { useAllRelayListeners } from '../hooks/useRelayListeners'
import { useEgressProfiles } from '../hooks/useEgressProfiles'
import { useDirtySnapshot, useUnsavedGuard } from '../composables/useUnsavedGuard'
import { useI18n } from '../i18n'
import { useAutoI18n } from '../i18n/domTranslator'
import RelayChainInput from './RelayChainInput.vue'
import BaseBadge from './base/BaseBadge.vue'
import BaseSelect from './base/BaseSelect.vue'
import ConfirmDialog from './base/ConfirmDialog.vue'
import FieldError from './base/FieldError.vue'
import WorkbenchSection from './base/WorkbenchSection.vue'
import InlinePluginCapabilityCard from './plugins/InlinePluginCapabilityCard.vue'
import L4FlowPreview from './l4/L4FlowPreview.vue'
import { buildProxyEntryAuthPayload } from './l4/proxyEntryAuth'
import { getDefaultTuning, mergeTuning, normalizeTrustedPeersList, resetTuningForProtocol } from './l4/tuningState'

const { t } = useI18n()

const L4_SECURITY_PLUGIN_IDS = ['ip-policy', 'rate-limit']

const L4_PROTOCOL_OPTIONS = [
  { value: 'tcp', label: 'TCP' },
  { value: 'udp', label: 'UDP' }
]

const MAX_L4_PORT_RANGE_COUNT = 1000

const MODE_ORDER = ['tcp', 'tls_sni', 'proxy']

const props = defineProps({
  initialData: { type: Object, default: null },
  l4Rules: { type: Array, default: () => [] },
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

const resolvedAgentId = computed(() => String(props.agentId?.value ?? props.agentId ?? '').trim())
const createL4Rule = useCreateL4Rule(props.agentId)
const updateL4Rule = useUpdateL4Rule(props.agentId)
const { data: relayListenersData } = useAllRelayListeners()
const { data: egressProfilesData } = useEgressProfiles()
const isEdit = computed(() => !!props.initialData?.id)
const relayListeners = computed(() => relayListenersData.value ?? [])
const egressProfiles = computed(() => egressProfilesData.value ?? [])
const enabledEgressProfiles = computed(() => egressProfiles.value.filter((profile) => {
  const id = Number(profile.id)
  return Number.isInteger(id) && id > 0 && profile.enabled !== false
}))

const modeCards = computed(() => [
  {
    value: 'tcp',
    title: t('l4Workbench.mode.tcp.title'),
    desc: t('l4Workbench.mode.tcp.desc'),
    badge: '',
  },
  {
    value: 'tls_sni',
    title: t('l4Workbench.mode.tlsSni.title'),
    desc: t('l4Workbench.mode.tlsSni.desc'),
    badge: t('l4Workbench.mode.tlsSni.tcpOnlyBadge'),
  },
  {
    value: 'proxy',
    title: t('l4Workbench.mode.proxy.title'),
    desc: t('l4Workbench.mode.proxy.desc'),
    badge: '',
  },
])

const backendPortModeOptions = computed(() => [
  { value: 'offset', label: t('l4Workbench.core.backendPortModeOffset') },
  { value: 'fixed', label: t('l4Workbench.core.backendPortModeFixed') },
])

const lbStrategyOptions = computed(() => [
  { value: 'adaptive', label: t('l4Workbench.sections.routing.lbAdaptive') },
  { value: 'round_robin', label: t('l4Workbench.sections.routing.lbRoundRobin') },
  { value: 'random', label: t('l4Workbench.sections.routing.lbRandom') },
])

const accessLogModeOptions = computed(() => [
  { value: 'inherit', label: t('l4Workbench.sections.routing.accessLogInherit') },
  { value: 'enabled', label: t('l4Workbench.sections.routing.accessLogEnabled') },
  { value: 'disabled', label: t('l4Workbench.sections.routing.accessLogDisabled') },
])

let backendIdCounter = 0

function createBackend(data = {}) {
  const host = data.host || ''
  const port = data.port || 0
  const address = host && port ? `${host}:${port}` : (data.address || '')
  return {
    id: `b-${Date.now()}-${backendIdCounter++}`,
    address,
    host,
    port,
  }
}

const SUPPORTED_L4_STRATEGIES = new Set(['adaptive', 'round_robin', 'random'])

function normalizeL4Strategy(value) {
  const strategy = String(value || '').trim().toLowerCase()
  return SUPPORTED_L4_STRATEGIES.has(strategy) ? strategy : 'adaptive'
}

function normalizeSNIHostsList(value) {
  if (Array.isArray(value)) {
    return value
      .map((item) => String(item || '').trim().toLowerCase().replace(/\.+$/, ''))
      .filter(Boolean)
  }
  if (typeof value === 'string') {
    return value
      .split(/[\s,]+/)
      .map((item) => item.trim().toLowerCase().replace(/\.+$/, ''))
      .filter(Boolean)
  }
  return []
}

function normalizeInitialBackends(initialData) {
  if (initialData?.backends?.length > 0) {
    return initialData.backends.map(b => createBackend(b))
  }
  return [createBackend()]
}

function normalizePolicyRef(value) {
  if (!value || typeof value !== 'object') return null
  const id = String(value.id || '').trim()
  if (!id) return null
  return value.overlay !== undefined ? { id, overlay: value.overlay } : { id }
}

function isValidIPv4(ip) {
  const parts = ip.split('.')
  if (parts.length !== 4) return false
  return parts.every((part) => /^\d{1,3}$/.test(part) && Number(part) >= 0 && Number(part) <= 255)
}

function isValidIPv6(ip) {
  if (!ip || ip.includes(':::')) return false
  const doubleColonParts = ip.split('::')
  if (doubleColonParts.length > 2) return false
  const checkGroup = (group) => /^[0-9a-fA-F]{1,4}$/.test(group)
  const expandSide = (side) => {
    if (!side) return []
    const items = side.split(':')
    const last = items[items.length - 1]
    if (last && last.includes('.')) {
      if (!isValidIPv4(last)) return null
      items.pop()
      if (!items.every(checkGroup)) return null
      return [...items, '0', '0']
    }
    if (!items.every(checkGroup)) return null
    return items
  }
  const left = expandSide(doubleColonParts[0])
  if (!left) return false
  if (doubleColonParts.length === 1) return left.length === 8
  const right = expandSide(doubleColonParts[1])
  if (!right) return false
  return left.length + right.length < 8
}

function isValidTrustedPeerEntry(entry) {
  const raw = String(entry || '').trim()
  if (!raw) return false
  const slashIdx = raw.indexOf('/')
  if (slashIdx === -1) {
    return isValidIPv4(raw) || isValidIPv6(raw)
  }
  if (raw.indexOf('/', slashIdx + 1) !== -1) return false
  const ip = raw.slice(0, slashIdx)
  const prefixRaw = raw.slice(slashIdx + 1)
  if (!/^\d{1,3}$/.test(prefixRaw)) return false
  const prefix = Number(prefixRaw)
  if (isValidIPv4(ip)) return prefix >= 0 && prefix <= 32
  if (isValidIPv6(ip)) return prefix >= 0 && prefix <= 128
  return false
}

function getRelayLayers(value) {
  if (Array.isArray(value?.relay_layers) && value.relay_layers.length > 0) {
    return value.relay_layers
  }
  return []
}

function createFormState(initialData) {
  const protocol = initialData?.protocol || 'tcp'
  const rawMode = String(initialData?.listen_mode || 'tcp').toLowerCase()
  const initialListenMode = rawMode === 'proxy'
    ? 'proxy'
    : (rawMode === 'tls_sni' && protocol === 'tcp' ? 'tls_sni' : 'tcp')
  const rawPort = initialData?.listen_port
  const listenPort = rawPort != null && rawPort !== '' && Number(rawPort) > 0 ? Number(rawPort) : ''
  const rawPortEnd = initialData?.listen_port_end
  const listenPortEnd = rawPortEnd != null && rawPortEnd !== '' && Number(rawPortEnd) > 0 ? Number(rawPortEnd) : ''
  const backendPortMode = String(initialData?.backend_port_mode || '').toLowerCase() === 'fixed' ? 'fixed' : 'offset'
  const tuning = mergeTuning(initialData?.tuning, protocol)
  const sniHosts = normalizeSNIHostsList(initialData?.sni_hosts)
  return {
    protocol,
    listen_host: initialData?.listen_host || '0.0.0.0',
    listen_port: listenPort,
    listen_port_end: initialListenMode === 'tcp' ? listenPortEnd : '',
    backend_port_mode: backendPortMode,
    backends: normalizeInitialBackends(initialData),
    load_balancing: {
      strategy: normalizeL4Strategy(initialData?.load_balancing?.strategy),
    },
    tuning,
    trusted_peers_text: tuning.proxy_protocol.trusted_peers.join('\n'),
    egress_profile_id: initialData?.egress_profile_id == null ? 0 : Number(initialData.egress_profile_id),
    enabled: initialData?.enabled !== false,
    access_log_mode: initialData?.access_log_enabled === true ? 'enabled' : (initialData?.access_log_enabled === false ? 'disabled' : 'inherit'),
    tags: Array.isArray(initialData?.tags) ? [...initialData.tags] : [],
    listen_mode: initialListenMode,
    sni_hosts_text: sniHosts.join('\n'),
    sni_default: initialData?.sni_default === true,
    proxy_entry_auth: {
      enabled: initialData?.proxy_entry_auth?.enabled === true,
      username: initialData?.proxy_entry_auth?.username || '',
      password: initialData?.proxy_entry_auth?.password || '',
    },
    policy_ref: normalizePolicyRef(initialData?.policy_ref),
    relay_layers: getRelayLayers(initialData),
    relay_obfs: initialData?.relay_obfs === true,
  }
}

const form = ref(createFormState(props.initialData))
const portRangeEnabled = ref(Boolean(form.value.listen_port_end && Number(form.value.listen_port_end) > 0))
const sectionsOpen = ref({
  proxy_protocol: false,
  security: false,
  routing: false,
})

const proxyProtocolSectionRef = ref(null)
const securitySectionRef = ref(null)
const routingSectionRef = ref(null)
const proxyAuthPanelRef = ref(null)

const tagInput = ref('')
const error = ref('')
const fieldErrors = ref({
  listen_port: '',
  listen_port_end: '',
  listen_mode: '',
  sni_hosts: '',
  trusted_peers: '',
  proxy_auth_password: '',
})
const backendErrors = ref([])
const dragState = ref({ from: -1, to: -1 })
const formRef = ref(null)
useAutoI18n(formRef)
const submitting = ref(false)
const isSubmitting = computed(() => (
  submitting.value
  || createL4Rule.isPending?.value === true
  || updateL4Rule.isPending?.value === true
))

const { isDirty, markClean } = useDirtySnapshot(() => ({
  protocol: form.value.protocol,
  listen_host: form.value.listen_host,
  listen_port: form.value.listen_port === '' || form.value.listen_port == null ? '' : Number(form.value.listen_port),
  listen_port_end: form.value.listen_port_end === '' || form.value.listen_port_end == null ? '' : Number(form.value.listen_port_end),
  backend_port_mode: form.value.backend_port_mode,
  backends: form.value.backends.map((b) => ({ address: b.address })),
  strategy: form.value.load_balancing?.strategy,
  proxy_protocol_decode: Boolean(form.value.tuning?.proxy_protocol?.decode),
  proxy_protocol_send: Boolean(form.value.tuning?.proxy_protocol?.send),
  proxy_protocol_trusted_peers: normalizeTrustedPeersList(form.value.trusted_peers_text),
  egress_profile_id: Number(form.value.egress_profile_id) || 0,
  enabled: form.value.enabled,
  access_log_mode: form.value.access_log_mode,
  tags: form.value.tags,
  listen_mode: form.value.listen_mode,
  sni_hosts: normalizeSNIHostsList(form.value.sni_hosts_text),
  sni_default: Boolean(form.value.sni_default),
  proxy_entry_auth: {
    enabled: Boolean(form.value.proxy_entry_auth?.enabled),
    username: form.value.proxy_entry_auth?.username || '',
    password: form.value.proxy_entry_auth?.password || ''
  },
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

async function handleFlowJump(sectionId) {
  if (sectionId === 'core-proxy-auth') {
    await nextTick()
    proxyAuthPanelRef.value?.scrollIntoView?.({ behavior: 'smooth', block: 'center' })
    return
  }
  if (Object.prototype.hasOwnProperty.call(sectionsOpen.value, sectionId)) {
    sectionsOpen.value[sectionId] = true
    await nextTick()
    const refMap = {
      proxy_protocol: proxyProtocolSectionRef.value,
      security: securitySectionRef.value,
      routing: routingSectionRef.value,
    }
    refMap[sectionId]?.scrollIntoView?.({ behavior: 'smooth', block: 'nearest' })
  }
}

async function focusFirstInvalidField() {
  if (fieldErrors.value.listen_port_end && !portRangeEnabled.value) {
    portRangeEnabled.value = true
  }
  if (fieldErrors.value.trusted_peers) {
    sectionsOpen.value.proxy_protocol = true
  }
  await nextTick()
  const field = formRef.value?.querySelector?.('[aria-invalid="true"]')
  if (!field) return
  if (typeof field.scrollIntoView === 'function') {
    field.scrollIntoView({ block: 'center', behavior: 'smooth' })
  }
  field.focus?.({ preventScroll: true })
}

function describeSubmitError(err) {
  const message = err?.response?.data?.message || err?.message || (typeof err === 'string' ? err : '')
  return String(message || '').trim() || t('l4Workbench.errors.submitFallback')
}

function resetBackendErrors() {
  backendErrors.value = form.value.backends.map(() => '')
}

function convergeIncompatibleEgressProfile() {
  if (String(form.value.protocol).toLowerCase() !== 'udp') return
  const currentId = Number(form.value.egress_profile_id)
  if (!Number.isInteger(currentId) || currentId <= 0) return
  const matched = egressProfiles.value.find((profile) => Number(profile.id) === currentId)
  if (matched && String(matched.type || '').toLowerCase() === 'http') {
    form.value.egress_profile_id = 0
  }
}

function applyProtocolChange(nextProto) {
  if (form.value.protocol === nextProto) return
  form.value.protocol = nextProto
  form.value.tuning = resetTuningForProtocol(form.value.tuning, nextProto)
  fieldErrors.value.listen_mode = ''
  fieldErrors.value.trusted_peers = ''
  if (nextProto === 'udp') {
    form.value.trusted_peers_text = ''
    form.value.relay_obfs = false
    if (form.value.listen_mode === 'tls_sni') {
      form.value.listen_mode = 'tcp'
    }
    convergeIncompatibleEgressProfile()
  }
  if (!isEdit.value) updateAutoTags()
}

function selectProtocol(nextProto) {
  applyProtocolChange(nextProto)
}

function selectListenMode(nextMode) {
  if (nextMode === 'tls_sni' && form.value.protocol !== 'tcp') {
    applyProtocolChange('tcp')
  }
  form.value.listen_mode = nextMode
  fieldErrors.value.listen_mode = ''
  fieldErrors.value.sni_hosts = ''
  fieldErrors.value.proxy_auth_password = ''
  if (nextMode !== 'tcp') {
    portRangeEnabled.value = false
    form.value.listen_port_end = ''
    fieldErrors.value.listen_port_end = ''
  }
}

async function onModeCardKeydown(event, currentMode) {
  const idx = MODE_ORDER.indexOf(currentMode)
  if (idx < 0) return
  let nextIdx = -1
  if (event.key === 'ArrowRight' || event.key === 'ArrowDown') nextIdx = (idx + 1) % MODE_ORDER.length
  else if (event.key === 'ArrowLeft' || event.key === 'ArrowUp') nextIdx = (idx - 1 + MODE_ORDER.length) % MODE_ORDER.length
  else if (event.key === 'Home') nextIdx = 0
  else if (event.key === 'End') nextIdx = MODE_ORDER.length - 1
  if (nextIdx < 0) return
  event.preventDefault()
  const nextMode = MODE_ORDER[nextIdx]
  selectListenMode(nextMode)
  await nextTick()
  formRef.value?.querySelector?.(`[data-test="l4-mode-card-${nextMode}"]`)?.focus?.()
}

function togglePortRange(enabled) {
  portRangeEnabled.value = Boolean(enabled)
  if (!portRangeEnabled.value) {
    form.value.listen_port_end = ''
    fieldErrors.value.listen_port_end = ''
    updateAutoTags()
  }
}

function onListenPortInput() {
  if (fieldErrors.value.listen_port) fieldErrors.value.listen_port = ''
  if (fieldErrors.value.listen_port_end) fieldErrors.value.listen_port_end = ''
  if (fieldErrors.value.listen_mode) fieldErrors.value.listen_mode = ''
  updateAutoTags()
}

function onListenPortEndInput() {
  if (fieldErrors.value.listen_port_end) fieldErrors.value.listen_port_end = ''
  updateAutoTags()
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

const parsedTrustedPeers = computed(() => normalizeTrustedPeersList(form.value.trusted_peers_text))
const parsedSniHosts = computed(() => normalizeSNIHostsList(form.value.sni_hosts_text))

const hasTuningChanges = computed(() => {
  const defaults = getDefaultTuning(form.value.protocol)
  const tuning = form.value.tuning
  return (
    tuning.proxy_protocol.decode !== defaults.proxy_protocol.decode ||
    tuning.proxy_protocol.send !== defaults.proxy_protocol.send ||
    parsedTrustedPeers.value.length > 0
  )
})

const isProxyEntry = computed(() => form.value.listen_mode === 'proxy')
const isTLSSNIMode = computed(() => form.value.listen_mode === 'tls_sni')
const isProxyEntryAuthAvailable = computed(() => form.value.listen_mode === 'proxy')
const requiresBackends = computed(() => !isProxyEntry.value)
const supportsPortRange = computed(() => form.value.listen_mode === 'tcp')
const hasRedactedProxyPassword = computed(() => (
  Boolean(props.initialData?.proxy_entry_auth?.enabled)
  && !String(props.initialData?.proxy_entry_auth?.password || '')
))

const previewBackends = computed(() => (
  form.value.backends
    .map((b) => String(b.address || '').trim())
    .filter(Boolean)
))

const filteredEgressProfiles = computed(() => enabledEgressProfiles.value.filter((profile) => {
  if (String(form.value.protocol).toLowerCase() !== 'udp') return true
  return profile.type !== 'http'
}))
const egressProfileOptions = computed(() => [
  { value: '0', label: t('l4Workbench.sections.routing.egressDirect') },
  ...filteredEgressProfiles.value.map((profile) => ({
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
  }
})
const selectedEgressProfileID = computed(() => {
  const id = Number(form.value.egress_profile_id)
  if (!Number.isInteger(id) || id <= 0) return null
  return filteredEgressProfiles.value.some((profile) => Number(profile.id) === id) ? id : null
})
const selectedEgressProfileLabel = computed(() => {
  const id = selectedEgressProfileID.value
  if (id == null) return ''
  const match = filteredEgressProfiles.value.find((profile) => Number(profile.id) === id)
  return match ? String(match.name || `#${match.id}`) : ''
})

const samePortTCPProxyRule = computed(() => {
  if (!(form.value.protocol === 'udp' && form.value.listen_mode === 'proxy')) return true
  const currentId = props.initialData?.id
  const listenPort = Number(form.value.listen_port)
  const listenHost = String(form.value.listen_host || '0.0.0.0').trim()
  return (props.l4Rules || []).some((rule) =>
    rule?.id !== currentId
    && rule?.protocol === 'tcp'
    && rule?.listen_mode === 'proxy'
    && Number(rule?.listen_port) === listenPort
    && String(rule?.listen_host || '0.0.0.0').trim() === listenHost
  )
})

const hasRelayConfig = computed(() => (
  Array.isArray(form.value.relay_layers) && form.value.relay_layers.length > 0
))
const relayHopCount = computed(() => (
  Array.isArray(form.value.relay_layers) ? form.value.relay_layers.length : 0
))

const selectedRelayListeners = computed(() => {
  const listenerMap = new Map(relayListeners.value.map((listener) => [Number(listener.id), listener]))
  const layers = getRelayLayers(form.value)
  if (!layers.length) return []
  return (layers[0] || [])
    .map((id) => listenerMap.get(Number(id)) || null)
    .filter(Boolean)
})
const firstRelayListener = computed(() => selectedRelayListeners.value[0] ?? null)

const relayObfsUnsupportedReason = computed(() => {
  const layers = getRelayLayers(form.value)
  if (!layers.length || !layers[0]?.length) {
    return t('l4Workbench.sections.routing.relayObfsDirectReason')
  }
  if (form.value.protocol !== 'tcp') {
    return t('l4Workbench.sections.routing.relayObfsUdpReason')
  }
  if (!firstRelayListener.value) {
    return t('l4Workbench.sections.routing.relayObfsMissingReason')
  }
  if (firstRelayListener.value.transport_mode !== 'tls_tcp') {
    return t('l4Workbench.sections.routing.relayObfsQuicReason')
  }
  return ''
})
const relayObfsDisabled = computed(() => Boolean(relayObfsUnsupportedReason.value))

// Configured counts for progressive WorkbenchSection badges
const proxyProtocolConfiguredCount = computed(() => {
  let count = 0
  if (form.value.tuning?.proxy_protocol?.decode) count += 1
  if (form.value.tuning?.proxy_protocol?.send) count += 1
  if (parsedTrustedPeers.value.length > 0) count += 1
  return count
})

const securityConfiguredCount = computed(() => (form.value.policy_ref?.id ? 1 : 0))

const routingConfiguredCount = computed(() => {
  let count = 0
  if (hasRelayConfig.value) count += 1
  if (form.value.relay_obfs) count += 1
  if (form.value.load_balancing?.strategy && form.value.load_balancing.strategy !== 'adaptive') count += 1
  if (selectedEgressProfileID.value != null) count += 1
  if (form.value.access_log_mode !== 'inherit') count += 1
  return count
})

watch(() => props.initialData, (value) => {
  form.value = createFormState(value)
  convergeIncompatibleEgressProfile()
  portRangeEnabled.value = Boolean(form.value.listen_port_end && Number(form.value.listen_port_end) > 0)
  sectionsOpen.value = { proxy_protocol: false, security: false, routing: false }
  tagInput.value = ''
  dragState.value = { from: -1, to: -1 }
  error.value = ''
  fieldErrors.value = {
    listen_port: '',
    listen_port_end: '',
    listen_mode: '',
    sni_hosts: '',
    trusted_peers: '',
    proxy_auth_password: '',
  }
  resetBackendErrors()
  markClean()
}, { immediate: true })

watch(egressProfiles, () => {
  convergeIncompatibleEgressProfile()
}, { immediate: true })

watch(() => form.value.listen_mode, () => {
  if (!isEdit.value) updateAutoTags()
})

watch([() => form.value.relay_layers, firstRelayListener], ([relayLayers]) => {
  if (
    !Array.isArray(relayLayers)
    || relayLayers.length === 0
    || firstRelayListener.value?.transport_mode !== 'tls_tcp'
  ) {
    form.value.relay_obfs = false
  }
  if (!isEdit.value) updateAutoTags()
})

const LB_TAG_MAP = { adaptive: 'ADP', round_robin: 'RR', random: 'RND' }
const LB_TAG_SET = new Set(Object.values(LB_TAG_MAP))
const LISTEN_MODE_LABELS = { tcp: 'TCP转发', udp: 'UDP转发', proxy: '代理', tls_sni: 'TLS SNI' }
const LISTEN_MODE_LABEL_SET = new Set(Object.values(LISTEN_MODE_LABELS))

function isL4AutoTag(tag) {
  return tag === 'TCP' || tag === 'UDP' || /^:\d+(-\d+)?$/.test(tag) ||
    /^(TCP|UDP) 监听端口 \d+/.test(tag) ||
    tag.startsWith('监听端口') || tag.startsWith('上游端口') ||
    LB_TAG_SET.has(tag) ||
    LISTEN_MODE_LABEL_SET.has(tag) ||
    tag === 'Relay'
}

function getListenModeTag(mode, protocol) {
  const m = String(mode || '').toLowerCase()
  const p = String(protocol || '').toLowerCase()
  if (m === 'proxy') return '代理'
  if (m === 'tls_sni') return 'TLS SNI'
  return p === 'udp' ? 'UDP转发' : 'TCP转发'
}

function formatPortAutoTag(port, portEnd) {
  if (!port) return null
  if (portEnd && portEnd > port) return `:${port}-${portEnd}`
  return `:${port}`
}

function updateAutoTags() {
  if (isEdit.value) return
  const protocol = form.value.protocol.toUpperCase()
  const listenPort = Number(form.value.listen_port)
  const listenPortEnd = supportsPortRange.value && portRangeEnabled.value ? Number(form.value.listen_port_end) : 0
  const portTag = formatPortAutoTag(listenPort, listenPortEnd)
  const lbTag = LB_TAG_MAP[form.value.load_balancing.strategy]
  const modeTag = getListenModeTag(form.value.listen_mode, form.value.protocol)
  const relayTag = (Array.isArray(form.value.relay_layers) && form.value.relay_layers.length > 0) ? 'Relay' : null
  form.value.tags = form.value.tags.filter(tag => !isL4AutoTag(tag))
  const sysTags = [
    protocol,
    ...(portTag ? [portTag] : []),
    ...(lbTag ? [lbTag] : []),
    modeTag,
    ...(relayTag ? [relayTag] : []),
  ]
  form.value.tags = [...sysTags, ...form.value.tags]
}

function handleStrategyChange() {
  form.value.load_balancing.strategy = normalizeL4Strategy(form.value.load_balancing.strategy)
  if (!isEdit.value) updateAutoTags()
}

function addBackend() {
  form.value.backends.push(createBackend())
  backendErrors.value.push('')
}

function removeBackend(index) {
  if (form.value.backends.length > 1) {
    form.value.backends.splice(index, 1)
    backendErrors.value.splice(index, 1)
  }
}

function parseBackendAddress(index) {
  const backend = form.value.backends[index]
  const address = backend.address?.trim() || ''
  const match = address.match(/^(.+):(\d+)$/)
  if (match) {
    backend.host = match[1]
    backend.port = parseInt(match[2], 10)
  } else {
    backend.host = address
    backend.port = 0
  }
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

function buildPayload() {
  form.value.backends.forEach((_, index) => parseBackendAddress(index))

  const protocol = form.value.protocol.toUpperCase()
  const listenPort = Number(form.value.listen_port)
  const rawPortEnd = portRangeEnabled.value ? form.value.listen_port_end : ''
  const parsedPortEnd = supportsPortRange.value && rawPortEnd !== '' && rawPortEnd != null ? Number(rawPortEnd) : 0
  const listenPortEnd = parsedPortEnd > listenPort ? parsedPortEnd : 0
  const portTag = formatPortAutoTag(listenPort, listenPortEnd)
  const lbTag = LB_TAG_MAP[form.value.load_balancing.strategy]
  const modeTag = getListenModeTag(form.value.listen_mode, form.value.protocol)
  const relayTag = (Array.isArray(form.value.relay_layers) && form.value.relay_layers.length > 0) ? 'Relay' : null
  const userTags = form.value.tags.filter(tag => !isL4AutoTag(tag))
  const sysTags = [
    protocol,
    ...(portTag ? [portTag] : []),
    ...(lbTag ? [lbTag] : []),
    modeTag,
    ...(relayTag ? [relayTag] : []),
  ]

  const validBackends = form.value.backends
    .filter(b => b.host && b.port)
    .map(b => ({
      host: b.host.trim(),
      port: Number(b.port),
    }))

  const proxyEntryAuth = isProxyEntryAuthAvailable.value
    ? buildProxyEntryAuthPayload(props.initialData?.proxy_entry_auth, form.value.proxy_entry_auth)
    : { enabled: false, username: '', password: '' }

  const sniHosts = isTLSSNIMode.value ? normalizeSNIHostsList(form.value.sni_hosts_text) : []

  const payload = {
    protocol: form.value.protocol,
    listen_host: form.value.listen_host.trim(),
    listen_port: listenPort,
    listen_port_end: listenPortEnd,
    backend_port_mode: listenPortEnd > listenPort ? (form.value.backend_port_mode === 'fixed' ? 'fixed' : 'offset') : '',
    backends: requiresBackends.value ? validBackends : [],
    load_balancing: {
      strategy: normalizeL4Strategy(form.value.load_balancing.strategy),
    },
    enabled: form.value.enabled,
    tags: [...sysTags, ...userTags],
    listen_mode: form.value.listen_mode,
    sni_hosts: sniHosts,
    sni_default: isTLSSNIMode.value ? Boolean(form.value.sni_default) : false,
    relay_layers: Array.isArray(form.value.relay_layers) ? form.value.relay_layers.map((l) => [...l]) : [],
    relay_obfs: form.value.protocol === 'tcp'
      && firstRelayListener.value?.transport_mode === 'tls_tcp'
      && Array.isArray(form.value.relay_layers)
      && form.value.relay_layers.length > 0
      && form.value.relay_obfs === true,
  }
  if (form.value.access_log_mode === 'enabled') {
    payload.access_log_enabled = true
  } else if (form.value.access_log_mode === 'disabled') {
    payload.access_log_enabled = false
  } else if (isEdit.value) {
    payload.access_log_enabled = null
  }
  if (proxyEntryAuth !== undefined) {
    payload.proxy_entry_auth = proxyEntryAuth
  }
  if (selectedEgressProfileID.value != null) {
    payload.egress_profile_id = selectedEgressProfileID.value
  } else if (isEdit.value && Number(form.value.egress_profile_id) === 0) {
    payload.egress_profile_id = 0
  }
  if (hasTuningChanges.value || isEdit.value) {
    const tuning = form.value.tuning
    const isUdp = form.value.protocol === 'udp'
    payload.tuning = {
      proxy_protocol: {
        decode: isUdp ? false : Boolean(tuning.proxy_protocol.decode),
        send: isUdp ? false : Boolean(tuning.proxy_protocol.send),
        trusted_peers: isUdp ? [] : parsedTrustedPeers.value,
      },
    }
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

  return payload
}

async function handleSubmit() {
  if (isSubmitting.value) return
  error.value = ''
  fieldErrors.value = {
    listen_port: '',
    listen_port_end: '',
    listen_mode: '',
    sni_hosts: '',
    trusted_peers: '',
    proxy_auth_password: '',
  }
  backendErrors.value = form.value.backends.map(() => '')
  form.value.backends.forEach((_, index) => parseBackendAddress(index))

  const validationErrors = []
  const rawPort = form.value.listen_port
  const listenPort = rawPort === '' || rawPort == null ? NaN : Number(rawPort)
  if (!Number.isInteger(listenPort) || listenPort < 1 || listenPort > 65535) {
    fieldErrors.value.listen_port = t('l4Workbench.errors.listenPortRange')
    validationErrors.push(fieldErrors.value.listen_port)
  }

  const rawPortEnd = portRangeEnabled.value ? form.value.listen_port_end : ''
  let listenPortEnd = 0
  if (supportsPortRange.value && rawPortEnd !== '' && rawPortEnd != null) {
    listenPortEnd = Number(rawPortEnd)
    if (!Number.isInteger(listenPortEnd) || listenPortEnd < 1 || listenPortEnd > 65535) {
      fieldErrors.value.listen_port_end = t('l4Workbench.errors.listenPortEndRange')
      validationErrors.push(fieldErrors.value.listen_port_end)
    } else if (Number.isInteger(listenPort) && listenPortEnd < listenPort) {
      fieldErrors.value.listen_port_end = t('l4Workbench.errors.listenPortEndLess')
      validationErrors.push(fieldErrors.value.listen_port_end)
    } else if (Number.isInteger(listenPort) && (listenPortEnd - listenPort + 1) > MAX_L4_PORT_RANGE_COUNT) {
      fieldErrors.value.listen_port_end = t('l4Workbench.errors.listenPortEndMax', { max: MAX_L4_PORT_RANGE_COUNT })
      validationErrors.push(fieldErrors.value.listen_port_end)
    }
  }

  const validBackends = form.value.backends.filter(b => b.host && b.port)
  if (requiresBackends.value && validBackends.length === 0) {
    backendErrors.value = form.value.backends.map(() => t('l4Workbench.errors.backendInvalid'))
    validationErrors.push(t('l4Workbench.errors.backendRequired'))
  } else if (
    supportsPortRange.value
    && Number.isInteger(listenPort)
    && listenPortEnd > listenPort
    && form.value.backend_port_mode !== 'fixed'
  ) {
    const span = listenPortEnd - listenPort
    form.value.backends.forEach((b, index) => {
      if (b.host && b.port && (Number(b.port) + span > 65535)) {
        backendErrors.value[index] = t('l4Workbench.errors.backendOffsetOverflow', { port: b.port, span })
        validationErrors.push(backendErrors.value[index])
      }
    })
  }

  if (!samePortTCPProxyRule.value) {
    fieldErrors.value.listen_mode = t('l4Workbench.errors.udpProxyNeedsTcp')
    validationErrors.push(fieldErrors.value.listen_mode)
  }

  if (isTLSSNIMode.value) {
    const hosts = normalizeSNIHostsList(form.value.sni_hosts_text)
    if (hosts.length === 0 && !form.value.sni_default) {
      fieldErrors.value.sni_hosts = t('l4Workbench.errors.sniRequired')
      validationErrors.push(fieldErrors.value.sni_hosts)
    }
  }

  if (isProxyEntryAuthAvailable.value) {
    try {
      buildProxyEntryAuthPayload(props.initialData?.proxy_entry_auth, form.value.proxy_entry_auth)
    } catch {
      fieldErrors.value.proxy_auth_password = t('l4Workbench.errors.proxyAuthPasswordRequired')
      validationErrors.push(fieldErrors.value.proxy_auth_password)
    }
  }

  if (form.value.protocol === 'tcp' && parsedTrustedPeers.value.length > 0) {
    const invalidPeer = parsedTrustedPeers.value.find((entry) => !isValidTrustedPeerEntry(entry))
    if (invalidPeer) {
      fieldErrors.value.trusted_peers = t('l4Workbench.errors.trustedPeersInvalid')
      validationErrors.push(fieldErrors.value.trusted_peers)
    }
  }

  if (validationErrors.length > 0) {
    error.value = validationErrors[0]
    await focusFirstInvalidField()
    return
  }

  submitting.value = true
  try {
    const payload = buildPayload()
    if (isEdit.value) {
      await updateL4Rule.mutateAsync({ id: props.initialData.id, ...payload })
    } else {
      await createL4Rule.mutateAsync(payload)
    }
    markClean()
    emit('success')
  } catch (err) {
    error.value = describeSubmitError(err)
  } finally {
    submitting.value = false
  }
}
</script>

<style scoped>
.rule-form {
  display: flex;
  flex-direction: column;
  min-height: 0;
  flex: 1 1 auto;
  width: 100%;
  max-height: 100%;
}

.rule-form__body {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
  flex: 1 1 auto;
  min-height: 0;
  overflow-x: hidden;
  overflow-y: auto;
  overscroll-behavior: contain;
  padding: var(--space-5);
  box-sizing: border-box;
}

.workbench-card {
  display: flex;
  flex-direction: column;
  gap: var(--space-3-5, 0.875rem);
  padding: var(--space-4);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  min-width: 0;
  box-sizing: border-box;
}

.workbench-sections {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  min-width: 0;
}

/* Mode selector cards */
.mode-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-2-5);
}

.mode-card {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: var(--space-1-5);
  padding: var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
  min-width: 0;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.mode-card:hover {
  border-color: var(--color-border-strong);
  background: var(--color-bg-hover);
}

.mode-card:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
  border-color: var(--color-primary);
}

.mode-card--active {
  border-color: var(--color-primary);
  background: color-mix(in srgb, var(--color-primary-subtle) 65%, var(--color-bg-surface));
  box-shadow: 0 0 0 1px color-mix(in srgb, var(--color-primary) 45%, transparent), var(--shadow-xs);
}

.mode-card--error {
  border-color: var(--color-danger);
  box-shadow: var(--shadow-focus-danger);
}

.mode-card__top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  width: 100%;
}

.mode-card__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2rem;
  height: 2rem;
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
  color: var(--color-text-secondary);
  flex-shrink: 0;
}

.mode-card--active .mode-card__icon {
  background: var(--color-primary);
  border-color: var(--color-primary);
  color: #ffffff;
}

.mode-card__badges {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
}

.mode-card__radio {
  width: 1rem;
  height: 1rem;
  border-radius: 50%;
  border: 2px solid var(--color-border-strong);
  background: var(--color-bg-surface);
  position: relative;
  flex-shrink: 0;
  transition: border-color var(--duration-fast) var(--ease-default);
}

.mode-card--active .mode-card__radio {
  border-color: var(--color-primary);
}

.mode-card--active .mode-card__radio::after {
  content: '';
  position: absolute;
  inset: 2px;
  border-radius: 50%;
  background: var(--color-primary);
}

.mode-card__title {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  line-height: 1.3;
}

.mode-card__desc {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.45;
  word-break: break-word;
}

.mode-card__note {
  font-size: var(--text-2xs);
  color: var(--color-warning);
  line-height: 1.35;
}

/* Listen entry row */
.listen-entry-row {
  display: flex;
  align-items: stretch;
  gap: var(--space-2);
  min-width: 0;
}

.protocol-segment {
  display: inline-flex;
  align-items: stretch;
  padding: 0.2rem;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  flex-shrink: 0;
}

.protocol-segment__btn {
  min-width: 3.25rem;
  padding: 0 var(--space-2-5);
  border: none;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  font-family: var(--font-mono);
  cursor: pointer;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.protocol-segment__btn:hover:not(.protocol-segment__btn--active) {
  color: var(--color-text-primary);
}

.protocol-segment__btn:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.protocol-segment__btn--active {
  background: var(--color-bg-surface-raised);
  color: var(--color-primary);
  box-shadow: var(--shadow-xs);
}

/* Sub-panels inside core card */
.sub-panel {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  padding: var(--space-3-5, 0.875rem);
  border-radius: var(--radius-lg);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
  min-width: 0;
}

.sub-panel--compact {
  padding: var(--space-3) var(--space-3-5, 0.875rem);
}

.sub-panel--accent {
  border-color: color-mix(in srgb, var(--color-primary) 24%, var(--color-border-default));
  background: color-mix(in srgb, var(--color-primary-subtle) 35%, var(--color-bg-subtle));
}

.sub-panel__title {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  line-height: 1.3;
}

.sub-panel__fields {
  padding-top: var(--space-2);
  border-top: 1px solid var(--color-border-subtle);
}

.inline-switch {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  cursor: pointer;
  min-width: 0;
}

.inline-switch__content {
  display: flex;
  flex-direction: column;
  gap: 0.1rem;
  min-width: 0;
}

.inline-switch__label {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  line-height: 1.3;
}

.inline-switch__desc {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.4;
}

/* Status & Tags footer inside core card */
.core-footer-grid {
  display: grid;
  grid-template-columns: minmax(0, 0.9fr) minmax(0, 1.3fr);
  gap: var(--space-3);
  padding-top: var(--space-3);
  border-top: 1px solid var(--color-border-subtle);
  align-items: start;
}

.status-tile {
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  border: 1px solid color-mix(in srgb, var(--color-primary) 20%, var(--color-border-default));
  background: color-mix(in srgb, var(--color-primary-subtle) 38%, var(--color-bg-surface));
}

.status-tile .toggle--status {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  width: 100%;
  cursor: pointer;
}

.status-tile .toggle__content {
  display: flex;
  flex-direction: column;
  gap: 0.15rem;
  min-width: 0;
}

.status-tile .toggle__label {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.status-tile .toggle__desc {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.module-block {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}

.obfs-box {
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-surface);
}

/* Sticky form footer */
.rule-form__footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: var(--space-2-5);
  flex: 0 0 auto;
  padding: var(--space-3) var(--space-5);
  padding-bottom: max(var(--space-3), env(safe-area-inset-bottom, 0px));
  border-top: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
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
}

/* Shared form primitives */
.form-row {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
}

.form-group {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  min-width: 0;
}

.form-group--block {
  display: flex;
  flex-direction: column;
  width: 100%;
}

.form-label {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-secondary);
  line-height: 1.35;
}

.form-label--required::after {
  content: ' *';
  color: var(--color-danger);
}

.field-hint,
.form-help-text {
  margin: 0.15rem 0 0;
  font-size: var(--text-xs);
  color: var(--color-text-muted);
  line-height: 1.45;
}

.form-help-text {
  color: var(--color-text-tertiary);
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
  gap: var(--space-2);
}

.section-title {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--font-bold);
  color: var(--color-text-primary);
  line-height: 1.3;
  letter-spacing: -0.015em;
}

.section-description {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-muted);
  line-height: 1.45;
}

.option-list {
  display: flex;
  flex-direction: column;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  overflow: hidden;
  background: var(--color-bg-surface);
}

.option-row {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2-5);
  padding: var(--space-2-5) var(--space-3);
  cursor: pointer;
  border-bottom: 1px solid var(--color-border-subtle);
  transition: background var(--duration-fast) var(--ease-default);
}

.option-row:last-child {
  border-bottom: none;
}

.option-row:hover {
  background: var(--color-bg-hover);
}

.option-row__content {
  display: flex;
  flex-direction: column;
  gap: 0.1rem;
  min-width: 0;
}

.option-row__label {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  line-height: 1.35;
}

.option-row__desc {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.45;
}

.toggle {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2);
  cursor: pointer;
}

.toggle--inline {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  white-space: nowrap;
  cursor: pointer;
}

.toggle--disabled {
  cursor: not-allowed;
  opacity: 0.72;
}

.toggle__input {
  position: absolute;
  opacity: 0;
  width: 0;
  height: 0;
}

.toggle__slider {
  position: relative;
  width: 42px;
  height: 24px;
  background: var(--color-border-strong);
  border-radius: var(--radius-full);
  transition: background var(--duration-fast) var(--ease-default);
  flex-shrink: 0;
}

.toggle__slider::after {
  content: '';
  position: absolute;
  top: 3px;
  left: 3px;
  width: 18px;
  height: 18px;
  background: #ffffff;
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
  transform: translateX(18px);
}

.toggle__input:focus-visible + .toggle__slider,
.toggle__input:focus-visible ~ .toggle__slider {
  box-shadow: var(--shadow-focus);
}

.toggle__label {
  font-size: var(--text-sm);
  color: var(--color-text-primary);
}

.input {
  width: 100%;
  min-width: 0;
  padding: 0.5rem 0.7rem;
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  transition: border-color var(--duration-fast) var(--ease-default), box-shadow var(--duration-fast) var(--ease-default);
  font-family: inherit;
  box-sizing: border-box;
  min-height: 2.5rem;
}

.input:focus {
  outline: none;
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.input--error {
  border-color: var(--color-danger);
}

.input::placeholder {
  color: var(--color-text-muted);
}

.input--textarea {
  height: auto;
  min-height: 4rem;
  padding: 0.5rem 0.65rem;
  resize: vertical;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  line-height: 1.5;
}

.protocol-input-group {
  display: flex;
  align-items: center;
  flex: 1 1 auto;
  min-width: 0;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  overflow: hidden;
  transition: border-color var(--duration-fast) var(--ease-default), box-shadow var(--duration-fast) var(--ease-default);
}

.protocol-input-group:focus-within {
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.protocol-input-group__host {
  flex: 1 1 auto;
  min-width: 0;
  border: none;
  border-radius: 0;
  box-shadow: none;
  background: transparent;
  font-family: var(--font-mono);
}

.protocol-input-group__host:focus {
  box-shadow: none;
}

.protocol-input-group__colon {
  color: var(--color-text-muted);
  font-family: var(--font-mono);
  font-weight: var(--font-semibold);
  padding: 0 0.15rem;
  flex-shrink: 0;
}

.protocol-input-group__port {
  width: 6.25rem;
  flex-shrink: 0;
  border: none;
  border-radius: 0;
  box-shadow: none;
  background: transparent;
  text-align: center;
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
}

.protocol-input-group__port:focus {
  box-shadow: none;
  background: color-mix(in srgb, var(--color-primary-subtle) 35%, transparent);
}

.rule-form__select {
  width: 100%;
}

/* Backends */
.backends-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.backends-list {
  display: flex;
  flex-direction: column;
  gap: var(--space-1-5);
  width: 100%;
}

.backend-item {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  padding: 0.35rem 0.45rem;
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  cursor: grab;
}

.backend-item--flat {
  padding: 0;
  background: transparent;
  border: none;
  border-radius: 0;
  cursor: default;
}

.backend-item--dragging {
  opacity: 0.5;
  border-color: var(--color-primary);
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
  flex-shrink: 0;
}

.backend-item__main {
  flex: 1 1 auto;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
}

.backend-address-input {
  font-family: var(--font-mono);
}

.backend-item__remove {
  flex-shrink: 0;
}

.backend-add {
  width: 100%;
  margin-top: var(--space-1-5);
  justify-content: center;
  border-style: dashed;
}

/* Tags */
.tag-input {
  width: 100%;
  box-sizing: border-box;
  min-height: 2.5rem;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  transition: border-color var(--duration-fast) var(--ease-default), box-shadow var(--duration-fast) var(--ease-default);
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
  min-height: calc(2.5rem - 2px);
  box-sizing: border-box;
}

.tag-input__field {
  flex: 1;
  min-width: 80px;
  border: none;
  background: transparent;
  padding: 0.15rem;
  font-size: var(--text-xs);
  color: var(--color-text-primary);
  outline: none;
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
  border-radius: var(--radius-full);
  font-size: var(--text-2xs);
  font-weight: var(--font-semibold);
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
}

.tag__remove:hover {
  background: var(--color-danger-50);
  color: var(--color-danger);
}

/* Alerts & links */
.relay-alert {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2);
  padding: var(--space-2-5) var(--space-3);
  border-radius: var(--radius-md);
  font-size: var(--text-xs);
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
  padding: 0.25rem 0.55rem;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font-size: var(--text-2xs);
  font-weight: var(--font-semibold);
  text-decoration: none;
  flex-shrink: 0;
  transition: border-color var(--duration-fast), color var(--duration-fast), background-color var(--duration-fast);
}

.relay-link:hover {
  border-color: var(--color-primary);
  color: var(--color-primary);
  background: var(--color-primary-subtle);
}

@media (max-width: 720px) {
  .rule-form__body {
    padding: var(--space-3-5, 0.875rem);
    gap: var(--space-3);
  }

  .mode-grid {
    grid-template-columns: 1fr;
  }

  .listen-entry-row {
    flex-direction: column;
  }

  .protocol-segment {
    width: 100%;
  }

  .protocol-segment__btn {
    flex: 1 1 50%;
    min-height: 2.15rem;
  }

  .form-row,
  .core-footer-grid {
    grid-template-columns: 1fr;
  }

  .section-header--split {
    flex-direction: column;
    align-items: flex-start;
  }

  .rule-form__footer {
    padding: var(--space-3) var(--space-4);
    padding-bottom: max(var(--space-3), env(safe-area-inset-bottom, 0px));
  }
}

@media (prefers-reduced-motion: reduce) {
  .mode-card,
  .protocol-segment__btn,
  .toggle__slider,
  .toggle__slider::after {
    transition: none;
  }
}
</style>
