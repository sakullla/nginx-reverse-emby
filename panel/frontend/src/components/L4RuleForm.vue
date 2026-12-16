<template>
  <form ref="formRef" class="rule-form" @submit.prevent="handleSubmit">
    <span id="l4-rule-form-tab-error-hint" class="visually-hidden">此分区有需要修正的字段</span>
    <div class="form-tabs rule-form__tabs" role="tablist" aria-label="L4 规则配置分区">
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
        :aria-describedby="tabErrors.basic ? 'l4-rule-form-tab-error-hint' : undefined"
        @click="activeTab = 'basic'"
        @keydown="onTabKeydown($event, 'basic')"
      >
        基础配置
        <span v-if="tabErrors.basic" class="form-tabs__dot form-tabs__dot--error" title="有错误" aria-hidden="true"></span>
      </button>
      <button
        :id="tabId('protocol')"
        type="button"
        role="tab"
        class="form-tabs__btn"
        data-tab="protocol"
        :class="{ 'form-tabs__btn--active': activeTab === 'protocol', 'form-tabs__btn--error': tabErrors.protocol }"
        :aria-selected="activeTab === 'protocol' ? 'true' : 'false'"
        :aria-controls="panelId('protocol')"
        :tabindex="activeTab === 'protocol' ? 0 : -1"
        :aria-describedby="tabErrors.protocol ? 'l4-rule-form-tab-error-hint' : undefined"
        @click="activeTab = 'protocol'"
        @keydown="onTabKeydown($event, 'protocol')"
      >
        转发设置
        <span v-if="tabErrors.protocol" class="form-tabs__dot form-tabs__dot--error" title="有错误" aria-hidden="true"></span>
        <span v-else-if="hasProtocolTuning" class="form-tabs__dot" title="已配置"></span>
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
    <!-- Tab 1: 基础配置 -->
    <div v-show="activeTab === 'basic'" :id="panelId('basic')" class="form-tab-panel" role="tabpanel" :aria-labelledby="tabId('basic')" data-tab-panel="basic">
      <div class="settings-card">
        <div class="section-header">
          <div>
            <h3 class="section-title">监听入口</h3>
            <p class="section-description">本机在哪个协议、地址和端口接流量</p>
          </div>
        </div>

        <div class="form-group form-group--block">
          <label class="form-label form-label--required">监听地址</label>
          <div class="protocol-input-group protocol-input-group--listen">
            <BaseSelect
              v-model="form.protocol"
              variant="embedded"
              name="protocol"
              aria-label="协议"
              class="protocol-input-group__select"
              :options="L4_PROTOCOL_OPTIONS"
              @update:model-value="handleProtocolChange"
            />
            <input
              v-model="form.listen_host"
              class="input protocol-input-group__host"
              placeholder="0.0.0.0"
            >
            <input
              v-model.number="form.listen_port"
              class="input protocol-input-group__port"
              :class="{ 'input--error': fieldErrors.listen_port }"
              type="number"
              min="1"
              max="65535"
              placeholder="25565"
              :aria-invalid="fieldErrors.listen_port ? 'true' : undefined"
              :aria-describedby="fieldErrors.listen_port ? 'l4-listen-port-error' : undefined"
              @input="onListenPortInput"
            >
          </div>
          <FieldError v-if="fieldErrors.listen_port" id="l4-listen-port-error">{{ fieldErrors.listen_port }}</FieldError>
          <p v-else class="field-hint">一般填 0.0.0.0 表示监听所有网卡</p>
        </div>

        <div v-if="supportsPortRange" class="form-row">
          <div class="form-group">
            <label class="form-label" for="l4-listen-port-end">结束端口（可选）</label>
            <input
              id="l4-listen-port-end"
              v-model="form.listen_port_end"
              data-test="listen-port-end"
              class="input"
              :class="{ 'input--error': fieldErrors.listen_port_end }"
              type="number"
              min="1"
              max="65535"
              placeholder="留空表示单端口"
              :aria-invalid="fieldErrors.listen_port_end ? 'true' : undefined"
              :aria-describedby="fieldErrors.listen_port_end ? 'l4-listen-port-end-error' : undefined"
              @input="onListenPortEndInput"
            >
            <FieldError v-if="fieldErrors.listen_port_end" id="l4-listen-port-end-error">{{ fieldErrors.listen_port_end }}</FieldError>
            <p v-else class="field-hint">填写大于起始端口的值即可启用连续端口段（最多 1000 个端口）</p>
          </div>

          <div v-if="hasPortRange" class="form-group">
            <label class="form-label">后端端口映射</label>
            <BaseSelect
              v-model="form.backend_port_mode"
              name="backend-port-mode"
              aria-label="后端端口映射"
              class="rule-form__select"
              :options="BACKEND_PORT_MODE_OPTIONS"
            />
            <p class="field-hint">偏移映射按端口差值递增；固定映射全部转发至后端端口</p>
          </div>
        </div>

        <div v-if="requiresBackends" class="form-group form-group--block">
          <div class="backends-header">
            <label class="form-label form-label--required">后端服务器</label>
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

              <div class="backend-item__main">
                <input
                  v-model="backend.address"
                  class="input backend-address-input"
                  :class="{ 'backend-address-input--flat': form.backends.length === 1, 'input--error': backendErrors[index] }"
                  :aria-invalid="backendErrors[index] ? 'true' : undefined"
                  :aria-describedby="backendErrors[index] ? `l4-backend-${index}-error` : undefined"
                  placeholder="IP:端口 或 域名:端口"
                  @input="backendErrors[index] = ''"
                  @blur="parseBackendAddress(index)"
                >
                <FieldError v-if="backendErrors[index]" :id="`l4-backend-${index}-error`">{{ backendErrors[index] }}</FieldError>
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
          <p class="field-hint">可填多台后端，多后端时按负载策略分发</p>
        </div>
      </div>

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
              v-model="tagInput"
              type="text"
              class="tag-input__field"
              placeholder="例如 game / minecraft"
              @keydown.enter.prevent="addTag"
            >
          </div>
        </div>
      </div>

      <div class="settings-card settings-card--compact settings-card--status">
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

    <!-- Tab 2: 转发设置 -->
    <div v-show="activeTab === 'protocol'" :id="panelId('protocol')" class="form-tab-panel" role="tabpanel" :aria-labelledby="tabId('protocol')" data-tab-panel="protocol">
      <div class="settings-card">
        <div class="section-header">
          <div>
            <h3 class="section-title">工作模式</h3>
            <p class="section-description">普通转发、TLS SNI 透明分流，或作为 SOCKS/HTTP 代理入口</p>
          </div>
        </div>

        <div class="field-block">
          <label class="form-label form-label--required">模式</label>
          <BaseSelect
            v-model="form.listen_mode"
            name="listen-mode"
            aria-label="模式"
            class="rule-form__select"
            :invalid="Boolean(fieldErrors.listen_mode)"
            :aria-describedby="fieldErrors.listen_mode ? 'l4-listen-mode-error' : undefined"
            :options="listenModeOptions"
            @update:model-value="handleListenModeChange"
          />
        </div>

        <FieldError v-if="fieldErrors.listen_mode" id="l4-listen-mode-error">{{ fieldErrors.listen_mode }}</FieldError>

        <template v-if="isTLSSNIMode">
          <div class="form-group">
            <label class="form-label" for="l4-sni-hosts">SNI 域名列表</label>
            <textarea
              id="l4-sni-hosts"
              v-model="form.sni_hosts_text"
              data-test="sni-hosts"
              class="input input--textarea"
              :class="{ 'input--error': fieldErrors.sni_hosts }"
              rows="3"
              placeholder="每行或逗号分隔，例如 app.example.com、*.media.example.com"
              :aria-invalid="fieldErrors.sni_hosts ? 'true' : undefined"
              :aria-describedby="fieldErrors.sni_hosts ? 'l4-sni-hosts-error' : undefined"
              @input="fieldErrors.sni_hosts = ''"
            ></textarea>
            <FieldError v-if="fieldErrors.sni_hosts" id="l4-sni-hosts-error">{{ fieldErrors.sni_hosts }}</FieldError>
            <p v-else class="field-hint">同一监听端口可配置多条不冲突的 TLS SNI 规则，无需终止 TLS</p>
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
              <span class="toggle__slider"></span>
              <span class="option-row__content">
                <span class="option-row__label">设为默认回退规则</span>
                <span class="option-row__desc">当 ClientHello SNI 未匹配同端口其他规则时转发至此规则</span>
              </span>
            </label>
          </div>
        </template>

        <div v-if="form.protocol === 'udp' && form.listen_mode === 'proxy'" class="relay-alert relay-alert--warning">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/>
            <line x1="12" y1="9" x2="12" y2="13"/>
            <line x1="12" y1="17" x2="12.01" y2="17"/>
          </svg>
          <span>UDP SOCKS5 入口依赖同监听地址、同端口的 TCP SOCKS5 入口规则完成认证与 UDP ASSOCIATE</span>
        </div>

        <template v-if="isProxyEntryAuthAvailable">
          <div class="option-list">
            <label class="option-row" :class="{ 'option-row--active': form.proxy_entry_auth.enabled }">
              <input
                v-model="form.proxy_entry_auth.enabled"
                type="checkbox"
                class="toggle__input"
              >
              <span class="toggle__slider"></span>
              <span class="option-row__content">
                <span class="option-row__label">启用入口认证</span>
                <span class="option-row__desc">为 SOCKS / HTTP 代理入口配置用户名密码</span>
              </span>
            </label>
          </div>

          <div v-if="form.proxy_entry_auth.enabled" class="form-row">
            <div class="form-group">
              <label class="form-label">用户名</label>
              <input v-model="form.proxy_entry_auth.username" class="input" autocomplete="off">
            </div>
            <div class="form-group">
              <label class="form-label">密码</label>
              <input v-model="form.proxy_entry_auth.password" class="input" type="password" autocomplete="new-password">
            </div>
          </div>
        </template>
      </div>

      <div v-if="form.protocol === 'tcp'" class="settings-card">
        <div class="section-header">
          <div>
            <h3 class="section-title">PROXY Protocol</h3>
            <p class="section-description">从前置拿到真实 IP，或继续传给上游</p>
          </div>
        </div>

        <div class="option-list">
          <label class="option-row" :class="{ 'option-row--active': form.tuning.proxy_protocol.decode }">
            <input
              v-model="form.tuning.proxy_protocol.decode"
              type="checkbox"
              class="toggle__input"
            >
            <span class="toggle__slider"></span>
            <span class="option-row__content">
              <span class="option-row__label">接收 PROXY Protocol</span>
              <span class="option-row__desc">从客户端 / 前置代理解析真实 IP</span>
            </span>
          </label>

          <label class="option-row" :class="{ 'option-row--active': form.tuning.proxy_protocol.send }">
            <input
              v-model="form.tuning.proxy_protocol.send"
              type="checkbox"
              class="toggle__input"
            >
            <span class="toggle__slider"></span>
            <span class="option-row__content">
              <span class="option-row__label">发送到上游</span>
              <span class="option-row__desc">向后端传递客户端真实 IP</span>
            </span>
          </label>
        </div>

        <div v-if="form.tuning.proxy_protocol.decode || form.trusted_peers_text" class="form-group">
          <label class="form-label" for="l4-proxy-trusted-peers">可信代理来源 (Trusted Peers)</label>
          <textarea
            id="l4-proxy-trusted-peers"
            v-model="form.trusted_peers_text"
            data-test="proxy-protocol-trusted-peers"
            class="input input--textarea"
            rows="2"
            placeholder="每行或逗号分隔 IP / CIDR，例如 10.0.0.0/8, 127.0.0.1/32"
          ></textarea>
          <p class="field-hint">仅对来自可信前置代理的 PROXY Protocol 源 IP 在策略评估时生效</p>
        </div>
      </div>

      <div class="settings-card">
        <div class="section-header">
          <div>
            <h3 class="section-title">转发出口</h3>
            <p class="section-description">多后端时怎么挑，以及连后端时从哪出站</p>
          </div>
        </div>

        <div class="form-group">
          <label class="form-label">代理访问日志</label>
          <BaseSelect
            v-model="form.access_log_mode"
            name="l4-access-log-mode"
            aria-label="代理访问日志"
            :options="ACCESS_LOG_MODE_OPTIONS"
          />
          <p class="field-hint">默认跟随节点全局设置，可按规则单独开启或关闭（不影响 Prometheus 指标）</p>
        </div>

        <div class="form-row">
          <div class="form-group">
            <label class="form-label">负载均衡策略</label>
            <BaseSelect
              v-model="form.load_balancing.strategy"
              name="load-balancing-strategy"
              aria-label="负载均衡策略"
              class="rule-form__select"
              :options="LB_STRATEGY_OPTIONS"
              @update:model-value="handleStrategyChange"
            />
            <p class="field-hint">多后端时生效</p>
          </div>

          <div class="form-group">
            <label class="form-label">出口 Profile</label>
            <BaseSelect
              v-model="egressProfileModel"
              name="egress-profile"
              aria-label="出口 Profile"
              class="rule-form__select"
              :options="egressProfileOptions"
            />
            <p class="field-hint">只影响这台 Agent 去连后端时怎么出站，不影响用户入口</p>
          </div>
        </div>
      </div>

      <InlinePluginCapabilityCard
        v-model="form.policy_ref"
        data-test="l4-plugin-capabilities"
        title="安全防护插件 (IP 策略 / 限流)"
        description="查看官方 L4 防护插件状态，支持一键安装/启用、直接绑定策略或打开插件页（插件未安装或市场不可用不影响保存规则）"
        :plugin-ids="L4_SECURITY_PLUGIN_IDS"
        :agent-id="resolvedAgentId"
        extension-point="l4.accept"
        bindable
      />
    </div>

    <!-- Tab 3: Relay 配置 -->
    <div v-show="activeTab === 'relay'" :id="panelId('relay')" class="form-tab-panel" role="tabpanel" :aria-labelledby="tabId('relay')" data-tab-panel="relay">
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
        <span>现在是直连，{{ form.protocol === 'udp' ? 'UDP' : 'TCP' }} 流量不经过 Relay，直接到后端</span>
      </div>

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
      <FieldError v-if="error" block class="rule-form__submit-error">{{ error }}</FieldError>
      <button
        type="button"
        class="btn btn--secondary"
        :disabled="isSubmitting"
        @click="emit('cancel')"
      >
        取消
      </button>
      <button
        type="submit"
        class="btn btn--primary rule-form__submit"
        :disabled="isSubmitting"
        :aria-busy="isSubmitting ? 'true' : undefined"
      >
        <span v-if="isSubmitting" class="spinner spinner--sm" aria-hidden="true"></span>
        <span>{{ isEdit ? '保存修改' : '创建规则' }}</span>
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
import { computed, inject, nextTick, ref, useId, watch } from 'vue'
import { routerKey } from 'vue-router'
import { useCreateL4Rule, useUpdateL4Rule } from '../hooks/useL4Rules'
import { useAllRelayListeners } from '../hooks/useRelayListeners'
import { useEgressProfiles } from '../hooks/useEgressProfiles'
import { useDirtySnapshot, useUnsavedGuard } from '../composables/useUnsavedGuard'
import { locale } from '../i18n'
import { useAutoI18n } from '../i18n/domTranslator'
import RelayChainInput from './RelayChainInput.vue'
import BaseSelect from './base/BaseSelect.vue'
import ConfirmDialog from './base/ConfirmDialog.vue'
import FieldError from './base/FieldError.vue'
import InlinePluginCapabilityCard from './plugins/InlinePluginCapabilityCard.vue'
import { buildProxyEntryAuthPayload } from './l4/proxyEntryAuth'
import { getDefaultTuning, mergeTuning, normalizeTrustedPeersList, resetTuningForProtocol } from './l4/tuningState'

