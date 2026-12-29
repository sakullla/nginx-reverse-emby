<template>
  <div
    ref="rootRef"
    class="svc-wb"
    :class="[`svc-wb--${mode}`, { 'svc-wb--in-drawer': inDrawer, 'svc-wb--page': !inDrawer }]"
    data-testid="service-workbench-form"
    :aria-busy="loading || undefined"
    @focusin="onFieldFocus"
    @pointerdown.capture="onPressStart"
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
      tabindex="-1"
      data-testid="workbench-submit-error"
    >
      {{ submitError }}
      <RouterLink v-if="submitError === t('serviceWizard.guide.timeout')" to="/services" target="_blank" rel="noopener noreferrer">
        {{ t('serviceWizard.guide.checkList') }}
      </RouterLink>
    </BaseCallout>

    <!-- Required block: kind, access address, backends, entry node. Optional
         fields join it only when they already hold a value (see placeFields). -->
    <section
      class="svc-wb__core"
      :class="{ 'svc-wb__core--pair': mode !== 'create' && !serviceNodeInCore && !isSingleNodeEnv }"
      :inert="loading"
      data-workbench-section="core"
      data-testid="workbench-core-section"
      :aria-label="t('serviceWizard.workbench.requiredAria')"
    >
      <div v-if="mode === 'create'" class="svc-wb__selector-tiers">
        <div class="svc-wb__tier" data-testid="workbench-kind-tier">
          <span class="svc-wb__tier-label">{{ t('serviceWizard.typeStep.kindAria') }}</span>
          <BaseSegmented
            class="svc-wb__kind"
            :model-value="draft.kind"
            :options="kindOptions"
            :aria-label="t('serviceWizard.typeStep.kindAria')"
            data-testid="workbench-kind-group"
            @update:model-value="selectKind"
          />
        </div>

        <div
          v-if="showTopPresets && draft.kind === 'web'"
          class="svc-wb__tier svc-wb__top-presets"
          data-testid="workbench-web-presets"
        >
          <div class="svc-wb__tier-head" data-testid="workbench-preset-tier">
            <span class="svc-wb__tier-label">{{ t('serviceWizard.workbench.quickPresetsTitle') }}</span>
            <span class="svc-wb__tier-hint">{{ t('serviceWizard.workbench.quickPresetsHint') }}</span>
          </div>
          <div class="svc-wb__preset-cards" role="group" :aria-label="t('serviceWizard.workbench.presetLabel')">
            <button
              v-for="tpl in webScenePresets"
              :key="tpl.id"
              type="button"
              class="svc-wb__preset-card"
              :data-preset-tone="webPresetTone(tpl.id)"
              :aria-pressed="selectedTemplate === tpl.id"
              :title="t(`serviceWizard.typeStep.templates.${tpl.id}.desc`)"
              :data-testid="`wizard-template-${tpl.id}`"
              @click="selectWebPreset(tpl.id)"
            >
              <span class="svc-wb__preset-icon-tray" aria-hidden="true">
                <span class="svc-wb__preset-icon" :class="webPresetIcon(tpl.id)"></span>
              </span>
              <span class="svc-wb__preset-copy">
                <span class="svc-wb__preset-title">{{ t(`serviceWizard.typeStep.templates.${tpl.id}.title`) }}</span>
                <span class="svc-wb__preset-desc">{{ t(`serviceWizard.typeStep.templates.${tpl.id}.desc`) }}</span>
              </span>
              <span v-if="selectedTemplate === tpl.id" class="svc-wb__preset-check" aria-hidden="true">
                <span class="i-ph-check-bold"></span>
              </span>
            </button>
          </div>
        </div>

        <div
          v-else-if="showTopPresets && draft.kind === 'port' && ((draft.listen_mode === 'tcp' && !draft.port_range_enabled) || portPreset === 'portProxy')"
          class="svc-wb__tier svc-wb__top-presets"
          data-testid="workbench-quick-ports"
        >
          <div class="svc-wb__tier-head" data-testid="workbench-preset-tier">
            <span class="svc-wb__tier-label">{{ t('serviceWizard.workbench.quickPresetsTitle') }}</span>
            <span class="svc-wb__tier-hint">{{ t('serviceWizard.workbench.quickPresetsHint') }}</span>
          </div>
          <div class="svc-wb__preset-cards svc-wb__preset-cards--ports" role="group" :aria-label="t('serviceWizard.workbench.quickPortsLabel')">
            <button
              v-for="preset in PORT_QUICK_PRESETS"
              :key="preset.id"
              type="button"
              class="svc-wb__preset-card"
              :data-preset-tone="portPresetTone(preset.id)"
              :aria-pressed="portPreset === preset.id"
              :title="t('serviceWizard.workbench.portPresetApplied', { name: t(preset.labelKey), entry: preset.listen_port, target: preset.backend_port })"
              :data-testid="`quick-port-${preset.id}`"
              @click="handlePortQuickPreset(preset.id)"
            >
              <span class="svc-wb__preset-icon-tray" aria-hidden="true">
                <span class="svc-wb__preset-icon" :class="portPresetIcon(preset.id)"></span>
              </span>
              <span class="svc-wb__preset-copy">
                <span class="svc-wb__preset-title">{{ t(preset.labelKey) }}</span>
                <span class="svc-wb__preset-desc svc-wb__preset-desc--mono">:{{ preset.listen_port }} → :{{ preset.backend_port }}</span>
              </span>
              <span v-if="portPreset === preset.id" class="svc-wb__preset-check" aria-hidden="true">
                <span class="i-ph-check-bold"></span>
              </span>
            </button>
            <button
              type="button"
              class="svc-wb__preset-card"
              data-preset-tone="proxy"
              :aria-pressed="portPreset === 'portProxy'"
              :title="t('serviceWizard.typeStep.templates.portProxy.desc')"
              data-testid="quick-port-portProxy"
              @click="handlePortProxyPreset"
            >
              <span class="svc-wb__preset-icon-tray" aria-hidden="true">
                <span class="svc-wb__preset-icon i-ph-shield-check"></span>
              </span>
              <span class="svc-wb__preset-copy">
                <span class="svc-wb__preset-title">{{ t('serviceWizard.workbench.quickPorts.proxy') }}</span>
                <span class="svc-wb__preset-desc">{{ t('serviceWizard.typeStep.templates.portProxy.desc') }}</span>
              </span>
              <span v-if="portPreset === 'portProxy'" class="svc-wb__preset-check" aria-hidden="true">
                <span class="i-ph-check-bold"></span>
              </span>
            </button>
          </div>
        </div>
      </div>

      <ServicePresetSummary
        v-if="linkedPresetLabel"
        :label="linkedPresetLabel"
        :effects="activePresetPills"
        @clear="clearLinkedPreset"
      />
      <ServicePresetSummary
        v-else-if="showTopPresets && activePresetPills.length"
        :label="t('serviceWizard.workbench.presetConfiguresTitle')"
        :effects="activePresetPills"
        @clear="resetActivePreset"
      />

      <!-- WEB -->
      <template v-if="draft.kind === 'web'">
        <ServiceWebEntryField
          :draft="draft"
          :errors="mergedErrors"
          :show-https-options="false"
          :simple="mode === 'create'"
          :placeholder="mode === 'create' ? domainExample : ''"
          :domain-suggestions="mode !== 'edit' ? domainSuggestions : []"
          :dns-target="mode !== 'edit' ? dnsTarget : ''"
          :default-subdomain="presetSubdomain"
        />

        <ServiceBackendsField
          :draft="draft"
          :errors="mergedErrors"
          :entry-agent-id="draft.entry_agent_id"
          :dial-node="dialNodeLabel"
          :allow-multiple="showExtras"
          :simple="mode === 'create'"
          :placeholder="mode === 'create' ? backendExample : ''"
          :show-address-hint="showAddressHint"
          :show-mode-switch="showExtras || draft.web_backend_mode === 'plugin_provider'"
          :show-load-balancing="false"
          :show-list="true"
        />
      </template>

      <!-- PORT -->
      <template v-else>
        <PortAccessModeCards
          v-if="accessModeInCore"
          :draft="draft"
          :error="mergedErrors['entry.listen_mode']"
        />

        <ServicePortEntryField
          :draft="draft"
          :errors="mergedErrors"
          :show-listen-mode="false"
          :show-range-toggle="false"
          :show-listen-host="false"
          :is-edit="mode === 'edit'"
          :port-hint="mode === 'create' && draft.listen_mode === 'tcp' && !draft.port_range_enabled
            ? t(draft.protocol === 'tcp' && portPreset === 'portGameTcp' ? 'serviceWizard.guide.gameHint' : 'serviceWizard.guide.portHint')
            : ''"
        />

        <p v-if="draft.listen_mode === 'proxy'" class="svc-wb__note" data-testid="wizard-proxy-no-backend">
          {{ t('serviceWizard.backendStep.proxyNoBackendBody') }}
        </p>
        <ServiceBackendsField
          v-else
          :draft="draft"
          :errors="mergedErrors"
          :dial-node="dialNodeLabel"
          :allow-multiple="showExtras"
          :simple="mode === 'create'"
          :show-address-hint="showAddressHint"
          :show-load-balancing="false"
          :show-list="true"
        />
      </template>

      <div v-if="mode !== 'create'" data-testid="workbench-name-row">
        <ServiceField
          v-slot="{ id, describedBy }"
          :label="t('serviceWizard.entryStep.nameLabel')"
          :description="t('serviceWizard.entryStep.nameDesc')"
          :error="mergedErrors.name"
          optional
        >
          <BaseInput
            :id="id"
            v-model="draft.name"
            :aria-describedby="describedBy"
            :placeholder="namePlaceholder"
            :data-testid="nameTestId"
          />
        </ServiceField>
      </div>

      <!-- Entry node (preselected and hidden in single-node setups) -->
      <div v-if="!isSingleNodeEnv" class="svc-wb__nodes" data-testid="workbench-nodes-block">
        <div class="svc-wb__nodes-grid">
          <ServiceField
            v-slot="{ describedBy }"
            :label="t('serviceWizard.backendStep.entryNodeLabel')"
            :description="t('serviceWizard.backendStep.entryNodeDesc')"
            :error="mergedErrors.entry_agent_id"
            required
          >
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
          </ServiceField>
          <ServiceField
            v-if="serviceNodeInCore"
            v-slot="{ describedBy }"
            :label="t('serviceWizard.backendStep.serviceNodeLabel')"
            :description="t('serviceWizard.backendStep.serviceNodeDesc')"
            :error="mergedErrors.service_agent_id"
            optional
          >
            <NodePicker
              v-model="draft.service_agent_id"
              kind="service_backend_node"
              :placeholder="t('serviceFields.editor.serviceNodeSameAsEntry')"
              :aria-label="t('serviceWizard.backendStep.serviceNodeLabel')"
              :aria-describedby="describedBy"
              :invalid="Boolean(mergedErrors.service_agent_id)"
              :data-testid="serviceAgentTestId"
            />
          </ServiceField>
        </div>
      </div>
      <BaseCallout
        v-if="selectedEntryAgentWarning"
        tone="warning"
        compact
        data-testid="workbench-node-warning"
      >
        {{ selectedEntryAgentWarning }}
      </BaseCallout>
    </section>

    <div
      class="svc-wb__path-summary"
      :aria-label="t('serviceWizard.workbench.pathSummary.label')"
      data-testid="workbench-path-summary"
    >
      <span class="svc-wb__path-label">
        <span class="svc-wb__path-icon i-ph-flow-arrow" aria-hidden="true" />
        <span>{{ t('serviceWizard.workbench.pathSummary.title') }}</span>
      </span>
      <ol class="svc-wb__path-steps">
        <li
          v-for="(step, idx) in livePathSteps"
          :key="step.key"
          class="svc-wb__path-step"
          :data-path-step="step.key"
        >
          <span v-if="idx > 0" class="svc-wb__path-arrow" aria-hidden="true">
            <span class="i-ph-arrow-right"></span>
          </span>
          <span
            class="svc-wb__path-token"
            :class="{
              'svc-wb__path-token--mono': step.mono,
              'svc-wb__path-token--placeholder': step.placeholder,
              'svc-wb__path-token--tag': step.tag
            }"
            :data-step-tone="step.tone || 'neutral'"
            :title="step.text"
          >
            <span v-if="step.icon" class="svc-wb__path-step-icon" :class="step.icon" aria-hidden="true"></span>
            <span class="svc-wb__path-token-text">{{ step.text }}</span>
          </span>
        </li>
      </ol>
    </div>

    <div class="svc-wb__advanced-head">
      <button
        v-if="mode === 'create'"
        ref="extrasTrigger"
        type="button"
        class="svc-wb__more"
        :disabled="loading"
        :title="t(draft.kind === 'web' ? 'serviceWizard.guide.webOptions' : 'serviceWizard.guide.portOptions')"
        :aria-expanded="showExtras"
        :aria-controls="extraId"
        data-testid="workbench-advanced-toggle"
        @click="extrasOpen = !extrasOpen"
      >
        <span :id="advancedHeadingId" class="svc-wb__more-copy">{{ t('serviceWizard.guide.options') }}</span>
        <span v-if="!showExtras && hasAdvancedErrors" class="svc-wb__advanced-error">{{ t('workbench.hasErrors') }}</span>
        <span v-else-if="!showExtras && totalCustomized" class="svc-wb__advanced-count">{{ configuredLabel(totalCustomized) }}</span>
        <span class="svc-wb__more-chevron" :class="showExtras ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true" />
      </button>
      <h3 v-else :id="advancedHeadingId" class="svc-wb__section-heading">
        {{ t('serviceFields.editor.advancedTitle') }}
      </h3>
      <button
        v-if="showExtras && openGroupCount >= 2"
        type="button"
        class="svc-wb__collapse-all"
        :disabled="loading"
        data-testid="workbench-collapse-all"
        @click="collapseAllGroups"
      >
        {{ t('serviceWizard.workbench.collapseAll') }}
      </button>
    </div>

    <div v-show="showExtras" :id="extraId" class="svc-wb__extras" :inert="loading">
      <div
        v-if="mode === 'create' || showCrossNodeSwitch"
        class="svc-wb__basics"
        data-workbench-section="basics"
        data-testid="workbench-basics"
      >
        <template v-if="mode === 'create'">
          <div v-if="!showTopPresets && draft.kind === 'web'" class="svc-wb__presets svc-wb__presets--web" data-testid="workbench-web-presets">
            <span :id="presetLabelId" class="svc-wb__presets-label">{{ t('serviceWizard.workbench.presetLabel') }}</span>
            <div class="svc-wb__preset-chips" role="group" :aria-labelledby="presetLabelId">
              <button
                v-for="tpl in webScenePresets"
                :key="tpl.id"
                type="button"
                class="svc-wb__preset-chip"
                :aria-pressed="selectedTemplate === tpl.id"
                :title="t(`serviceWizard.typeStep.templates.${tpl.id}.desc`)"
                :data-testid="`wizard-template-${tpl.id}`"
                @click="selectWebPreset(tpl.id)"
              >
                {{ t(`serviceWizard.typeStep.templates.${tpl.id}.title`) }}
              </button>
            </div>
            <ServicePresetSummary
              v-if="activePresetPills.length && !linkedPresetLabel"
              :label="t('serviceWizard.workbench.presetConfiguresTitle')"
              :effects="activePresetPills"
              @clear="resetActivePreset"
            />
          </div>
          <template v-else-if="draft.kind === 'port'">
            <div v-if="!accessModeInCore" ref="accessModeRef">
              <PortAccessModeCards inline :draft="draft" :error="mergedErrors['entry.listen_mode']" />
            </div>
            <div
              v-if="!showTopPresets && draft.listen_mode === 'tcp' && !draft.port_range_enabled"
              class="svc-wb__presets"
              data-testid="workbench-quick-ports"
            >
              <span :id="presetLabelId" class="svc-wb__presets-label">{{ t('serviceWizard.workbench.quickPortsLabel') }}</span>
              <div class="svc-wb__preset-chips" role="group" :aria-labelledby="presetLabelId">
                <button
                  v-for="preset in PORT_QUICK_PRESETS"
                  :key="preset.id"
                  type="button"
                  class="svc-wb__preset-chip"
                  :aria-pressed="portPreset === preset.id"
                  :title="t('serviceWizard.workbench.portPresetApplied', { name: t(preset.labelKey), entry: preset.listen_port, target: preset.backend_port })"
                  :data-testid="`quick-port-${preset.id}`"
                  @click="handlePortQuickPreset(preset.id)"
                >
                  {{ t(preset.labelKey) }}
                </button>
              </div>
            </div>
          </template>

          <ServiceField
            v-slot="{ id, describedBy }"
            :label="t('serviceWizard.entryStep.nameLabel')"
            :description="t('serviceWizard.entryStep.nameDesc')"
            :error="mergedErrors.name"
            optional
          >
            <BaseInput
              :id="id"
              v-model="draft.name"
              :aria-describedby="describedBy"
              :placeholder="namePlaceholder"
              :data-testid="nameTestId"
            />
          </ServiceField>
        </template>

        <template v-if="showCrossNodeSwitch">
          <ServiceSwitch
            :model-value="crossNodeEnabled"
            :label="t('serviceWizard.workbench.crossNodeToggle')"
            :description="t('serviceWizard.workbench.crossNodeHint')"
            data-testid="workbench-cross-node-switch"
            @update:model-value="handleCrossNodeToggle"
          />
          <ServiceField
            v-if="crossNodeEnabled"
            v-slot="{ describedBy }"
            :label="t('serviceWizard.backendStep.serviceNodeLabel')"
            :description="t('serviceWizard.backendStep.serviceNodeDesc')"
            :error="mergedErrors.service_agent_id"
            optional
          >
            <NodePicker
              v-model="draft.service_agent_id"
              kind="service_backend_node"
              :placeholder="t('serviceFields.editor.serviceNodeSameAsEntry')"
              :aria-label="t('serviceWizard.backendStep.serviceNodeLabel')"
              :aria-describedby="describedBy"
              :invalid="Boolean(mergedErrors.service_agent_id)"
              :data-testid="serviceAgentTestId"
            />
          </ServiceField>
        </template>
      </div>
      <ServiceHealthPolicy
        :draft="draft"
        :error="policyProblem?.message"
        :error-field="policyProblem?.field"
      />
      <section :aria-labelledby="advancedHeadingId" data-testid="workbench-advanced-sections">
        <div class="svc-wb__sections">
          <WorkbenchSection
            v-for="group in groups"
            :key="group.key"
            :section-id="group.sectionId"
            :data-test="`workbench-section-${group.sectionId}`"
            :data-workbench-section="group.key"
            :model-value="Boolean(openSections[group.key])"
            :title="group.title"
            flat
            :summary="openSections[group.key] ? '' : group.summary"
            :configured="group.count > 0"
            :configured-text="configuredLabel(group.count)"
            :has-error="group.hasError"
            :default-open="false"
            :keep-mounted="false"
            @update:model-value="(val) => { openSections[group.key] = val }"
          >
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
                  :show-http3="true"
                />
                <p v-else class="svc-wb__muted" data-testid="workbench-http3-needs-https">
                  {{ t('serviceFields.editor.http3NeedsHttps') }}
                </p>
              </template>
              <template v-else>
                <ServiceField
                  v-slot="{ id, describedBy }"
                  :label="t('serviceFields.portEntry.listenHostLabel')"
                  :description="t('serviceFields.portEntry.listenHostDesc')"
                  :error="mergedErrors['entry.listen_host']"
                >
                  <BaseInput
                    :id="id"
                    v-model="draft.listen_host"
                    :aria-describedby="describedBy"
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

    <!-- On-demand preflight: backend reachability, DNS check & OS-aware firewall reminder -->
    <ServicePreflightPanel
      :inert="loading"
      :draft="draft"
      :input="candidateInput"
      :entry-agent="entryMachine"
      @locate="jumpToField"
    />

    <!-- Sticky footer wrapper: keeps expandable diff tray visible above actions regardless of scroll position -->
    <div
      v-if="!hideFooter"
      ref="footerRef"
      class="svc-wb__footer-wrap"
      :class="{
        'svc-wb__footer-wrap--clean': mode === 'edit' && !diff.hasChanges && !hasLocalValidationErrors && !missing.length,
        'svc-wb__footer-wrap--dirty': mode === 'edit' && diff.hasChanges
      }"
      data-testid="workbench-footer-wrap"
    >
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
        <button
          v-else-if="hasLocalValidationErrors"
          type="button"
          class="svc-wb__status svc-wb__status--error"
          :data-testid="mode === 'edit' ? 'editor-footer-status' : 'workbench-local-error-status'"
          @click="handlePrimarySubmit"
        >
          <span class="i-ph-warning-circle" aria-hidden="true" />
          {{ t('serviceFields.editor.validationBlocked') }}
        </button>
        <template v-else-if="mode === 'edit'">
          <div v-if="diff.hasChanges" class="svc-wb__dirty-summary" data-testid="editor-footer-status">
            <span class="svc-wb__status svc-wb__status--dirty">
              <span class="svc-wb__dirty-dot" aria-hidden="true" />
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
        <!-- Background check of the draft (never blocks); messages for the
             required fields show at the field, with a shortcut here. -->
        <div v-else class="svc-wb__check">
          <span v-if="previewLoading" class="svc-wb__status" role="status" data-testid="preview-bar-loading">
            {{ t('serviceWizard.workbench.previewBar.checkingHint') }}
          </span>
          <span v-else-if="previewFailed" class="svc-wb__status svc-wb__status--warning" role="status" data-testid="preview-bar-unavailable">
            {{ t('serviceWizard.workbench.previewBar.unavailable') }}
          </span>
          <!-- While a check runs, the last result keeps its space but is hidden. -->
          <div
            v-if="shownCheck && (preview || previewLoading)"
            class="svc-wb__check-result"
            :class="{ 'svc-wb__check-result--stale': previewLoading }"
          >
            <div v-if="checkIssues.length" class="svc-wb__missing" role="status">
              <span class="svc-wb__missing-label">{{ t('serviceWizard.composer.fixTitle') }}:</span>
              <component
                :is="issue.field ? 'button' : 'span'"
                v-for="(issue, index) in checkIssues"
                :key="index"
                :type="issue.field ? 'button' : undefined"
                class="svc-wb__missing-chip svc-wb__missing-chip--danger"
                data-testid="preview-bar-conflict"
                @click="issue.field && jumpToField(issue.field)"
              >
                {{ issue.label || issue.message }}
              </component>
            </div>
            <template v-else-if="shownCheck.valid">
              <span
                v-for="(warning, index) in checkWarnings"
                :key="index"
                class="svc-wb__status svc-wb__status--warning"
                role="status"
                data-testid="preview-bar-warning"
              >{{ warning }}</span>
              <span v-if="certHint || !checkWarnings.length" class="svc-wb__status svc-wb__status--ready" role="status">
                <span class="i-ph-check-circle" aria-hidden="true" />
                <span v-if="certHint" data-testid="preview-bar-cert">{{ certHint }}</span>
                <template v-else>{{ t('serviceWizard.workbench.checked') }}</template>
              </span>
            </template>
          </div>
        </div>
      </div>

      <div class="svc-wb__footer-actions">
        <template v-if="mode !== 'edit'">
          <BaseButton
            variant="ghost"
            :disabled="loading"
            data-testid="wizard-cancel-btn"
            @click="$emit('cancel')"
          >
            {{ t('serviceWizard.actions.cancel') }}
          </BaseButton>
          <BaseButton
            variant="primary"
            :loading="loading"
            :disabled="missing.length > 0 || loading"
            aria-keyshortcuts="Control+S Meta+S Control+Enter Meta+Enter"
            :title="t('serviceWizard.workbench.publishShortcutHint')"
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
            aria-keyshortcuts="Control+S Meta+S"
            :title="t('serviceWizard.workbench.saveShortcutHint')"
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
      :check-field="checkField"
      @retry="retryCheck++"
      @fix-field="fixCheckedField"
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
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, shallowRef, useId, watch } from 'vue'
import { BaseButton, BaseCallout, BaseInput, BaseSegmented, WorkbenchSection } from '../../base'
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
  draftToServiceInput,
  isLocalAddress
} from '../fields'
import { previewService, fetchService } from '../../../api'
import { rebaseDraft, prepareServiceEdit, protectionError } from '../editor/serviceChanges'
import { safeChangeText } from '../editor/serviceDiff'
import { healthPolicyIssue } from '../fields/serviceHealthPolicy'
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
import { getViewportBounds } from '../../../composables/useOverlayViewport'
import ServicePresetSummary from './ServicePresetSummary.vue'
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

