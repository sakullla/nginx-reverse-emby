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
      <RouterLink v-if="submitError === t('serviceWizard.guide.timeout')" to="/services" target="_blank" rel="noopener noreferrer">
        {{ t('serviceWizard.guide.checkList') }}
      </RouterLink>
    </BaseCallout>

    <!-- Required block: kind, access address, backends, entry node -->
    <section
      class="svc-wb__core"
      :class="{ 'svc-wb__core--pair': mode === 'create' && !crossNodeEnabled && !isSingleNodeEnv }"
      data-workbench-section="core"
      data-testid="workbench-core-section"
      :aria-label="t('serviceWizard.workbench.requiredAria')"
    >
      <div v-if="mode === 'create'" class="svc-wb__core-head" data-testid="workbench-basic-header">
        <span class="svc-wb__basic-pill">{{ t('serviceWizard.workbench.basicBadge') }}</span>
        <span class="svc-wb__basic-sub">{{ t('serviceWizard.workbench.basicSubtitle') }}</span>
      </div>

      <div
        v-if="mode === 'create'"
        class="svc-wb__kind-grid"
        @keydown.left.prevent="focusKind('web')"
        @keydown.right.prevent="focusKind('port')"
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

      <h3 v-else-if="mode === 'edit'" class="svc-wb__section-heading">{{ t('serviceFields.editor.basicTitle') }}</h3>

      <!-- WEB -->
      <template v-if="draft.kind === 'web'">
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
                <span v-if="WEB_PRESET_ICONS[tpl.id]" class="svc-wb__preset-icon" :class="WEB_PRESET_ICONS[tpl.id]" aria-hidden="true"></span>
                <span>{{ t(`serviceWizard.typeStep.templates.${tpl.id}.title`) }}</span>
                <span v-if="tpl.id === 'webEmby'" class="svc-wb__preset-rec">{{ t('serviceWizard.workbench.presetRecommended') }}</span>
              </button>
            </div>
          </div>

          <div
            v-if="activePresetNotice"
            class="svc-wb__preset-banner"
            data-testid="workbench-preset-banner"
          >
            <div class="svc-wb__preset-banner-head">
              <div class="svc-wb__preset-banner-title">
                <span class="i-ph-sparkle svc-wb__preset-banner-icon" aria-hidden="true"></span>
                <strong>{{ t('serviceWizard.workbench.presetConfiguresTitle') }}</strong>
              </div>
              <BaseButton
                variant="ghost"
                size="sm"
                data-testid="workbench-preset-reset"
                @click="resetActivePreset"
              >
                {{ t('serviceWizard.workbench.presetReset') }}
              </BaseButton>
            </div>
            <p class="svc-wb__preset-banner-summary">{{ activePresetNotice }}</p>
            <div v-if="activePresetPills.length" class="svc-wb__preset-pills" data-testid="workbench-preset-pills">
              <span v-for="pill in activePresetPills" :key="pill" class="svc-wb__preset-pill">
                <span class="i-ph-check-bold" aria-hidden="true"></span>
                {{ pill }}
              </span>
            </div>
          </div>
        </div>

        <div class="svc-wb__flow" :class="{ 'svc-wb__flow--guided': mode !== 'edit' }">
          <div class="svc-wb__flow-step">
            <div v-if="mode !== 'edit'" class="svc-wb__step-rail" aria-hidden="true">
              <span class="svc-wb__step-num">1</span>
              <span class="svc-wb__step-line" />
              <span class="svc-wb__step-arrow i-ph-arrow-down" />
            </div>
            <div class="svc-wb__step-body">
              <ServiceWebEntryField
                :draft="draft"
                :errors="mergedErrors"
                :show-frontend-url="true"
                :show-https-options="mode !== 'create'"
                :simple="mode === 'create'"
                :placeholder="mode === 'create' ? domainExample : ''"
                :domain-suggestions="mode !== 'edit' ? domainSuggestions : []"
                :default-subdomain="presetSubdomain"
                :show-redirect="true"
                :show-redirect-status="true"
                :show-https-notice="true"
                :show-http3="false"
              />

              <details v-if="mode === 'create'" class="svc-wb__help" data-testid="domain-help">
                <summary class="svc-wb__help-summary">
                  <span class="svc-wb__help-chevron i-ph-caret-right" aria-hidden="true" />
                  <span>{{ t('serviceWizard.guide.domainQuestion') }}</span>
                </summary>
                <div class="svc-wb__help-body">
                  <p>{{ t('serviceWizard.guide.domainHelp', { node: agentLabel(draft.entry_agent_id) || t('serviceWizard.backendStep.entryNodeLabel') }) }}</p>
                  <div v-if="dnsTarget" class="svc-wb__dns">
                    <span>{{ t('serviceWizard.guide.dnsTarget') }}</span>
                    <CopyField :value="dnsTarget" :label="t('serviceWizard.guide.dnsTarget')" inline />
                  </div>
                </div>
              </details>
            </div>
          </div>

          <div class="svc-wb__flow-step">
            <div v-if="mode !== 'edit'" class="svc-wb__step-rail" aria-hidden="true">
              <span class="svc-wb__step-num">2</span>
            </div>
            <div class="svc-wb__step-body">
              <ServiceBackendsField
                :draft="draft"
                :errors="mergedErrors"
                :entry-agent-id="draft.entry_agent_id"
                :allow-multiple="showExtras"
                :simple="mode === 'create'"
                :placeholder="mode === 'create' ? backendExample : ''"
                :show-mode-switch="showExtras || draft.web_backend_mode === 'plugin_provider'"
                :show-load-balancing="false"
                :show-list="true"
              />
              <p v-if="mode === 'create' && draft.web_backend_mode !== 'plugin_provider' && !draft.web_backends[0]?.url" class="svc-wb__field-note">
                {{ t('serviceWizard.guide.backendHint') }}
              </p>
            </div>
          </div>
        </div>
      </template>

      <!-- PORT -->
      <template v-else>
        <PortAccessModeCards
          :draft="draft"
          :error="mergedErrors['entry.listen_mode']"
        />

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
              :class="{ 'svc-wb__preset-chip--active': portPreset === preset.id }"
              :aria-pressed="portPreset === preset.id"
              :data-testid="`quick-port-${preset.id}`"
              @click="handlePortQuickPreset(preset.id)"
            >
              <span v-if="PORT_PRESET_ICONS[preset.id]" class="svc-wb__preset-icon" :class="PORT_PRESET_ICONS[preset.id]" aria-hidden="true"></span>
              <span>{{ t(preset.labelKey) }}</span>
            </button>
          </div>
          <BaseButton v-if="portPreset" size="sm" variant="ghost" @click="clearPortPreset">
            {{ t('serviceWizard.workbench.presetReset') }}
          </BaseButton>
        </div>

        <div
          v-if="mode === 'create' && portPresetNotice"
          class="svc-wb__preset-banner svc-wb__preset-banner--compact"
          data-testid="workbench-port-preset-banner"
        >
          <span class="i-ph-sparkle svc-wb__preset-banner-icon" aria-hidden="true"></span>
          <span>{{ portPresetNotice }}</span>
        </div>

        <BeginnerTip
          v-if="mode === 'create'"
          tone="info"
          compact
          dismissible
          storage-key="nre_tip_port_l4"
          icon="i-ph-plugs-connected"
          :title="t('serviceWizard.workbench.portL4TipTitle')"
          :description="t('serviceWizard.workbench.portL4TipBody')"
          data-testid="workbench-port-l4-tip"
        />

        <div class="svc-wb__flow" :class="{ 'svc-wb__flow--guided': mode !== 'edit' && draft.listen_mode !== 'proxy' }">
          <div class="svc-wb__flow-step">
            <div v-if="mode !== 'edit' && draft.listen_mode !== 'proxy'" class="svc-wb__step-rail" aria-hidden="true">
              <span class="svc-wb__step-num">1</span>
              <span class="svc-wb__step-line" />
              <span class="svc-wb__step-arrow i-ph-arrow-down" />
            </div>
            <div class="svc-wb__step-body">
              <ServicePortEntryField
                :draft="draft"
                :errors="mergedErrors"
                :show-listen-mode="false"
                :show-range-toggle="false"
                :show-listen-host="false"
                :is-edit="mode === 'edit'"
              />
              <p v-if="mode === 'create' && draft.listen_mode === 'tcp' && !draft.port_range_enabled" class="svc-wb__field-note">
                {{ t(draft.protocol === 'tcp' && portPreset === 'portGameTcp'
                  ? 'serviceWizard.guide.gameHint'
                  : 'serviceWizard.guide.portHint') }}
              </p>
            </div>
          </div>

          <div class="svc-wb__flow-step">
            <div v-if="mode !== 'edit' && draft.listen_mode !== 'proxy'" class="svc-wb__step-rail" aria-hidden="true">
              <span class="svc-wb__step-num">2</span>
            </div>
            <div class="svc-wb__step-body">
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
                :allow-multiple="showExtras"
                :simple="mode === 'create'"
                :show-load-balancing="false"
                :show-list="true"
              />
              <p v-if="mode === 'create' && draft.listen_mode !== 'proxy' && !draft.port_backends[0]?.host" class="svc-wb__field-note">
                {{ t('serviceWizard.guide.targetHint') }}
              </p>
            </div>
          </div>
        </div>
      </template>

      <!-- Optional service name directly accessible on first screen -->
      <div class="svc-wb__name-row" data-testid="workbench-name-row">
        <ServiceField
          :label="t('serviceWizard.entryStep.nameLabel')"
          :description="t('serviceWizard.entryStep.nameDesc')"
          :error="mergedErrors.name"
          optional
        >
          <BaseInput
            v-model="draft.name"
            :placeholder="namePlaceholder"
            :data-testid="nameTestId"
          />
          <p
            v-if="mode !== 'edit' && !draft.name.trim() && autoNamePreview"
            class="svc-wb__name-preview"
            data-testid="workbench-name-auto-preview"
          >
            {{ t('serviceWizard.entryStep.nameAutoPreview', { name: autoNamePreview }) }}
          </p>
        </ServiceField>
      </div>

      <!-- Entry node (preselected and hidden in single-node setups) -->
      <div
        v-if="!isSingleNodeEnv"
        class="svc-wb__nodes"
        data-testid="workbench-nodes-block"
      >
        <div class="svc-wb__nodes-grid">
          <ServiceField
            :label="mode === 'create' ? t('serviceWizard.guide.entryMachine') : t('serviceWizard.backendStep.entryNodeLabel')"
            :description="t('serviceWizard.backendStep.entryNodeDesc')"
            :error="mergedErrors.entry_agent_id"
            required
          >
            <template #default="{ describedBy }">
              <NodePicker
                v-model="draft.entry_agent_id"
                kind="service_entry_node"
                :clearable="false"
                :placeholder="t('serviceWizard.backendStep.entryNodePlaceholder')"
                :aria-label="t('serviceWizard.backendStep.entryNodeLabel')"
                :aria-describedby="describedBy"
                :invalid="Boolean(mergedErrors.entry_agent_id)"
                :data-testid="entryAgentTestId"
              />
            </template>
          </ServiceField>

          <ServiceField
            v-if="crossNodeEnabled"
            :label="mode === 'create' ? t('serviceWizard.guide.appMachine') : t('serviceWizard.backendStep.serviceNodeLabel')"
            :description="t('serviceWizard.backendStep.serviceNodeDesc')"
            :error="mergedErrors.service_agent_id"
            optional
          >
            <NodePicker
              v-model="draft.service_agent_id"
              kind="service_backend_node"
              :placeholder="t('serviceFields.editor.serviceNodeSameAsEntry')"
              :aria-label="t('serviceWizard.backendStep.serviceNodeLabel')"
              :invalid="Boolean(mergedErrors.service_agent_id)"
              :data-testid="serviceAgentTestId"
            />
          </ServiceField>
        </div>

        <ServiceSwitch
          :model-value="crossNodeEnabled"
          :label="t('serviceWizard.workbench.crossNodeToggle')"
          :description="t('serviceWizard.workbench.crossNodeHint')"
          data-testid="workbench-cross-node-switch"
          @update:model-value="handleCrossNodeToggle"
        />

        <BeginnerTip
          v-if="crossNodeEnabled"
          tone="info"
          compact
          icon="i-ph-arrows-left-right"
          :title="t('serviceWizard.workbench.crossNodeTipTitle')"
          :description="t('serviceWizard.workbench.crossNodeTipBody')"
          data-testid="workbench-cross-node-tip"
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

      <BaseCallout
        v-else-if="selectedEntryAgentWarning"
        tone="warning"
        compact
        data-testid="workbench-node-warning"
      >
        {{ selectedEntryAgentWarning }}
      </BaseCallout>

      <p v-if="localAddressHint" class="svc-wb__context" data-testid="workbench-local-address" aria-live="polite">
        <span aria-hidden="true" class="i-ph-info" />
        {{ localAddressHint }}
      </p>
    </section>

    <!-- Live traffic path preview (never blocks) -->
    <ServicePathPreviewBar
      :draft="draft"
      :interactive="mode === 'create'"
      :example-domain="domainExample"
      :example-backend="backendExample"
      :agents="knownAgents"
      :single-node="isSingleNodeEnv"
      :preview="preview"
      :preview-loading="previewLoading"
      @jump-field="jumpToField"
    />

    <!-- On-demand preflight: backend reachability, DNS check & OS-aware firewall reminder -->
    <ServicePreflightPanel
      :draft="draft"
      :input="candidateInput"
      :entry-agent="entryMachine"
      @locate="jumpToField"
    />

    <button
      v-if="mode === 'create'"
      type="button"
      class="svc-wb__more"
      :aria-expanded="showExtras"
      :aria-controls="extraId"
      data-testid="workbench-advanced-toggle"
      @click="extrasOpen = !extrasOpen"
    >
      <span class="svc-wb__more-icon" aria-hidden="true">
        <span class="i-ph-sliders-horizontal" />
      </span>
      <span class="svc-wb__more-copy">
        <span class="svc-wb__more-title-row">
          <span>{{ t('serviceWizard.guide.options') }}</span>
          <span class="svc-wb__more-tag">{{ t('serviceWizard.workbench.advancedBadge') }}</span>
        </span>
        <small>{{ t(draft.kind === 'web' ? 'serviceWizard.guide.webOptions' : 'serviceWizard.guide.portOptions') }}</small>
      </span>
      <span v-if="totalCustomized" class="svc-wb__advanced-count svc-wb__more-changed">{{ t('serviceFields.editor.groupChanged', { count: totalCustomized }) }}</span>
      <span class="svc-wb__more-chevron" :class="showExtras ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true" />
    </button>

    <div v-show="showExtras" :id="extraId" class="svc-wb__extras">
      <ServiceHealthPolicy :draft="draft" :error="mergedErrors['options.health_check'] || mergedErrors.health_check" />
      <!-- Advanced options: collapsed groups by intent, with a mini-nav -->
      <section class="svc-wb__advanced" :aria-labelledby="advancedHeadingId" data-testid="workbench-advanced-sections">
        <div class="svc-wb__advanced-head">
          <div class="svc-wb__advanced-title-row">
            <h3 :id="advancedHeadingId" class="svc-wb__section-heading">
              {{ t('serviceFields.editor.advancedTitle') }}
              <span v-if="totalCustomized > 0" class="svc-wb__advanced-count" data-testid="workbench-advanced-changed">
                {{ t('serviceFields.editor.groupChanged', { count: totalCustomized }) }}
              </span>
            </h3>
            <button
              v-if="openGroupCount >= 2"
              type="button"
              class="svc-wb__collapse-all"
              data-testid="workbench-collapse-all"
              @click="collapseAllGroups"
            >
              {{ t('serviceWizard.workbench.collapseAll') }}
            </button>
          </div>
          <nav class="svc-wb__mini-nav" :aria-label="t('serviceFields.editor.navAria')" data-testid="workbench-mini-nav">
            <button
              v-for="group in groups"
              :key="group.key"
              type="button"
              class="svc-wb__nav-item"
              :class="{
                'svc-wb__nav-item--open': openSections[group.key],
                'svc-wb__nav-item--changed': group.count > 0,
                'svc-wb__nav-item--error': group.hasError
              }"
              :aria-controls="`svc-wb-group-${group.key}`"
              :aria-pressed="openSections[group.key] ? 'true' : 'false'"
              :data-testid="`workbench-nav-${group.key}`"
              @click="openGroup(group.key)"
            >
              <span class="svc-wb__nav-label">{{ group.title }}</span>
              <span v-if="group.hasError" class="svc-wb__nav-error" :aria-label="t('serviceFields.editor.navHasError')" role="img"></span>
              <span v-else-if="group.count > 0" class="svc-wb__nav-count">{{ group.count }}</span>
            </button>
          </nav>
        </div>

        <div class="svc-wb__sections">
          <WorkbenchSection
            v-for="group in groups"
            :id="`svc-wb-group-${group.key}`"
            :key="group.key"
            :section-id="group.sectionId"
            :data-test="`workbench-section-${group.sectionId}`"
            :data-workbench-section="group.key"
            :model-value="Boolean(openSections[group.key])"
            :title="group.title"
            :summary="group.summary"
            :configured="group.count > 0"
            :configured-text="configuredLabel(group.count)"
            :has-error="group.hasError"
            :default-open="false"
            :keep-mounted="false"
            @update:model-value="(val) => { openSections[group.key] = val }"
          >
            <template v-if="GROUP_ICONS[group.key]" #icon>
              <span :class="GROUP_ICONS[group.key]" aria-hidden="true" />
            </template>
            <!-- 访问与安全 -->
            <template v-if="group.key === 'accessSecurity'">
              <template v-if="draft.kind === 'web'">
                <ServiceBasicAuthField :draft="draft" :errors="mergedErrors" />
                <div class="svc-wb__divider" />
                <ServiceSecurityHeadersField :draft="draft" :errors="mergedErrors" />
                <div class="svc-wb__divider" />
              </template>
              <ServicePolicyLoggingField
                :draft="draft"
                :errors="mergedErrors"
                :entry-agent-id="draft.entry_agent_id"
                :show-policy="true"
                :show-access-log="false"
                :show-tags="false"
                :show-legacy-unmapped="false"
              />
              <template v-if="draft.kind === 'web'">
                <div class="svc-wb__divider" />
                <ServiceUpstreamField :draft="draft" :errors="mergedErrors" part="trustedProxies" />
              </template>
            </template>

            <!-- 请求头与跨域 -->
            <template v-else-if="group.key === 'headersCors'">
              <ServiceHeadersField :draft="draft" :errors="mergedErrors" />
              <div class="svc-wb__divider" />
              <ServiceCorsField :draft="draft" :errors="mergedErrors" />
            </template>

            <!-- 后端连接 -->
            <template v-else-if="group.key === 'backendConnection'">
              <ServiceBackendsField
                v-if="draft.kind === 'web' || draft.listen_mode !== 'proxy'"
                :draft="draft"
                :errors="mergedErrors"
                :entry-agent-id="draft.entry_agent_id"
                :show-list="false"
                :show-mode-switch="false"
                :show-load-balancing="true"
              />
              <template v-if="draft.kind === 'web'">
                <div class="svc-wb__divider" />
                <ServiceUpstreamField :draft="draft" :errors="mergedErrors" part="connection" />
              </template>
              <p v-else-if="draft.listen_mode === 'proxy'" class="svc-wb__muted" data-testid="workbench-backend-proxy-note">
                {{ t('serviceWizard.backendStep.proxyNoBackendTitle') }}
              </p>
            </template>

            <!-- 媒体优化 -->
            <template v-else-if="group.key === 'media'">
              <ServiceUpstreamField :draft="draft" :errors="mergedErrors" part="media" />
            </template>

            <!-- 路由与 Relay -->
            <template v-else-if="group.key === 'routingRelay'">
              <template v-if="isSingleNodeEnv">
                <div class="svc-wb__nodes-grid">
                  <ServiceField
                    :label="t('serviceWizard.backendStep.entryNodeLabel')"
                    :error="mergedErrors.entry_agent_id"
                  >
                    <NodePicker
                      v-model="draft.entry_agent_id"
                      kind="service_entry_node"
                      :clearable="false"
                      :aria-label="t('serviceWizard.backendStep.entryNodeLabel')"
                      data-testid="workbench-adv-entry-agent-select"
                    />
                  </ServiceField>
                  <ServiceField
                    :label="t('serviceWizard.backendStep.serviceNodeLabel')"
                    :error="mergedErrors.service_agent_id"
                    optional
                  >
                    <NodePicker
                      v-model="draft.service_agent_id"
                      kind="service_backend_node"
                      :placeholder="t('serviceFields.editor.serviceNodeSameAsEntry')"
                      :aria-label="t('serviceWizard.backendStep.serviceNodeLabel')"
                      data-testid="workbench-adv-service-agent-select"
                    />
                  </ServiceField>
                </div>
                <div class="svc-wb__divider" />
              </template>
              <ServiceRoutingField
                :draft="draft"
                :errors="mergedErrors"
                :egress-profiles="egressProfiles"
                :show-advanced-options="true"
              />
            </template>

            <!-- 协议 -->
            <template v-else-if="group.key === 'protocol'">
              <template v-if="draft.kind === 'web'">
                <ServiceWebEntryField
                  v-if="draft.frontend_protocol === 'https://'"
                  :draft="draft"
                  :errors="mergedErrors"
                  :show-frontend-url="false"
                  :show-https-options="true"
                  :show-redirect="mode === 'create'"
                  :show-http3="true"
                />
                <p v-else class="svc-wb__muted" data-testid="workbench-http3-needs-https">
                  {{ t('serviceFields.editor.http3NeedsHttps') }}
                </p>
              </template>
              <template v-else>
                <ServiceField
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
                </ServiceField>
                <div class="svc-wb__divider" />
                <ServiceProxyProtocolField :draft="draft" :errors="mergedErrors" />
              </template>
            </template>

            <!-- 日志与标签 -->
            <template v-else-if="group.key === 'loggingMeta'">
              <ServicePolicyLoggingField
                :draft="draft"
                :errors="mergedErrors"
                :show-policy="false"
                :show-access-log="true"
                :show-tags="true"
                :show-legacy-unmapped="true"
              />
            </template>
          </WorkbenchSection>
        </div>
      </section>
    </div>

    <!-- Sticky footer wrapper: keeps expandable diff tray visible above actions regardless of scroll position -->
    <div v-if="!hideFooter" class="svc-wb__footer-wrap">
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

      <div class="svc-wb__footer" data-testid="editor-footer">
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
          :data-testid="mode === 'edit' ? 'editor-footer-status' : 'workbench-local-error-status'"
        >
          {{ t('serviceFields.editor.validationBlocked') }}
        </span>
        <template v-else-if="mode === 'edit'">
          <div v-if="diff.hasChanges" class="svc-wb__dirty-summary" data-testid="editor-footer-status">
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
        </template>
      </div>

      <div class="svc-wb__footer-actions">
        <template v-if="mode !== 'edit'">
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
        </template>
        <template v-else>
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
        </template>
      </div>
      </div>
    </div>

    <!-- Concise summary before every submit (create: what will be published; edit: what changes) -->
    <ServiceConfirmSaveModal
      v-model="confirmModalOpen"
      :mode="mode === 'edit' ? 'edit' : 'create'"
      :diff="diff"
      :impact="confirmedPlan?.impact"
      :checking="checking"
      :check-error="checkError"
      :conflict="conflictRows"
      :choose-backends="chooseBackends"
      @rebase="rebase"
      :summary="createSummary"
      :agents="knownAgents"
      :egress-profiles="egressProfiles"
      :cutover-mode="draft.cutover_mode"
      :loading="loading"
      @update:cutover-mode="(val) => { draft.cutover_mode = val }"
      @confirm="handleConfirm"
    />
  </div>
