<template>
  <div
    ref="rootRef"
    class="svc-wb"
    :class="[`svc-wb--${mode}`, { 'svc-wb--in-drawer': inDrawer }]"
    data-testid="service-workbench-form"
  >
    <BaseCallout
      v-if="mode === 'clone'"
      tone="info"
      compact
      data-testid="workbench-clone-notice"
    >
      {{ t('serviceWizard.workbench.cloneNotice') }}
    </BaseCallout>

    <BaseCallout
      v-if="submitError"
      tone="danger"
      live
      data-testid="workbench-submit-error"
    >
      {{ submitError }}
    </BaseCallout>

    <!-- Live traffic path preview bar (always non-blocking) -->
    <ServicePathPreviewBar
      :draft="draft"
      :agents="agents"
      :single-node="isSingleNodeEnv"
      :preview="preview"
      :preview-loading="previewLoading"
      @jump-field="jumpToField"
    />

    <!-- Core First Screen -->
    <section
      class="svc-wb__core"
      data-workbench-section="core"
      data-testid="workbench-core-section"
    >
      <!-- Create mode: Web vs Port selector -->
      <div
        v-if="mode === 'create'"
        class="svc-wb__kind-grid"
        role="radiogroup"
        :aria-label="t('serviceWizard.typeStep.kindAria')"
        data-testid="workbench-kind-group"
      >
        <button
          type="button"
          role="radio"
          class="svc-wb__kind-card"
          :class="{ 'svc-wb__kind-card--active': draft.kind === 'web' }"
          :aria-checked="draft.kind === 'web' ? 'true' : 'false'"
          data-testid="wizard-kind-web"
          @click="selectKind('web')"
        >
          <span class="svc-wb__kind-icon i-ph-globe" aria-hidden="true" />
          <span class="svc-wb__kind-body">
            <span class="svc-wb__kind-title">{{ t('serviceWizard.typeStep.webTitle') }}</span>
            <span class="svc-wb__kind-desc">{{ t('serviceWizard.typeStep.webDescription') }}</span>
          </span>
        </button>

        <button
          type="button"
          role="radio"
          class="svc-wb__kind-card"
          :class="{ 'svc-wb__kind-card--active': draft.kind === 'port' }"
          :aria-checked="draft.kind === 'port' ? 'true' : 'false'"
          data-testid="wizard-kind-port"
          @click="selectKind('port')"
        >
          <span class="svc-wb__kind-icon i-ph-plugs-connected" aria-hidden="true" />
          <span class="svc-wb__kind-body">
            <span class="svc-wb__kind-title">{{ t('serviceWizard.typeStep.portTitle') }}</span>
            <span class="svc-wb__kind-desc">{{ t('serviceWizard.typeStep.portDescription') }}</span>
          </span>
        </button>
      </div>

      <!-- Edit mode subtle heading (keeps clear hierarchy and i18n identity label) -->
      <div v-else-if="mode === 'edit'" class="svc-wb__core-head">
        <h3 class="svc-wb__section-heading">{{ t('serviceFields.editor.basicTitle') }}</h3>
        <p class="svc-wb__hint">{{ t('serviceFields.editor.basicDesc') }}</p>
      </div>

      <!-- WEB CORE FIELDS -->
      <template v-if="draft.kind === 'web'">
        <!-- Streamlined Web Scene Presets (create mode only) -->
        <div v-if="mode === 'create'" class="svc-wb__presets" data-testid="workbench-web-presets">
          <div class="svc-wb__presets-row">
            <span class="svc-wb__presets-label">{{ t('serviceWizard.workbench.presetLabel') }}</span>
            <div class="svc-wb__preset-chips">
              <button
                v-for="tpl in webScenePresets"
                :key="tpl.id"
                type="button"
                class="svc-wb__preset-chip"
                :class="{ 'svc-wb__preset-chip--active': selectedTemplate === tpl.id }"
                :aria-pressed="selectedTemplate === tpl.id ? 'true' : 'false'"
                :data-testid="`wizard-template-${tpl.id}`"
                @click="selectWebPreset(tpl.id)"
              >
                {{ t(`serviceWizard.typeStep.templates.${tpl.id}.title`) }}
              </button>
            </div>
          </div>

          <div
            v-if="activePresetNotice"
            class="svc-wb__preset-banner"
            data-testid="workbench-preset-banner"
          >
            <span>{{ activePresetNotice }}</span>
            <BaseButton
              variant="ghost"
              size="sm"
              data-testid="workbench-preset-reset"
              @click="resetActivePreset"
            >
              {{ t('serviceWizard.workbench.presetReset') }}
            </BaseButton>
          </div>
        </div>

        <!-- Step 1: Public access address (+ HTTPS redirect quick switch & auto-cert note) -->
        <ServiceWebEntryField
          :draft="draft"
          :errors="mergedErrors"
          :show-frontend-url="true"
          :show-https-options="true"
          :show-redirect="true"
          :show-redirect-status="true"
          :show-https-notice="true"
          :show-http3="false"
        />

        <!-- Step 2: Backend target -->
        <ServiceBackendsField
          :draft="draft"
          :errors="mergedErrors"
          :entry-agent-id="draft.entry_agent_id"
          :allow-multiple="true"
          :show-mode-switch="false"
          :show-load-balancing="false"
          :show-list="true"
        />

        <!-- Step 3: Optional Service Name -->
        <BaseField
          :label="t('serviceWizard.entryStep.nameLabel')"
          :description="t('serviceWizard.entryStep.nameDesc')"
          :error="mergedErrors.name"
          optional
        >
          <BaseInput
            v-model="draft.name"
            :placeholder="t('serviceWizard.entryStep.namePlaceholderWeb')"
            :data-testid="nameTestId"
          />
        </BaseField>
      </template>

      <!-- PORT CORE FIELDS -->
      <template v-else>
        <!-- Step 1: 4 Access Mode Cards (deduplicated; no competing port template strip) -->
        <PortAccessModeCards
          :draft="draft"
          :error="mergedErrors['entry.listen_mode']"
        />

        <!-- Lightweight single-port quick-fill chips (create mode, single port only) -->
        <div
          v-if="mode === 'create' && draft.listen_mode === 'tcp' && !draft.port_range_enabled"
          class="svc-wb__quick-ports"
          data-testid="workbench-quick-ports"
        >
          <span class="svc-wb__presets-label">{{ t('serviceWizard.workbench.quickPortsLabel') }}</span>
          <div class="svc-wb__preset-chips">
            <button
              v-for="preset in PORT_QUICK_PRESETS"
              :key="preset.id"
              type="button"
              class="svc-wb__preset-chip"
              :data-testid="`quick-port-${preset.id}`"
              @click="handlePortQuickPreset(preset.id)"
            >
              {{ t(preset.labelKey) }}
            </button>
          </div>
        </div>

        <!-- Step 2: Protocol & Public Port(s) (0.0.0.0 listen_host hidden to advanced) -->
        <ServicePortEntryField
          :draft="draft"
          :errors="mergedErrors"
          :show-listen-mode="false"
          :show-range-toggle="false"
          :show-listen-host="false"
          :is-edit="mode === 'edit'"
        />

        <!-- Step 3: Backend Target (auto-hidden in proxy mode) -->
        <BaseCallout
          v-if="draft.listen_mode === 'proxy'"
          tone="info"
          compact
          :title="t('serviceWizard.backendStep.proxyNoBackendTitle')"
          data-testid="wizard-proxy-no-backend"
        >
          {{ t('serviceWizard.backendStep.proxyNoBackendBody') }}
        </BaseCallout>

        <ServiceBackendsField
          v-else
          :draft="draft"
          :errors="mergedErrors"
          :allow-multiple="true"
          :show-load-balancing="false"
          :show-list="true"
        />

        <!-- Step 4: Optional Service Name -->
        <BaseField
          :label="t('serviceWizard.entryStep.nameLabel')"
          :description="t('serviceWizard.entryStep.nameDesc')"
          :error="mergedErrors.name"
          optional
        >
          <BaseInput
            v-model="draft.name"
            :placeholder="t('serviceWizard.entryStep.namePlaceholderPort')"
            :data-testid="nameTestId"
          />
        </BaseField>
      </template>

      <!-- Multi-node simplified selector (hidden completely on first screen in single-node env) -->
      <div
        v-if="!isSingleNodeEnv"
        class="svc-wb__nodes-card"
        data-testid="workbench-nodes-block"
      >
        <div class="svc-wb__nodes-grid">
          <BaseField
            :label="t('serviceWizard.backendStep.entryNodeLabel')"
            :description="t('serviceWizard.backendStep.entryNodeDesc')"
            :error="mergedErrors.entry_agent_id"
            required
          >
            <BaseSelect
              v-if="hasAgentsList"
              v-model="draft.entry_agent_id"
              :options="entryAgentOptions"
              :placeholder="t('serviceWizard.backendStep.entryNodePlaceholder')"
              :aria-label="t('serviceWizard.backendStep.entryNodeLabel')"
              :invalid="Boolean(mergedErrors.entry_agent_id)"
              class="svc-wb__select-fill"
              name="workbench-entry-agent"
              :data-testid="entryAgentTestId"
            />
            <BaseInput
              v-else
              v-model="draft.entry_agent_id"
              mono
              :invalid="Boolean(mergedErrors.entry_agent_id)"
              :data-testid="entryAgentTestId"
            />
          </BaseField>

          <div v-if="crossNodeEnabled" class="svc-wb__service-node">
            <BaseField
              :label="t('serviceWizard.backendStep.serviceNodeLabel')"
              :description="t('serviceWizard.backendStep.serviceNodeDesc')"
              :error="mergedErrors.service_agent_id"
              optional
            >
              <BaseSelect
                v-if="hasAgentsList"
                v-model="draft.service_agent_id"
                :options="serviceAgentOptions"
                :aria-label="t('serviceWizard.backendStep.serviceNodeLabel')"
                :invalid="Boolean(mergedErrors.service_agent_id)"
                class="svc-wb__select-fill"
                name="workbench-service-agent"
                :data-testid="serviceAgentTestId"
              />
              <BaseInput
                v-else
                v-model="draft.service_agent_id"
                mono
                :placeholder="t('serviceWizard.backendStep.serviceNodeSameAsEntry')"
                :invalid="Boolean(mergedErrors.service_agent_id)"
                :data-testid="serviceAgentTestId"
              />
            </BaseField>
          </div>
        </div>

        <BaseSwitch
          :model-value="crossNodeEnabled"
          :label="t('serviceWizard.workbench.crossNodeToggle')"
          :description="t('serviceWizard.workbench.crossNodeHint')"
          data-testid="workbench-cross-node-switch"
          @update:model-value="handleCrossNodeToggle"
        />

        <BaseCallout
          v-if="selectedEntryAgentWarning"
          tone="warning"
          compact
          data-testid="workbench-node-warning"
        >
          {{ selectedEntryAgentWarning }}
        </BaseCallout>
      </div>

      <!-- Single-node mild warning if that single node is offline / needs upgrade -->
      <BaseCallout
        v-else-if="selectedEntryAgentWarning"
        tone="warning"
        compact
        data-testid="workbench-node-warning"
      >
        {{ selectedEntryAgentWarning }}
      </BaseCallout>
    </section>

    <!-- 5 Unified Collapsible Advanced WorkbenchSections (isomorphic across create/clone/edit) -->
    <section class="svc-wb__advanced" :aria-labelledby="advancedHeadingId" data-testid="workbench-advanced-sections">
      <div class="svc-wb__advanced-head">
        <h3 :id="advancedHeadingId" class="svc-wb__section-heading">{{ t('serviceFields.editor.advancedTitle') }}</h3>
        <p class="svc-wb__hint">{{ t('serviceFields.editor.advancedDesc') }}</p>
      </div>

      <div class="svc-wb__sections">
        <!-- 1. Access Security & Protection -->
        <WorkbenchSection
          section-id="access-security"
          data-test="workbench-section-access-security"
          data-workbench-section="accessSecurity"
          :model-value="Boolean(openSections.accessSecurity)"
          :title="t('serviceFields.editor.sections.accessSecurity.title')"
          :summary="draft.kind === 'web'
            ? t('serviceFields.editor.sections.accessSecurity.desc')
            : t('serviceFields.editor.sections.accessSecurity.descPort')"
          :configured="customizations.accessSecurity > 0"
          :configured-text="configuredLabel(customizations.accessSecurity)"
          :has-error="sectionHasError('accessSecurity')"
          :default-open="false"
          :keep-mounted="false"
          @update:model-value="(val) => { openSections.accessSecurity = val }"
        >
          <template v-if="draft.kind === 'web'">
            <ServiceBasicAuthField :draft="draft" :errors="mergedErrors" />
            <div class="svc-wb__divider" />
            <ServiceSecurityHeadersField :draft="draft" :errors="mergedErrors" />
            <div class="svc-wb__divider" />
            <ServicePolicyLoggingField
              :draft="draft"
              :errors="mergedErrors"
              :entry-agent-id="draft.entry_agent_id"
              :show-policy="true"
              :show-access-log="false"
              :show-tags="false"
              :show-legacy-unmapped="false"
            />
            <div class="svc-wb__divider" />
            <ServiceUpstreamField
              :draft="draft"
              :errors="mergedErrors"
              :show-proxy-behavior="false"
              :show-trusted-proxies="true"
              :show-tls-and-timeouts="false"
            />
          </template>
          <template v-else>
            <ServicePolicyLoggingField
              :draft="draft"
              :errors="mergedErrors"
              :entry-agent-id="draft.entry_agent_id"
              :show-policy="true"
              :show-access-log="false"
              :show-tags="false"
              :show-legacy-unmapped="false"
            />
          </template>
        </WorkbenchSection>

        <!-- 2. Request/Response Headers & CORS (Web only) -->
        <WorkbenchSection
          v-if="draft.kind === 'web'"
          section-id="headers-cors"
          data-test="workbench-section-headers-cors"
          data-workbench-section="headersCors"
          :model-value="Boolean(openSections.headersCors)"
          :title="t('serviceFields.editor.sections.headersCors.title')"
          :summary="t('serviceFields.editor.sections.headersCors.desc')"
          :configured="customizations.headersCors > 0"
          :configured-text="configuredLabel(customizations.headersCors)"
          :has-error="sectionHasError('headersCors')"
          :default-open="false"
          @update:model-value="(val) => { openSections.headersCors = val }"
        >
          <ServiceHeadersField :draft="draft" :errors="mergedErrors" />
          <div class="svc-wb__divider" />
          <ServiceCorsField :draft="draft" :errors="mergedErrors" />
        </WorkbenchSection>

        <!-- 3. Proxy & Upstream Tuning -->
        <WorkbenchSection
          section-id="protocol-upstream"
          data-test="workbench-section-protocol-upstream"
          data-workbench-section="protocolUpstream"
          :model-value="Boolean(openSections.protocolUpstream)"
          :title="t('serviceFields.editor.sections.protocolUpstream.title')"
          :summary="draft.kind === 'web'
            ? t('serviceFields.editor.sections.protocolUpstream.descWeb')
            : t('serviceFields.editor.sections.protocolUpstream.descPort')"
          :configured="customizations.protocolUpstream > 0"
          :configured-text="configuredLabel(customizations.protocolUpstream)"
          :has-error="sectionHasError('protocolUpstream')"
          :default-open="false"
          @update:model-value="(val) => { openSections.protocolUpstream = val }"
        >
          <template v-if="draft.kind === 'web'">
            <template v-if="draft.frontend_protocol === 'https://'">
              <ServiceWebEntryField
                :draft="draft"
                :errors="mergedErrors"
                :show-frontend-url="false"
                :show-https-options="true"
                :show-redirect="false"
                :show-http3="true"
              />
              <div class="svc-wb__divider" />
            </template>

            <ServiceUpstreamField
              :draft="draft"
              :errors="mergedErrors"
              :show-proxy-behavior="true"
              :show-trusted-proxies="false"
              :show-tls-and-timeouts="false"
            />
            <div class="svc-wb__divider" />
            <ServiceBackendsField
              :draft="draft"
              :errors="mergedErrors"
              :entry-agent-id="draft.entry_agent_id"
              :show-list="false"
              :show-mode-switch="true"
              :show-load-balancing="true"
            />
            <div class="svc-wb__divider" />
            <ServiceUpstreamField
              :draft="draft"
              :errors="mergedErrors"
              :show-proxy-behavior="false"
              :show-trusted-proxies="false"
              :show-tls-and-timeouts="true"
            />
          </template>

          <template v-else>
            <BaseField
              :label="t('serviceFields.portEntry.listenHostLabel')"
              :description="t('serviceFields.portEntry.listenHostDesc')"
              :error="mergedErrors['entry.listen_host']"
            >
              <BaseInput
                v-model="draft.listen_host"
                mono
                :placeholder="t('serviceFields.portEntry.listenHostPlaceholder')"
                data-testid="port-listen-host-input"
              />
            </BaseField>

            <template v-if="draft.listen_mode !== 'proxy'">
              <div class="svc-wb__divider" />
              <ServiceBackendsField
                :draft="draft"
                :errors="mergedErrors"
                :show-list="false"
                :show-load-balancing="true"
              />
            </template>

            <div class="svc-wb__divider" />
            <ServiceProxyProtocolField :draft="draft" :errors="mergedErrors" />
          </template>
        </WorkbenchSection>

        <!-- 4. Cross-Node Relay & Egress -->
        <WorkbenchSection
          section-id="routing-relay"
          data-test="workbench-section-routing-relay"
          data-workbench-section="routingRelay"
          :model-value="Boolean(openSections.routingRelay)"
          :title="t('serviceFields.editor.sections.routingRelay.title')"
          :summary="t('serviceFields.editor.sections.routingRelay.desc')"
          :configured="customizations.routingRelay > 0"
          :configured-text="configuredLabel(customizations.routingRelay)"
          :has-error="sectionHasError('routingRelay')"
          :default-open="false"
          @update:model-value="(val) => { openSections.routingRelay = val }"
        >
          <template v-if="isSingleNodeEnv">
            <div class="svc-wb__nodes-grid">
              <BaseField
                :label="t('serviceWizard.backendStep.entryNodeLabel')"
                :error="mergedErrors.entry_agent_id"
              >
                <BaseSelect
                  v-if="hasAgentsList"
                  v-model="draft.entry_agent_id"
                  :options="entryAgentOptions"
                  :aria-label="t('serviceWizard.backendStep.entryNodeLabel')"
                  class="svc-wb__select-fill"
                  name="workbench-adv-entry-agent"
                  data-testid="workbench-adv-entry-agent-select"
                />
                <BaseInput
                  v-else
                  v-model="draft.entry_agent_id"
                  mono
                  data-testid="workbench-adv-entry-agent-input"
                />
              </BaseField>

              <BaseField
                :label="t('serviceWizard.backendStep.serviceNodeLabel')"
                :error="mergedErrors.service_agent_id"
                optional
              >
                <BaseSelect
                  v-if="hasAgentsList"
                  v-model="draft.service_agent_id"
                  :options="serviceAgentOptions"
                  :aria-label="t('serviceWizard.backendStep.serviceNodeLabel')"
                  class="svc-wb__select-fill"
                  name="workbench-adv-service-agent"
                  data-testid="workbench-adv-service-agent-select"
                />
                <BaseInput
                  v-else
                  v-model="draft.service_agent_id"
                  mono
                  :placeholder="t('serviceWizard.backendStep.serviceNodeSameAsEntry')"
                  data-testid="workbench-adv-service-agent-input"
                />
              </BaseField>
            </div>
            <div class="svc-wb__divider" />
          </template>

          <ServiceRoutingField
            :draft="draft"
            :errors="mergedErrors"
            :relay-listeners="relayListeners"
            :egress-profiles="egressProfiles"
            :show-advanced-options="true"
          />
        </WorkbenchSection>

        <!-- 5. Logging, Tags & Compatibility -->
        <WorkbenchSection
          section-id="logging-meta"
          data-test="workbench-section-logging-meta"
          data-workbench-section="loggingMeta"
          :model-value="Boolean(openSections.loggingMeta)"
          :title="t('serviceFields.editor.sections.loggingMeta.title')"
          :summary="t('serviceFields.editor.sections.loggingMeta.desc')"
          :configured="customizations.loggingMeta > 0"
          :configured-text="configuredLabel(customizations.loggingMeta)"
          :has-error="sectionHasError('loggingMeta')"
          :default-open="false"
          @update:model-value="(val) => { openSections.loggingMeta = val }"
        >
          <ServicePolicyLoggingField
            :draft="draft"
            :errors="mergedErrors"
            :show-policy="false"
            :show-access-log="true"
            :show-tags="true"
            :show-legacy-unmapped="true"
          />
        </WorkbenchSection>
      </div>
    </section>

    <!-- Edit mode: Optional collapsible human-readable changes summary (never raw JSON) -->
    <div
      v-if="mode === 'edit' && changesOpen && humanChanges.length"
      class="svc-wb__changes-panel"
      data-testid="editor-human-changes-panel"
    >
      <ul class="svc-wb__changes-list">
        <li
          v-for="item in humanChanges"
          :key="item.key"
          class="svc-wb__change-item"
          :data-change-key="item.key"
        >
          <span class="svc-wb__change-label">{{ item.label }}</span>
          <span class="svc-wb__change-before">{{ item.beforeText }}</span>
          <span class="svc-wb__change-arrow i-ph-arrow-right" aria-hidden="true" />
          <span class="svc-wb__change-after">{{ item.afterText }}</span>
        </li>
      </ul>
    </div>

    <!-- Built-in sticky footer (can be hidden when BaseDrawer renders actions in its footer slot) -->
    <div v-if="!hideFooter" class="svc-wb__footer" data-testid="editor-footer">
      <!-- Create / Clone Footer -->
      <template v-if="mode !== 'edit'">
        <div class="svc-wb__footer-status">
          <div v-if="missing.length" class="svc-wb__missing" data-testid="composer-incomplete">
            <span class="svc-wb__missing-label">{{ t('serviceWizard.composer.incompleteTitle') }}:</span>
            <button
              v-for="item in missing"
              :key="item.field"
              type="button"
              class="svc-wb__missing-chip"
              :data-testid="`composer-missing-${item.field}`"
              @click="jumpToField(item.field)"
            >
              {{ item.label }}
            </button>
          </div>
          <span
            v-else-if="hasLocalValidationErrors"
            class="svc-wb__status svc-wb__status--error"
            data-testid="workbench-local-error-status"
          >
            {{ t('serviceFields.editor.validationBlocked') }}
          </span>
        </div>

        <div class="svc-wb__footer-actions">
          <BaseButton
            variant="ghost"
            data-testid="wizard-cancel-btn"
            @click="$emit('cancel')"
          >
            {{ t('serviceWizard.actions.cancel') }}
          </BaseButton>
          <BaseButton
            variant="primary"
            :loading="loading"
            :disabled="missing.length > 0 || loading"
            data-testid="wizard-submit-btn"
            @click="handlePrimarySubmit"
          >
            {{ loading ? t('serviceWizard.actions.creating') : t('serviceWizard.actions.createService') }}
          </BaseButton>
        </div>
      </template>

      <!-- Edit Footer: One-click direct save + expandable human-readable summary -->
      <template v-else>
        <div class="svc-wb__footer-status">
          <div v-if="missing.length" class="svc-wb__missing" data-testid="composer-incomplete">
            <span class="svc-wb__missing-label">{{ t('serviceWizard.composer.incompleteTitle') }}:</span>
            <button
              v-for="item in missing"
              :key="item.field"
              type="button"
              class="svc-wb__missing-chip"
              :data-testid="`composer-missing-${item.field}`"
              @click="jumpToField(item.field)"
            >
              {{ item.label }}
            </button>
          </div>
          <span
            v-else-if="hasLocalValidationErrors"
            class="svc-wb__status svc-wb__status--error"
            data-testid="editor-footer-status"
          >
            {{ t('serviceFields.editor.validationBlocked') }}
          </span>
          <div v-else-if="diff.hasChanges" class="svc-wb__dirty-summary" data-testid="editor-footer-status">
            <span class="svc-wb__status svc-wb__status--dirty">
              {{ t('serviceFields.editor.changedCount', { count: diff.changes.length }) }}
            </span>
            <button
              type="button"
              class="svc-wb__changes-toggle"
              :aria-expanded="changesOpen ? 'true' : 'false'"
              data-testid="editor-toggle-changes-btn"
              @click="changesOpen = !changesOpen"
            >
              {{ changesOpen
                ? t('serviceFields.editor.confirm.hideChanges')
                : t('serviceFields.editor.confirm.viewChanges', { count: diff.changes.length }) }}
            </button>
          </div>
          <span v-else class="svc-wb__status" data-testid="editor-footer-status">
            {{ t('serviceFields.common.noChanges') }}
          </span>
        </div>

        <div class="svc-wb__footer-actions">
          <BaseButton
            variant="ghost"
            :disabled="(!diff.hasChanges && !hasLocalValidationErrors && !missing.length) || loading"
            data-testid="editor-reset-btn"
            @click="resetDraft"
          >
            {{ t('serviceFields.common.reset') }}
          </BaseButton>
          <BaseButton
            variant="primary"
            :disabled="!diff.hasChanges || loading"
            :loading="loading"
            data-testid="editor-save-btn"
            @click="handlePrimarySubmit"
          >
            {{ loading ? t('serviceFields.editor.confirm.saving') : t('serviceFields.editor.confirm.directSaveBtn') }}
          </BaseButton>
        </div>
      </template>
    </div>

    <!-- High-risk confirmation modal (only for entry node migration or public domain/port change) -->
    <ServiceConfirmSaveModal
      v-if="mode === 'edit'"
      v-model="confirmModalOpen"
      :diff="diff"
      :agents="agents"
      :egress-profiles="egressProfiles"
      :cutover-mode="draft.cutover_mode"
      :loading="loading"
      @update:cutover-mode="(val) => { draft.cutover_mode = val }"
      @confirm="emitConfirmedSave"
    />
  </div>