const PRESET_PILL_KEYS = Object.freeze({
  webEmby: ['autoHttps', 'redirect301', 'rillightAccel', 'websocketRange', 'redirectRewrite'],
  webNas: ['autoHttps', 'redirect301', 'websocketPanel', 'tagNas'],
  webSite: ['autoHttps', 'redirect301', 'standardProxy', 'tagWeb']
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
  previewFailed: { type: Boolean, default: false },
  hideFooter: { type: Boolean, default: false },
  inDrawer: { type: Boolean, default: false }
})

const emit = defineEmits(['submit', 'save', 'reset', 'cancel', 'draft-change'])

const { t, isEnglish: en } = useI18n()
const baselineService = ref(null)
const confirmedPlan = ref(null)
const checkError = ref('')
const checkField = ref('')
const retryCheck = ref(0)
const checking = ref(false)
const conflictRows = ref(null)
const latest = ref(null)
const rootRef = ref(null)
const footerRef = ref(null)
const advancedHeadingId = `svc-wb-adv-${useId()}`

const draft = reactive(createEmptyDraft(props.initialKind === 'port' ? 'port' : 'web'))
const selectedTemplate = ref('')
const presetLabelId = useId()
// Preset the form was opened with (starter link): shown in the required block.
const linkedPreset = ref('')
const portPreset = ref('')
let retainedPreset = null
let portBefore = null
let webTag = ''
let portTag = ''
const extrasOpen = ref(false)
const extrasTrigger = ref(null)
const extraId = useId()
const showExtras = computed(() => props.mode !== 'create' || extrasOpen.value)
const showTopPresets = computed(() => props.mode === 'create' && !String(props.initialTemplate || '').trim())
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
const accessModeInCore = ref(true)
const serviceNodeInCore = ref(false)
const accessModeRef = ref(null)
const confirmModalOpen = ref(false)
const changesOpen = ref(false)
const baselineSnapshot = ref('')
const entryDefaultApplied = ref(false)

