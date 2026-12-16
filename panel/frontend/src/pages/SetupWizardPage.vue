<template>
  <div class="setup-page">
    <aside class="setup-hero" aria-hidden="true">
      <div class="setup-hero__grid"></div>
      <div class="setup-hero__glow"></div>
      <div class="setup-hero__inner">
        <div class="setup-hero__brand">
          <span class="setup-hero__logo"><BrandMark /></span>
          <span class="setup-hero__name">NRE</span>
        </div>
        <div class="setup-hero__copy">
          <p class="setup-hero__headline">首次运行，<br>三步完成初始化。</p>
          <p class="setup-hero__lede">无需提前手写环境变量文件。核验启动日志中的一次性初始化码后，控制面将自动持久化安全凭证并启用 Secret Vault。</p>
        </div>
        <ol class="setup-hero__steps">
          <li>
            <span class="setup-hero__step-num">1</span>
            <span>从容器或进程启动日志获取一次性初始化码</span>
          </li>
          <li>
            <span class="setup-hero__step-num">2</span>
            <span>自动生成或自定义面板访问令牌与节点注册令牌</span>
          </li>
          <li>
            <span class="setup-hero__step-num">3</span>
            <span>保存凭证并进入控制台，初始化向导将永久关闭</span>
          </li>
        </ol>
      </div>
    </aside>

    <main class="setup-main">
      <div v-if="themeContext" class="setup-toolbar">
        <ThemeSelector />
      </div>

      <div v-if="!completedTokens" class="setup-card" data-testid="setup-form-card">
        <div class="setup-card__header">
          <div class="setup-card__mark"><BrandMark /></div>
          <h1 class="setup-card__title">首次初始化向导</h1>
          <p class="setup-card__subtitle">输入启动日志中输出的一次性初始化码以激活控制面</p>
        </div>

        <form class="setup-form" @submit.prevent="handleSubmit">
          <div class="form-group">
            <label for="setup-code-input" class="setup-label">一次性初始化码</label>
            <input
              id="setup-code-input"
              v-model="setupCode"
              type="text"
              class="input input--mono"
              :class="{ 'input--error': error }"
              data-testid="setup-code-input"
              placeholder="粘贴启动日志中的 32 位十六进制初始化码"
              :disabled="submitting"
              autocomplete="off"
              spellcheck="false"
              autofocus
              :aria-invalid="error ? 'true' : undefined"
              :aria-describedby="error ? 'setup-error' : 'setup-code-hint'"
            />
            <p id="setup-code-hint" class="setup-hint">
              查看方式：执行 <code>docker logs nginx-reverse-emby</code> 或查看服务启动标准输出中的 <code>One-time Setup Code</code>。
            </p>
          </div>

          <div class="setup-mode">
            <label class="setup-mode__option" :class="{ 'setup-mode__option--active': tokenMode === 'auto' }">
              <input v-model="tokenMode" type="radio" value="auto" :disabled="submitting" data-testid="setup-mode-auto" />
              <span>
                <strong>自动生成随机令牌</strong>
                <small>推荐：为面板登录与节点注册分别生成 256 位随机密钥</small>
              </span>
            </label>
            <label class="setup-mode__option" :class="{ 'setup-mode__option--active': tokenMode === 'custom' }">
              <input v-model="tokenMode" type="radio" value="custom" :disabled="submitting" data-testid="setup-mode-custom" />
              <span>
                <strong>自定义令牌</strong>
                <small>可自定义面板访问令牌或节点注册令牌（至少 16 位，留空则自动生成）</small>
              </span>
            </label>
          </div>

          <div v-if="tokenMode === 'custom'" class="setup-custom-fields" data-testid="setup-custom-fields">
            <div class="form-group">
              <label for="setup-panel-token" class="setup-label">面板访问令牌（可选）</label>
              <div class="input-wrap">
                <input
                  id="setup-panel-token"
                  v-model="customPanelToken"
                  :type="revealCustom ? 'text' : 'password'"
                  class="input input--with-action"
                  data-testid="setup-panel-token-input"
                  placeholder="留空自动生成，至少 16 位字符"
                  :disabled="submitting"
                  autocomplete="new-password"
                />
                <button
                  type="button"
                  class="reveal-btn"
                  @click="revealCustom = !revealCustom"
                >
                  {{ revealCustom ? '隐藏' : '显示' }}
                </button>
              </div>
            </div>
            <div class="form-group">
              <label for="setup-register-token" class="setup-label">节点注册令牌（可选）</label>
              <input
                id="setup-register-token"
                v-model="customRegisterToken"
                :type="revealCustom ? 'text' : 'password'"
                class="input"
                data-testid="setup-register-token-input"
                placeholder="留空自动生成，至少 16 位字符"
                :disabled="submitting"
                autocomplete="new-password"
              />
            </div>
          </div>

          <FieldError v-if="error" id="setup-error" class="setup-error" data-testid="setup-error">{{ error }}</FieldError>

          <button type="submit" class="btn btn--primary btn--lg btn--full" data-testid="setup-submit" :disabled="submitting">
            <span v-if="submitting" class="spinner spinner--sm"></span>
            <span v-else>完成初始化</span>
          </button>
        </form>
      </div>

      <div v-else class="setup-card setup-card--done" data-testid="setup-complete-card">
        <div class="setup-card__header">
          <div class="setup-done-badge" aria-hidden="true">
            <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
              <polyline points="20 6 9 17 4 12" />
            </svg>
          </div>
          <h1 class="setup-card__title">初始化已完成</h1>
          <p class="setup-card__subtitle">凭证已安全写入数据目录的 <code>bootstrap.json</code>（权限 0600），并已自动为你登录。</p>
        </div>

        <div class="setup-warning" role="alert">
          以下令牌仅在此处展示一次，关闭页面后将无法再次直接查看，请立即复制保存。
        </div>

        <div class="token-cards">
          <div class="token-card">
            <div class="token-card__head">
              <span class="token-card__label">面板访问令牌（Panel Token）</span>
              <button
                type="button"
                class="btn btn--secondary btn--sm"
                data-testid="copy-panel-token"
                @click="copyTokenValue('panel', completedTokens.panel_token)"
              >
                {{ copiedKey === 'panel' ? '已复制' : '复制' }}
              </button>
            </div>
            <code class="token-card__value" data-testid="generated-panel-token">{{ completedTokens.panel_token }}</code>
          </div>

          <div class="token-card">
            <div class="token-card__head">
              <span class="token-card__label">节点注册令牌（Register Token）</span>
              <button
                type="button"
                class="btn btn--secondary btn--sm"
                data-testid="copy-register-token"
                @click="copyTokenValue('register', completedTokens.register_token)"
              >
                {{ copiedKey === 'register' ? '已复制' : '复制' }}
              </button>
            </div>
            <code class="token-card__value" data-testid="generated-register-token">{{ completedTokens.register_token }}</code>
          </div>
        </div>

        <button
          type="button"
          class="btn btn--primary btn--lg btn--full"
          data-testid="enter-panel-btn"
          @click="enterPanel"
        >
          进入控制台
        </button>
      </div>
    </main>
  </div>