</template>

<script setup>
import { computed, nextTick, onMounted, reactive, ref, useId, watch } from 'vue'
import { BaseButton, BaseCallout, BaseField, BaseInput, BaseSelect, BaseSwitch, WorkbenchSection } from '../../base'
import {
  ServiceBackendsField,
  ServiceBasicAuthField,
  ServiceCorsField,
  ServiceHeadersField,
  ServicePolicyLoggingField,
  ServicePortEntryField,
  ServiceProxyProtocolField,
  ServiceRoutingField,
  ServiceSecurityHeadersField,
  ServiceUpstreamField,
  ServiceWebEntryField,
  cloneDraftFromServiceView,
  computeWorkbenchCustomizations,
  createEmptyDraft,
  draftFromServiceView,
  draftToServiceInput,
  workbenchSectionForFieldError
} from '../fields'
import {
  PORT_QUICK_PRESETS,
  WIZARD_TEMPLATES,
  applyPortQuickPreset,
  applyWizardTemplate,
  getWebScenePresets,
  pickDefaultEntryAgent,
  revertWizardTemplate,
  validateComposerDraft
} from '../composer/serviceTemplates'
import PortAccessModeCards from '../composer/PortAccessModeCards.vue'
import { buildHumanReadableChanges, computeServiceDiff } from '../editor/serviceDiff'
import { shouldHideRoutingOnFirstScreen } from '../list/servicePresenter'
import ServicePathPreviewBar from './ServicePathPreviewBar.vue'
import ServiceConfirmSaveModal from './ServiceConfirmSaveModal.vue'
import { useI18n } from '../../../i18n'

