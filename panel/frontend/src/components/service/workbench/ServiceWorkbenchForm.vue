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
      v-if="submitError || uncertain"
      :tone="uncertain ? 'warning' : 'danger'"
      live
      tabindex="-1"
      data-testid="workbench-submit-error"
    >
      {{ uncertain ? t('serviceWizard.guide.timeout') : submitError }}
      <RouterLink v-if="uncertain" to="/services" target="_blank" rel="noopener noreferrer">
        {{ t('serviceWizard.guide.checkList') }}
      </RouterLink>
    </BaseCallout>

    <!-- Required block: kind, access address, backends, entry node, forwarding mode -->
    <section
      class="svc-wb__core"
      :class="{ 'svc-wb__core--pair': mode !== 'create' && !isSingleNodeEnv }"
      :inert="loading || uncertain"
      data-workbench-section="core"
      data-testid="workbench-core-section"
      :aria-label="t('serviceWizard.workbench.requiredAria')"
    >
      <ServiceTypePicker
        v-if="mode === 'create'"
        :kind="draft.kind"
        :show-presets="showTopPresets && (!corePresetLabel || presetPickerOpen)"
        :selected="draft.kind === 'web' ? selectedTemplate : portPreset"
        @select-kind="selectKind"
        @select-web="selectWebPreset"
        @select-port="handlePortQuickPreset"
        @select-proxy="handlePortProxyPreset"
      />

      <ServicePresetSummary
        v-if="corePresetLabel"
        :key="corePresetLabel"
        :label="corePresetLabel"
        :effects="activePresetPills"
        :expanded="presetPickerOpen"
        @toggle="presetPickerOpen = !presetPickerOpen"
        @clear="clearCorePreset"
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
          :clone-hint="clonePortHint"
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
          :clone-hint="clonePortHint"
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

      <!-- One eligible entry is already selected. Keep its name in view. -->
      <div v-if="!isSingleNodeEnv" class="svc-wb__nodes" data-testid="workbench-nodes-block">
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
      </div>
      <div v-else class="svc-wb__single-node" data-testid="workbench-single-entry">
        <span>{{ t('serviceWizard.guide.singleNode') }}</span>
        <strong>{{ routeInfo.entry || t('serviceWizard.guide.nodeLoading') }}</strong>
      </div>

      <BaseCallout
        v-if="selectedEntryAgentWarning"
        tone="warning"
        compact
        data-testid="workbench-node-warning"
      >
        {{ selectedEntryAgentWarning }}
      </BaseCallout>

      <!-- Simplified two-option forwarding mode: Direct (default) vs Via Relay -->
      <ServiceRoutingField
        :draft="draft"
        :errors="mergedErrors"
        :agents="knownAgents"
        :show-forwarding-mode="true"
        :show-egress="false"
      />
      <p v-if="routeInfo.viaRelay && !dialNodeLabel" class="svc-wb__note" data-testid="workbench-unknown-dial">
        {{ t('serviceWizard.guide.unknownDial') }}
      </p>
    </section>

    <!-- On-demand connectivity & DNS check: mounted only when expanded -->
    <div
      v-if="preflightOpen"
      :id="preflightId"
      ref="preflightBody"
      tabindex="-1"
      class="svc-wb__preflight-body"
      :inert="loading || uncertain"
    >
      <ServicePreflightPanel
        ref="preflightPanel"
        :draft="draft"
        :input="candidateInput"
        :entry-agent="entryMachine"
        :route-info="routeInfo"
        @locate="jumpToField"
        @checked="revealPreflightResult"
      />
    </div>

    <div class="svc-wb__advanced-head">
      <button
        v-if="mode === 'create'"
        ref="extrasTrigger"
        type="button"
        class="svc-wb__more"
        :disabled="loading || uncertain"
        :title="t(draft.kind === 'web' ? 'serviceWizard.guide.webOptions' : 'serviceWizard.guide.portOptions')"
        :aria-expanded="showExtras"
        :aria-controls="extraId"
        data-testid="workbench-advanced-toggle"
        @click="toggleExtras"
      >
        <span :id="advancedHeadingId" class="svc-wb__more-copy">{{ t('serviceWizard.guide.options') }}</span>
        <span v-if="!showExtras && hasAdvancedErrors" class="svc-wb__advanced-error">{{ t('workbench.hasErrors') }}</span>
        <span v-else-if="!showExtras && advancedSummary" class="svc-wb__advanced-count">{{ advancedSummary }}</span>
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

    <div v-show="showExtras" :id="extraId" ref="extrasBody" class="svc-wb__extras" :inert="loading || uncertain">
      <div
        v-if="mode === 'create'"
        class="svc-wb__basics"
        data-workbench-section="basics"
        data-testid="workbench-basics"
      >
        <div v-if="draft.kind === 'port' && !accessModeInCore" ref="accessModeRef">
          <PortAccessModeCards inline :draft="draft" :error="mergedErrors['entry.listen_mode']" />
        </div>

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

            <!-- 路由与 Relay（出口 Profile 与单节点入口回退） -->
            <template v-else-if="group.key === 'routingRelay'">
              <template v-if="isSingleNodeEnv">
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
                <div class="svc-wb__divider" />
              </template>
              <ServiceRoutingField
                :draft="draft"
                :errors="mergedErrors"
                :egress-profiles="egressProfiles"
                :show-forwarding-mode="false"
                :show-egress="true"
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
                    :invalid="Boolean(mergedErrors['entry.listen_host'])"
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

    <!-- Sticky footer -->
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
        </div>

        <div class="svc-wb__footer-actions">
          <BaseButton
            v-if="mode !== 'edit'"
            class="svc-wb__cancel"
            variant="ghost"
            :disabled="loading"
            data-testid="wizard-cancel-btn"
            @click="$emit('cancel')"
          >
            {{ t('serviceWizard.actions.cancel') }}
          </BaseButton>
          <BaseButton
            variant="secondary"
            :disabled="loading || uncertain || (!canPreflight && !preflightOpen)"
            :aria-expanded="preflightOpen"
            :aria-controls="preflightOpen ? preflightId : undefined"
            data-testid="workbench-preflight-toggle"
            @click="togglePreflight"
          >
            {{ preflightAction }}
          </BaseButton>
          <template v-if="mode !== 'edit'">
            <BaseButton
              variant="primary"
              :loading="loading"
              :disabled="(!uncertain && missing.length > 0) || loading"
              aria-keyshortcuts="Control+S Meta+S Control+Enter Meta+Enter"
              :title="t('serviceWizard.workbench.publishShortcutHint')"
              data-testid="wizard-submit-btn"
              @click="handlePrimarySubmit"
            >
              {{ loading ? t('serviceWizard.actions.creating') : t(uncertain ? 'serviceWizard.guide.retryOriginal' : 'serviceWizard.actions.createService') }}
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

    <!-- Focused modal in edit mode ONLY for cross-node entry migration or 409 conflict rebase -->
    <ServiceConfirmSaveModal
      v-if="mode === 'edit'"
      v-model="confirmModalOpen"
      mode="edit"
      :diff="diff"
      :impact="confirmedPlan?.impact"
      :checking="checking"
      :check-error="checkError"
      :check-field="checkField"
      :check-service-id="checkServiceId"
      :conflict="conflictRows"
      :choose-backends="chooseBackends"
      :agents="knownAgents"
      :egress-profiles="egressProfiles"
      :cutover-mode="draft.cutover_mode"
      :loading="loading"
      @retry="retryCheck++"
      @fix-field="fixCheckedField"
      @rebase="rebase"
      @update:cutover-mode="(val) => { draft.cutover_mode = val }"
      @confirm="handleConfirm"
    />
  </div>