</template>

<script setup>
import { RouterLink } from 'vue-router'
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, useId, watch } from 'vue'
import { BaseButton, BaseCallout, BaseInput, BeginnerTip, CopyField, WorkbenchSection } from '../../base'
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
  advancedGroupForField,
  advancedGroupsForKind,
  cloneDraftFromServiceView,
  composeFrontendUrl,
  computeAdvancedGroupCustomizations,
  createEmptyDraft,
  draftFromServiceView,
  draftToServiceInput
} from '../fields'
import { previewService, fetchService } from '../../../api'
import { rebaseDraft, prepareServiceEdit, protectionError } from '../editor/serviceChanges'
import { safeChangeText } from '../editor/serviceDiff'
import { healthPolicyError } from '../fields/serviceHealthPolicy'
import ServiceHealthPolicy from '../fields/ServiceHealthPolicy.vue'
import ServiceField from '../fields/ServiceField.vue'
import ServiceSwitch from '../fields/ServiceSwitch.vue'
import NodePicker from '../../pickers/NodePicker.vue'
import {
  PORT_QUICK_PRESETS,
  WIZARD_TEMPLATES,
  applyPortQuickPreset,
  applyWizardTemplate,
  getWebScenePresets,
  pickDefaultEntryAgent,
  readLastEntryAgent,
  revertWizardTemplate,
  validateComposerDraft
} from '../composer/serviceTemplates'
import PortAccessModeCards from '../composer/PortAccessModeCards.vue'
import { buildHumanReadableChanges, computeServiceDiff } from '../editor/serviceDiff'
import { shouldHideRoutingOnFirstScreen } from '../list/servicePresenter'
import { agentsFromServices, mergeAgentLists, useAgentFleet, useAgentLookup } from '../serviceAgents.js'
import { useQueryClient } from '@tanstack/vue-query'
import { prefetchAgentOptions } from '../../../hooks/useAgentOptions'
import { useAuthState } from '../../../context/useAuthState'
import ServicePathPreviewBar from './ServicePathPreviewBar.vue'
import ServicePreflightPanel from './ServicePreflightPanel.vue'
import ServiceConfirmSaveModal from './ServiceConfirmSaveModal.vue'
import { formatServiceProtocol } from '../../../api/serviceModel'
import { useI18n } from '../../../i18n'