const FIELD_FOCUS_SELECTORS = {
  entry_agent_id: [
    '[data-testid="wizard-entry-agent-select"] button',
    '[data-testid="editor-entry-agent-select"] button',
    '[data-testid="wizard-entry-agent-select"] input',
    '[data-testid="editor-entry-agent-select"] input',
    '[data-testid="workbench-adv-entry-agent-select"] button',
    '[data-testid="workbench-adv-entry-agent-input"] input'
  ],
  service_agent_id: [
    '[data-testid="wizard-service-agent-select"] button',
    '[data-testid="editor-service-agent-select"] button',
    '[data-testid="wizard-service-agent-select"] input',
    '[data-testid="editor-service-agent-select"] input',
    '[data-testid="workbench-adv-service-agent-select"] button',
    '[data-testid="workbench-adv-service-agent-input"] input'
  ],
  backends: [
    '[data-testid^="web-backend-url-"] input[aria-invalid="true"]',
    '[data-testid^="port-backend-host-"] input[aria-invalid="true"]',
    '[data-testid^="web-backend-url-"] input',
    '[data-testid^="port-backend-host-"] input',
    '[data-testid="plugin-provider-select"] button',
    '[data-testid="plugin-provider-instance-id"] input'
  ],
  'entry.frontend_url': '[data-testid="frontend-host-input"] input',
  'entry.listen_port': '[data-testid="port-listen-port-input"] input',
  'entry.listen_port_end': '[data-testid="port-listen-port-end-input"] input',
  'entry.listen_host': '[data-testid="port-listen-host-input"] input',
  'entry.sni_hosts': '[data-testid="sni-hosts-textarea"]',
  'entry.listen_mode': '[data-testid^="wizard-port-mode-"][aria-checked="true"]',
  'entry.proxy_entry_auth.username': '[data-testid="proxy-auth-username"] input',
  policy_ref: [
    '[data-testid="policy-ref-overlay-textarea"][aria-invalid="true"]',
    '[data-testid="policy-ref-id-input"] input[aria-invalid="true"]',
    '[data-testid="policy-ref-overlay-textarea"]',
    '[data-testid="policy-ref-id-input"] input'
  ],
  'policy_ref.overlay': '[data-testid="policy-ref-overlay-textarea"]',
  name: '[data-testid="wizard-service-name-input"] input, [data-testid="editor-service-name-input"] input'
}