</template>

<script setup>
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { completeSetup, fetchSetupStatus } from '../api/setup'
import { markSetupCompleted } from '../router'
import { useAuthState } from '../context/useAuthState'
import { useOptionalTheme } from '../context/ThemeContext'
import { copyText } from '../utils/clipboard'
import { messageStore } from '../stores/messages'
import BrandMark from '../components/base/BrandMark.vue'
import FieldError from '../components/base/FieldError.vue'
import ThemeSelector from '../components/base/ThemeSelector.vue'

const router = useRouter()
const themeContext = useOptionalTheme()
const { clearCredentials, setToken } = useAuthState()

const setupCode = ref('')
const tokenMode = ref('auto')
const customPanelToken = ref('')
const customRegisterToken = ref('')
const revealCustom = ref(false)
const submitting = ref(false)
const error = ref('')
const completedTokens = ref(null)
const copiedKey = ref('')
let copyResetTimer = null

onBeforeUnmount(() => {
  if (copyResetTimer) {
    clearTimeout(copyResetTimer)
    copyResetTimer = null
  }
})

onMounted(async () => {
  const status = await fetchSetupStatus()
  if (status?.ok && !status.setup_required && !completedTokens.value) {
    markSetupCompleted()
    router.replace({ name: 'login' }).catch(() => {})
  }
})

function formatSetupError(err) {
  const code = err?.code || err?.response?.data?.code
  if (code === 'invalid_setup_code') return '初始化码无效，请核对启动日志后重试'
  if (code === 'too_many_attempts') return '尝试次数过多，请稍后再试'
  if (code === 'setup_already_completed') return '初始化已完成，请前往登录页'
  return err?.response?.data?.message || err?.message || '初始化失败，请重试'
}