const GROUP_SECTION_IDS = Object.freeze({
  accessSecurity: 'access-security',
  headersCors: 'headers-cors',
  backendConnection: 'backend-connection',
  media: 'media',
  routingRelay: 'routing-relay',
  protocol: 'protocol',
  loggingMeta: 'logging-meta'
})

const GROUP_ICONS = Object.freeze({
  accessSecurity: 'i-ph-shield-check',
  headersCors: 'i-ph-arrows-left-right',
  backendConnection: 'i-ph-plugs',
  media: 'i-ph-film-strip',
  routingRelay: 'i-ph-git-branch',
  protocol: 'i-ph-sliders',
  loggingMeta: 'i-ph-tag'
})

const PRESET_PILL_KEYS = Object.freeze({
  webEmby: ['autoHttps', 'redirect301', 'rillightAccel', 'websocketRange', 'redirectRewrite'],
  webNas: ['autoHttps', 'redirect301', 'websocketPanel', 'tagNas'],
  webSite: ['autoHttps', 'redirect301', 'standardProxy', 'tagWeb']
})

const WEB_PRESET_ICONS = Object.freeze({
  webEmby: 'i-ph-film-strip',
  webNas: 'i-ph-hard-drives',
  webSite: 'i-ph-globe-simple'
})

const PORT_PRESET_ICONS = Object.freeze({
  portSsh: 'i-ph-terminal-window',
  portGameTcp: 'i-ph-game-controller',
  portDatabase: 'i-ph-database'
})