const props = defineProps({
  mode: {
    type: String,
    default: 'create',
    validator: (v) => ['create', 'clone', 'edit'].includes(v)
  },
  service: { type: Object, default: null },
  initialKind: { type: String, default: 'web' },
  initialTemplate: { type: String, default: '' },
  agents: { type: Array, default: () => [] },
  relayListeners: { type: Array, default: () => [] },
  egressProfiles: { type: Array, default: () => [] },
  errors: { type: Object, default: () => ({}) },
  loading: { type: Boolean, default: false },
  submitError: { type: String, default: '' },
  preview: { type: Object, default: null },
  previewLoading: { type: Boolean, default: false },
  hideFooter: { type: Boolean, default: false },
  inDrawer: { type: Boolean, default: false }
})

const emit = defineEmits(['submit', 'save', 'reset', 'cancel', 'draft-change'])

const { t } = useI18n()
const rootRef = ref(null)
const advancedHeadingId = `svc-wb-adv-${useId()}`

const draft = reactive(createEmptyDraft(props.initialKind === 'port' ? 'port' : 'web'))
const selectedTemplate = ref('')
const openSections = reactive({
  accessSecurity: false,
  headersCors: false,
  protocolUpstream: false,
  routingRelay: false,
  loggingMeta: false
})
const crossNodeEnabled = ref(false)
const confirmModalOpen = ref(false)
const changesOpen = ref(false)
const baselineSnapshot = ref('')