const webScenePresets = getWebScenePresets()

function webPresetIcon(id) {
  return {
    webEmby: 'i-ph-film-strip',
    webNas: 'i-ph-hard-drives',
    webSite: 'i-ph-globe-simple'
  }[id] || 'i-ph-sparkle'
}

function webPresetTone(id) {
  return {
    webEmby: 'udp',
    webNas: 'http',
    webSite: 'https'
  }[id] || 'primary'
}

function portPresetIcon(id) {
  return {
    portSsh: 'i-ph-terminal-window',
    portGameTcp: 'i-ph-game-controller',
    portDatabase: 'i-ph-database'
  }[id] || 'i-ph-plugs-connected'
}

function portPresetTone(id) {
  return {
    portSsh: 'tcp',
    portGameTcp: 'https',
    portDatabase: 'quic'
  }[id] || 'tcp'
}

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
  if (props.mode !== 'edit' && autoNamePreview.value) {
    return t('serviceWizard.entryStep.nameAutoPlaceholder', { name: autoNamePreview.value })
  }
  if (props.mode === 'create' && draft.kind === 'web') return t('serviceWizard.entryStep.nameAuto')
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

// Rarely used fields sit in the advanced settings unless they are already in
// use. Decided when a draft is loaded, not while editing, so that a control
// never moves away from the pointer.
function placeFields() {
  crossNodeEnabled.value = Boolean(draft.service_agent_id && draft.service_agent_id !== draft.entry_agent_id)
  serviceNodeInCore.value = crossNodeEnabled.value
  accessModeInCore.value = props.mode !== 'create' ||
    (draft.kind === 'port' && (draft.listen_mode !== 'tcp' || draft.port_range_enabled))
}