const FIELD_FOCUS_SELECTORS = {
  entry_agent_id: [
    '[data-testid="wizard-entry-agent-select"] button',
    '[data-testid="editor-entry-agent-select"] button',
    '[data-testid="workbench-adv-entry-agent-select"] button'
  ],
  service_agent_id: [
    '[data-testid="wizard-service-agent-select"] button',
    '[data-testid="editor-service-agent-select"] button',
    '[data-testid="workbench-adv-service-agent-select"] button'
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
  'entry.proxy_entry_auth.password': '[data-testid="proxy-auth-password"] input',
  'entry.redirect_http_to_https': '[data-testid="redirect-http-switch"] button',
  'entry.redirect_http_status': '[data-testid="redirect-status-select"] button',
  'entry.http3_enabled': '[data-testid="http3-mode-segmented"] button',
  'options.timeouts': '[data-testid="timeout-dial-seconds"] input',
  'options.upstream_tls': '[data-testid="upstream-tls-server-name"] input',
  'options.user_agent': '[data-testid="user-agent-input"] input',
  'options.trusted_proxy_ranges': '[data-testid="trusted-proxy-ranges"]',
  'routing.relay_layers': '[data-testid^="relay-layer-picker-"] button, [data-testid="add-relay-layer"]',
  'routing.relay_listen_port': '[data-testid="routing-relay-port"] input',
  'routing.relay_public_host': '[data-testid="routing-relay-host"] input',
  egress_profile_id: '[data-testid="egress-profile-select"] button',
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
  initialEntryAgentId: { type: String, default: '' },
  // Optional known nodes (tests, callers that already hold them). Without
  // it the form looks nodes up through /agents/options.
  agents: { type: Array, default: null },
  egressProfiles: { type: Array, default: () => [] },
  errors: { type: Object, default: () => ({}) },
  loading: { type: Boolean, default: false },
  submitError: { type: String, default: '' },
  confirmPreview: Function,
  preview: { type: Object, default: null },
  previewLoading: { type: Boolean, default: false },
  hideFooter: { type: Boolean, default: false },
  inDrawer: { type: Boolean, default: false }
})

const emit = defineEmits(['submit', 'save', 'reset', 'cancel', 'draft-change'])

const { t, isEnglish: en } = useI18n()
const baselineService = ref(null)
const confirmedPlan = ref(null)
const checkError = ref('')
const checking = ref(false)
const conflictRows = ref(null)
const latest = ref(null)
const rootRef = ref(null)
const advancedHeadingId = `svc-wb-adv-${useId()}`

const draft = reactive(createEmptyDraft(props.initialKind === 'port' ? 'port' : 'web'))
const selectedTemplate = ref('')
const portPreset = ref('')
let retainedPreset = null
let portBefore = null
let webTag = ''
let portTag = ''
const extrasOpen = ref(false)
const extraId = useId()
const showExtras = computed(() => props.mode !== 'create' || extrasOpen.value)
const domainExample = computed(() => ({
  webNas: 'nas.example.com',
  webSite: 'app.example.com'
}[selectedTemplate.value] || 'media.example.com'))
const presetSubdomain = computed(() => ({
  webEmby: 'emby',
  webNas: 'nas',
  webSite: 'app'
}[selectedTemplate.value] || 'app'))
const backendExample = computed(() => ({
  webNas: 'http://192.168.1.20:5000',
  webSite: 'http://192.168.1.20:8080'
}[selectedTemplate.value] || 'http://127.0.0.1:8096'))
const openSections = reactive(Object.fromEntries(Object.keys(GROUP_SECTION_IDS).map((key) => [key, false])))
const crossNodeEnabled = ref(false)
const confirmModalOpen = ref(false)
const changesOpen = ref(false)
const baselineSnapshot = ref('')
const entryDefaultApplied = ref(false)

const webScenePresets = getWebScenePresets()

const nameTestId = computed(() => (props.mode === 'edit' ? 'editor-service-name-input' : 'wizard-service-name-input'))
const autoNamePreview = computed(() => {
  if (draft.kind === 'web') {
    const clean = String(draft.frontend_host || '').trim().replace(/^https?:\/\//i, '').replace(/[/?#].*$/, '')
    return clean
  }
  const port = String(draft.listen_port || '').trim()
  if (!port) return ''
  const proto = formatServiceProtocol(draft.protocol)
  const rangeEnd = draft.listen_mode === 'tcp' && draft.port_range_enabled && String(draft.listen_port_end || '').trim()
    ? `-${String(draft.listen_port_end).trim()}`
    : ''
  return `${proto} ${port}${rangeEnd}`
})
const namePlaceholder = computed(() => {
  return draft.kind === 'web'
    ? t('serviceWizard.entryStep.namePlaceholderWeb')
    : t('serviceWizard.entryStep.namePlaceholderPort')
})
const entryAgentTestId = computed(() => (props.mode === 'edit' ? 'editor-entry-agent-select' : 'wizard-entry-agent-select'))
const serviceAgentTestId = computed(() => (props.mode === 'edit' ? 'editor-service-agent-select' : 'wizard-service-agent-select'))

// ---- Nodes: passed in, or looked up through /agents/options ----

const agentsProvided = computed(() => Array.isArray(props.agents))
const queryClient = useQueryClient()
const { hasToken } = useAuthState()
const fleet = useAgentFleet({ enabled: computed(() => !agentsProvided.value) })
const lastEntryAgent = readLastEntryAgent()
const lookupIds = computed(() => [draft.entry_agent_id, draft.service_agent_id, 'local', lastEntryAgent])
const lookup = useAgentLookup(lookupIds, {
  enabled: computed(() => !agentsProvided.value),
  upgradeIds: computed(() => [draft.entry_agent_id]),
  upgradeCheckEnabled: computed(() => !fleet.upgradeKnown.value || fleet.upgradeTotal.value > 0)
})

if (!agentsProvided.value && hasToken.value) {
  prefetchAgentOptions(queryClient)
}

const knownAgents = computed(() => {
  if (agentsProvided.value) return props.agents
  return mergeAgentLists(lookup.agents.value, agentsFromServices(props.service), fleet.onlineAgents.value)
})

const nodesReady = computed(() => (
  agentsProvided.value || (fleet.loaded.value && Boolean(lookup.ready.value))
))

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
  baselineService.value = props.service ? JSON.parse(JSON.stringify(props.service)) : null
  selectedTemplate.value = ''
  portPreset.value = ''
  portBefore = null
  retainedPreset = null
  webTag = ''
  portTag = ''
  extrasOpen.value = false
  changesOpen.value = false
  confirmModalOpen.value = false
  entryDefaultApplied.value = false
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
    const initialEntry = String(props.initialEntryAgentId || '').trim()
    const preferredAgent = initialEntry || (nodesReady.value ? pickDefaultEntryAgent(knownAgents.value) : '')
    replaceDraft(createEmptyDraft(kind, { entryAgentId: preferredAgent }))
    if (preferredAgent) entryDefaultApplied.value = true
    if (props.initialTemplate && WIZARD_TEMPLATES.some((item) => item.id === props.initialTemplate)) {
      const beforePreset = JSON.parse(takeSnapshot())
      applyWizardTemplate(draft, props.initialTemplate)
      if (PORT_QUICK_PRESETS.some(item => item.id === props.initialTemplate)) {
        portBefore = beforePreset
        portPreset.value = props.initialTemplate
      }
      if (webScenePresets.some((item) => item.id === props.initialTemplate)) {
        retainedPreset = beforePreset
        selectedTemplate.value = props.initialTemplate
      }
    }
  }

  crossNodeEnabled.value = Boolean(draft.service_agent_id && draft.service_agent_id !== draft.entry_agent_id)
  baselineSnapshot.value = takeSnapshot()
}

initDraft()

// A stable key from service ID + editable spec so 3s status polling
// (pending / deleting / cutover) does not wipe unsaved edits or open groups.
const serviceConfigKey = computed(() => {
  if (!props.service) return ''
  return `${props.service.id ?? ''}:${props.service.version ?? ''}:${JSON.stringify(draftToServiceInput(draftFromServiceView(props.service)))}`
})

watch(
  () => [props.mode, serviceConfigKey.value, props.initialKind, props.initialTemplate, props.initialEntryAgentId],
  () => {
    // Preserve the original version even when polling replaces the query data.
    if (props.mode === 'edit' && baselineService.value?.version && baselineService.value.id === props.service?.id &&
      takeSnapshot() !== baselineSnapshot.value) return
    initDraft()
  }
)