const webScenePresets = getWebScenePresets()

const nameTestId = computed(() => (props.mode === 'edit' ? 'editor-service-name-input' : 'wizard-service-name-input'))
const entryAgentTestId = computed(() => (props.mode === 'edit' ? 'editor-entry-agent-select' : 'wizard-entry-agent-select'))
const serviceAgentTestId = computed(() => (props.mode === 'edit' ? 'editor-service-agent-select' : 'wizard-service-agent-select'))

function replaceDraft(next) {
  Object.keys(draft).forEach((key) => {
    delete draft[key]
  })
  Object.assign(draft, next)
}

function takeSnapshot() {
  return JSON.stringify(draft)
}

function initDraft() {
  selectedTemplate.value = ''
  changesOpen.value = false
  confirmModalOpen.value = false
  Object.keys(openSections).forEach((key) => {
    openSections[key] = false
  })

  if (props.mode === 'edit' && props.service) {
    replaceDraft(draftFromServiceView(props.service))
  } else if (props.mode === 'clone' && props.service) {
    replaceDraft(cloneDraftFromServiceView(props.service, {
      copySuffix: t('serviceWizard.workbench.cloneNameSuffix')
    }))
  } else {
    const kind = props.initialKind === 'port' ? 'port' : 'web'
    const preferredAgent = pickDefaultEntryAgent(props.agents)
    replaceDraft(createEmptyDraft(kind, { entryAgentId: preferredAgent }))
    if (props.initialTemplate && WIZARD_TEMPLATES.some((item) => item.id === props.initialTemplate)) {
      applyWizardTemplate(draft, props.initialTemplate)
      if (webScenePresets.some((item) => item.id === props.initialTemplate)) {
        selectedTemplate.value = props.initialTemplate
      }
    }
  }

  crossNodeEnabled.value = Boolean(draft.service_agent_id && draft.service_agent_id !== draft.entry_agent_id)
  baselineSnapshot.value = takeSnapshot()
}