</template>

<script setup>
import { RouterLink } from 'vue-router'
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, shallowRef, useId, watch } from 'vue'
import { BaseButton, BaseCallout, BaseInput, WorkbenchSection } from '../../base'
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
  computeAdvancedGroupCustomizations,
  createEmptyDraft,
  draftFromServiceView,
  draftToServiceInput,
  isLocalAddress
} from '../fields'
import { previewService, fetchService } from '../../../api'
import { rebaseDraft, prepareServiceEdit, protectionError } from '../editor/serviceChanges'
import { healthPolicyIssue } from '../fields/serviceHealthPolicy'
import ServiceHealthPolicy from '../fields/ServiceHealthPolicy.vue'
import ServiceField from '../fields/ServiceField.vue'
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
import { usePublicationRoute } from './usePublicationRoute'
import ServiceTypePicker from './ServiceTypePicker.vue'
import { describeServiceIssue } from '../serviceBackendMessages.js'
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

const FIELD_FOCUS_SELECTORS = {
  entry_agent_id: [
    '[data-testid="wizard-entry-agent-select"] button',
    '[data-testid="editor-entry-agent-select"] button',
    '[data-testid="workbench-adv-entry-agent-select"] button'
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
  'routing.path_mode': '[data-testid="routing-path-mode"] button',
  'routing.relay_layers': '[data-testid^="relay-layer-picker-"] button, [data-testid="add-relay-layer"]',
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

const INTERNAL_DRAFT_KEYS = new Set(['_clone_meta', '_protocol_selected', '_original_policy_ref', 'legacy_routing_snapshot'])

function clonePlain(value) {
  if (value === null || typeof value !== 'object') return value
  if (Array.isArray(value)) return value.map(clonePlain)
  const out = {}
  for (const key of Object.keys(value)) {
    if (INTERNAL_DRAFT_KEYS.has(key)) continue
    out[key] = clonePlain(value[key])
  }
  return out
}

function samePlain(a, b) {
  if (a === b) return true
  if (a == null || b == null) return false
  if (typeof a !== typeof b) return false
  if (Array.isArray(a)) {
    if (!Array.isArray(b) || a.length !== b.length) return false
    for (let i = 0; i < a.length; i += 1) {
      if (!samePlain(a[i], b[i])) return false
    }
    return true
  }
  if (typeof a === 'object') {
    if (Array.isArray(b)) return false
    const keysA = Object.keys(a).filter((key) => !INTERNAL_DRAFT_KEYS.has(key))
    const keysB = Object.keys(b).filter((key) => !INTERNAL_DRAFT_KEYS.has(key))
    if (keysA.length !== keysB.length) return false
    for (const key of keysA) {
      if (!samePlain(a[key], b[key])) return false
    }
    return true
  }
  return false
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
  agents: { type: Array, default: null },
  egressProfiles: { type: Array, default: () => [] },
  errors: { type: Object, default: () => ({}) },
  loading: { type: Boolean, default: false },
  submitError: { type: String, default: '' },
  uncertain: { type: Boolean, default: false },
  hideFooter: { type: Boolean, default: false },
  inDrawer: { type: Boolean, default: false }
})

const emit = defineEmits(['submit', 'save', 'reset', 'cancel', 'draft-change'])

const { t, isEnglish: en } = useI18n()
const baselineService = shallowRef(null)
const confirmedPlan = shallowRef(null)
const checkError = ref('')
const checkField = ref('')
const checkServiceId = ref('')
const retryCheck = ref(0)
const checking = ref(false)
const conflictRows = shallowRef(null)
const latest = shallowRef(null)
const conflictModalRequested = ref(false)
const conflictPending = ref(false)
const rootRef = ref(null)
const footerRef = ref(null)
const advancedHeadingId = `svc-wb-adv-${useId()}`

const draft = reactive(createEmptyDraft(props.initialKind === 'port' ? 'port' : 'web'))
const selectedTemplate = ref('')
const presetPickerOpen = ref(false)
const portPreset = ref('')
let retainedPreset = null
let portBefore = null
let webTag = ''
let portTag = ''
const extrasOpen = ref(false)
const extrasTrigger = ref(null)
const extrasBody = ref(null)
const extraId = useId()
const preflightOpen = ref(false)
const preflightPanel = ref(null)
const preflightBody = ref(null)
const preflightId = useId()
const preflightAction = computed(() => {
  if (preflightOpen.value) return t('serviceWizard.workbench.preflightToggleHide')
  if (draft.kind === 'port' && draft.listen_mode === 'proxy') return t('serviceWizard.workbench.firewall')
  if (draft.kind === 'web' && draft.web_backend_mode === 'plugin_provider') return t('serviceWizard.workbench.preflight.checkDns')
  return t('serviceWizard.workbench.preflightToggle')
})
const canPreflight = computed(() => {
  if (draft.kind === 'web') {
    return Boolean(String(draft.frontend_host || '').trim()) ||
      (draft.web_backend_mode !== 'plugin_provider' && (draft.web_backends || []).some((item) => Boolean(String(item?.url || '').trim())))
  }
  return Boolean(String(draft.listen_port || '').trim()) ||
    (draft.listen_mode !== 'proxy' && (draft.port_backends || []).some((item) => Boolean(String(item?.host || '').trim())))
})
const showExtras = computed(() => props.mode !== 'create' || extrasOpen.value)
const showTopPresets = computed(() => draft.kind === 'web' ||
  (draft.listen_mode === 'tcp' && !draft.port_range_enabled) || portPreset.value === 'portProxy')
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
const accessModeInCore = ref(true)
const accessModeRef = ref(null)
const confirmModalOpen = ref(false)
const changesOpen = ref(false)
const baselineDraft = shallowRef(null)
const entryDefaultApplied = ref(false)
const clonePortHintActive = ref(false)
let initialCloneHost = ''
let initialClonePort = ''

const webScenePresets = getWebScenePresets()
const disabledPresetPills = {
  rillight_acceleration: 'streamingOff',
  pass_proxy_headers: 'proxyHeadersOff',
  proxy_redirect: 'redirectRewriteOff'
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

const clonePortHint = computed(() => {
  if (props.mode !== 'clone' || !clonePortHintActive.value) return ''
  const meta = draft._clone_meta
  if (!meta?.portIncremented || !meta.originalPort || !meta.nextPort) return ''
  return t('serviceWizard.workbench.clonePortIncremented', {
    from: meta.originalPort,
    to: meta.nextPort
  })
})

watch(
  () => (draft.kind === 'web' ? draft.frontend_host : draft.listen_port),
  (nextVal) => {
    if (!clonePortHintActive.value) return
    const baselineVal = draft.kind === 'web' ? initialCloneHost : initialClonePort
    if (String(nextVal ?? '') !== baselineVal) {
      clonePortHintActive.value = false
    }
  }
)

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

function placeFields() {
  accessModeInCore.value = props.mode !== 'create' ||
    (draft.kind === 'port' && (draft.listen_mode !== 'tcp' || draft.port_range_enabled))
}

function initDraft() {
  baselineService.value = props.service ? JSON.parse(JSON.stringify(props.service)) : null
  selectedTemplate.value = ''
  presetPickerOpen.value = false
  portPreset.value = ''
  portBefore = null
  retainedPreset = null
  webTag = ''
  portTag = ''
  extrasOpen.value = false
  preflightOpen.value = false
  changesOpen.value = false
  confirmModalOpen.value = false
  conflictModalRequested.value = false
  conflictPending.value = false
  entryDefaultApplied.value = false
  clonePortHintActive.value = false
  initialCloneHost = ''
  initialClonePort = ''
  Object.keys(openSections).forEach((key) => {
    openSections[key] = false
  })

  if (props.mode === 'edit' && props.service) {
    replaceDraft(draftFromServiceView(props.service))
  } else if (props.mode === 'clone' && props.service) {
    replaceDraft(cloneDraftFromServiceView(props.service, {
      copySuffix: t('serviceWizard.workbench.cloneNameSuffix')
    }))
    initialCloneHost = String(draft.frontend_host ?? '')
    initialClonePort = String(draft.listen_port ?? '')
    clonePortHintActive.value = Boolean(draft._clone_meta?.portIncremented)
  } else {
    const kind = props.initialKind === 'port' ? 'port' : 'web'
    const initialEntry = String(props.initialEntryAgentId || '').trim()
    const preferredAgent = initialEntry || (nodesReady.value ? pickDefaultEntryAgent(knownAgents.value) : '')
    replaceDraft(createEmptyDraft(kind, { entryAgentId: preferredAgent }))
    if (preferredAgent) entryDefaultApplied.value = true
    if (props.initialTemplate && WIZARD_TEMPLATES.some((item) => item.id === props.initialTemplate)) {
      const beforePreset = clonePlain(draft)
      applyWizardTemplate(draft, props.initialTemplate)
      if (props.initialTemplate === 'portProxy' || PORT_QUICK_PRESETS.some((item) => item.id === props.initialTemplate)) {
        portBefore = beforePreset
        portPreset.value = props.initialTemplate
      }
      if (webScenePresets.some((item) => item.id === props.initialTemplate)) {
        rememberWebPreset(props.initialTemplate, beforePreset)
      }
    }
  }

  placeFields()
  baselineDraft.value = clonePlain(draft)
}

initDraft()

// Avoid wiping dirty edits or open groups when 3s status polling refreshes the service.
let lastLoadedServiceInput = props.service ? draftToServiceInput(draftFromServiceView(props.service)) : null
let lastLoadedServiceMeta = props.service ? `${props.service.id ?? ''}:${props.service.version ?? ''}` : ''

watch(
  () => [props.mode, props.service, props.initialKind, props.initialTemplate, props.initialEntryAgentId],
  ([nextMode, nextService], [prevMode, prevService, prevKind, prevTemplate, prevEntry]) => {
    const propsChanged = nextMode !== prevMode || props.initialKind !== prevKind ||
      props.initialTemplate !== prevTemplate || props.initialEntryAgentId !== prevEntry
    if (!propsChanged && nextService === prevService) return
    // A clone is a snapshot. Polling its source must not replace local edits.
    if (!propsChanged && nextMode === 'clone' && nextService?.id === baselineService.value?.id) return

    if (!propsChanged && nextMode === 'edit' && nextService && baselineService.value?.id === nextService.id) {
      const nextMeta = `${nextService.id ?? ''}:${nextService.version ?? ''}`
      const nextInput = draftToServiceInput(draftFromServiceView(nextService))
      const configUnchanged = nextMeta === lastLoadedServiceMeta && samePlain(nextInput, lastLoadedServiceInput)
      if (configUnchanged) return
      // Preserve unsaved dirty edits when polling delivers a newer version.
      if (baselineService.value?.version && !samePlain(draft, baselineDraft.value)) return
      lastLoadedServiceMeta = nextMeta
      lastLoadedServiceInput = nextInput
    } else {
      lastLoadedServiceMeta = nextService ? `${nextService.id ?? ''}:${nextService.version ?? ''}` : ''
      lastLoadedServiceInput = nextService ? draftToServiceInput(draftFromServiceView(nextService)) : null
    }

    initDraft()
    holdIssues([])
  }
)

// Preselect the default entry node once node facts arrive (create mode) without marking dirty.
watch(
  () => [nodesReady.value, knownAgents.value],
  () => {
    if (props.mode !== 'create' || entryDefaultApplied.value || draft.entry_agent_id || !nodesReady.value) return
    const list = knownAgents.value
    if (!Array.isArray(list) || !list.length) return
    const wasPristine = samePlain(draft, baselineDraft.value)
    const preferred = pickDefaultEntryAgent(list, lastEntryAgent)
    if (preferred) {
      draft.entry_agent_id = preferred
      entryDefaultApplied.value = true
    }
    if (wasPristine) baselineDraft.value = clonePlain(draft)
  },
  { immediate: true }
)

// ---- Press & scroll stability helpers ----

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
  settlePress(PRESS_GRACE_MS)
}

function onPressEnd() {
  settlePress(0)
}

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

function keepPressedInPlace() {
  const { target, top, scrollTop } = pressed
  const container = scrollerOf(target)
  if (!container || !target.getClientRects().length) return
  const atEnd = container.scrollHeight - container.clientHeight - container.scrollTop < 2
  if (container.scrollTop !== scrollTop && !atEnd) return
  container.scrollTop += target.getBoundingClientRect().top - top
}

function scrollerOf(el) {
  return el?.closest('.drawer__body, .content')
}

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

async function revealFocusedField() {
  await nextTick()
  const field = document.activeElement
  if (!rootRef.value?.contains(field) || footerRef.value?.contains(field)) return
  if (!field.matches('input, textarea, select, :focus-visible')) return
  const container = scrollerOf(rootRef.value)
  if (!container) return
  const viewport = getViewportBounds()
  const footerTop = footerRef.value?.getBoundingClientRect().top ?? viewport.bottom
  const bounds = container.getBoundingClientRect()
  const limit = Math.min(footerTop, viewport.bottom, bounds.bottom)
  // A backend field can contain many rows. Keep the focused row and its
  // own error together without trying to fit the entire list on screen.
  const box = field.closest('.svc-list-row, .svc-port-backend-row, .base-field')?.getBoundingClientRect()
  const tabInset = parseFloat(getComputedStyle(field).scrollMarginBlockStart) || 0
  const start = Math.max(viewport.top, bounds.top + tabInset)
  const { top, bottom } = box?.height <= Math.min(200, limit - start - 16) ? box : field.getBoundingClientRect()
  if (bottom > limit - 8) container.scrollTop += bottom - limit + 8
  else if (viewport.top > 0 && top < start) container.scrollTop -= start - top + 8
}

function onViewportChange() {
  // BaseDrawer follows the visual viewport itself. Both the create page
  // and the embedded settings editor scroll inside the full-height shell.
  const root = rootRef.value
  if (!props.inDrawer && root) {
    const bounds = scrollerOf(root)?.getBoundingClientRect()
    if (bounds) {
      const inset = Math.max(0, bounds.bottom - getViewportBounds().bottom)
      root.style.setProperty('--wb-keyboard-inset', `${inset}px`)
    }
  }
  revealFocusedField()
}

async function toggleExtras() {
  extrasOpen.value = !extrasOpen.value
  if (!extrasOpen.value) return
  await nextTick()
  if (extrasOpen.value) revealBelow(extrasTrigger.value, extrasBody.value)
}

function revealPreflightResult(result) {
  const panel = result.closest('.preflight')
  // Opening the footer check runs DNS and the backend probe together.
  // Bring both results into view when they fit, without moving a user
  // who has already moved on to another field.
  if (document.activeElement === preflightBody.value) revealBelow(panel, panel, Infinity)
  else revealBelow(panel, result)
}

async function togglePreflight() {
  if (preflightOpen.value) {
    preflightOpen.value = false
    return
  }
  const invalid = Object.keys(localErrors.value).find(key => /^(entry\.(frontend_url|listen_|protocol)|backends|entry_agent_id|routing)/.test(key))
  if (invalid) return jumpToField(invalid)
  preflightOpen.value = true
  await nextTick()
  if (!preflightOpen.value || props.loading) return
  scrollToElement(preflightBody.value)
  preflightBody.value?.focus({ preventScroll: true })
  preflightPanel.value?.runQuickCheck()
}

function revealBelow(anchor, result, extent = 140) {
  const container = scrollerOf(result)
  if (!container || !anchor || result.closest('[inert]')) return
  const scroller = container.getBoundingClientRect()
  const viewport = getViewportBounds()
  const footer = footerRef.value?.getBoundingClientRect().top ?? viewport.bottom
  const limit = Math.min(footer, scroller.bottom, viewport.bottom) - 12
  const box = result.getBoundingClientRect()
  const start = Math.max(viewport.top, scroller.top)
  const room = anchor.getBoundingClientRect().top - start - 12
  const delta = Math.min(box.bottom, box.top + extent) - limit
  if (room > 0 && delta > 0) {
    pressed = null
    container.scrollTop += Math.min(room, delta)
  }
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

async function focusCloneEntry() {
  const targetField = draft.kind === 'web' ? 'entry.frontend_url' : 'entry.listen_port'
  await jumpToField(targetField)
  const selector = FIELD_FOCUS_SELECTORS[targetField]
  const el = rootRef.value?.querySelector(selector)
  if (!el) return
  const meta = draft._clone_meta
  if (draft.kind === 'web' && meta && meta.portStart >= 0 && meta.portEnd > meta.portStart && typeof el.setSelectionRange === 'function') {
    try {
      el.setSelectionRange(meta.portStart, meta.portEnd)
      return
    } catch { /* fall back to select */ }
  }
  if (typeof el.select === 'function') {
    try { el.select() } catch { /* ignore */ }
  }
}

onMounted(() => {
  if (props.mode === 'clone') {
    nextTick(() => focusCloneEntry())
  }
  if (typeof window !== 'undefined') window.addEventListener('keydown', onFormKeydown)
  window.visualViewport?.addEventListener('resize', onViewportChange)
  window.visualViewport?.addEventListener('scroll', onViewportChange)
  if (window.visualViewport) onViewportChange()
})

onBeforeUnmount(() => {
  stopPress()
  if (typeof window !== 'undefined') window.removeEventListener('keydown', onFormKeydown)
  window.visualViewport?.removeEventListener('resize', onViewportChange)
  window.visualViewport?.removeEventListener('scroll', onViewportChange)
})

// ---- Entry node facts & suggestions ----

const entryMachine = computed(() => knownAgents.value.find((agent) => agent.id === draft.entry_agent_id))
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
    items.push({ raw, label: raw, isWildcard, suffix: base })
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

const routeInfo = usePublicationRoute(draft, knownAgents, computed(() => (
  props.mode === 'edit' && !diff.value.changes.some(({ key }) => ['entry_agent_id', 'backends', 'routing'].includes(key))
    ? baselineService.value?.path
    : null
)))
const dialNodeLabel = computed(() => routeInfo.value.label)

const isSingleNodeEnv = computed(() => {
  if (props.mode === 'create' && (missingMachine.value || selectedEntryAgentWarning.value || (nodesReady.value && !draft.entry_agent_id))) return false
  if (agentsProvided.value) return shouldHideRoutingOnFirstScreen(props.agents, draft)
  if (!fleet.loaded.value) return shouldHideRoutingOnFirstScreen([], draft)
  return shouldHideRoutingOnFirstScreen(fleet.onlineAgents.value, draft)
})

const showAddressHint = computed(() => props.mode !== 'edit' || !isSingleNodeEnv.value ||
  diff.value.changes.some(({ key }) => key === 'backends'))

const selectedEntryAgentWarning = computed(() => {
  const agent = entryMachine.value
  if (!agent) return ''
  if (agent.config_blocked === 'needs_upgrade') return t('serviceWizard.backendStep.nodeNeedsUpgradeWarning')
  if (agent.status && agent.status !== 'online') return t('serviceWizard.backendStep.nodeOfflineWarning')
  return ''
})

// ---- Kind, web scene presets & quick port presets ----

function selectKind(kind) {
  const normalized = kind === 'port' ? 'port' : 'web'
  if (draft.kind === normalized) return
  presetPickerOpen.value = false
  if (normalized === 'port') {
    webTag = draft.tags_text
    draft.tags_text = portTag
  } else {
    portTag = draft.tags_text
    draft.tags_text = webTag
  }
  draft.kind = normalized
}

watch(() => [draft.listen_mode, draft.port_range_enabled], () => {
  if (portPreset.value === 'portProxy' && draft.listen_mode !== 'proxy') {
    portPreset.value = ''
    portBefore = null
  }
  keepInPlace(accessModeRef.value)
})

function rememberWebPreset(templateId, before, enabled = []) {
  const disabled = Object.entries(disabledPresetPills).filter(([key]) => !draft[key] && (before[key] || enabled.includes(key)))
  retainedPreset = { before, disabled }
  selectedTemplate.value = templateId
}

function selectWebPreset(templateId) {
  presetPickerOpen.value = false
  if (selectedTemplate.value === templateId) {
    resetActivePreset()
    return
  }
  // Explain changes from the visible settings, including an option the
  // previous preset enabled. Clearing still restores the user's own values.
  const enabled = Object.keys(disabledPresetPills).filter(key => draft[key])
  resetActivePreset()
  const before = clonePlain(draft)
  if (applyWizardTemplate(draft, templateId)) rememberWebPreset(templateId, before, enabled)
}

function resetActivePreset() {
  if (!selectedTemplate.value) return
  revertWizardTemplate(draft, selectedTemplate.value, retainedPreset?.before)
  retainedPreset = null
  selectedTemplate.value = ''
}

const activePresetPills = computed(() => {
  if (draft.kind !== 'web' || !selectedTemplate.value) return []
  const keys = []
  if (draft.frontend_protocol === 'https://') {
    keys.push('autoHttps')
    if (draft.redirect_http_to_https && draft.redirect_http_status === 301) keys.push('redirect301')
  } else keys.push('httpKept')
  if (draft.rillight_acceleration) keys.push('rillightAccel')
  for (const [field, pill] of retainedPreset?.disabled || []) {
    if (!draft[field]) keys.push(pill)
  }
  if (selectedTemplate.value === 'webEmby' && draft.proxy_redirect) keys.push('redirectRewrite')
  const tag = webScenePresets.find(item => item.id === selectedTemplate.value)?.patch.tags_text
  if (tag && tag === draft.tags_text && retainedPreset?.before.tags_text !== tag) {
    keys.push({ media: 'tagMedia', nas: 'tagNas', web: 'tagWeb' }[tag])
  }
  return keys.map((key) => t(`serviceWizard.workbench.presetPills.${key}`))
})

const corePresetLabel = computed(() => {
  if (!showTopPresets.value) return ''
  let name = ''
  if (draft.kind === 'web' && selectedTemplate.value) {
    name = t(`serviceWizard.typeStep.templates.${selectedTemplate.value}.title`)
  } else if (draft.kind === 'port' && portPreset.value) {
    const quick = PORT_QUICK_PRESETS.find((item) => item.id === portPreset.value)
    name = t(quick?.labelKey || 'serviceWizard.workbench.quickPorts.proxy')
  }
  return name ? t('serviceWizard.workbench.presetActive', { name }) : ''
})

watch([corePresetLabel, presetPickerOpen], async ([label, expanded]) => {
  const active = document.activeElement
  if (!label || expanded || !rootRef.value?.contains(active) || !active.matches('.svc-wb__preset-pill')) return
  await nextTick()
  rootRef.value?.querySelector('[data-testid="workbench-preset-banner"]')?.focus({ preventScroll: true })
})

async function clearCorePreset() {
  const id = draft.kind === 'web' ? `wizard-template-${selectedTemplate.value}` : `quick-port-${portPreset.value}`
  if (draft.kind === 'web') resetActivePreset()
  else clearPortPreset()
  presetPickerOpen.value = false
  await nextTick()
  const core = rootRef.value?.querySelector('[data-workbench-section="core"]')
  const target = core?.querySelector(`[data-testid="${id}"]`) || core?.querySelector('input:not([disabled])')
  target?.focus({ preventScroll: true })
}

function clearPortPreset() {
  if (portPreset.value === 'portProxy') {
    revertWizardTemplate(draft, 'portProxy', portBefore)
    portPreset.value = ''
    portBefore = null
    return
  }
  const preset = PORT_QUICK_PRESETS.find((item) => item.id === portPreset.value)
  if (!preset) return
  if (draft.listen_port === preset.listen_port) draft.listen_port = portBefore?.listen_port || ''
  if (draft.tags_text === preset.tags_text) draft.tags_text = portBefore?.tags_text || ''
  if (draft.port_backends[0]?.port === preset.backend_port) draft.port_backends[0].port = portBefore?.port_backends?.[0]?.port || ''
  if (draft.protocol === 'tcp') draft.protocol = portBefore?.protocol || 'tcp'
  portPreset.value = ''
  portBefore = null
}

function handlePortQuickPreset(presetId) {
  presetPickerOpen.value = false
  const resetOnly = portPreset.value === presetId
  if (portPreset.value) clearPortPreset()
  if (resetOnly) return
  const before = clonePlain(draft)
  if (applyPortQuickPreset(draft, presetId)) {
    portPreset.value = presetId
    portBefore = before
  }
}

function handlePortProxyPreset() {
  presetPickerOpen.value = false
  const resetOnly = portPreset.value === 'portProxy'
  if (portPreset.value) clearPortPreset()
  if (resetOnly) return
  const before = clonePlain(draft)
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

// Compute human-readable changes only when the diff panel or confirm modal is open.
const humanChanges = computed(() => {
  if (props.mode !== 'edit' || (!changesOpen.value && !confirmModalOpen.value)) return []
  return buildHumanReadableChanges(diff.value, {
    t,
    agents: knownAgents.value,
    egressProfiles: props.egressProfiles
  })
})

const validation = computed(() => validateComposerDraft(draft, t, originalInput.value))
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

// Server field errors stay until their field changes; skipped entirely when empty.
const heldIssues = shallowRef([])
const fieldIssues = computed(() => {
  if (!heldIssues.value.length) return []
  return heldIssues.value.filter(({ field, value }) => samePlain(value, readFieldValue(field)))
})

function holdIssues(issues) {
  heldIssues.value = issues
    .filter(({ field, message }) => field && message)
    .map(({ field, message }) => ({ field, message, value: clonePlain(readFieldValue(field)) }))
}

function readFieldValue(field) {
  let value = candidateInput.value
  for (const key of field.match(/[^.[\]]+/g) || []) {
    if (value?.[key] === undefined) break
    value = value[key]
  }
  return value
}

watch(() => fieldIssues.value.map(({ field, message }) => field + message).join(), () => {
  const el = document.activeElement
  if (!rootRef.value?.contains(el) || footerRef.value?.contains(el)) return
  const { top, bottom } = el.getBoundingClientRect()
  if (bottom > 0 && top < window.innerHeight) keepInPlace(el)
})

const mergedErrors = computed(() => {
  if (!fieldIssues.value.length) return localErrors.value
  return {
    ...localErrors.value,
    ...Object.fromEntries(fieldIssues.value.map(({ field, message }) => [field, message]))
  }
})

const customizations = computed(() => computeAdvancedGroupCustomizations(draft))

function groupBadgeCount(key) {
  if (key === 'routingRelay') {
    const egressId = Number(String(draft.egress_profile_id || '').trim())
    return Number.isInteger(egressId) && egressId > 0 ? 1 : 0
  }
  return customizations.value[key] || 0
}

const totalCustomized = computed(() => (
  advancedGroupsForKind(draft.kind).reduce((sum, key) => sum + groupBadgeCount(key),
    (draft.health_check ? 1 : 0) + (props.mode === 'create' && String(draft.name || '').trim() ? 1 : 0))
))

const advancedSummary = computed(() => {
  const parts = []
  if (draft.kind === 'web' && draft.web_backend_mode === 'plugin_provider') {
    parts.push(t('serviceWizard.guide.pluginTarget'))
  } else if (candidateInput.value.backends.length > 1) {
    parts.push(t('serviceWizard.guide.multipleTargets', { count: candidateInput.value.backends.length }))
  }
  if (totalCustomized.value) parts.push(configuredLabel(totalCustomized.value))
  return parts.join(' · ')
})

const isDirty = computed(() => (
  props.mode === 'edit'
    ? diff.value.hasChanges
    : !samePlain(draft, baselineDraft.value)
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
  if (key === 'routing' || key.startsWith('routing.') || key === 'service_agent_id') return 'core'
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
  count: groupBadgeCount(key),
  hasError: sectionHasError(key)
})))

const hasAdvancedErrors = computed(() => Boolean(
  policyProblem.value || sectionHasError('basics') || groups.value.some((group) => group.hasError)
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
    if (issues.length) holdIssues(issues.map(([field, message]) => describeServiceIssue({ field, message }, t)))
    const firstField = expandErrorSections(nextErrors)
    if (firstField) {
      jumpToField(firstField)
    }
  },
  { immediate: true, deep: true }
)

// Lightweight dirty/readiness tracking — zero per-keystroke JSON.stringify.
watch(
  () => [isDirty.value, missing.value.length, Object.keys(localErrors.value).length],
  () => {
    emit('draft-change', {
      ready: missing.value.length === 0 && Object.keys(localErrors.value).length === 0,
      dirty: isDirty.value,
      missing: missing.value,
      localErrors: localErrors.value
    })
  },
  { immediate: true }
)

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

async function jumpToField(field) {
  pressed = null
  const section = sectionForField(field)
  if (section !== 'core' || /^backends\[[1-9]/.test(field)) extrasOpen.value = true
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
  // A keyboard shortcut may leave focus on this input, with no focusin
  // event to correct scrollIntoView's layout-viewport position.
  if (target === document.activeElement) revealFocusedField()
  else target?.focus?.({ preventScroll: true })
}

// ---- Actions ----

function resetDraft() {
  initDraft()
  holdIssues([])
  emit('reset')
}

function emitDirectSave() {
  if (hasLocalValidationErrors.value || missing.value.length > 0) return
  const payload = prepareServiceEdit(baselineService.value, draft, diff.value)
  payload.version = baselineService.value?.version
  if (confirmedPlan.value?.plan_token) payload.planToken = confirmedPlan.value.plan_token
  confirmModalOpen.value = false
  conflictModalRequested.value = false
  conflictPending.value = false
  changesOpen.value = false
  emit('save', payload)
}

function emitCreate() {
  if (hasLocalValidationErrors.value || missing.value.length > 0) return
  emit('submit', {
    input: draftToServiceInput(draft, { includeCutover: false }),
    draft,
    agents: knownAgents.value
  })
}

const chooseBackends = computed(() => Boolean(latest.value) && !rebaseDraft(baselineService.value, latest.value, draft))

function rebase(choice) {
  if (!latest.value) return
  const next = rebaseDraft(baselineService.value, latest.value, draft, choice)
  if (!next) return
  baselineService.value = latest.value
  lastLoadedServiceMeta = `${latest.value.id ?? ''}:${latest.value.version ?? ''}`
  lastLoadedServiceInput = draftToServiceInput(draftFromServiceView(latest.value))
  baselineDraft.value = clonePlain(draftFromServiceView(latest.value))
  replaceDraft(next)
  placeFields()
  holdIssues([])
  confirmModalOpen.value = false
  conflictModalRequested.value = false
  conflictPending.value = false
  emit('reset')
}

function acceptSaved(view) {
  if (!view?.version || view.id !== props.service?.id) return
  baselineService.value = view
  lastLoadedServiceMeta = `${view.id ?? ''}:${view.version ?? ''}`
  lastLoadedServiceInput = draftToServiceInput(draftFromServiceView(view))
  replaceDraft(draftFromServiceView(view))
  placeFields()
  holdIssues([])
  conflictPending.value = false
  baselineDraft.value = clonePlain(draft)
}

function openConflictReview() {
  if (props.mode !== 'edit') return
  conflictModalRequested.value = true
  conflictPending.value = false
  confirmModalOpen.value = true
  retryCheck.value += 1
}

function fixCheckedField() {
  const field = checkField.value
  confirmModalOpen.value = false
  if (field) nextTick(() => jumpToField(field))
}

watch([() => props.submitError, () => props.uncertain], async ([message, uncertain]) => {
  if (!message && !uncertain) return
  if (props.mode === 'edit' && /Reopen Save to compare|再次点击保存可比较草稿/.test(message)) {
    conflictPending.value = true
  }
  await nextTick()
  const error = rootRef.value?.querySelector('[data-testid="workbench-submit-error"]')
  scrollToElement(error)
  error?.focus({ preventScroll: true })
})

let checkSeq = 0
onBeforeUnmount(() => { checkSeq += 1 })

async function loadConflictDiff(base, seq) {
  const current = await fetchService(base.id)
  if (seq !== checkSeq || !current?.version || current.version === base.version) return false
  latest.value = current
  conflictRows.value = buildHumanReadableChanges(computeServiceDiff(
    draftToServiceInput(draftFromServiceView(current)), candidateInput.value
  ), { t, agents: knownAgents.value, egressProfiles: props.egressProfiles })
  return true
}

// Runs ONLY when the edit modal opens (node move or 409 conflict) — never while typing!
watch([confirmModalOpen, retryCheck, () => (confirmModalOpen.value ? draft.cutover_mode : null)], async ([open]) => {
  const seq = ++checkSeq
  checkError.value = ''
  checkField.value = ''
  checkServiceId.value = ''
  checking.value = false
  conflictRows.value = null
  latest.value = null
  confirmedPlan.value = null
  if (!open || props.mode !== 'edit') return
  const base = baselineService.value
  if (!base?.id) return

  if (conflictModalRequested.value) {
    checking.value = true
    try {
      const loaded = await loadConflictDiff(base, seq)
      if (seq !== checkSeq) return
      if (!loaded) {
        checkError.value = protectionError({ status: 409, conflict: true }, en.value)
      }
    } catch (error) {
      if (seq !== checkSeq) return
      checkError.value = protectionError(error, en.value)
    } finally {
      if (seq === checkSeq) checking.value = false
    }
    return
  }

  if (!base.version) return
  checking.value = true
  try {
    const change = prepareServiceEdit(base, draft, diff.value)
    const result = await previewService(change.patch || change.input, {
      id: base.id,
      version: base.version,
      action: change.isMetaOnly ? 'patch' : undefined
    })
    if (seq !== checkSeq) return
    if (result?.valid === false || !result?.plan_token) {
      const issues = (result?.errors || []).map((error) => describeServiceIssue(error, t))
      const first = issues[0]
      checkField.value = first?.field || ''
      checkServiceId.value = first?.serviceId || ''
      checkError.value = first?.message || protectionError(null, en.value)
      if (issues.length) holdIssues(issues)
      return
    }
    confirmedPlan.value = result
    holdIssues([])
  } catch (error) {
    if (seq !== checkSeq) return
    checkError.value = protectionError(error, en.value)
    checkField.value = error?.fields?.[0]?.field || Object.keys(error?.fieldErrors || {})[0] || ''
    if (error?.status === 409 || error?.conflict) {
      try {
        await loadConflictDiff(base, seq)
      } catch { /* Keep the original draft if access was lost. */ }
    }
  } finally {
    if (seq === checkSeq) checking.value = false
  }
})

function handleConfirm() {
  if (!confirmModalOpen.value || props.loading || checking.value || checkError.value) return
  emitDirectSave()
}

function handlePrimarySubmit() {
  if (props.loading) return
  if (props.uncertain) {
    emit('submit')
    return
  }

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

  if (props.mode !== 'edit') {
    // Create & Clone: one-step publish directly with no confirmation modal.
    emitCreate()
    return
  }

  if (!diff.value.hasChanges) return

  // Edit: only cross-node entry migration or 409 conflict opens the focused modal.
  if (conflictPending.value) {
    openConflictReview()
    return
  }
  if (diff.value.hasNodeMove) {
    conflictModalRequested.value = false
    confirmModalOpen.value = true
    return
  }
  emitDirectSave()
}

function focusStart() {
  const root = rootRef.value
  const scroller = scrollerOf(root)
  if (scroller) scroller.scrollTop = 0
  root?.querySelector('.service-type-picker [aria-checked="true"]')?.focus({ preventScroll: true })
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
  preflightOpen,
  toggleChanges,
  getInput: () => draftToServiceInput(draft, { includeCutover: diff.value.hasNodeMove }),
  acceptSaved,
  openConflictReview,
  resetDraft,
  submit: handlePrimarySubmit,
  confirm: handleConfirm,
  focusStart,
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
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-6);
  min-width: 0;
}

.svc-wb__core :deep(.base-field__label) {
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
  font-size: var(--text-sm);
}

.svc-wb__single-node {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.6;
}

.svc-wb__single-node span { flex-shrink: 0; }
.svc-wb__single-node strong {
  font-weight: var(--font-medium);
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}

.svc-wb__preflight-body {
  padding: var(--space-4);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  min-width: 0;
  overflow-wrap: anywhere;
  scroll-margin-bottom: 6rem;
}

.svc-wb__preflight-body:focus-visible {
  outline: 2px solid var(--color-focus-ring);
  outline-offset: 2px;
}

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

.svc-wb--create .svc-wb__advanced-head {
  border-top: 0;
  border-bottom: 1px solid var(--color-border-subtle);
}

.svc-wb__advanced-head h3 { padding-top: var(--space-4); }
.svc-wb__extras { gap: 0; min-width: 0; }
.svc-wb__more {
  display: flex;
  flex: 1;
  gap: var(--space-2);
  align-items: center;
  min-width: 0;
  min-height: 2.75rem;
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
  max-width: 58%;
  text-align: end;
  overflow-wrap: anywhere;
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

@container publisher (max-width: 32rem) {
  .svc-wb__core { gap: var(--space-5); }
  .svc-wb__core :deep(:is(.base-input input, .base-select__trigger, .resource-picker__trigger)) {
    min-height: 2.75rem;
  }
  .svc-wb__core :deep(.base-field__label) { margin-bottom: var(--space-1); }
}

.svc-wb__nodes {
  display: grid;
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
  background: var(--wb-surface);
  border-top: 1px solid var(--color-border-default);
  transition: border-color var(--duration-fast) var(--ease-default);
}

.svc-wb__footer-wrap--dirty {
  z-index: 4;
  border-top-color: var(--color-primary-200);
}

.svc-wb--page {
  margin-bottom: var(--wb-keyboard-inset, 0px);
}

.svc-wb--page .svc-wb__footer-wrap {
  bottom: calc(var(--wb-keyboard-inset, 0px) - var(--content-inset-bottom, 0px));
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
  .svc-wb--page.svc-wb--edit .svc-wb__footer-wrap:not(.svc-wb__footer-wrap--dirty) { position: static; }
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
  overflow-wrap: break-word;
  word-break: normal;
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
  min-height: 1.75rem;
  flex: 1 1 12rem;
}

.svc-wb__footer-status:empty { display: none; }

.svc-wb__footer-actions {
  margin-inline-start: auto;
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-wrap: wrap;
  max-width: 100%;
}

.svc-wb__footer-actions :deep(.btn) {
  min-height: 2.75rem;
  max-width: 100%;
  white-space: normal;
  overflow-wrap: anywhere;
}

.svc-wb__dirty-summary {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
}

.svc-wb__status {
  min-width: 0;
  max-width: 100%;
  overflow-wrap: break-word;
  word-break: normal;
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
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  text-align: start;
  color: var(--color-danger-text);
  font-weight: var(--font-medium);
  background: transparent;
  border: 0;
  cursor: pointer;
  padding: var(--space-1) 0;
}

.svc-wb__status--error:hover { text-decoration: underline; }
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
  min-width: 0;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-1-5);
}