const L4_SECURITY_PLUGIN_IDS = ['ip-policy', 'rate-limit']

const L4_PROTOCOL_OPTIONS = [
  { value: 'tcp', label: 'TCP' },
  { value: 'udp', label: 'UDP' }
]

const BACKEND_PORT_MODE_OPTIONS = [
  { value: 'offset', label: '偏移映射 (端口一一对应)' },
  { value: 'fixed', label: '固定映射 (全部映射至后端端口)' }
]

const MAX_L4_PORT_RANGE_COUNT = 1000

const LB_STRATEGY_OPTIONS = [
  { value: 'adaptive', label: '自适应 (Adaptive)' },
  { value: 'round_robin', label: '轮询 (Round Robin)' },
  { value: 'random', label: '随机 (Random)' }
]

const props = defineProps({
  initialData: { type: Object, default: null },
  l4Rules: { type: Array, default: () => [] },
  agentId: { type: [String, Object], required: true }
})
const emit = defineEmits(['success', 'cancel', 'dirty-change', 'navigate-listeners'])

const router = inject(routerKey, null)
const tabIdPrefix = `l4-rule-form-${useId()}`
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

const ACCESS_LOG_MODE_OPTIONS = computed(() => [
  { value: 'inherit', label: locale.value === 'en-US' ? 'Follow Global Default' : '跟随全局默认' },
  { value: 'enabled', label: locale.value === 'en-US' ? 'On' : '开启' },
  { value: 'disabled', label: locale.value === 'en-US' ? 'Off' : '关闭' },
])