initDraft()

// Build a stable key from service ID + editable spec so 3s runtime status polling
// (pending / deleting / cutover) does not wipe unsaved edits or collapse open sections.
const serviceConfigKey = computed(() => {
  if (!props.service) return ''
  return `${props.service.id ?? ''}:${JSON.stringify(draftToServiceInput(draftFromServiceView(props.service)))}`
})

watch(
  () => [props.mode, serviceConfigKey.value, props.initialKind, props.initialTemplate],
  () => {
    initDraft()
  }
)

// Assign default entry node once agents arrive in create mode without marking dirty
watch(
  () => props.agents,
  (list) => {
    if (!Array.isArray(list) || !list.length) return
    if (props.mode === 'create' && !draft.entry_agent_id) {
      const wasPristine = takeSnapshot() === baselineSnapshot.value
      const preferred = pickDefaultEntryAgent(list)
      if (preferred) draft.entry_agent_id = preferred
      if (wasPristine) baselineSnapshot.value = takeSnapshot()
    }
  },
  { immediate: true }
)

onMounted(() => {
  if (props.mode === 'clone') {
    const targetField = draft.kind === 'web' ? 'entry.frontend_url' : 'entry.listen_port'
    nextTick(() => jumpToField(targetField))
  }
})

// ---- Agents & single-node detection ----

const hasAgentsList = computed(() => Array.isArray(props.agents) && props.agents.length > 0)

const hasCrossNodeServiceAgent = computed(() => (
  Boolean(draft.service_agent_id && draft.service_agent_id !== draft.entry_agent_id)
))

const isSingleNodeEnv = computed(() => shouldHideRoutingOnFirstScreen(props.agents, draft))

function formatAgentLabel(agent) {
  const parts = [agent.name || agent.id]
  if (agent.config_blocked === 'needs_upgrade') parts.push(t('serviceFields.editor.nodeNeedsUpgrade'))
  else if (agent.status && agent.status !== 'online') parts.push(t('serviceFields.editor.nodeOffline'))
  else if (agent.status === 'online') parts.push(t('serviceFields.editor.nodeOnline'))
  return parts.length > 1 ? `${parts[0]} (${parts.slice(1).join(', ')})` : parts[0]
}

const entryAgentOptions = computed(() => {
  const list = (props.agents || []).map((agent) => ({
    value: agent.id,
    label: formatAgentLabel(agent)
  }))
  const current = String(draft.entry_agent_id || '').trim()
  if (current && !list.some((item) => item.value === current)) {
    list.unshift({ value: current, label: current })
  }
  return list
})

const serviceAgentOptions = computed(() => {
  const list = [
    { value: '', label: t('serviceFields.editor.serviceNodeSameAsEntry') },
    ...(props.agents || []).map((agent) => ({
      value: agent.id,
      label: formatAgentLabel(agent)
    }))
  ]
  const current = String(draft.service_agent_id || '').trim()
  if (current && !list.some((item) => item.value === current)) {
    list.push({ value: current, label: current })
  }
  return list
})

const selectedEntryAgentWarning = computed(() => {
  const agent = (props.agents || []).find((item) => item.id === draft.entry_agent_id)
  if (!agent) return ''
  if (agent.config_blocked === 'needs_upgrade') return t('serviceWizard.backendStep.nodeNeedsUpgradeWarning')
  if (agent.status && agent.status !== 'online') return t('serviceWizard.backendStep.nodeOfflineWarning')
  return ''
})

function handleCrossNodeToggle(nextVal) {
  crossNodeEnabled.value = Boolean(nextVal)
  if (!nextVal) {
    draft.service_agent_id = ''
  }
}

watch(
  () => draft.service_agent_id,
  (val) => {
    if (val && val !== draft.entry_agent_id) {
      crossNodeEnabled.value = true
    }
  }
)

// ---- Kind, Web Scene Presets & Quick Port Presets ----

function selectKind(kind) {
  const normalized = kind === 'port' ? 'port' : 'web'
  if (draft.kind === normalized) return
  if (selectedTemplate.value) {
    revertWizardTemplate(draft, selectedTemplate.value)
    selectedTemplate.value = ''
  }
  draft.kind = normalized
}

function selectWebPreset(templateId) {
  if (selectedTemplate.value === templateId) {
    resetActivePreset()
    return
  }
  if (applyWizardTemplate(draft, templateId, { previousTemplateId: selectedTemplate.value })) {
    selectedTemplate.value = templateId
  }
}

function resetActivePreset() {
  if (!selectedTemplate.value) return
  revertWizardTemplate(draft, selectedTemplate.value)
  selectedTemplate.value = ''
}

const activePresetNotice = computed(() => {
  if (!selectedTemplate.value) return ''
  const titleKey = `serviceWizard.typeStep.templates.${selectedTemplate.value}.title`
  const summaryKey = `serviceWizard.workbench.presetHighlights.${selectedTemplate.value}`
  const summary = t(summaryKey)
  if (summary === summaryKey) return ''
  return t('serviceWizard.workbench.presetApplied', {
    name: t(titleKey),
    summary
  })
})

function handlePortQuickPreset(presetId) {
  applyPortQuickPreset(draft, presetId)
}

// ---- Validation, Diff & Customizations ----

const candidateInput = computed(() => draftToServiceInput(draft, { includeCutover: false }))