async function handleSubmit() {
  if (submitting.value) return
  error.value = ''

  const code = setupCode.value.trim()
  if (!code) {
    error.value = '请输入一次性初始化码'
    return
  }

  const payload = { setup_code: code }
  if (tokenMode.value === 'custom') {
    const panelToken = customPanelToken.value.trim()
    const registerToken = customRegisterToken.value.trim()
    if (panelToken && panelToken.length < 16) {
      error.value = '自定义面板访问令牌长度至少需要 16 位字符'
      return
    }
    if (registerToken && registerToken.length < 16) {
      error.value = '自定义节点注册令牌长度至少需要 16 位字符'
      return
    }
    if (panelToken) payload.panel_token = panelToken
    if (registerToken) payload.register_token = registerToken
  }

  submitting.value = true
  try {
    const res = await completeSetup(payload)
    markSetupCompleted()
    clearCredentials()
    if (res?.panel_token) {
      setToken(res.panel_token)
    }
    completedTokens.value = {
      panel_token: res?.panel_token || '',
      register_token: res?.register_token || ''
    }
  } catch (err) {
    error.value = formatSetupError(err)
  } finally {
    submitting.value = false
  }
}

async function copyTokenValue(key, value) {
  if (!value) return
  const result = await copyText(value)
  if (result.ok) {
    copiedKey.value = key
    messageStore.success('已复制到剪贴板')
    if (copyResetTimer) clearTimeout(copyResetTimer)
    copyResetTimer = setTimeout(() => {
      copiedKey.value = ''
      copyResetTimer = null
    }, 1800)
    return
  }
  messageStore.error(result.error || '复制失败，请手动复制')
}

async function enterPanel() {
  await router.push({ name: 'dashboard' })
}
</script>

<style scoped>
.setup-page {
  min-height: 100dvh;
  display: grid;
  grid-template-columns: minmax(0, 1.05fr) minmax(0, 1fr);
  background: var(--color-bg-canvas);
}

.setup-hero {
  position: relative;
  overflow: hidden;
  margin: var(--space-3);
  border-radius: var(--radius-3xl);
  background: #0b0b14;
  color: #f4f4f8;
  isolation: isolate;
}

.setup-hero__grid {
  position: absolute;
  inset: 0;
  background-image:
    linear-gradient(rgb(255 255 255 / 0.05) 1px, transparent 1px),
    linear-gradient(90deg, rgb(255 255 255 / 0.05) 1px, transparent 1px);
  background-size: 44px 44px;
  -webkit-mask-image: radial-gradient(ellipse 80% 70% at 30% 40%, #000 20%, transparent 75%);
  mask-image: radial-gradient(ellipse 80% 70% at 30% 40%, #000 20%, transparent 75%);
  z-index: -1;
}

.setup-hero__glow {
  position: absolute;
  inset: -20% -10% auto auto;
  width: 80%;
  height: 90%;
  background:
    radial-gradient(closest-side, rgb(109 106 245 / 0.55), transparent),
    radial-gradient(closest-side at 70% 70%, rgb(34 184 207 / 0.35), transparent);
  filter: blur(40px);
  z-index: -1;
}

.setup-hero__inner {
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  gap: var(--space-10);
  height: 100%;
  padding: clamp(2rem, 4vw, 3.5rem);
  box-sizing: border-box;
}

.setup-hero__brand {
  display: flex;
  align-items: center;
  gap: var(--space-3);
}

.setup-hero__logo {
  display: flex;
  width: 36px;
  height: 36px;
  border-radius: var(--radius-lg);
  background: var(--color-brand-bg);
  color: #fff;
  box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.3), 0 8px 24px -6px rgb(109 106 245 / 0.6);
}

.setup-hero__name {
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
  letter-spacing: -0.02em;
}

.setup-hero__headline {
  margin: 0;
  font-size: clamp(1.9rem, 3.2vw, 2.75rem);
  font-weight: var(--font-bold);
  line-height: 1.15;
  letter-spacing: -0.035em;
  background: linear-gradient(180deg, #ffffff 30%, rgb(255 255 255 / 0.6));
  -webkit-background-clip: text;
  background-clip: text;
  color: transparent;
}

.setup-hero__lede {
  max-width: 28rem;
  margin: var(--space-4) 0 0;
  color: rgb(244 244 248 / 0.66);
  font-size: var(--text-base);
  line-height: 1.65;
}

.setup-hero__steps {
  display: grid;
  gap: var(--space-3);
  margin: 0;
  padding: 0;
  list-style: none;
  color: rgb(244 244 248 / 0.85);
  font-size: var(--text-sm);
}

.setup-hero__steps li {
  display: flex;
  align-items: center;
  gap: var(--space-3);
}

.setup-hero__step-num {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  flex-shrink: 0;
  border-radius: var(--radius-full);
  background: rgb(255 255 255 / 0.1);
  border: 1px solid rgb(255 255 255 / 0.14);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: #b9b7ff;
}

.setup-main {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: var(--space-8) var(--space-4);
}

.setup-toolbar {
  position: absolute;
  top: var(--space-4);
  right: var(--space-4);
  z-index: 10;
}

.setup-card {
  width: 100%;
  max-width: 440px;
}

.setup-card__header {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: var(--space-2);
  margin-bottom: var(--space-6);
}

.setup-card__mark {
  display: none;
  width: 44px;
  height: 44px;
  margin-bottom: var(--space-2);
  border-radius: var(--radius-lg);
  background: var(--color-brand-bg);
  color: var(--color-brand-ink);
}

.setup-done-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 44px;
  height: 44px;
  border-radius: var(--radius-full);
  background: var(--color-success-50);
  color: var(--color-success);
  margin-bottom: var(--space-1);
}

.setup-card__title {
  margin: 0;
  font-size: var(--text-2xl);
  font-weight: var(--font-bold);
  letter-spacing: -0.03em;
  color: var(--color-text-primary);
}

.setup-card__subtitle {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
  line-height: 1.5;
}

.setup-card__subtitle code,
.setup-hint code {
  font-family: var(--font-mono);
  font-size: 0.92em;
  padding: 0 0.3em;
  border-radius: var(--radius-xs);
  background: var(--color-bg-subtle);
  color: var(--color-text-primary);
}

.setup-form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.form-group {
  display: flex;
  flex-direction: column;
  gap: var(--space-1-5);
}

.setup-label {
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
}

.setup-hint {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.55;
}

.input-wrap {
  position: relative;
}

.input {
  width: 100%;
  height: var(--control-height-lg);
  padding: 0 var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-xs);
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  outline: none;
  font-family: inherit;
  box-sizing: border-box;
  transition: border-color var(--duration-fast), box-shadow var(--duration-fast);
}