const form = ref(createFormState(props.initialData))

const activeTab = ref('basic')
const tagInput = ref('')
const error = ref('')
const fieldErrors = ref({ listen_port: '', listen_port_end: '', listen_mode: '', sni_hosts: '' })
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

const tabErrors = computed(() => ({
  basic: Boolean(fieldErrors.value.listen_port || fieldErrors.value.listen_port_end) || backendErrors.value.some(Boolean),
  protocol: Boolean(fieldErrors.value.listen_mode || fieldErrors.value.sni_hosts),
  relay: false
}))

const TAB_ORDER = ['basic', 'protocol', 'relay']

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

async function focusFirstInvalidField() {
  const firstTab = TAB_ORDER.find((tab) => tabErrors.value[tab])
  if (firstTab) activeTab.value = firstTab
  await nextTick()
  const panel = formRef.value?.querySelector?.(`[data-tab-panel="${activeTab.value}"]`) || formRef.value
  const field = panel?.querySelector?.('[aria-invalid="true"]')
  if (!field) return
  if (typeof field.scrollIntoView === 'function') {
    field.scrollIntoView({ block: 'center', behavior: 'smooth' })
  }
  field.focus?.({ preventScroll: true })
}

function describeSubmitError(err) {
  const message = err?.response?.data?.message || err?.message || (typeof err === 'string' ? err : '')
  return String(message || '').trim() || '保存失败，请稍后重试'
}