.svc-wb__missing-label {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.svc-wb__missing-chip {
  max-width: 100%;
  overflow-wrap: break-word;
  word-break: normal;
  padding: var(--space-1) var(--space-2);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-sm);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-xs);
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default),
              background-color var(--duration-fast) var(--ease-default),
              color var(--duration-fast) var(--ease-default);
}

button.svc-wb__missing-chip:hover {
  border-color: var(--color-primary-200);
  color: var(--color-primary);
  background: var(--color-primary-50);
}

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
  .svc-wb .svc-wb__footer {
    gap: var(--space-1);
  }

  .svc-wb__footer-status { flex-basis: 100%; }

  .svc-wb__footer-actions {
    width: 100%;
    justify-content: flex-end;
  }

  .svc-wb__footer-actions .svc-wb__cancel { display: none; }

  .svc-wb__footer-actions :deep(.btn--primary) {
    flex: 1 1 min-content;
  }

  .svc-wb--edit .svc-wb__footer-actions :deep(.btn) {
    flex: 1 1 0;
    min-width: 0;
    padding-inline: var(--space-1-5);
    text-wrap: balance;
  }

  .svc-wb :deep(input),
  .svc-wb :deep(textarea),
  .svc-wb :deep(button) {
    scroll-margin-block: 5rem 9rem;
  }

  .svc-wb--in-drawer {
    padding: var(--space-5) var(--space-5) 0;
  }

  .svc-wb__footer {
    padding: var(--space-2-5) var(--space-3);
  }

  .svc-wb--in-drawer .svc-wb__footer-wrap {
    margin-inline: calc(-1 * var(--space-5));
  }

  .svc-wb--in-drawer .svc-wb__changes-panel {
    padding: var(--space-2-5) var(--space-4);
  }

  .svc-wb--in-drawer .svc-wb__footer {
    padding: var(--space-4) var(--space-5) max(var(--space-4), env(safe-area-inset-bottom, 0px));
  }
}

@media (max-height: 500px) {
  .svc-wb__changes-panel { max-height: 23dvh; }
  .svc-wb .svc-wb__footer { padding-block: var(--space-1-5); }
  .svc-wb__footer-status { max-height: 5rem; overflow-y: auto; }
}
</style>