function initDraft() {
  baselineService.value = props.service ? JSON.parse(JSON.stringify(props.service)) : null
  selectedTemplate.value = ''
  linkedPreset.value = ''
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
        linkedPreset.value = props.initialTemplate
      }
      if (webScenePresets.some((item) => item.id === props.initialTemplate)) {
        retainedPreset = beforePreset
        selectedTemplate.value = props.initialTemplate
        linkedPreset.value = props.initialTemplate
      }
    }
  }

  placeFields()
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
    holdIssues([])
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

// Scrolling during a press would move the control away from the pointer, and
// FieldHint only opens once the press has settled. Reveal the field after both.
const PRESS_GRACE_MS = 350
let pressing = false
let revealAfterPress = false
let pressTimer = null
let pressed = null

function onFieldFocus() {
  if (pressing) revealAfterPress = true
  else revealFocusedField()
}

function onPressStart() {
  clearTimeout(pressTimer)
  pressed = null
  if (pressing) return
  pressing = true
  document.addEventListener('pointerup', onPressRelease, true)
  document.addEventListener('pointercancel', onPressEnd, true)
  document.addEventListener('click', onPressClick, true)
}

function onPressRelease() {
  // On touch, focus moves after pointerup; no click follows a release elsewhere.
  settlePress(PRESS_GRACE_MS)
}

function onPressEnd() {
  settlePress(0)
}

// Runs before the handlers of the click, so `top` is where the user pressed.
function onPressClick({ target }) {
  if (rootRef.value?.contains(target) && !footerRef.value?.contains(target)) {
    pressed = {
      target,
      top: target.getBoundingClientRect().top,
      scrollTop: scrollerOf(target)?.scrollTop
    }
  }
  onPressEnd()
}

// The explanation of the field left by this press has closed by now. Scroll by
// its height so that the next control stays under the pointer. At the top there
// is nothing to scroll back, and the control moves up once.
function keepPressedInPlace() {
  const { target, top, scrollTop } = pressed
  const container = scrollerOf(target)
  if (!container || !target.getClientRects().length) return
  // Scrolled since, other than by the content getting shorter: leave it there.
  const atEnd = container.scrollHeight - container.clientHeight - container.scrollTop < 2
  if (container.scrollTop !== scrollTop && !atEnd) return
  container.scrollTop += target.getBoundingClientRect().top - top
}

function scrollerOf(el) {
  return el?.closest('.drawer__body, .content')
}

// Keep a control where it is while the next render changes what is above it.
async function keepInPlace(el) {
  const container = scrollerOf(el)
  if (!container) return
  const top = el.getBoundingClientRect().top
  await nextTick()
  if (el.isConnected) container.scrollTop += el.getBoundingClientRect().top - top
  if (pressed) pressed.scrollTop = container.scrollTop
}

function settlePress(delay) {
  clearTimeout(pressTimer)
  pressTimer = setTimeout(() => {
    const reveal = revealAfterPress
    if (pressed) keepPressedInPlace()
    stopPress()
    if (reveal) revealFocusedField()
  }, delay)
}

function stopPress() {
  clearTimeout(pressTimer)
  pressing = false
  revealAfterPress = false
  pressed = null
  document.removeEventListener('pointerup', onPressRelease, true)
  document.removeEventListener('pointercancel', onPressEnd, true)
  document.removeEventListener('click', onPressClick, true)
}

// Native focus scrolling doesn't reserve space for sticky actions or the phone keyboard.
async function revealFocusedField() {
  await nextTick()
  const field = document.activeElement
  if (!rootRef.value?.contains(field) || footerRef.value?.contains(field)) return
  if (!field.matches('input, textarea, select, :focus-visible')) return
  const container = scrollerOf(rootRef.value)
  if (!container) return
  const viewport = getViewportBounds()
  const footerTop = footerRef.value?.getBoundingClientRect().top ?? viewport.bottom
  const limit = Math.min(footerTop, viewport.bottom, container.getBoundingClientRect().bottom)
  // Include the hint or error under the control, unless the field is a long list.
  const box = field.closest('.base-field')?.getBoundingClientRect()
  const bottom = box?.height < 200 ? box.bottom : field.getBoundingClientRect().bottom
  if (bottom > limit - 8) container.scrollTop += bottom - limit + 16
}

function onFormKeydown(event) {
  if (event.defaultPrevented || event.isComposing || event.keyCode === 229 || event.repeat || event.altKey) return
  if (props.hideFooter || confirmModalOpen.value || !(event.metaKey || event.ctrlKey)) return
  const key = String(event.key || '').toLowerCase()
  const isSave = key === 's' && !event.shiftKey
  const isEnter = event.key === 'Enter'
  if (props.mode === 'edit' ? !isSave : !(isSave || isEnter)) return
  const root = rootRef.value
  if (!root) return
  const target = event.target === window || event.target === document ? document.activeElement : event.target
  const inModal = root.closest('[aria-modal="true"]')
  if (
    target !== document.body &&
    target !== document.documentElement &&
    target !== inModal &&
    !root.contains(target)
  ) return
  if (document.querySelector('[aria-modal="true"]') && !inModal) return
  event.preventDefault()
  handlePrimarySubmit()
}

onMounted(() => {
  if (props.mode === 'clone') {
    const targetField = draft.kind === 'web' ? 'entry.frontend_url' : 'entry.listen_port'
    nextTick(() => jumpToField(targetField))
  }
  if (typeof window !== 'undefined') window.addEventListener('keydown', onFormKeydown)
  window.visualViewport?.addEventListener('resize', revealFocusedField)
})

