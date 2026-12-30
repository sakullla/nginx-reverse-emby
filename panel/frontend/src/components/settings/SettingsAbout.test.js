import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as clipboard from '../../utils/clipboard'
import { setPanelTimeZone } from '../../utils/panelDateTime'
import { flushPromises, mount } from '@vue/test-utils'
import { ref } from 'vue'
import SettingsAbout from './SettingsAbout.vue'
import { __resetPreferenceCacheForTests } from '../../hooks/usePreference'
import { setLocale } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'

const routerPush = vi.fn()
const systemInfoState = vi.hoisted(() => ({
  data: null,
  isLoading: null,
  isError: null,
  error: null,
  isFetching: null,
  refetch: vi.fn()
}))

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: routerPush })
}))

vi.mock('../../hooks/useSystemInfo', () => ({
  useSystemInfo: () => ({
    data: systemInfoState.data,
    isLoading: systemInfoState.isLoading,
    isError: systemInfoState.isError,
    error: systemInfoState.error,
    isFetching: systemInfoState.isFetching,
    refetch: systemInfoState.refetch
  })
}))

const PREF_KEY = 'pref:onboarding.checklist.v1'

function mountAbout() {
  return mount(SettingsAbout)
}

beforeEach(() => {
  localStorage.clear()
  setLocale('zh-CN', { persist: false })
  __resetPreferenceCacheForTests()
  routerPush.mockClear()
  systemInfoState.refetch.mockReset()
  systemInfoState.data = ref({
    app_version: '1.2.3',
    build_time: '2026-10-05T00:00:00Z',
    local_apply_runtime: 'go',
    go_version: 'go1.25',
    role: 'local',
    local_agent_enabled: true,
    online_agents: 1,
    total_agents: 1,
    started_at: null,
    data_dir: '/data'
  })
  systemInfoState.isLoading = ref(false)
  systemInfoState.isError = ref(false)
  systemInfoState.error = ref(null)
  systemInfoState.isFetching = ref(false)
})

afterEach(() => {
  setLocale('zh-CN', { persist: false })
})

describe('SettingsAbout 定位与入口', () => {
  it('使用通用反代 + L4 转发定位,不再出现媒体管理旧文案', () => {
    const text = mountAbout().text()
    expect(text).toContain('通用 HTTP/HTTPS 反代 + L4 TCP/UDP 转发控制面板')
    expect(text).not.toContain('媒体管理控制面板')
  })

  it('提供指向文档站的外链', () => {
    const link = mountAbout().get('[data-testid="about-docs-link"]')
    expect(link.attributes('href')).toBe('https://sakullla.github.io/nginx-reverse-emby/')
    expect(link.attributes('target')).toBe('_blank')
    expect(link.attributes('rel')).toContain('noopener')
  })

  it('项目入口统一使用 Phosphor 图标并在新窗口打开', () => {
    const wrapper = mountAbout()
    const links = wrapper.findAll('a.project-link')
    expect(links).toHaveLength(3)
    for (const link of links) {
      expect(link.attributes('target')).toBe('_blank')
      const icon = link.get('.project-link__icon [class^="i-ph-"]')
      expect(icon.exists()).toBe(true)
    }
  })

  it('版本与运行状态合并在同一张卡片中，不再嵌套带边框的子卡片', () => {
    const wrapper = mountAbout()
    const card = wrapper.get('[data-testid="about-system"]')
    expect(card.text()).toContain('1.2.3')
    expect(card.text()).toContain('/data')
    expect(card.findAll('.settings-section')).toHaveLength(0)
    expect(wrapper.get('[data-testid="about-onboarding"]').text()).toContain('上手引导')
  })

  it('重新打开上手引导通过 reopenOnboardingChecklist 持久化 reopened=true 并跳转首页', async () => {
    localStorage.setItem(PREF_KEY, JSON.stringify({
      started: true,
      dismissed: true,
      verifyDone: true,
      httpsDone: true,
      reopened: false
    }))
    __resetPreferenceCacheForTests()

    const wrapper = mountAbout()
    await wrapper.get('[data-testid="reopen-onboarding"]').trigger('click')

    expect(routerPush).toHaveBeenCalledWith('/')
    expect(JSON.parse(localStorage.getItem(PREF_KEY))).toEqual({
      started: true,
      dismissed: false,
      verifyDone: false,
      httpsDone: false,
      reopened: true
    })
  })

  it('copies only support facts and shows the same summary on clipboard failure', async () => {
    Object.assign(systemInfoState.data.value, {
      timezone: 'Asia/Shanghai',
      master_register_token: 'example-private-register',
      service_center_migration: { paths: ['example-private-path'] }
    })
    const copy = vi.spyOn(clipboard, 'copyText').mockResolvedValueOnce({ ok: false })
    setPanelTimeZone('Asia/Shanghai')
    const wrapper = mountAbout()
    try {
      await wrapper.get('[data-testid="about-copy-summary"]').trigger('click')
      await flushPromises()
      const text = copy.mock.calls[0][0]
      expect(text).toContain('1.2.3')
      expect(text).toContain('Asia/Shanghai')
      expect(text).toContain('2026/10/05 08:00:00')
      expect(text).toContain('1 / 1')
      expect(text).not.toContain('/data')
      expect(text).not.toContain('example-private')
      expect(wrapper.get('.manual-copy textarea').element.value).toBe(text)
      systemInfoState.data.value = null
      await flushPromises()
      expect(wrapper.find('.manual-copy').exists()).toBe(false)
    } finally {
      wrapper.unmount()
      copy.mockRestore()
      setPanelTimeZone('UTC')
    }
  })

  it('系统信息加载失败时展示 ErrorState 并支持重试', async () => {
    systemInfoState.data.value = null
    systemInfoState.isError.value = true
    systemInfoState.error.value = new Error('info endpoint timeout')

    const wrapper = mountAbout()
    const errorSection = wrapper.get('[data-testid="about-error"]')

    expect(errorSection.find('[role="alert"]').exists()).toBe(true)
    expect(errorSection.text()).toContain('系统信息加载失败')
    expect(errorSection.text()).toContain('info endpoint timeout')

    await errorSection.get('button').trigger('click')
    expect(systemInfoState.refetch).toHaveBeenCalledTimes(1)
  })

  it('renders in en-US with zero leaked Chinese', () => {
    setLocale('en-US', { persist: false })
    const wrapper = mountAbout()

    expect(wrapper.get('[data-testid="about-system"]').attributes('aria-label')).toBe('About')
    expect(wrapper.text()).toContain('Reopen Onboarding Guide')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})