// Preselect the default entry node once the node facts arrive (create mode),
// without marking the draft dirty.
watch(
  () => [nodesReady.value, knownAgents.value],
  () => {
    if (props.mode !== 'create' || entryDefaultApplied.value || draft.entry_agent_id || !nodesReady.value) return
    const list = knownAgents.value
    if (!Array.isArray(list) || !list.length) return
    const wasPristine = takeSnapshot() === baselineSnapshot.value
    const preferred = pickDefaultEntryAgent(list, lastEntryAgent)
    if (preferred) {
      draft.entry_agent_id = preferred
      entryDefaultApplied.value = true
    }
    if (wasPristine) baselineSnapshot.value = takeSnapshot()
  },
  { immediate: true }
)

function onFormKeydown(event) {
  if (props.mode !== 'edit' || props.hideFooter || confirmModalOpen.value) return
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 's') {
    event.preventDefault()
    if (canSubmit.value) handlePrimarySubmit()
  }
}

onMounted(() => {
  if (props.mode === 'clone') {
    const targetField = draft.kind === 'web' ? 'entry.frontend_url' : 'entry.listen_port'
    nextTick(() => jumpToField(targetField))
  }
  if (typeof window !== 'undefined') window.addEventListener('keydown', onFormKeydown)
})

onBeforeUnmount(() => {
  if (typeof window !== 'undefined') window.removeEventListener('keydown', onFormKeydown)
})

// Single-node rule: hide node choices on the first screen when at most one
// node is online and the draft does not route across nodes. While the fleet
// size loads (two one-row lookups) the node block stays hidden, so a
// single-node setup never sees it flash in and out; edits that already
// route across nodes show it at once.
const entryMachine = computed(() => knownAgents.value.find(agent => agent.id === draft.entry_agent_id))
const missingMachine = computed(() => Boolean(props.mode === 'create' && nodesReady.value && draft.entry_agent_id && !entryMachine.value))

function isIpLiteral(host) {
  return /^\d{1,3}(\.\d{1,3}){3}$/.test(host) || host.includes(':')
}