onBeforeUnmount(() => {
  stopPress()
  if (typeof window !== 'undefined') window.removeEventListener('keydown', onFormKeydown)
  window.visualViewport?.removeEventListener('resize', revealFocusedField)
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
      const authority = token.replace(/^https?:\/\//i, '').replace(/\/.*$/, '')
      const cleaned = authority.replace(/^([^:]+|\[[^\]]+\]):\d+$/, '$1')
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
    const isWildcard = raw.startsWith('*.')
    const base = isWildcard ? raw.slice(2) : raw
    if (!base || !base.includes('.') || base.includes('*') || isIpLiteral(base) || isLocalAddress(base) || base === '0.0.0.0') {
      continue
    }
    items.push({
      raw,
      label: raw,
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

// The last check still names the right node as long as the route is the same.
const routeKey = computed(() => JSON.stringify([draft.entry_agent_id, draft.service_agent_id, candidateInput.value.routing]))
const checkedDial = shallowRef({})
const dialNodeLabel = computed(() => props.mode === 'create'
  ? agentLabel((checkedDial.value.route === routeKey.value && checkedDial.value.id) || draft.service_agent_id || draft.entry_agent_id)
  : '')

const isSingleNodeEnv = computed(() => {
  if (props.mode === 'create' && (missingMachine.value || selectedEntryAgentWarning.value || (nodesReady.value && !draft.entry_agent_id))) return false
  if (agentsProvided.value) return shouldHideRoutingOnFirstScreen(props.agents, draft)
  if (!fleet.loaded.value) return shouldHideRoutingOnFirstScreen([], draft)
  return shouldHideRoutingOnFirstScreen(fleet.onlineAgents.value, draft)
})

const showCrossNodeSwitch = computed(() => !isSingleNodeEnv.value && !serviceNodeInCore.value)

// A saved address needs no reminder; a changed one does.
const showAddressHint = computed(() => props.mode !== 'edit' || diff.value.changes.some(({ key }) => key === 'backends'))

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

const kindOptions = computed(() => ['web', 'port'].map((kind) => ({
  value: kind,
  label: t(`serviceWizard.typeStep.${kind}Title`),
  testId: `wizard-kind-${kind}`
})))

// Another access mode adds or removes fields above the cards; keep the cards
// where they are on screen.
watch(() => [draft.listen_mode, draft.port_range_enabled], () => {
  if (portPreset.value === 'portProxy' && draft.listen_mode !== 'proxy') {
    portPreset.value = ''
    portBefore = null
  }
  keepInPlace(accessModeRef.value)
})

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

const activePresetPills = computed(() => {
  if (draft.kind !== 'web') return []
  const keys = PRESET_PILL_KEYS[selectedTemplate.value] || []
  return keys.map((key) => t(`serviceWizard.workbench.presetPills.${key}`))
})

const linkedPresetLabel = computed(() => {
  if (!linkedPreset.value) return ''
  const name = draft.kind === 'web'
    ? selectedTemplate.value && t(`serviceWizard.typeStep.templates.${selectedTemplate.value}.title`)
    : portPreset.value && t(PORT_QUICK_PRESETS.find((item) => item.id === portPreset.value).labelKey)
  return name ? t('serviceWizard.workbench.presetActive', { name }) : ''
})

function clearLinkedPreset() {
  if (draft.kind === 'web') resetActivePreset()
  else clearPortPreset()
  linkedPreset.value = ''
}

function clearPortPreset() {
  if (portPreset.value === 'portProxy') {
    revertWizardTemplate(draft, 'portProxy', portBefore)
    portPreset.value = ''
    portBefore = null
    return
  }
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

function handlePortProxyPreset() {
  const resetOnly = portPreset.value === 'portProxy'
  if (portPreset.value) clearPortPreset()
  if (resetOnly) return
  const before = JSON.parse(takeSnapshot())
  if (applyWizardTemplate(draft, 'portProxy')) {
    portPreset.value = 'portProxy'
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
const localPolicyIssue = computed(() => healthPolicyIssue(draft, t))
const policyProblem = computed(() => {
  const issue = fieldIssues.value.find(({ field }) => isPolicyField(field))
  if (!issue) return localPolicyIssue.value
  return { field: issue.field.split('health_check.')[1] || '', message: issue.message }
})

const localErrors = computed(() => {
  const errors = { ...validation.value.errors }
  if (missingMachine.value) errors.entry_agent_id = t('serviceWizard.guide.unknownMachine')
  if (localPolicyIssue.value) errors['options.health_check'] = localPolicyIssue.value.message
  return errors
})
const missing = computed(() => validation.value.missing)
const hasLocalValidationErrors = computed(() => Object.keys(localErrors.value).length > 0)

// ---- Background check (/services/preview): field messages and the footer line ----

// Every edit clears `preview` until the next check is back.
const shownCheck = shallowRef(null)

const checkIssues = computed(() => {
  if (shownCheck.value?.valid !== false) return []
  return (shownCheck.value.errors || []).map((error) => ({
    field: error.field || '',
    message: safeChangeText(error.message),
    label: requiredFieldLabel(error.field)
  }))
})

// Field messages from the last check or rejected submit. They never block
// submitting. Each stays until its field changes or a newer answer arrives:
// clearing them on every edit would move the whole form up and down.
const heldIssues = shallowRef([])
const fieldIssues = computed(() => heldIssues.value.filter(({ field, value }) => value === fieldValue(field)))

function holdIssues(issues) {
  heldIssues.value = issues
    .filter(({ field, message }) => field && message)
    .map(({ field, message }) => ({ field, message, value: fieldValue(field) }))
}

// Submitted value of a field path; a path without a value uses its parent.
function fieldValue(field) {
  let value = candidateInput.value
  for (const key of field.match(/[^.[\]]+/g) || []) {
    if (value?.[key] === undefined) break
    value = value[key]
  }
  return JSON.stringify(value)
}

watch(() => props.preview, (result) => {
  if (!result) return
  shownCheck.value = result
  holdIssues(checkIssues.value)
  const id = result.plan?.path?.dial_agent_id
  if (id) checkedDial.value = { id, route: routeKey.value }
}, { immediate: true })

// A message that comes or goes above the control in use must not move it.
watch(() => fieldIssues.value.map(({ field, message }) => field + message).join(), () => {
  const el = document.activeElement
  if (!rootRef.value?.contains(el) || footerRef.value?.contains(el)) return
  const { top, bottom } = el.getBoundingClientRect()
  if (bottom > 0 && top < window.innerHeight) keepInPlace(el)
})

const checkWarnings = computed(() => (shownCheck.value?.plan?.warnings || [])
  .map((warning) => (typeof warning === 'string' ? warning : warning?.message))
  .filter(Boolean)
  .slice(0, 2))

const certHint = computed(() => {
  const { domain, action } = shownCheck.value?.plan?.certificate || {}
  if (!domain || !['reuse', 'issue'].includes(action)) return ''
  return t(`serviceWizard.workbench.previewBar.${action === 'reuse' ? 'certReuseHint' : 'certIssueHint'}`, { domain })
})

// Name of a field whose message is visible in the required block. For any
// other field the footer shows the message itself.
function requiredFieldLabel(field) {
  const key = String(field || '')
  if (sectionForField(key) !== 'core') return ''
  if (/^backends(\[\d+\]\.(url|host|port))?$/.test(key)) {
    return t(`serviceWizard.composer.missing.${draft.kind === 'web' ? 'backendUrl' : 'portBackend'}`)
  }
  const labelKey = {
    'entry.frontend_url': 'serviceWizard.composer.missing.frontendUrl',
    'entry.listen_port': 'serviceWizard.composer.missing.listenPort',
    'entry.listen_port_end': 'serviceWizard.composer.missing.listenPortEnd',
    'entry.sni_hosts': 'serviceWizard.composer.missing.sniHosts',
    'entry.protocol': 'serviceFields.portEntry.protocolLabel',
    entry_agent_id: 'serviceWizard.composer.missing.entryNode',
    service_agent_id: 'serviceWizard.backendStep.serviceNodeLabel',
    name: 'serviceWizard.entryStep.nameLabel'
  }[key]
  return labelKey ? t(labelKey) : ''
}

const mergedErrors = computed(() => ({
  ...localErrors.value,
  ...Object.fromEntries(fieldIssues.value.map(({ field, message }) => [field, message]))
}))

const customizations = computed(() => computeAdvancedGroupCustomizations(draft))
const totalCustomized = computed(() => (
  advancedGroupsForKind(draft.kind).reduce((sum, key) => sum + (customizations.value[key] || 0),
    (draft.health_check ? 1 : 0) + (props.mode === 'create' && String(draft.name || '').trim() ? 1 : 0))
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

function isPolicyField(field) {
  return /^(?:options\.)?health_check(?:\.|$)/.test(field)
}

function sectionForField(field) {
  const key = String(field || '').trim()
  if (!isSingleNodeEnv.value && key === 'entry_agent_id') return 'core'
  if (!isSingleNodeEnv.value && key === 'service_agent_id') return serviceNodeInCore.value ? 'core' : 'basics'
  if (key === 'name') return props.mode === 'create' ? 'basics' : 'core'
  if (key === 'entry.listen_mode') return accessModeInCore.value ? 'core' : 'basics'
  if (isPolicyField(key)) return 'healthCheck'
  if (key.startsWith('entry.redirect_')) return 'protocol'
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

const hasAdvancedErrors = computed(() => Boolean(
  policyProblem.value || sectionHasError('basics') || groups.value.some(group => group.hasError)
))
const openGroupCount = computed(() => groups.value.filter((group) => Boolean(openSections[group.key])).length)

function collapseAllGroups() {
  for (const key of Object.keys(openSections)) openSections[key] = false
  const trigger = extrasTrigger.value || rootRef.value?.querySelector('[data-workbench-section] .workbench-section__trigger')
  trigger?.focus({ preventScroll: true })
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
    const issues = Object.entries(nextErrors || {}).filter(([, message]) => message)
    if (issues.length) holdIssues(issues.map(([field, message]) => ({ field, message })))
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

const livePathSteps = computed(() => {
  const steps = []
  const isWeb = draft.kind === 'web'

  if (isWeb) {
    const cleanHost = String(draft.frontend_host || '').trim().replace(/^https?:\/\//i, '')
    const isHttps = draft.frontend_protocol === 'https://'
    const entryIcon = isHttps ? 'i-ph-lock-simple' : 'i-ph-globe-simple'
    const entryTone = isHttps ? 'https' : 'http'
    if (cleanHost) {
      steps.push({
        key: 'entry',
        icon: entryIcon,
        tone: entryTone,
        text: safeChangeText(composeFrontendUrl(draft.frontend_protocol, draft.frontend_host)),
        mono: true
      })
    } else {
      steps.push({
        key: 'entry',
        icon: entryIcon,
        tone: entryTone,
        text: t('serviceWizard.workbench.pathSummary.entryPlaceholderWeb'),
        placeholder: true
      })
    }
  } else {
    const rawPort = String(draft.listen_port ?? '').trim()
    const entryIcon = draft.listen_mode === 'proxy' ? 'i-ph-shield-check' : 'i-ph-plugs-connected'
    const entryTone = draft.listen_mode === 'proxy'
      ? 'proxy'
      : draft.listen_mode === 'tls_sni'
        ? 'sni'
        : String(draft.protocol || '').toLowerCase() === 'udp'
          ? 'udp'
          : 'tcp'
    if (rawPort) {
      const proto = formatServiceProtocol(draft.protocol)
      const rangeEnd = draft.listen_mode === 'tcp' && draft.port_range_enabled && String(draft.listen_port_end ?? '').trim()
        ? `-${String(draft.listen_port_end).trim()}`
        : ''
      const modeSuffix = draft.listen_mode === 'tls_sni' ? ' SNI' : ''
      steps.push({
        key: 'entry',
        icon: entryIcon,
        tone: entryTone,
        text: `${proto} :${rawPort}${rangeEnd}${modeSuffix}`,
        mono: true
      })
    } else {
      steps.push({
        key: 'entry',
        icon: entryIcon,
        tone: entryTone,
        text: t('serviceWizard.workbench.pathSummary.entryPlaceholderPort'),
        placeholder: true
      })
    }
  }

  const entryNodeName = agentLabel(draft.entry_agent_id)
  if (entryNodeName) {
    steps.push({ key: 'entry-node', icon: 'i-ph-hard-drives', tone: 'primary', text: entryNodeName })
  }

  const hasCrossNode = Boolean(draft.service_agent_id && draft.service_agent_id !== draft.entry_agent_id)
  if (draft.path_mode === 'custom') {
    const hopCount = (draft.relay_layers || []).filter((layer) => Array.isArray(layer) && layer.length > 0).length
    steps.push({
      key: 'relay',
      icon: 'i-ph-git-branch',
      tone: 'relay',
      text: hopCount > 0
        ? t('serviceWizard.workbench.pathSummary.customRelayHops', { count: hopCount })
        : t('serviceWizard.workbench.pathSummary.customRelay'),
      tag: true
    })
  } else if (hasCrossNode || draft.path_mode === 'relay') {
    steps.push({
      key: 'relay',
      icon: 'i-ph-arrows-left-right',
      tone: 'relay',
      text: t('serviceWizard.workbench.pathSummary.relay'),
      tag: true
    })
  }

  if (hasCrossNode) {
    steps.push({ key: 'service-node', icon: 'i-ph-desktop-tower', tone: 'info', text: agentLabel(draft.service_agent_id) })
  }

  if (isWeb) {
    if (draft.web_backend_mode === 'plugin_provider') {
      const inst = String(draft.plugin_provider?.instance_id || '').trim()
      const prov = String(draft.plugin_provider?.provider_id || '').trim()
      if (inst && prov) {
        steps.push({ key: 'target', icon: 'i-ph-puzzle-piece', tone: 'success', text: `${inst} · ${prov}`, mono: true })
      } else {
        steps.push({ key: 'target', icon: 'i-ph-puzzle-piece', tone: 'success', text: t('serviceWizard.workbench.pathSummary.targetPlaceholder'), placeholder: true })
      }
    } else {
      const urls = (draft.web_backends || []).map((item) => String(item?.url || '').trim()).filter(Boolean)
      if (urls.length) {
        const first = safeChangeText(urls[0])
        const label = urls.length > 1
          ? t('serviceCenter.common.multipleBackends', { first, count: urls.length })
          : first
        steps.push({ key: 'target', icon: 'i-ph-cube', tone: 'success', text: label, mono: true })
      } else {
        steps.push({ key: 'target', icon: 'i-ph-cube', tone: 'success', text: t('serviceWizard.workbench.pathSummary.targetPlaceholder'), placeholder: true })
      }
    }
  } else if (draft.listen_mode === 'proxy') {
    steps.push({ key: 'target', icon: 'i-ph-shield-check', tone: 'proxy', text: t('serviceWizard.workbench.pathSummary.proxyTarget') })
  } else {
    const targets = (draft.port_backends || [])
      .map((item) => {
        const host = String(item?.host || '').trim()
        const port = String(item?.port ?? '').trim()
        if (host && port) return `${host}:${port}`
        if (host) return host
        if (port) return `:${port}`
        return ''
      })
      .filter(Boolean)
    if (targets.length) {
      const first = targets[0]
      const label = targets.length > 1
        ? t('serviceCenter.common.multipleBackends', { first, count: targets.length })
        : first
      steps.push({ key: 'target', icon: 'i-ph-cube', tone: 'success', text: label, mono: true })
    } else {
      steps.push({ key: 'target', icon: 'i-ph-cube', tone: 'success', text: t('serviceWizard.workbench.pathSummary.targetPlaceholder'), placeholder: true })
    }
  }

  return steps
})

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

/** Missing-field chips, errors and preview conflicts: open the group, then focus the field. */
async function jumpToField(field) {
  pressed = null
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
    || sectionEl.querySelector('[data-policy-invalid] button:not(:disabled)')
    || sectionEl.querySelector('.base-field--invalid input, .base-field--invalid textarea, .base-field--invalid button')
    || sectionEl.querySelector('.workbench-section--error .workbench-section__trigger')
    || sectionEl.querySelector('input:not(:disabled), textarea:not(:disabled), select:not(:disabled), button:not(:disabled)')
  scrollToElement(target || sectionEl)
  target?.focus?.({ preventScroll: true })
}

// ---- Actions ----

function resetDraft() {
  initDraft()
  holdIssues([])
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
  placeFields()
  holdIssues([])
  confirmModalOpen.value = false
  emit('reset')
}

function acceptSaved(view) {
  if (!view?.version || view.id !== props.service?.id) return
  baselineService.value = view
  replaceDraft(draftFromServiceView(view))
  placeFields()
  holdIssues([])
  baselineSnapshot.value = takeSnapshot()
}

function fixCheckedField() {
  const field = checkField.value
  confirmModalOpen.value = false
  if (field) nextTick(() => jumpToField(field))
}

watch(() => props.submitError, async message => {
  if (!message) return
  await nextTick()
  const error = rootRef.value?.querySelector('[data-testid="workbench-submit-error"]')
  scrollToElement(error)
  error?.focus({ preventScroll: true })
})

let checkSeq = 0
onBeforeUnmount(() => { checkSeq++ })
watch([confirmModalOpen, candidateInput, () => draft.cutover_mode, retryCheck], async ([open]) => {
  const seq = ++checkSeq
  checkError.value = ''
  checkField.value = ''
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
      : props.confirmPreview ? await props.confirmPreview(candidateInput.value) : props.preview
    if (seq !== checkSeq) return
    if (result?.valid === false || (edit && !result?.plan_token)) {
      checkField.value = result?.errors?.[0]?.field || ''
      checkError.value = safeChangeText(result?.errors?.[0]?.message) || protectionError(null, en.value)
      return
    }
    confirmedPlan.value = result
    if (result) holdIssues([])
  } catch (error) {
    if (seq !== checkSeq) return
    checkError.value = protectionError(error, en.value)
    checkField.value = error?.fields?.[0]?.field || Object.keys(error?.fieldErrors || {})[0] || ''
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
  if (!confirmModalOpen.value || props.loading || checking.value || checkError.value) return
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
  jumpToField
})
</script>

<style scoped>
.svc-wb {
  --wb-surface: var(--color-bg-surface);
  container: publisher / inline-size;
  display: grid;
  reading-flow: grid-rows;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  min-width: 0;
  overflow-anchor: none;
}

/* One readable column; wider lines only add distance. */
.svc-wb--page {
  max-width: 48rem;
}

/* Keep optional settings within reach before check results grow. */
.svc-wb--create > .preflight,
.svc-wb:not(.svc-wb--create) > .svc-wb__advanced-head,
.svc-wb:not(.svc-wb--create) > .svc-wb__extras,
.svc-wb > .svc-wb__footer-wrap {
  order: 1;
}

@container publisher (min-width: 34rem) {
  .svc-wb__core.svc-wb__core--pair {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .svc-wb__core--pair > * {
    grid-column: 1 / -1;
  }

  .svc-wb__core--pair > :is([data-testid="workbench-name-row"], .svc-wb__nodes) {
    grid-column: auto;
    align-content: start;
  }
}

.svc-wb__note {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.5;
}

.svc-wb__extras,
.svc-wb__core {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.svc-wb__selector-tiers {
  display: grid;
  gap: var(--space-3-5);
  min-width: 0;
  padding-bottom: var(--space-3);
  border-bottom: 1px solid var(--color-border-subtle);
}

.svc-wb__tier {
  display: grid;
  gap: var(--space-1-5);
  justify-items: start;
  min-width: 0;
}

.svc-wb__tier-head {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: var(--space-1) var(--space-2);
  min-width: 0;
}

.svc-wb__tier-label {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  letter-spacing: 0.02em;
}

.svc-wb__tier-hint {
  color: var(--color-text-muted);
  font-size: var(--text-xs);
}

.svc-wb__kind {
  justify-self: start;
  flex-shrink: 0;
}

.svc-wb__top-presets {
  width: 100%;
  min-width: 0;
}

.svc-wb__path-summary {
  display: grid;
  gap: var(--space-2);
  padding: var(--space-3) var(--space-3-5);
  border-radius: var(--radius-lg);
  border: 1px solid var(--color-border-default);
  background: linear-gradient(135deg, var(--color-primary-50) 0%, var(--color-bg-subtle) 65%);
  box-shadow: var(--shadow-xs);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.45;
  min-width: 0;
}

.svc-wb--in-drawer .svc-wb__path-summary {
  padding: var(--space-3) var(--space-3-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: linear-gradient(135deg, var(--color-primary-50) 0%, var(--color-bg-subtle) 65%);
}

.svc-wb__path-label {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
}

.svc-wb__path-icon {
  flex-shrink: 0;
  color: var(--color-primary);
  font-size: 0.9375rem;
}

.svc-wb__path-steps {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
  margin: 0;
  padding: 0;
  list-style: none;
  min-width: 0;
}

.svc-wb__path-step {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
  max-width: 100%;
}

.svc-wb__path-arrow {
  display: inline-flex;
  align-items: center;
  color: var(--color-primary-300);
  font-size: 0.8125rem;
  flex-shrink: 0;
  user-select: none;
}

.svc-wb__path-token {
  --step-bg: var(--color-bg-surface);
  --step-border: var(--color-border-default);
  --step-color: var(--color-text-primary);
  --step-icon: var(--color-text-tertiary);
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
  max-width: 100%;
  padding: 0.25rem var(--space-2-5);
  border-radius: var(--radius-md);
  border: 1px solid var(--step-border);
  background: var(--step-bg);
  color: var(--step-color);
  font-weight: var(--font-semibold);
  box-shadow: var(--shadow-xs);
  transition: border-color var(--duration-fast) var(--ease-default), background-color var(--duration-fast) var(--ease-default);
}

.svc-wb__path-token[data-step-tone="https"] {
  --step-bg: var(--color-proto-https-bg);
  --step-border: var(--color-proto-https-border);
  --step-color: var(--color-proto-https-text);
  --step-icon: var(--color-proto-https-text);
}
.svc-wb__path-token[data-step-tone="http"] {
  --step-bg: var(--color-proto-http-bg);
  --step-border: var(--color-proto-http-border);
  --step-color: var(--color-proto-http-text);
  --step-icon: var(--color-proto-http-text);
}
.svc-wb__path-token[data-step-tone="tcp"] {
  --step-bg: var(--color-proto-tcp-bg);
  --step-border: var(--color-proto-tcp-border);
  --step-color: var(--color-proto-tcp-text);
  --step-icon: var(--color-proto-tcp-text);
}
.svc-wb__path-token[data-step-tone="udp"] {
  --step-bg: var(--color-proto-udp-bg);
  --step-border: var(--color-proto-udp-border);
  --step-color: var(--color-proto-udp-text);
  --step-icon: var(--color-proto-udp-text);
}
.svc-wb__path-token[data-step-tone="sni"] {
  --step-bg: var(--color-proto-sni-bg);
  --step-border: var(--color-proto-sni-border);
  --step-color: var(--color-proto-sni-text);
  --step-icon: var(--color-proto-sni-text);
}
.svc-wb__path-token[data-step-tone="proxy"] {
  --step-bg: var(--color-proto-proxy-bg);
  --step-border: var(--color-proto-proxy-border);
  --step-color: var(--color-proto-proxy-text);
  --step-icon: var(--color-proto-proxy-text);
}
.svc-wb__path-token[data-step-tone="primary"] {
  --step-bg: var(--color-bg-surface);
  --step-border: var(--color-primary-200);
  --step-color: var(--color-text-primary);
  --step-icon: var(--color-primary);
}
.svc-wb__path-token[data-step-tone="relay"] {
  --step-bg: var(--color-proto-relay-bg);
  --step-border: var(--color-proto-relay-border);
  --step-color: var(--color-proto-relay-text);
  --step-icon: var(--color-proto-relay-text);
}
.svc-wb__path-token[data-step-tone="info"] {
  --step-bg: var(--color-info-soft);
  --step-border: var(--color-info-border);
  --step-color: var(--color-info-text);
  --step-icon: var(--color-info-text);
}
.svc-wb__path-token[data-step-tone="success"] {
  --step-bg: var(--color-success-soft);
  --step-border: var(--color-success-border);
  --step-color: var(--color-success-text);
  --step-icon: var(--color-success-text);
}

.svc-wb__path-step-icon {
  font-size: 0.8125rem;
  color: var(--step-icon);
  flex-shrink: 0;
}

.svc-wb__path-token-text {
  min-width: 0;
  overflow-wrap: break-word;
}

.svc-wb__path-token--mono {
  font-family: var(--font-mono);
  font-size: 0.75rem;
  font-variant-numeric: tabular-nums;
}

.svc-wb__path-token--placeholder {
  border-style: dashed;
  background: var(--color-bg-surface);
  border-color: var(--color-border-strong);
  color: var(--color-text-muted);
  font-weight: var(--font-normal);
  box-shadow: none;
}

.svc-wb__path-token--tag {
  font-weight: var(--font-semibold);
}

/* Settings a first-time publisher rarely needs, above the option groups. */
.svc-wb__basics {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
  padding-block: var(--space-1) var(--space-5);
}

.svc-wb__advanced-head {
  display: flex;
  gap: var(--space-2);
  align-items: center;
  justify-content: space-between;
  border-top: 1px solid var(--color-border-subtle);
  min-width: 0;
}

.svc-wb__advanced-head h3 { padding-top: var(--space-4); }
.svc-wb__extras { gap: 0; min-width: 0; }
.svc-wb__more {
  display: flex;
  flex: 1;
  gap: var(--space-2);
  align-items: center;
  min-width: 0;
  min-height: 2.875rem;
  padding: var(--space-2) 0;
  border: 0;
  background: transparent;
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  text-align: start;
  cursor: pointer;
  scroll-margin-bottom: 6rem;
}

.svc-wb__more:hover,
.svc-wb__more[aria-expanded="true"] {
  color: var(--color-primary);
}

.svc-wb__more-copy {
  flex: 1;
}

.svc-wb__advanced-count,
.svc-wb__advanced-error {
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
}

.svc-wb__advanced-error { color: var(--color-danger); }

.svc-wb__more-chevron {
  width: 1rem;
  height: 1rem;
  color: var(--color-text-tertiary);
}

.svc-wb__more:focus-visible {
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

.svc-wb__presets {
  display: grid;
  gap: var(--space-1-5);
  min-width: 0;
}

.svc-wb__presets-label {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

/* The effects of the chosen preset open from the heading row, so choosing one
   does not move the settings below. */
.svc-wb__presets--web {
  grid-template-columns: auto minmax(0, 1fr);
  grid-template-rows: minmax(var(--control-height-sm), auto);
  align-items: center;
}

.svc-wb__presets--web :deep(.preset-summary) {
  display: contents;
}

.svc-wb__presets--web :deep(.preset-summary__row) {
  grid-area: 1 / 2;
  justify-content: flex-end;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.svc-wb__presets--web > .svc-wb__preset-chips,
.svc-wb__presets--web :deep(.preset-summary__details) {
  grid-column: 1 / -1;
}

.svc-wb__preset-cards {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 10rem), 1fr));
  gap: var(--space-2);
  width: 100%;
  min-width: 0;
}

.svc-wb__preset-cards--ports {
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 8.75rem), 1fr));
}

.svc-wb__preset-card {
  --preset-bg: var(--color-primary-subtle);
  --preset-border: var(--color-primary-200);
  --preset-color: var(--color-primary);
  position: relative;
  display: flex;
  align-items: flex-start;
  gap: var(--space-2-5);
  min-width: 0;
  padding: var(--space-2-5) var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-xs);
  color: var(--color-text-primary);
  font: inherit;
  text-align: start;
  cursor: pointer;
  transition:
    transform var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.svc-wb__preset-card[data-preset-tone="https"] {
  --preset-bg: var(--color-proto-https-bg);
  --preset-border: var(--color-proto-https-border);
  --preset-color: var(--color-proto-https-text);
}
.svc-wb__preset-card[data-preset-tone="http"] {
  --preset-bg: var(--color-proto-http-bg);
  --preset-border: var(--color-proto-http-border);
  --preset-color: var(--color-proto-http-text);
}
.svc-wb__preset-card[data-preset-tone="tcp"] {
  --preset-bg: var(--color-proto-tcp-bg);
  --preset-border: var(--color-proto-tcp-border);
  --preset-color: var(--color-proto-tcp-text);
}
.svc-wb__preset-card[data-preset-tone="udp"] {
  --preset-bg: var(--color-proto-udp-bg);
  --preset-border: var(--color-proto-udp-border);
  --preset-color: var(--color-proto-udp-text);
}
.svc-wb__preset-card[data-preset-tone="quic"] {
  --preset-bg: var(--color-proto-quic-bg);
  --preset-border: var(--color-proto-quic-border);
  --preset-color: var(--color-proto-quic-text);
}
.svc-wb__preset-card[data-preset-tone="proxy"] {
  --preset-bg: var(--color-proto-proxy-bg);
  --preset-border: var(--color-proto-proxy-border);
  --preset-color: var(--color-proto-proxy-text);
}

.svc-wb__preset-card:hover {
  border-color: var(--color-border-strong);
  box-shadow: var(--shadow-surface-hover);
}

@media (prefers-reduced-motion: no-preference) {
  .svc-wb__preset-card:hover {
    transform: translateY(-1px);
  }
}

.svc-wb__preset-card[aria-pressed="true"] {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
  box-shadow: 0 0 0 1px var(--color-primary-200), var(--shadow-sm);
}

.svc-wb__preset-card:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.svc-wb__preset-icon-tray {
  display: inline-grid;
  place-items: center;
  width: 2rem;
  height: 2rem;
  border-radius: var(--radius-md);
  border: 1px solid var(--preset-border);
  background: var(--preset-bg);
  color: var(--preset-color);
  flex-shrink: 0;
}

.svc-wb__preset-icon-tray .svc-wb__preset-icon {
  font-size: 1rem;
  color: inherit;
}

.svc-wb__preset-copy {
  display: grid;
  gap: 2px;
  min-width: 0;
  flex: 1;
}

.svc-wb__preset-title {
  padding-inline-end: 1.375rem;
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  line-height: 1.3;
}

.svc-wb__preset-card[aria-pressed="true"] .svc-wb__preset-title {
  color: var(--color-primary);
}

.svc-wb__preset-desc {
  font-size: 0.6875rem;
  color: var(--color-text-tertiary);
  line-height: 1.35;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.svc-wb__preset-desc--mono {
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
}

.svc-wb__preset-card .svc-wb__preset-check {
  position: absolute;
  top: var(--space-2);
  inset-inline-end: var(--space-2);
  display: inline-grid;
  place-items: center;
  width: 1.125rem;
  height: 1.125rem;
  border-radius: var(--radius-full);
  background: var(--color-button-bg);
  color: var(--color-button-ink);
  font-size: 0.625rem;
}

.svc-wb__preset-chips {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}

.svc-wb__preset-chip {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  padding: 0.3125rem var(--space-2-5);
  border: 1px solid var(--color-border-default);
  min-height: var(--control-height-sm);
  border-radius: var(--radius-control);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default), background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.svc-wb__preset-icon {
  font-size: 0.875rem;
  color: var(--color-text-tertiary);
  flex-shrink: 0;
}

.svc-wb__preset-check {
  font-size: 0.75rem;
  color: var(--color-primary);
  flex-shrink: 0;
}

.svc-wb__preset-chip:hover {
  border-color: var(--color-border-strong);
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.svc-wb__preset-chip[aria-pressed="true"] {
  border-color: var(--color-primary-300);
  background: var(--color-primary-50);
  color: var(--color-primary);
}

.svc-wb__preset-chip[aria-pressed="true"] .svc-wb__preset-icon {
  color: var(--color-primary);
}

.svc-wb__preset-chip:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

@container publisher (max-width: 32rem) {
  .svc-wb__core { gap: var(--space-3); }
}

/* Entry/service node: plain fields in the required block, no tinted box. */
.svc-wb__nodes {
  display: grid;
  gap: var(--space-3);
  min-width: 0;
}

.svc-wb__nodes-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(14rem, 100%), 1fr));
  gap: var(--space-3);
  min-width: 0;
}

.svc-wb__collapse-all {
  min-height: 2.25rem;
  padding: var(--space-1) var(--space-2);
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

.svc-wb__sections { min-width: 0; }

/* Same surface as the page or drawer around it — flatten inherited elevation. */
.svc-wb__sections :deep(:is(.workbench-section, .workbench-section__body)) {
  background: transparent;
  box-shadow: none;
}

.svc-wb__divider {
  height: 1px;
  background: var(--color-border-subtle);
  margin: var(--space-3) 0;
}

.svc-wb__footer-wrap {
  position: sticky;
  bottom: 0;
  z-index: 3;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  background: var(--color-glass-bg);
  backdrop-filter: blur(var(--chrome-blur, 14px));
  -webkit-backdrop-filter: blur(var(--chrome-blur, 14px));
  border-top: 1px solid var(--color-glass-border);
  box-shadow: 0 -4px 16px -8px rgb(var(--shadow-color) / 0.12);
  transition: border-color var(--duration-fast) var(--ease-default), box-shadow var(--duration-fast) var(--ease-default);
}

.svc-wb__footer-wrap--dirty {
  z-index: 4;
  border-top-color: var(--color-primary-200);
  box-shadow: 0 -8px 22px -10px rgb(var(--shadow-color) / 0.18);
}

.svc-wb--page .svc-wb__footer-wrap--dirty {
  box-shadow: 0 -8px 22px -10px rgb(var(--shadow-color) / 0.18);
}

.svc-wb--page .svc-wb__footer-wrap {
  bottom: calc(-1 * var(--content-inset-bottom, 0px));
  margin-inline: calc(-1 * var(--section-pad, 0px));
  margin-bottom: calc(-1 * var(--section-pad, 0px));
  border-radius: 0 0 calc(var(--radius-xl) - 1px) calc(var(--radius-xl) - 1px);
  overflow: hidden;
}

.svc-wb--page :is(.svc-wb__footer, .svc-wb__changes-panel) {
  padding-inline: var(--section-pad, var(--space-4));
}

.svc-wb--page :deep(.workbench-section) {
  scroll-margin-block-start: var(--detail-tab-height, 0px);
}

.svc-wb--page :deep(:is(input, textarea, button, [tabindex])) {
  scroll-margin-bottom: 6rem;
}

@media (max-height: 30rem) {
  .svc-wb--page .svc-wb__footer-wrap:not(.svc-wb__footer-wrap--dirty) { position: static; }
}

.svc-wb--in-drawer .svc-wb__footer-wrap {
  margin: 0 calc(-1 * var(--space-5));
}

.svc-wb__changes-panel {
  max-height: 11rem;
  overflow-y: auto;
  padding: var(--space-2-5) var(--space-4);
  border-bottom: 1px solid var(--color-border-subtle);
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
  background: transparent;
}

.svc-wb__footer-status {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
  /* One line is always reserved, so check results do not move the footer. */
  min-height: 1.75rem;
  flex: 1 1 12rem;
}

.svc-wb__check {
  display: grid;
  min-width: 0;
}

.svc-wb__check > * {
  grid-area: 1 / 1;
  align-self: center;
}

.svc-wb__check-result {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.svc-wb__check-result--stale { visibility: hidden; }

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
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  color: var(--color-primary);
  font-weight: var(--font-semibold);
}

.svc-wb__dirty-dot {
  width: 0.4375rem;
  height: 0.4375rem;
  border-radius: var(--radius-full);
  background: var(--color-primary);
  box-shadow: 0 0 0 3px var(--color-primary-subtle);
  flex-shrink: 0;
}

.svc-wb__status--error {
  color: var(--color-danger-text);
  font-weight: var(--font-medium);
  background: transparent;
  border: 0;
  cursor: pointer;
  padding: var(--space-1) 0;
}

.svc-wb__status--error:hover { text-decoration: underline; }

.svc-wb__status--ready,
.svc-wb__status--error {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  text-align: start;
}

.svc-wb__status--ready { color: var(--color-success-text); overflow-wrap: anywhere; }
.svc-wb__status--warning { color: var(--color-warning-text); }
.svc-wb__status > [aria-hidden] { font-size: 1rem; flex-shrink: 0; }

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
  gap: var(--space-1) var(--space-1-5);
}

.svc-wb__missing-label {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.svc-wb__missing-chip {
  padding: var(--space-1) var(--space-2);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-sm);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-xs);
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default), background-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

button.svc-wb__missing-chip:hover {
  border-color: var(--color-primary-200);
  color: var(--color-primary);
  background: var(--color-primary-50);
}

.svc-wb__missing-chip--danger,
button.svc-wb__missing-chip--danger:hover {
  border-color: var(--color-danger-border);
  background: var(--color-danger-50);
  color: var(--color-danger-text);
  text-align: start;
}

span.svc-wb__missing-chip--danger { cursor: default; }

.svc-wb--in-drawer {
  --wb-surface: var(--color-bg-surface-raised);
  padding: var(--space-5) var(--space-5) 0;
  scroll-padding-bottom: 6.5rem;
  display: flex;
  reading-flow: flex-visual;
  flex-direction: column;
  flex: 1 0 auto;
  gap: var(--space-4);
}

.svc-wb--in-drawer .svc-wb__footer-wrap {
  margin-top: auto;
}

.svc-wb--in-drawer .svc-wb__changes-panel {
  padding: var(--space-2-5) var(--space-5);
}

.svc-wb--in-drawer .svc-wb__footer {
  padding: var(--space-3-5, 0.875rem) var(--space-5);
}

@media (max-width: 640px) {
  .svc-wb--page .svc-wb__footer-wrap,
  .svc-wb--page .svc-wb__footer-wrap--dirty {
    position: static;
    box-shadow: none;
  }

  .svc-wb .svc-wb__footer {
    gap: var(--space-1);
  }

  .svc-wb__footer-status { flex-basis: 100%; }

  .svc-wb__footer-actions {
    width: 100%;
    justify-content: flex-end;
  }

  .svc-wb__footer-actions :deep(.btn--primary) {
    flex: 1;
  }

  .svc-wb :deep(input),
  .svc-wb :deep(textarea),
  .svc-wb :deep(button) {
    scroll-margin-block: 5rem 9rem;
  }

  .svc-wb--in-drawer {
    padding: var(--space-4) var(--space-4) 0;
  }

  .svc-wb__footer {
    padding: var(--space-2-5) var(--space-3);
  }

  .svc-wb--in-drawer .svc-wb__footer-wrap {
    margin-inline: calc(-1 * var(--space-4));
  }

  .svc-wb--in-drawer .svc-wb__changes-panel {
    padding: var(--space-2-5) var(--space-4);
  }

  .svc-wb--in-drawer .svc-wb__footer {
    padding: var(--space-3) var(--space-4) max(var(--space-3), env(safe-area-inset-bottom, 0px));
  }
}

@media (max-height: 500px) {
  .svc-wb__changes-panel { max-height: 23dvh; }
  .svc-wb .svc-wb__footer { padding-block: var(--space-1-5); }
  .svc-wb__footer-status { max-height: 5rem; overflow-y: auto; }
}
</style>