const originalInput = computed(() => (
  props.mode === 'edit' && props.service
    ? draftToServiceInput(draftFromServiceView(props.service))
    : null
))

const diff = computed(() => {
  if (props.mode !== 'edit' || !originalInput.value) {
    return {
      changes: [],
      hasChanges: false,
      hasEntryChange: false,
      hasNodeMove: false,
      hasPublicAddressChange: false,
      requiresConfirm: false,
      isMetaOnly: false
    }
  }
  return computeServiceDiff(originalInput.value, candidateInput.value)
})

const humanChanges = computed(() => (
  buildHumanReadableChanges(diff.value, {
    t,
    agents: props.agents,
    egressProfiles: props.egressProfiles
  })
))

const validation = computed(() => validateComposerDraft(draft, t))
const localErrors = computed(() => validation.value.errors)
const missing = computed(() => validation.value.missing)
const hasLocalValidationErrors = computed(() => Object.keys(localErrors.value).length > 0)

const mergedErrors = computed(() => ({
  ...localErrors.value,
  ...(props.errors || {})
}))

const customizations = computed(() => computeWorkbenchCustomizations(draft))

const isDirty = computed(() => (
  props.mode === 'edit'
    ? diff.value.hasChanges
    : takeSnapshot() !== baselineSnapshot.value
))

const canSubmit = computed(() => {
  if (props.loading) return false
  if (missing.value.length > 0) return false
  if (props.mode === 'edit') return diff.value.hasChanges
  return true
})

function configuredLabel(count) {
  if (!count) return ''
  return count === 1
    ? t('serviceFields.common.customized')
    : t('serviceFields.common.customizedCount', { count })
}

function sectionForField(field) {
  const key = String(field || '').trim()
  if (!isSingleNodeEnv.value && (key === 'entry_agent_id' || key === 'service_agent_id')) {
    return 'core'
  }
  return workbenchSectionForFieldError(key, draft.kind)
}

function sectionHasError(sectionKey) {
  return Object.entries(mergedErrors.value).some(([field, msg]) => (
    Boolean(msg) && sectionForField(field) === sectionKey
  ))
}

function expandErrorSections(errorsObj) {
  const keys = Object.keys(errorsObj || {}).filter((key) => Boolean(errorsObj[key]))
  let firstField = ''
  for (const field of keys) {
    if (!firstField) firstField = field
    if (!isSingleNodeEnv.value && field === 'service_agent_id') {
      crossNodeEnabled.value = true
    }
    const section = sectionForField(field)
    if (section !== 'core' && Object.prototype.hasOwnProperty.call(openSections, section)) {
      openSections[section] = true
    }
  }
  return firstField
}

// Auto-expand sections when server errors arrive
watch(
  () => props.errors,
  (nextErrors) => {
    const firstField = expandErrorSections(nextErrors)
    if (firstField) {
      jumpToField(firstField)
    }
  },
  { immediate: true, deep: true }
)

// Emit live draft changes for non-blocking preview & dirty tracking
watch(
  () => [JSON.stringify(candidateInput.value), missing.value.length, Object.keys(localErrors.value).length, isDirty.value],
  () => {
    emit('draft-change', {
      input: candidateInput.value,
      ready: missing.value.length === 0 && Object.keys(localErrors.value).length === 0,
      dirty: isDirty.value,
      missing: missing.value,
      localErrors: localErrors.value
    })
  },
  { immediate: true }
)

// ---- Focus / Scroll Helpers ----

function queryFocusSelector(container, spec) {
  if (!container || !spec) return null
  if (Array.isArray(spec)) {
    for (const sel of spec) {
      const found = container.querySelector(sel)
      if (found) return found
    }
    return null
  }
  return container.querySelector(spec)
}

async function jumpToField(field) {
  if (!isSingleNodeEnv.value && field === 'service_agent_id') {
    crossNodeEnabled.value = true
  }
  const section = sectionForField(field)
  if (section !== 'core' && Object.prototype.hasOwnProperty.call(openSections, section)) {
    openSections[section] = true
  }
  await nextTick()
  await nextTick()
  const root = rootRef.value
  if (!root) return
  const sectionEl = root.querySelector(`[data-workbench-section="${section}"]`) || root
  const selector = FIELD_FOCUS_SELECTORS[field]
  const target = queryFocusSelector(sectionEl, selector)
    || sectionEl.querySelector('[aria-invalid="true"]')
    || sectionEl.querySelector('.base-field--invalid input, .base-field--invalid textarea, .base-field--invalid button')
    || sectionEl.querySelector('.workbench-section--error .workbench-section__trigger')
    || sectionEl.querySelector('input, textarea, select, button')
  const scrollTarget = target || sectionEl
  if (typeof scrollTarget?.scrollIntoView === 'function') {
    scrollTarget.scrollIntoView({ block: 'center', behavior: 'smooth' })
  }
  target?.focus?.({ preventScroll: true })
}

// ---- Actions ----

function resetDraft() {
  initDraft()
  emit('reset')
}

function emitConfirmedSave() {
  if (hasLocalValidationErrors.value || missing.value.length > 0) return
  const input = draftToServiceInput(draft, { includeCutover: diff.value.hasNodeMove })
  const payload = {
    input,
    diff: diff.value,
    isMetaOnly: diff.value.isMetaOnly,
    patch: diff.value.isMetaOnly ? { name: input.name, tags: input.tags } : null
  }
  confirmModalOpen.value = false
  changesOpen.value = false
  emit('save', payload)
}

function handlePrimarySubmit() {
  if (props.loading) return

  // Validate local fields first; auto-expand and focus any collapsed section with errors
  if (hasLocalValidationErrors.value) {
    const firstField = expandErrorSections(localErrors.value)
    if (firstField) jumpToField(firstField)
    return
  }

  // Block submit/confirm modal when required fields are empty and focus the first missing field
  if (missing.value.length > 0) {
    jumpToField(missing.value[0].field)
    return
  }

  if (props.mode === 'edit') {
    if (!diff.value.hasChanges) return
    if (diff.value.requiresConfirm) {
      confirmModalOpen.value = true
      return
    }
    emitConfirmedSave()
    return
  }

  // Create / clone mode: non-blocking submit when required fields are filled
  emit('submit', {
    input: draftToServiceInput(draft, { includeCutover: false }),
    draft
  })
}

function toggleChanges() {
  changesOpen.value = !changesOpen.value
}