function splitAgentHostCandidates(agent) {
  if (!agent) return []
  const sources = [agent.ddns_domain, agent.public_host, agent.host]
  const seen = new Set()
  const result = []
  for (const raw of sources) {
    const tokens = String(raw || '').split(/[,;\s]+/).map((s) => s.trim()).filter(Boolean)
    for (const token of tokens) {
      const cleaned = token.replace(/^https?:\/\//i, '').replace(/\/.*$/, '')
      const key = cleaned.toLowerCase()
      if (!cleaned || seen.has(key)) continue
      seen.add(key)
      result.push(cleaned)
    }
  }
  return result
}

const domainSuggestions = computed(() => {
  const candidates = splitAgentHostCandidates(entryMachine.value)
  const items = []
  for (const raw of candidates) {
    const withoutPort = raw.replace(/:\d+$/, '')
    const isWildcard = withoutPort.startsWith('*.')
    const base = isWildcard ? withoutPort.slice(2) : withoutPort
    if (!base || !base.includes('.') || base.includes('*') || isIpLiteral(base) || isLocalAddress(base) || base === '0.0.0.0') {
      continue
    }
    items.push({
      raw: withoutPort,
      label: withoutPort,
      isWildcard,
      suffix: base
    })
  }
  items.sort((a, b) => Number(b.isWildcard) - Number(a.isWildcard))
  return items.slice(0, 3)
})

const dnsTarget = computed(() => {
  const candidates = splitAgentHostCandidates(entryMachine.value)
  const concrete = candidates.find((host) => (
    !host.includes('*') && !isLocalAddress(host) && host !== '0.0.0.0' && host.includes('.')
  ))
  return concrete || ''
})

function isLocalAddress(host) {
  return /^(localhost\.?$|127\.|10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.|169\.254\.|\[?::1\]?$|\[?f[cd][0-9a-f]{2}:|\[?fe[89ab][0-9a-f]:)/i.test(host)
}

const localAddressHint = computed(() => {
  if (props.mode !== 'create') return ''
  const local = (candidateInput.value.backends || []).some(item => {
    if (item.host) return isLocalAddress(item.host)
    if (!item.url) return false
    try { return isLocalAddress(new URL(item.url).hostname) } catch { return false }
  })
  if (!local) return ''
  const node = agentLabel(props.preview?.plan?.path?.dial_agent_id || draft.service_agent_id || draft.entry_agent_id)
  return node ? t('serviceWizard.guide.localTarget', { node }) : ''
})

const isSingleNodeEnv = computed(() => {
  if (props.mode === 'create' && (missingMachine.value || selectedEntryAgentWarning.value || (nodesReady.value && !draft.entry_agent_id))) return false
  if (agentsProvided.value) return shouldHideRoutingOnFirstScreen(props.agents, draft)
  if (!fleet.loaded.value) return shouldHideRoutingOnFirstScreen([], draft)
  return shouldHideRoutingOnFirstScreen(fleet.onlineAgents.value, draft)
})

const selectedEntryAgentWarning = computed(() => {
  const agent = entryMachine.value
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

// ---- Kind, web scene presets & quick port presets ----

function focusKind(kind) {
  selectKind(kind)
  rootRef.value?.querySelector('[data-testid="wizard-kind-' + kind + '"]')?.focus()
}

function selectKind(kind) {
  const normalized = kind === 'port' ? 'port' : 'web'
  if (draft.kind === normalized) return
  if (normalized === 'port') {
    webTag = draft.tags_text
    draft.tags_text = portTag
  } else {
    portTag = draft.tags_text
    draft.tags_text = webTag
  }
  draft.kind = normalized
}

function selectWebPreset(templateId) {
  if (selectedTemplate.value === templateId) {
    resetActivePreset()
    return
  }
  resetActivePreset()
  const before = JSON.parse(takeSnapshot())
  if (applyWizardTemplate(draft, templateId)) {
    retainedPreset = before
    selectedTemplate.value = templateId
  }
}

function resetActivePreset() {
  if (!selectedTemplate.value) return
  revertWizardTemplate(draft, selectedTemplate.value, retainedPreset)
  retainedPreset = null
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

const activePresetPills = computed(() => {
  const keys = PRESET_PILL_KEYS[selectedTemplate.value] || []
  return keys.map((key) => t(`serviceWizard.workbench.presetPills.${key}`))
})

const portPresetNotice = computed(() => {
  if (!portPreset.value) return ''
  const preset = PORT_QUICK_PRESETS.find((item) => item.id === portPreset.value)
  if (!preset) return ''
  return t('serviceWizard.workbench.portPresetApplied', { name: t(preset.labelKey) })
})

function clearPortPreset() {
  const preset = PORT_QUICK_PRESETS.find(item => item.id === portPreset.value)
  if (!preset) return
  if (draft.listen_port === preset.listen_port) draft.listen_port = portBefore?.listen_port || ''
  if (draft.tags_text === preset.tags_text) draft.tags_text = portBefore?.tags_text || ''
  if (draft.port_backends[0]?.port === preset.backend_port) draft.port_backends[0].port = portBefore?.port_backends?.[0]?.port || ''
  if (draft.protocol === 'tcp') draft.protocol = portBefore?.protocol || 'tcp'
  portPreset.value = ''
  portBefore = null
}

function handlePortQuickPreset(presetId) {
  const resetOnly = portPreset.value === presetId
  if (portPreset.value) clearPortPreset()
  if (resetOnly) return
  const before = JSON.parse(takeSnapshot())
  if (applyPortQuickPreset(draft, presetId)) {
    portPreset.value = presetId
    portBefore = before
  }
}

// ---- Validation, diff & customizations ----

const candidateInput = computed(() => draftToServiceInput(draft, { includeCutover: false }))

const originalInput = computed(() => (
  props.mode === 'edit' && baselineService.value
    ? draftToServiceInput(draftFromServiceView(baselineService.value))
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
    agents: knownAgents.value,
    egressProfiles: props.egressProfiles
  })
))

const validation = computed(() => validateComposerDraft(draft, t))
const localErrors = computed(() => {
  const errors = { ...validation.value.errors }
  if (missingMachine.value) errors.entry_agent_id = t('serviceWizard.guide.unknownMachine')
  const healthError = healthPolicyError(draft, en.value)
  if (healthError) errors['options.health_check'] = healthError
  return errors
})
const missing = computed(() => validation.value.missing)
const hasLocalValidationErrors = computed(() => Object.keys(localErrors.value).length > 0)

const mergedErrors = computed(() => ({
  ...localErrors.value,
  ...(props.errors || {})
}))

const customizations = computed(() => computeAdvancedGroupCustomizations(draft))
const totalCustomized = computed(() => (
  advancedGroupsForKind(draft.kind).reduce((sum, key) => sum + (customizations.value[key] || 0), 0)
))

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
  return t('serviceFields.editor.groupChanged', { count })
}

function groupSummary(key) {
  const base = `serviceFields.editor.groups.${key}`
  if (draft.kind === 'port') {
    const portKey = `${base}.descPort`
    const value = t(portKey)
    if (value !== portKey) return value
  }
  return t(`${base}.desc`)
}

function sectionForField(field) {
  const key = String(field || '').trim()
  if (!isSingleNodeEnv.value && (key === 'entry_agent_id' || key === 'service_agent_id')) {
    return 'core'
  }
  if (props.mode === 'create' && key.startsWith('entry.redirect_')) return 'protocol'
  return advancedGroupForField(key, draft.kind)
}

function sectionHasError(sectionKey) {
  return Object.entries(mergedErrors.value).some(([field, msg]) => (
    Boolean(msg) && sectionForField(field) === sectionKey
  ))
}

const groups = computed(() => advancedGroupsForKind(draft.kind).map((key) => ({
  key,
  sectionId: GROUP_SECTION_IDS[key],
  title: t(`serviceFields.editor.groups.${key}.title`),
  summary: groupSummary(key),
  count: customizations.value[key] || 0,
  hasError: sectionHasError(key)
})))

const openGroupCount = computed(() => groups.value.filter((group) => Boolean(openSections[group.key])).length)

function collapseAllGroups() {
  for (const key of Object.keys(openSections)) openSections[key] = false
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

// Open groups with server errors and focus the first field.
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

// Live draft changes for the non-blocking preview & dirty tracking.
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

// ---- Create summary (confirm modal) ----

function agentLabel(id) {
  const clean = String(id || '').trim()
  if (!clean) return ''
  const found = (knownAgents.value || []).find((agent) => agent.id === clean)
  return found?.name || clean
}

const createSummary = computed(() => {
  if (props.mode === 'edit') return []
  const items = []
  const isWeb = draft.kind === 'web'
  const rangeEnd = draft.port_range_enabled && draft.listen_port_end ? '-' + draft.listen_port_end : ''
  const access = isWeb
    ? safeChangeText(composeFrontendUrl(draft.frontend_protocol, draft.frontend_host))
    : [formatServiceProtocol(draft.protocol), String(draft.listen_port || '') + rangeEnd].join(' ')
  const backends = candidateInput.value.backends || []
  const first = backends[0]
  if (first) {
    const address = first.plugin_provider
      ? [first.plugin_provider.provider_id, first.plugin_provider.instance_id].join(' · ')
      : (safeChangeText(first.url) || [first.host, first.port].join(':'))
    const target = backends.length > 1 ? t('serviceCenter.common.multipleBackends', { first: address, count: backends.length }) : address
    items.push({
      key: 'mapping',
      label: t('serviceWizard.guide.confirmLabel'),
      value: t(isWeb ? 'serviceWizard.guide.confirmWeb' : 'serviceWizard.guide.confirmPort', { access, target })
    })
  } else {
    items.push({ key: 'address', label: t('serviceCenter.fields.entryAddress'), value: access, mono: true })
  }
  items.push({ key: 'entry', label: t('serviceWizard.backendStep.entryNodeLabel'), value: agentLabel(draft.entry_agent_id) || '—' })
  if (draft.service_agent_id && draft.service_agent_id !== draft.entry_agent_id) {
    items.push({ key: 'service', label: t('serviceWizard.backendStep.serviceNodeLabel'), value: agentLabel(draft.service_agent_id) })
  }
  if (!isWeb) {
    items.push({
      key: 'scope',
      label: t('serviceWizard.guide.listenScope'),
      value: draft.listen_host === '0.0.0.0' ? t('serviceWizard.guide.allInterfaces') : draft.listen_host
    })
    if (draft.listen_mode === 'proxy') {
      items.push({
        key: 'auth',
        label: t('serviceWizard.guide.auth'),
        value: t(draft.proxy_entry_auth.enabled ? 'serviceWizard.guide.password' : 'serviceWizard.guide.noAuth')
      })
    }
  }
  const previewCert = confirmedPlan.value?.plan?.certificate || props.preview?.plan?.certificate
  if (previewCert?.domain && (previewCert.action === 'reuse' || previewCert.action === 'issue')) {
    items.push({
      key: 'certificate',
      label: t('serviceWizard.workbench.confirmPreviewCert'),
      value: previewCert.action === 'reuse'
        ? t('serviceWizard.workbench.previewBar.certReuseHint', { domain: previewCert.domain })
        : t('serviceWizard.workbench.previewBar.certIssueHint', { domain: previewCert.domain })
    })
  } else if (isWeb) {
    items.push({
      key: 'certificate',
      label: t('serviceWizard.workbench.confirmPreviewCert'),
      value: t(draft.frontend_protocol === 'https://' ? 'serviceWizard.guide.autoHttps' : 'serviceWizard.guide.httpWarning')
    })
  }
  const previewListener = confirmedPlan.value?.plan?.listener || props.preview?.plan?.listener
  if (previewListener?.action) {
    const actionKey = `serviceWizard.confirmStep.listenerActions.${previewListener.action}`
    const actionText = t(actionKey)
    items.push({
      key: 'relay',
      label: t('serviceWizard.workbench.confirmPreviewRelay'),
      value: actionText === actionKey ? previewListener.name : `${actionText} (${previewListener.listen_port ? `:${previewListener.listen_port}` : previewListener.name})`
    })
  }
  const changedGroups = groups.value.filter((group) => group.count > 0)
  if (changedGroups.length) {
    items.push({
      key: 'advanced',
      label: t('serviceFields.editor.advancedTitle'),
      value: changedGroups.map((group) => `${group.title} (${group.count})`).join('、')
    })
  }
  return items
})

// ---- Focus / scroll helpers ----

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

function scrollToElement(el) {
  if (typeof el?.scrollIntoView === 'function') {
    el.scrollIntoView({ block: 'center', behavior: 'auto' })
  }
}

/** Mini-nav: open a group and bring it into view. */
async function openGroup(key) {
  extrasOpen.value = true
  if (!Object.prototype.hasOwnProperty.call(openSections, key)) return
  openSections[key] = true
  await nextTick()
  const el = rootRef.value?.querySelector(`[data-workbench-section="${key}"]`)
  if (el && typeof el.scrollIntoView === 'function') el.scrollIntoView({ block: 'start', behavior: 'auto' })
  el?.querySelector('.workbench-section__trigger')?.focus?.({ preventScroll: true })
}

/** Missing-field chips, errors and preview conflicts: open the group, then focus the field. */
async function jumpToField(field) {
  if (sectionForField(field) !== 'core' || /^backends\[[1-9]/.test(field)) extrasOpen.value = true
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
  const match = /^backends\[(\d+)\]\.(url|host|port)$/.exec(field || '')
  const selector = match
    ? '[data-testid="' + (match[2] === 'url' ? 'web' : 'port') + '-backend-' + match[2] + '-' + match[1] + '"] input'
    : FIELD_FOCUS_SELECTORS[field]
  const target = queryFocusSelector(sectionEl, selector)
    || sectionEl.querySelector('[aria-invalid="true"]')
    || sectionEl.querySelector('.base-field--invalid input, .base-field--invalid textarea, .base-field--invalid button')
    || sectionEl.querySelector('.workbench-section--error .workbench-section__trigger')
    || sectionEl.querySelector('input, textarea, select, button')
  scrollToElement(target || sectionEl)
  target?.focus?.({ preventScroll: true })
}

// ---- Actions ----

function resetDraft() {
  initDraft()
  emit('reset')
}

function emitConfirmedSave() {
  if (hasLocalValidationErrors.value || missing.value.length > 0) return
  const payload = prepareServiceEdit(baselineService.value, draft, diff.value)
  payload.version = baselineService.value?.version
  payload.planToken = confirmedPlan.value?.plan_token
  confirmModalOpen.value = false
  changesOpen.value = false
  emit('save', payload)
}

function emitCreate() {
  if (hasLocalValidationErrors.value || missing.value.length > 0) return
  confirmModalOpen.value = false
  emit('submit', {
    planToken: confirmedPlan.value?.plan_token,
    input: draftToServiceInput(draft, { includeCutover: false }),
    draft
  })
}

const chooseBackends = computed(() => latest.value && !rebaseDraft(baselineService.value, latest.value, draft))

function rebase(choice) {
  if (!latest.value) return
  const next = rebaseDraft(baselineService.value, latest.value, draft, choice)
  if (!next) return
  baselineService.value = latest.value
  baselineSnapshot.value = JSON.stringify(draftFromServiceView(latest.value))
  replaceDraft(next)
  confirmModalOpen.value = false
  emit('reset')
}

function acceptSaved(view) {
  if (!view?.version || view.id !== props.service?.id) return
  baselineService.value = view
  replaceDraft(draftFromServiceView(view))
  baselineSnapshot.value = takeSnapshot()
}

let checkSeq = 0
watch([confirmModalOpen, candidateInput, () => draft.cutover_mode], async ([open]) => {
  const seq = ++checkSeq
  checkError.value = ''
  checking.value = false
  conflictRows.value = null
  latest.value = null
  confirmedPlan.value = null
  if (!open) return
  const edit = props.mode === 'edit'
  const base = baselineService.value
  if (edit && !base?.version) return
  checking.value = true
  try {
    const change = edit ? prepareServiceEdit(base, draft, diff.value) : null
    const result = edit
      ? await previewService(change.patch || change.input, { id: base.id, version: base.version, action: change.isMetaOnly ? 'patch' : undefined })
      : props.preview?.valid ? props.preview : await props.confirmPreview?.(candidateInput.value)
    if (seq !== checkSeq) return
    if (result?.valid === false || (edit && !result?.plan_token)) {
      checkError.value = safeChangeText(result?.errors?.[0]?.message) || protectionError(null, en.value)
      return
    }
    confirmedPlan.value = result
  } catch (error) {
    if (seq !== checkSeq) return
    checkError.value = protectionError(error, en.value)
    if (edit && (error?.status === 409 || error?.conflict)) {
      try {
        const current = await fetchService(base.id)
        if (seq !== checkSeq || !current?.version || current.version === base.version) return
        latest.value = current
        conflictRows.value = buildHumanReadableChanges(computeServiceDiff(
          draftToServiceInput(draftFromServiceView(current)), candidateInput.value
        ), { t, agents: knownAgents.value })
      } catch { /* Keep the original draft if access was lost. */ }
    }
  } finally {
    if (seq === checkSeq) checking.value = false
  }
})

function handleConfirm() {
  if (checking.value || checkError.value) return
  if (props.mode === 'edit') emitConfirmedSave()
  else emitCreate()
}

function handlePrimarySubmit() {
  if (props.loading) return

  // Local field errors first: open and focus the group that holds them.
  if (hasLocalValidationErrors.value) {
    const firstField = expandErrorSections(localErrors.value)
    if (firstField) jumpToField(firstField)
    return
  }

  // Required fields still empty: focus the first one.
  if (missing.value.length > 0) {
    jumpToField(missing.value[0].field)
    return
  }

  if (props.mode === 'edit' && !diff.value.hasChanges) return
  // Every submit shows the concise summary first.
  confirmModalOpen.value = true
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
  confirmModalOpen,
  toggleChanges,
  getInput: () => draftToServiceInput(draft, { includeCutover: diff.value.hasNodeMove }),
  acceptSaved,
  resetDraft,
  submit: handlePrimarySubmit,
  confirm: handleConfirm,
  openGroup,
  jumpToField
})
</script>

<style scoped>
.svc-wb {
  --wb-surface: var(--color-bg-surface);
  display: grid;
  gap: var(--space-5);
  min-width: 0;
  overflow-anchor: none;
}

.svc-wb--create {
  container: publisher / inline-size;
  grid-template-columns: minmax(0, 1fr) auto;
  column-gap: 0;
}

.svc-wb--create > * {
  grid-column: 1 / -1;
}

@container publisher (min-width: 49rem) {
  .svc-wb--create > .svc-wb__core {
    grid-column: 1;
  }

  .svc-wb--create > .path-preview {
    grid-column: 2;
    width: 17rem;
    margin-inline-start: var(--space-5);
    align-self: start;
    position: sticky;
    top: var(--space-4);
  }
}

@container publisher (36rem <= width < 49rem) or (min-width: 56rem) {
  .svc-wb__core.svc-wb__core--pair {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .svc-wb__core--pair > * {
    grid-column: 1 / -1;
  }

  .svc-wb__core--pair > .svc-wb__name-row,
  .svc-wb__core--pair > .svc-wb__nodes {
    grid-column: auto;
    align-content: start;
    border-top: 1px solid var(--color-border-subtle);
    padding-top: var(--space-3);
  }
}

.svc-wb__field-note {
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  margin: 0;
  line-height: 1.5;
}

.svc-wb__extras,
.svc-wb__core {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.svc-wb__core-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  padding-bottom: var(--space-2-5);
  border-bottom: 1px solid var(--color-border-subtle);
}

.svc-wb__basic-pill {
  display: inline-flex;
  align-items: center;
  height: 1.375rem;
  padding: 0 var(--space-2-5);
  border-radius: var(--radius-full);
  background: var(--color-primary-50);
  border: 1px solid color-mix(in srgb, var(--color-primary) 28%, var(--color-border-subtle));
  color: var(--color-primary);
  font-size: 0.6875rem;
  font-weight: var(--font-semibold);
  letter-spacing: 0.01em;
}

.svc-wb__basic-sub {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.45;
}

.svc-wb__flow {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.svc-wb__flow-step {
  min-width: 0;
}

.svc-wb__flow--guided {
  gap: 0;
}

.svc-wb__flow--guided .svc-wb__flow-step {
  display: grid;
  grid-template-columns: 1.375rem minmax(0, 1fr);
  gap: var(--space-2-5);
  align-items: stretch;
}

.svc-wb__flow--guided .svc-wb__flow-step:first-child .svc-wb__step-body {
  padding-bottom: var(--space-4);
}

.svc-wb__step-rail {
  display: flex;
  flex-direction: column;
  align-items: center;
  padding-top: 0.125rem;
}

.svc-wb__step-num {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: 1.25rem;
  height: 1.25rem;
  border-radius: var(--radius-full);
  border: 1px solid color-mix(in srgb, var(--color-primary) 30%, var(--color-border-subtle));
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-size: 0.6875rem;
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
  line-height: 1;
}

.svc-wb--create .svc-wb__step-num {
  background: var(--color-primary);
  border-color: transparent;
  color: var(--color-text-inverse, white);
}

.svc-wb__step-line {
  width: 1px;
  flex: 1 1 auto;
  min-height: var(--space-3);
  margin-top: var(--space-1);
  background: var(--color-border-subtle);
}

.svc-wb__step-arrow {
  flex-shrink: 0;
  width: 0.75rem;
  height: 0.75rem;
  margin-bottom: var(--space-1);
  color: var(--color-text-muted);
}

.svc-wb__step-body {
  display: grid;
  gap: var(--space-2-5);
  min-width: 0;
}

.svc-wb__help,
.svc-wb__context {
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  line-height: 1.6;
  overflow-wrap: anywhere;
  margin: 0;
}

.svc-wb__help-summary {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  color: var(--color-primary);
  cursor: pointer;
  width: fit-content;
  list-style: none;
  user-select: none;
}

.svc-wb__help-summary::-webkit-details-marker {
  display: none;
}

.svc-wb__help-summary:hover {
  text-decoration: underline;
}

.svc-wb__help-chevron {
  flex-shrink: 0;
  width: 0.8rem;
  height: 0.8rem;
  transition: transform var(--duration-fast) var(--ease-default);
}

.svc-wb__help[open] .svc-wb__help-chevron {
  transform: rotate(90deg);
}

.svc-wb__help-body {
  margin-top: var(--space-2);
  padding: var(--space-2-5) var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
}

.svc-wb__help p {
  margin: 0 0 var(--space-2);
}

.svc-wb__help p:last-child {
  margin-bottom: 0;
}

.svc-wb__dns,
.svc-wb__context,
.svc-wb__more {
  display: flex;
  gap: var(--space-2);
  align-items: center;
  min-width: 0;
}

.svc-wb__context span,
.svc-wb__more > span {
  flex-shrink: 0;
}

.svc-wb__more {
  text-align: start;
  width: 100%;
  box-sizing: border-box;
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  padding: var(--space-3) var(--space-3-5);
  cursor: pointer;
  color: var(--color-text-primary);
  font: inherit;
  font-weight: var(--font-semibold);
  scroll-margin-bottom: 6rem;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.svc-wb__more:hover {
  border-color: var(--color-border-strong);
  background: var(--color-bg-hover);
}

.svc-wb__more[aria-expanded="true"] {
  border-color: color-mix(in srgb, var(--color-primary) 40%, var(--color-border-default));
  background: var(--color-primary-50);
  color: var(--color-primary);
}

.svc-wb__more-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.875rem;
  height: 1.875rem;
  border-radius: var(--radius-control);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
  color: var(--color-text-secondary);
  font-size: 1rem;
}

.svc-wb__more[aria-expanded="true"] .svc-wb__more-icon {
  border-color: color-mix(in srgb, var(--color-primary) 30%, var(--color-border-subtle));
  color: var(--color-primary);
}

.svc-wb__more-copy {
  flex: 1;
  min-width: 0;
}

.svc-wb__more-title-row {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  font-size: var(--text-sm);
}

.svc-wb__more-tag {
  display: inline-flex;
  align-items: center;
  height: 1.125rem;
  padding: 0 var(--space-1-5);
  border-radius: var(--radius-full);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
  color: var(--color-text-tertiary);
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
}

.svc-wb__more-changed {
  padding: 2px var(--space-2);
  border-radius: var(--radius-full);
  background: var(--color-bg-surface);
  border: 1px solid color-mix(in srgb, var(--color-primary) 26%, var(--color-border-subtle));
  font-variant-numeric: tabular-nums;
}

.svc-wb__more-chevron {
  width: 1rem;
  height: 1rem;
  color: var(--color-text-tertiary);
}

.svc-wb__more small {
  display: block;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-normal);
  margin-top: 2px;
}

.svc-wb__more:focus-visible,
.svc-wb__help-summary:focus-visible,
.svc-wb__missing-chip:focus-visible {
  outline: 2px solid var(--color-primary);
  outline-offset: 2px;
  border-radius: var(--radius-sm);
}

.svc-wb__section-heading {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.svc-wb__muted {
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

.svc-wb__kind-card::after {
  content: '';
  box-sizing: border-box;
  margin-inline-start: auto;
  flex: none;
  width: 0.875rem;
  height: 0.875rem;
  margin-top: 0.15rem;
  border-radius: 50%;
  border: 1px solid var(--color-border-strong);
}

.svc-wb__kind-card--active::after {
  border: 0.25rem solid var(--color-primary);
  background: var(--wb-surface);
}

.svc-wb__kind-card:hover {
  border-color: var(--color-border-strong);
  background: var(--color-bg-hover);
}

.svc-wb__kind-card--active,
.svc-wb__kind-card--active:hover {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--color-primary) 22%, transparent);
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
  color: var(--color-text-secondary);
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
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  padding: 0.25rem var(--space-2-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-full);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default), background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.svc-wb__preset-icon {
  flex-shrink: 0;
  width: 0.875rem;
  height: 0.875rem;
  opacity: 0.8;
}

.svc-wb__preset-chip:hover {
  border-color: var(--color-border-strong);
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

.svc-wb__preset-rec {
  display: inline-flex;
  align-items: center;
  height: 1.0625rem;
  padding: 0 0.375rem;
  border-radius: var(--radius-full);
  background: var(--color-primary);
  color: var(--color-on-primary);
  font-size: 0.625rem;
  font-weight: var(--font-semibold);
  line-height: 1;
}

.svc-wb__preset-banner {
  display: grid;
  gap: var(--space-2);
  padding: var(--space-3) var(--space-3-5);
  border: 1px solid color-mix(in srgb, var(--color-primary) 24%, var(--color-border-subtle));
  border-radius: var(--radius-lg);
  background: var(--color-primary-50);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.svc-wb__preset-banner--compact {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-2) var(--space-3);
}

.svc-wb__preset-banner-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.svc-wb__preset-banner-title {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  color: var(--color-primary);
  font-size: var(--text-xs);
}

.svc-wb__preset-banner-icon {
  flex-shrink: 0;
  width: 0.9375rem;
  height: 0.9375rem;
  color: var(--color-primary);
}

.svc-wb__preset-banner-summary {
  margin: 0;
  color: var(--color-text-secondary);
  line-height: 1.45;
}

.svc-wb__preset-pills {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}

.svc-wb__preset-pill {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  padding: 2px var(--space-2);
  border: 1px solid color-mix(in srgb, var(--color-primary) 22%, var(--color-border-subtle));
  border-radius: var(--radius-full);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
  line-height: 1.35;
}

.svc-wb__preset-pill > span {
  width: 0.6875rem;
  height: 0.6875rem;
  color: var(--color-primary);
}

/* Entry/service node: plain fields in the required block, no tinted box. */
.svc-wb__nodes {
  display: grid;
  gap: var(--space-3);
  padding-top: var(--space-3);
  border-top: 1px solid var(--color-border-subtle);
  min-width: 0;
}

.svc-wb__name-row {
  min-width: 0;
}

.svc-wb__name-preview {
  margin: var(--space-1) 0 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  line-height: 1.4;
}

.svc-wb__nodes-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(14rem, 100%), 1fr));
  gap: var(--space-3);
  min-width: 0;
}

.svc-wb__advanced {
  display: grid;
  gap: var(--space-3);
  min-width: 0;
}

.svc-wb__advanced-head {
  display: grid;
  gap: var(--space-2);
  padding: var(--space-2) 0;
  background: var(--wb-surface);
}

.svc-wb__advanced-title-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.svc-wb__collapse-all {
  padding: 2px var(--space-2);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-tertiary);
  font: inherit;
  font-size: var(--text-xs);
  cursor: pointer;
}

.svc-wb__collapse-all:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.svc-wb__collapse-all:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.svc-wb__advanced-count {
  color: var(--color-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.svc-wb__mini-nav {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2) var(--space-2-5);
  min-width: 0;
  /* room for the corner count badges on the first line */
  padding-top: 0.5rem;
}

/* The chip width depends only on its label: the count badge and the error dot
   sit on the chip corner, so toggling an option never re-wraps the nav and
   never shifts the content below it (no scroll jump). */
.svc-wb__nav-item {
  position: relative;
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-height: 1.75rem;
  padding: 0 var(--space-2-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-full);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  white-space: nowrap;
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default), background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.svc-wb__nav-item:hover {
  border-color: var(--color-border-strong);
  color: var(--color-text-primary);
}

.svc-wb__nav-item:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.svc-wb__nav-item--open {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.svc-wb__nav-item--changed {
  border-color: color-mix(in srgb, var(--color-primary) 40%, var(--color-border-default));
}

.svc-wb__nav-count {
  position: absolute;
  top: -0.5rem;
  right: -0.5625rem;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 1rem;
  height: 1rem;
  padding: 0 0.25rem;
  border-radius: var(--radius-full);
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-size: 0.625rem;
  font-weight: var(--font-semibold);
  line-height: 1;
  box-shadow: 0 0 0 2px var(--wb-surface);
  pointer-events: none;
}

.svc-wb__nav-error {
  position: absolute;
  top: -0.125rem;
  right: -0.125rem;
  width: 6px;
  height: 6px;
  border-radius: var(--radius-full);
  background: var(--color-danger-solid, var(--color-danger));
}

.svc-wb__nav-item--error {
  border-color: var(--color-danger-border, var(--color-danger));
  color: var(--color-danger-text);
}

.svc-wb__sections {
  display: grid;
  gap: var(--space-2);
  min-width: 0;
}

.svc-wb__divider {
  height: 1px;
  background: var(--color-border-subtle);
  margin: var(--space-3) 0;
}

.svc-wb__footer-wrap {
  position: static;
  display: grid;
  margin-top: var(--space-2);
  background: var(--wb-surface);
  border-top: 1px solid var(--color-border-subtle);
}

.svc-wb--in-drawer .svc-wb__footer-wrap {
  position: sticky;
  bottom: 0;
  z-index: 2;
  margin: var(--space-3) calc(-1 * var(--space-5)) 0;
  box-shadow: 0 -6px 16px -8px rgb(var(--shadow-color) / var(--shadow-alpha-md));
}

.svc-wb__changes-panel {
  max-height: 11rem;
  overflow-y: auto;
  padding: var(--space-2-5) var(--space-4);
  border-bottom: 1px solid var(--color-border-subtle);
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
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-3) var(--space-4);
  background: var(--wb-surface);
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
  margin-inline-start: auto;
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

.svc-wb__changes-toggle:focus-visible,
.svc-wb__missing-chip:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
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
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  padding: 2px var(--space-2);
  border: 1px solid var(--color-warning-border, var(--color-border-default));
  border-radius: var(--radius-full);
  background: var(--color-warning-50);
  color: var(--color-warning-text);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
}

.svc-wb__missing-chip::after {
  content: '→';
  opacity: 0.7;
}

.svc-wb__missing-chip:hover {
  border-color: var(--color-warning-text);
}

.svc-wb--in-drawer {
  --wb-surface: var(--color-bg-surface-raised);
  padding: var(--space-5) var(--space-5) 0;
  scroll-padding-bottom: 6.5rem;
}

.svc-wb--in-drawer .svc-wb__changes-panel {
  padding: var(--space-2-5) var(--space-5);
}

.svc-wb--in-drawer .svc-wb__footer {
  padding: var(--space-3-5, 0.875rem) var(--space-5);
}

@media (max-width: 640px) {
  .svc-wb__footer-status:empty {
    display: none;
  }

  .svc-wb__footer-actions {
    width: 100%;
    justify-content: flex-end;
  }

  .svc-wb__footer-actions :deep([data-testid="wizard-submit-btn"]) {
    flex: 1;
  }

  .svc-wb :deep(input),
  .svc-wb :deep(textarea),
  .svc-wb :deep(button) {
    scroll-margin-block: 5rem 9rem;
  }

  .svc-wb__kind-card {
    padding: var(--space-2-5);
    gap: var(--space-1-5);
  }

  .svc-wb__kind-card::after {
    display: none;
  }

  .svc-wb__kind-icon {
    width: 1rem;
    height: 1rem;
  }

  .svc-wb--in-drawer {
    padding: var(--space-4) var(--space-4) 0;
  }

  .svc-wb__mini-nav {
    gap: var(--space-2) var(--space-2-5);
  }

  .svc-wb__nav-item {
    padding: 0 var(--space-2);
  }

  .svc-wb__footer {
    padding: var(--space-2-5) var(--space-3);
  }

  .svc-wb--in-drawer .svc-wb__footer-wrap {
    margin: 0 calc(-1 * var(--space-4));
  }

  .svc-wb--in-drawer .svc-wb__changes-panel {
    padding: var(--space-2-5) var(--space-4);
  }

  .svc-wb--in-drawer .svc-wb__footer {
    padding: var(--space-3) var(--space-4) max(var(--space-3), env(safe-area-inset-bottom, 0px));
  }
}
</style>