.input--mono {
  font-family: var(--font-mono);
}

.input--with-action {
  padding-right: 4rem;
}

.input:focus {
  border-color: var(--color-border-focus);
  box-shadow: var(--shadow-focus);
}

.input--error,
.input--error:focus {
  border-color: var(--color-danger);
}

.reveal-btn {
  position: absolute;
  top: 50%;
  right: var(--space-1-5);
  transform: translateY(-50%);
  border: 0;
  background: transparent;
  color: var(--color-text-tertiary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  padding: var(--space-1) var(--space-2);
  border-radius: var(--radius-sm);
  cursor: pointer;
}

.reveal-btn:hover {
  color: var(--color-text-primary);
  background: var(--color-bg-hover);
}

.setup-mode {
  display: grid;
  gap: var(--space-2);
}

.setup-mode__option {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2-5);
  padding: var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  cursor: pointer;
  transition: border-color var(--duration-fast), background-color var(--duration-fast);
}

.setup-mode__option--active {
  border-color: var(--color-primary);
  background: color-mix(in srgb, var(--color-primary) 5%, var(--color-bg-surface));
}

.setup-mode__option input {
  margin-top: 3px;
}

.setup-mode__option strong {
  display: block;
  font-size: var(--text-sm);
  color: var(--color-text-primary);
}

.setup-mode__option small {
  display: block;
  margin-top: 2px;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.45;
}

.setup-custom-fields {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
}

.setup-error {
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-danger);
  background: var(--color-danger-50);
  border: 1px solid color-mix(in srgb, var(--color-danger) 25%, transparent);
  padding: var(--space-2) var(--space-3);
  border-radius: var(--radius-md);
  margin: 0;
}

.setup-warning {
  margin-bottom: var(--space-4);
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  border: 1px solid color-mix(in srgb, var(--color-warning) 35%, transparent);
  background: var(--color-warning-50);
  color: var(--color-warning);
  font-size: var(--text-xs);
  line-height: 1.55;
  font-weight: var(--font-medium);
}

.token-cards {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  margin-bottom: var(--space-5);
}

.token-card {
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.token-card__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.token-card__label {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-secondary);
}

.token-card__value {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  color: var(--color-text-primary);
  background: var(--color-bg-subtle);
  padding: var(--space-2) var(--space-2-5);
  border-radius: var(--radius-md);
  word-break: break-all;
  user-select: all;
}

.btn--full {
  width: 100%;
}

.spinner {
  width: var(--space-4);
  height: var(--space-4);
  border: 2px solid color-mix(in srgb, var(--color-text-inverse) 30%, transparent);
  border-top-color: var(--color-text-inverse);
  border-radius: 50%;
  animation: spin 1s linear infinite;
}

@keyframes spin {
  to { transform: rotate(360deg); }
}

@media (max-width: 900px) {
  .setup-page {
    grid-template-columns: 1fr;
    background: var(--color-bg-atmosphere);
  }

  .setup-hero {
    display: none;
  }

  .setup-main {
    padding-top: var(--space-16);
  }

  .setup-card__mark {
    display: flex;
  }
}
</style>