function resetBackendErrors() {
  backendErrors.value = form.value.backends.map(() => '')
}

function onListenPortInput() {
  if (fieldErrors.value.listen_port) fieldErrors.value.listen_port = ''
  if (fieldErrors.value.listen_port_end) fieldErrors.value.listen_port_end = ''
  updateAutoTags()
}

function onListenPortEndInput() {
  if (fieldErrors.value.listen_port_end) fieldErrors.value.listen_port_end = ''
  updateAutoTags()
}

function handleListenModeChange() {
  fieldErrors.value.listen_mode = ''
  fieldErrors.value.sni_hosts = ''
  if (form.value.listen_mode !== 'tcp') {
    form.value.listen_port_end = ''
    fieldErrors.value.listen_port_end = ''
  }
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

const hasTuningChanges = computed(() => {
  const defaults = getDefaultTuning(form.value.protocol)
  const t = form.value.tuning
  return (
    t.proxy_protocol.decode !== defaults.proxy_protocol.decode ||
    t.proxy_protocol.send !== defaults.proxy_protocol.send ||
    parsedTrustedPeers.value.length > 0
  )
})

const isProxyEntry = computed(() => form.value.listen_mode === 'proxy')
const isTLSSNIMode = computed(() => form.value.listen_mode === 'tls_sni')
const isProxyEntryAuthAvailable = computed(() => form.value.listen_mode === 'proxy')
const requiresBackends = computed(() => !isProxyEntry.value)
const supportsPortRange = computed(() => form.value.listen_mode === 'tcp')
const hasPortRange = computed(() => {
  if (!supportsPortRange.value) return false
  const start = Number(form.value.listen_port)
  const end = Number(form.value.listen_port_end)
  return Number.isInteger(end) && end > 0 && (!Number.isInteger(start) || end > start)
})
const listenModeOptions = computed(() => {
  if (form.value.protocol === 'udp') {
    return [
      { value: 'tcp', label: 'UDP 转发' },
      { value: 'proxy', label: 'SOCKS / HTTP 代理' }
    ]
  }
  return [
    { value: 'tcp', label: 'TCP 转发' },
    { value: 'tls_sni', label: 'TLS SNI 透明分流' },
    { value: 'proxy', label: 'SOCKS / HTTP 代理' }
  ]
})
const filteredEgressProfiles = computed(() => enabledEgressProfiles.value.filter((profile) => {
  if (String(form.value.protocol).toLowerCase() !== 'udp') return true
  return profile.type !== 'http'
}))
const egressProfileOptions = computed(() => [
  { value: '0', label: 'Direct' },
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

const hasProtocolTuning = computed(() => {
  return (
    hasTuningChanges.value ||
    isProxyEntry.value ||
    isTLSSNIMode.value ||
    selectedEgressProfileID.value != null ||
    Boolean(form.value.policy_ref?.id)
  )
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
  return selectedRelayListeners.value[0] ?? null
})
const relayObfsUnsupportedReason = computed(() => {
  const layers = getRelayLayers(form.value)
  if (!layers.length || !layers[0]?.length) {
    return '当前为直连模式，此选项不会生效'
  }
  if (form.value.protocol !== 'tcp') {
    return 'UDP Relay 不支持隐私增强'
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

watch(() => props.initialData, (value) => {
  form.value = createFormState(value)
  tagInput.value = ''
  dragState.value = { from: -1, to: -1 }
  error.value = ''
  fieldErrors.value = { listen_port: '', listen_port_end: '', listen_mode: '', sni_hosts: '' }
  resetBackendErrors()
  activeTab.value = 'basic'
  markClean()
}, { immediate: true })

watch(() => form.value.protocol, (newProto) => {
  form.value.tuning = resetTuningForProtocol(form.value.tuning, newProto)
  if (newProto === 'udp') {
    form.value.trusted_peers_text = ''
    form.value.relay_obfs = false
    if (form.value.listen_mode === 'tls_sni') {
      form.value.listen_mode = 'tcp'
    }
  }
})

watch(() => form.value.listen_mode, (mode, previousMode) => {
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

function isL4AutoTag(t) {
  return t === 'TCP' || t === 'UDP' || /^:\d+(-\d+)?$/.test(t) ||
    /^(TCP|UDP) 监听端口 \d+/.test(t) ||
    t.startsWith('监听端口') || t.startsWith('上游端口') ||
    LB_TAG_SET.has(t) ||
    LISTEN_MODE_LABEL_SET.has(t) ||
    t === 'Relay'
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
  const listenPortEnd = supportsPortRange.value ? Number(form.value.listen_port_end) : 0
  const portTag = formatPortAutoTag(listenPort, listenPortEnd)
  const lbTag = LB_TAG_MAP[form.value.load_balancing.strategy]
  const modeTag = getListenModeTag(form.value.listen_mode, form.value.protocol)
  const relayTag = (Array.isArray(form.value.relay_layers) && form.value.relay_layers.length > 0) ? 'Relay' : null
  form.value.tags = form.value.tags.filter(t => !isL4AutoTag(t))
  const sysTags = [
    protocol,
    ...(portTag ? [portTag] : []),
    ...(lbTag ? [lbTag] : []),
    modeTag,
    ...(relayTag ? [relayTag] : []),
  ]
  form.value.tags = [...sysTags, ...form.value.tags]
}

function handleProtocolChange() {
  if (!isEdit.value) updateAutoTags()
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
  const rawPortEnd = form.value.listen_port_end
  const parsedPortEnd = supportsPortRange.value && rawPortEnd !== '' && rawPortEnd != null ? Number(rawPortEnd) : 0
  const listenPortEnd = parsedPortEnd > listenPort ? parsedPortEnd : 0
  const portTag = formatPortAutoTag(listenPort, listenPortEnd)
  const lbTag = LB_TAG_MAP[form.value.load_balancing.strategy]
  const modeTag = getListenModeTag(form.value.listen_mode, form.value.protocol)
  const relayTag = (Array.isArray(form.value.relay_layers) && form.value.relay_layers.length > 0) ? 'Relay' : null
  const userTags = form.value.tags.filter(t => !isL4AutoTag(t))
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
    const t = form.value.tuning
    const isUdp = form.value.protocol === 'udp'
    payload.tuning = {
      proxy_protocol: {
        decode: isUdp ? false : Boolean(t.proxy_protocol.decode),
        send: isUdp ? false : Boolean(t.proxy_protocol.send),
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
  fieldErrors.value = { listen_port: '', listen_port_end: '', listen_mode: '', sni_hosts: '' }
  backendErrors.value = form.value.backends.map(() => '')
  form.value.backends.forEach((_, index) => parseBackendAddress(index))

  const validationErrors = []
  const rawPort = form.value.listen_port
  const listenPort = rawPort === '' || rawPort == null ? NaN : Number(rawPort)
  if (!Number.isInteger(listenPort) || listenPort < 1 || listenPort > 65535) {
    fieldErrors.value.listen_port = '监听端口必须在 1-65535 之间'
    validationErrors.push(fieldErrors.value.listen_port)
  }

  const rawPortEnd = form.value.listen_port_end
  let listenPortEnd = 0
  if (supportsPortRange.value && rawPortEnd !== '' && rawPortEnd != null) {
    listenPortEnd = Number(rawPortEnd)
    if (!Number.isInteger(listenPortEnd) || listenPortEnd < 1 || listenPortEnd > 65535) {
      fieldErrors.value.listen_port_end = '结束端口必须在 1-65535 之间'
      validationErrors.push(fieldErrors.value.listen_port_end)
    } else if (Number.isInteger(listenPort) && listenPortEnd < listenPort) {
      fieldErrors.value.listen_port_end = '结束端口不能小于起始端口'
      validationErrors.push(fieldErrors.value.listen_port_end)
    } else if (Number.isInteger(listenPort) && (listenPortEnd - listenPort + 1) > MAX_L4_PORT_RANGE_COUNT) {
      fieldErrors.value.listen_port_end = `端口段最多支持 ${MAX_L4_PORT_RANGE_COUNT} 个连续端口`
      validationErrors.push(fieldErrors.value.listen_port_end)
    }
  }

  const validBackends = form.value.backends.filter(b => b.host && b.port)
  if (requiresBackends.value && validBackends.length === 0) {
    backendErrors.value = form.value.backends.map(() => '请填写有效的 IP:端口 或 域名:端口')
    validationErrors.push('至少需要一个有效的后端服务器')
  } else if (
    supportsPortRange.value
    && Number.isInteger(listenPort)
    && listenPortEnd > listenPort
    && form.value.backend_port_mode !== 'fixed'
  ) {
    const span = listenPortEnd - listenPort
    form.value.backends.forEach((b, index) => {
      if (b.host && b.port && (Number(b.port) + span > 65535)) {
        backendErrors.value[index] = `偏移映射后端口超出 65535（${b.port}+${span}）`
        validationErrors.push(backendErrors.value[index])
      }
    })
  }

  if (!samePortTCPProxyRule.value) {
    fieldErrors.value.listen_mode = '需要先维护同端口 TCP SOCKS5 入口规则'
    validationErrors.push(fieldErrors.value.listen_mode)
  }

  if (isTLSSNIMode.value) {
    const hosts = normalizeSNIHostsList(form.value.sni_hosts_text)
    if (hosts.length === 0 && !form.value.sni_default) {
      fieldErrors.value.sni_hosts = 'TLS SNI 模式至少需要填写一个 SNI 域名，或启用默认回退规则'
      validationErrors.push(fieldErrors.value.sni_hosts)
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
    // API failures are also toasted by useL4Rules; keep the form open and show the reason inline.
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
  border-radius: var(--radius-xl);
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

.field-hint,
.form-help-text {
  margin: 0.25rem 0 0;
  font-size: 0.75rem;
  color: var(--color-text-muted);
  line-height: 1.45;
}

.form-help-text {
  color: var(--color-text-tertiary);
}

.form-group--block {
  display: block;
  width: 100%;
}

.form-group--block + .form-group--block {
  margin-top: 0.55rem;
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
  box-sizing: border-box;
  height: 32px;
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

/* 协议 + 地址 + 端口：一体控件，与弹窗内容区对齐拉满 */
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

.protocol-input-group__port {
  width: 5.5rem;
  flex-shrink: 0;
  min-height: 2.5rem;
  height: auto;
  border: none;
  border-left: 1px solid var(--color-border-subtle);
  border-radius: 0;
  box-shadow: none;
  background: transparent;
  text-align: center;
  font-variant-numeric: tabular-nums;
}

.protocol-input-group__port:focus {
  border-color: transparent;
  box-shadow: none;
  background: color-mix(in srgb, var(--color-primary-subtle) 35%, transparent);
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

.backend-item__main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
}

.backend-address-input {
  flex: 1;
  min-width: 0;
}

.backend-address-input--flat {
  min-height: 2.5rem;
  height: auto;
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

.toggle {
  display: flex;
  align-items: flex-start;
  gap: 0.55rem;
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
  gap: 0.75rem;
  margin-top: 0.7rem;
  padding-top: 0.7rem;
  border-top: 1px solid var(--color-border-subtle);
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
  .form-row {
    grid-template-columns: 1fr;
  }

  .section-header--split {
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

  .form-tab-panel {
    gap: 0.55rem;
  }

  /* 窄屏仍保持协议/地址/端口同一行，避免端口单独占满一行 */
  .protocol-input-group--listen {
    flex-wrap: nowrap;
  }

  .protocol-input-group__select,
  .input--protocol {
    min-width: 4.25rem;
    font-size: 0.75rem;
  }

  .protocol-input-group__port {
    width: 4.75rem;
    border-left: 1px solid var(--color-border-subtle);
    border-top: none;
  }
}

.input--textarea {
  height: auto;
  min-height: 4rem;
  padding: 0.5rem 0.65rem;
  resize: vertical;
  font-family: var(--font-mono);
  font-size: 0.8125rem;
  line-height: 1.45;
}
</style>