defineExpose({
  draft,
  diff,
  humanChanges,
  customizations,
  missing,
  localErrors,
  hasLocalValidationErrors,
  isDirty,
  canSubmit,
  changesOpen,
  toggleChanges,
  getInput: () => draftToServiceInput(draft, { includeCutover: diff.value.hasNodeMove }),
  resetDraft,
  submit: handlePrimarySubmit,
  jumpToField
})
</script>

<style scoped>
.svc-wb {
  display: grid;
  gap: var(--space-5);
  min-width: 0;
  overflow-anchor: none;
}

.svc-wb__core {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.svc-wb__core-head {
  display: grid;
  gap: 2px;
}

.svc-wb__section-heading {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.svc-wb__hint {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  line-height: 1.45;
}

.svc-wb__kind-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-2-5);
}

.svc-wb__kind-card {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2-5);
  padding: var(--space-3) var(--space-3-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default), background var(--duration-fast) var(--ease-default);
}

.svc-wb__kind-card:hover {
  border-color: var(--color-primary-300);
  background: var(--color-bg-hover);
}

.svc-wb__kind-card--active,
.svc-wb__kind-card--active:hover {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
}

.svc-wb__kind-card:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.svc-wb__kind-icon {
  flex-shrink: 0;
  width: 1.25rem;
  height: 1.25rem;
  margin-top: 2px;
  color: var(--color-text-tertiary);
}

.svc-wb__kind-card--active .svc-wb__kind-icon {
  color: var(--color-primary);
}

.svc-wb__kind-body {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.svc-wb__kind-title {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.svc-wb__kind-card--active .svc-wb__kind-title {
  color: var(--color-primary);
}

.svc-wb__kind-desc {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.4;
}

.svc-wb__presets,
.svc-wb__quick-ports {
  display: grid;
  gap: var(--space-2);
  min-width: 0;
}

.svc-wb__presets-row,
.svc-wb__quick-ports {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
}

.svc-wb__presets-label {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.svc-wb__preset-chips {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}

.svc-wb__preset-chip {
  padding: 0.25rem var(--space-2-5);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-full);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default), background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.svc-wb__preset-chip:hover {
  border-color: var(--color-primary-300);
  color: var(--color-text-primary);
}

.svc-wb__preset-chip--active {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
  color: var(--color-primary);
}

.svc-wb__preset-chip:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.svc-wb__preset-banner {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: var(--space-2) var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-size: var(--text-xs);
}

.svc-wb__nodes-card {
  display: grid;
  gap: var(--space-3);
  padding: var(--space-3-5);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  min-width: 0;
}

.svc-wb__nodes-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(14rem, 1fr));
  gap: var(--space-3);
  min-width: 0;
}

.svc-wb__select-fill {
  display: flex;
  width: 100%;
  max-width: 100%;
  min-width: 0;
}

.svc-wb__advanced {
  display: grid;
  gap: var(--space-3);
  min-width: 0;
}

.svc-wb__advanced-head {
  display: grid;
  gap: 2px;
}

.svc-wb__sections {
  display: grid;
  gap: var(--space-2-5);
  min-width: 0;
}

.svc-wb__divider {
  height: 1px;
  background: var(--color-border-subtle);
  margin: var(--space-3) 0;
}

.svc-wb__changes-panel {
  padding: var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  min-width: 0;
}

.svc-wb__changes-list {
  display: grid;
  gap: var(--space-2);
  margin: 0;
  padding: 0;
  list-style: none;
}

.svc-wb__change-item {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
  font-size: var(--text-xs);
  line-height: 1.45;
  word-break: break-word;
}

.svc-wb__change-label {
  font-weight: var(--font-semibold);
  color: var(--color-text-secondary);
}

.svc-wb__change-label::after {
  content: ':';
}

.svc-wb__change-before {
  color: var(--color-text-tertiary);
  text-decoration: line-through;
}

.svc-wb__change-arrow {
  width: 0.85rem;
  height: 0.85rem;
  color: var(--color-text-muted);
}

.svc-wb__change-after {
  color: var(--color-text-primary);
  font-weight: var(--font-medium);
}

.svc-wb__footer {
  position: sticky;
  bottom: 0;
  z-index: 2;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-3) var(--space-4);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: color-mix(in srgb, var(--color-bg-surface) 94%, transparent);
  backdrop-filter: blur(8px);
  box-shadow: var(--shadow-surface);
}

.svc-wb__footer-status {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
  flex: 1 1 12rem;
}

.svc-wb__footer-actions {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-shrink: 0;
}

.svc-wb__dirty-summary {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
}

.svc-wb__status {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.svc-wb__status--dirty {
  color: var(--color-primary);
  font-weight: var(--font-medium);
}

.svc-wb__status--error {
  color: var(--color-danger-text);
  font-weight: var(--font-medium);
}

.svc-wb__changes-toggle {
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--color-primary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
}

.svc-wb__changes-toggle:hover {
  text-decoration: underline;
}

.svc-wb__missing {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
}

.svc-wb__missing-label {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.svc-wb__missing-chip {
  padding: 2px var(--space-2);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-full);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  cursor: pointer;
}

.svc-wb__missing-chip:hover {
  border-color: var(--color-primary);
  color: var(--color-primary);
}

.svc-wb--in-drawer {
  padding: var(--space-5) var(--space-5) 0;
}

.svc-wb--in-drawer .svc-wb__footer {
  margin: 0 calc(-1 * var(--space-5));
  padding: var(--space-3-5, 0.875rem) var(--space-5);
  border-radius: 0;
  border-left: 0;
  border-right: 0;
  border-bottom: 0;
  background: var(--color-bg-surface);
  backdrop-filter: none;
  box-shadow: 0 -1px 0 var(--color-border-subtle);
}

@media (max-width: 640px) {
  .svc-wb__kind-grid {
    grid-template-columns: minmax(0, 1fr);
  }

  .svc-wb--in-drawer {
    padding: var(--space-4) var(--space-4) 0;
  }

  .svc-wb__footer {
    padding: var(--space-2-5) var(--space-3);
    background: var(--color-bg-surface);
    backdrop-filter: none;
    border-bottom-left-radius: 0;
    border-bottom-right-radius: 0;
    box-shadow: 0 -2px 10px color-mix(in srgb, var(--color-text-primary) 8%, transparent), 0 18px 0 var(--color-bg-page);
  }

  .svc-wb--in-drawer .svc-wb__footer {
    margin: 0 calc(-1 * var(--space-4));
    padding: var(--space-3) var(--space-4) max(var(--space-3), env(safe-area-inset-bottom, 0px));
    border-radius: 0;
    box-shadow: 0 -1px 0 var(--color-border-subtle);
  }
}
</style>
