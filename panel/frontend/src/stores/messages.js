import { reactive, readonly } from 'vue'

/**
 * 全局消息状态管理 - SaaS 标准消息提醒方案
 * 支持 success、error、info、warning 四种消息类型
 * 消息自动消失，error 类型显示 8 秒，其他类型显示 5 秒
 * 支持 hover 暂停计时
 */

let idCounter = 0

const state = reactive({
  messages: []
})

function startTimer(id) {
  const message = state.messages.find((m) => m.id === id)
  if (!message) return
  if (message.timerId != null) {
    clearTimeout(message.timerId)
  }
  message.endTime = Date.now() + message.remaining
  message.timerId = setTimeout(() => {
    removeMessage(id)
  }, message.remaining)
}

function normalizeActions(actions) {
  if (!Array.isArray(actions)) return []
  return actions
    .filter((action) => action && typeof action === 'object' && String(action.label || '').trim())
    .map((action, index) => ({
      id: action.id || `action-${index}`,
      label: String(action.label),
      variant: action.variant || 'secondary',
      to: action.to || null,
      onClick: typeof action.onClick === 'function' ? action.onClick : null,
      dismissOnClick: action.dismissOnClick === undefined ? Boolean(action.to) : Boolean(action.dismissOnClick),
      testId: action.testId || ''
    }))
}

/**
 * 添加消息
 * @param {Object} options
 * @param {string} options.type - 消息类型: 'success' | 'error' | 'info' | 'warning'
 * @param {string} options.title - 消息标题（可选）
 * @param {string} options.text - 消息内容
 * @param {number} options.duration - 显示时长（毫秒），默认 error / 带操作 8000ms，其他 5000ms
 * @param {Array} options.actions - 可选快捷操作按钮 [{ label, onClick, to, variant, dismissOnClick }]
 * @param {boolean} options.keepAcrossModalClose - 跨弹窗/抽屉切换保持不误消
 */
function addMessage({ type = 'info', title = '', text = '', duration, actions = [], keepAcrossModalClose = false } = {}) {
  const normalizedActions = normalizeActions(actions)
  const hasActions = normalizedActions.length > 0
  const keepAcrossModals = Boolean(keepAcrossModalClose || hasActions)
  const brief = !title && Boolean(text) && (type === 'success' || type === 'info') && !hasActions
  // A repeated copy should refresh one confirmation, including while the
  // pointer or keyboard has paused it. Keep distinct warnings and errors.
  if (brief && type === 'success' && !duration && !keepAcrossModals) {
    const existing = state.messages.find(
      (item) => item.brief && item.type === type && item.text === text && item.duration === 5000 && !item.keepAcrossModalClose
    )
    if (existing) {
      existing.remaining = existing.duration
      if (existing.timerId != null) startTimer(existing.id)
      return existing.id
    }
  }
  const id = ++idCounter
  const defaultDuration = (type === 'error' || hasActions) ? 8000 : 5000
  const message = {
    id,
    type,
    title: title || getDefaultTitle(type),
    brief,
    text,
    actions: normalizedActions,
    keepAcrossModalClose: keepAcrossModals,
    duration: duration || defaultDuration,
    timerId: null,
    endTime: 0,
    remaining: 0
  }
  message.remaining = message.duration
  state.messages.push(message)
  startTimer(id)
  return id
}

/**
 * 暂停指定消息的自动移除计时
 */
function pauseTimer(id) {
  const message = state.messages.find((m) => m.id === id)
  if (!message || message.timerId == null) return
  clearTimeout(message.timerId)
  message.timerId = null
  message.remaining = Math.max(0, message.endTime - Date.now())
}

/**
 * 恢复指定消息的自动移除计时
 */
function resumeTimer(id) {
  const message = state.messages.find((m) => m.id === id)
  if (!message || message.timerId != null) return
  if (message.remaining <= 0) {
    removeMessage(id)
    return
  }
  startTimer(id)
}

/**
 * 根据类型获取默认标题
 */
function getDefaultTitle(type) {
  const titles = {
    success: '操作成功',
    error: '操作失败',
    info: '提示',
    warning: '警告'
  }
  return titles[type] || '提示'
}

/**
 * 移除指定消息
 */
function removeMessage(id) {
  const index = state.messages.findIndex((m) => m.id === id)
  if (index > -1) {
    const message = state.messages[index]
    if (message.timerId != null) {
      clearTimeout(message.timerId)
    }
    state.messages.splice(index, 1)
  }
}

function resolveMessageOptions(titleOrOptions, extraOptions) {
  if (titleOrOptions && typeof titleOrOptions === 'object') {
    return { ...titleOrOptions }
  }
  const options = extraOptions && typeof extraOptions === 'object' ? { ...extraOptions } : {}
  if (typeof titleOrOptions === 'string' && titleOrOptions) {
    options.title = titleOrOptions
  }
  return options
}

/**
 * 快捷方法：显示成功消息
 * 支持 success(text, title?)、success(text, options) 或 success(text, title, options)
 */
function showSuccess(text, titleOrOptions = '', extraOptions = null) {
  return addMessage({ type: 'success', text, ...resolveMessageOptions(titleOrOptions, extraOptions) })
}

/**
 * 快捷方法：显示错误消息
 * 支持传入 Error 对象或字符串
 */
function showError(error, title = '') {
  let text = ''
  let errorDetails = ''

  if (error instanceof Error) {
    text = error.message || '未知错误'
    // 如果有后端返回的详细信息
    if (error.response?.data) {
      const data = error.response.data
      if (data.message) text = data.message
      if (data.details) errorDetails = data.details
    }
  } else if (typeof error === 'string') {
    text = error
  } else if (error && typeof error === 'object') {
    text = error.message || JSON.stringify(error)
  }

  // 组合错误信息
  const fullText = errorDetails ? `${text}: ${errorDetails}` : text

  return addMessage({
    type: 'error',
    title: title || '操作失败',
    text: fullText
  })
}

/**
 * 快捷方法：显示信息消息
 */
function showInfo(text, titleOrOptions = '', extraOptions = null) {
  return addMessage({ type: 'info', text, ...resolveMessageOptions(titleOrOptions, extraOptions) })
}

/**
 * 快捷方法：显示警告消息
 */
function showWarning(text, titleOrOptions = '', extraOptions = null) {
  return addMessage({ type: 'warning', text, ...resolveMessageOptions(titleOrOptions, extraOptions) })
}

/**
 * 清空所有消息
 */
function clearAll() {
  state.messages.forEach((m) => {
    if (m.timerId != null) {
      clearTimeout(m.timerId)
    }
  })
  state.messages.splice(0, state.messages.length)
}

export const messageStore = {
  state: readonly(state),
  add: addMessage,
  remove: removeMessage,
  pauseTimer,
  resumeTimer,
  success: showSuccess,
  error: showError,
  info: showInfo,
  warning: showWarning,
  clearAll
}

// 兼容旧版 ruleStore.statusMessage 的 API
// 用于 StatusMessage.vue 的过渡
export function useMessageStore() {
  return messageStore
}
