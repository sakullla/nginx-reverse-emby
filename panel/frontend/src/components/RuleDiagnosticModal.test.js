import { describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import RuleDiagnosticModal from './RuleDiagnosticModal.vue'
import { messageStore } from '../stores/messages.js'

function buildTask(kind, adaptive = {}, children = []) {
  return {
    state: 'completed',
    result: {
      kind,
      summary: {
        sent: 3,
        succeeded: 3,
        failed: 0,
        loss_rate: 0,
        avg_latency_ms: 18,
        min_latency_ms: 10,
        max_latency_ms: 22,
        quality: '极佳'
      },
      backends: [
        {
          backend: 'backend-a',
          summary: {
            sent: 3,
            succeeded: 3,
            failed: 0,
            loss_rate: 0,
            avg_latency_ms: 18,
            min_latency_ms: 10,
            max_latency_ms: 22,
            quality: '极佳'
          },
          adaptive: {
            preferred: true,
            reason: 'performance_higher',
            stability: 1,
            recent_succeeded: 3,
            recent_failed: 0,
            latency_ms: 18,
            sustained_throughput_bps: 4 * 1024 * 1024,
            performance_score: 0.88,
            state: 'warm',
            sample_confidence: 1,
            slow_start_active: false,
            outlier: false,
            traffic_share_hint: 'normal',
            ...adaptive
          },
          children
        }
      ],
      samples: []
    }
  }
}

function mountModal(props = {}) {
  return mount(RuleDiagnosticModal, {
    props: {
      modelValue: true,
      kind: 'http',
      ruleLabel: 'Test Rule',
      endpointLabel: 'https://edge.example.test',
      task: buildTask('http'),
      ...props
    },
    global: {
      stubs: {
        BaseModal: {
          name: 'BaseModal',
          template: '<div><slot /><div class="modal-footer-stub"><slot name="footer" /></div></div>',
          props: ['modelValue', 'title', 'size', 'showFooter', 'closeOnClickModal', 'preventClose']
        },
        Transition: false
      }
    }
  })
}

describe('RuleDiagnosticModal', () => {
  it('announces polled diagnostic state changes through a live region', async () => {
    const wrapper = mountModal()
    const state = wrapper.get('.diagnostic-modal__state')
    expect(state.attributes('role')).toBe('status')
    expect(state.attributes('aria-live')).toBe('polite')
    expect(state.text()).toBe('已完成')

    await wrapper.setProps({ task: { ...buildTask('http'), state: 'failed', error: 'agent offline' } })
    expect(wrapper.get('.diagnostic-modal__state').text()).toBe('失败')
  })

  it('renders HTTP-only adaptive throughput and performance fields in history details', async () => {
    const wrapper = mountModal()
    await wrapper.get('.diagnostic-modal__section-title--toggle').trigger('click')

    expect(wrapper.text()).not.toContain('持续吞吐')
    expect(wrapper.text()).not.toContain('综合性能')

    await wrapper.get('.diagnostic-backend-item__toggle').trigger('click')

    expect(wrapper.text()).toContain('持续吞吐')
    expect(wrapper.text()).toContain('综合性能')
    expect(wrapper.text()).toContain('4.0 MB/s')
  })

  it('keeps throughput metrics visible for HTTP diagnostics even when throughput is unavailable', async () => {
    const wrapper = mountModal({
      task: buildTask('http', { sustained_throughput_bps: 0 })
    })
    await wrapper.get('.diagnostic-modal__section-title--toggle').trigger('click')
    await wrapper.get('.diagnostic-backend-item__toggle').trigger('click')

    expect(wrapper.text()).toContain('持续吞吐')
    expect(wrapper.text()).toContain('-')
    expect(wrapper.text()).not.toContain('0 B/s')
  })

  it('omits HTTP-only adaptive fields for l4 diagnostics', async () => {
    const wrapper = mountModal({
      kind: 'l4_tcp',
      task: buildTask('l4_tcp', {
        sustained_throughput_bps: 4 * 1024 * 1024,
        performance_score: 0.88,
        reason: 'performance_higher'
      })
    })
    await wrapper.get('.diagnostic-modal__section-title--toggle').trigger('click')

    expect(wrapper.text()).not.toContain('持续吞吐')
    expect(wrapper.text()).not.toContain('综合性能')
    expect(wrapper.text()).not.toContain('原因:')
  })

  it('renders adaptive history stats in expanded details', async () => {
    const wrapper = mountModal({
      task: buildTask('http', {
        stability: 0.5,
        recent_succeeded: 0,
        recent_failed: 3,
        latency_ms: 0,
        sample_confidence: 0.55,
        state: 'cold',
        slow_start_active: false
      })
    })
    await wrapper.get('.diagnostic-modal__section-title--toggle').trigger('click')
    await wrapper.get('.diagnostic-backend-item__toggle').trigger('click')

    expect(wrapper.text()).toContain('历史统计')
    expect(wrapper.text()).not.toContain('本次延迟 18 ms')
    expect(wrapper.text()).toContain('近24h成功')
    expect(wrapper.text()).toContain('近24h失败')
    expect(wrapper.text()).toContain('历史延迟')
    expect(wrapper.text()).toContain('3')
    expect(wrapper.text()).toContain('0')
    expect(wrapper.text()).not.toContain('历史延迟18 ms')
    expect(wrapper.text()).toContain('50%')
    expect(wrapper.text()).not.toContain('优选状态')
    expect(wrapper.text()).not.toContain('采样置信')
    expect(wrapper.text()).not.toContain('慢启动')
  })

  it('keeps current probe latency in the card and history latency in expanded details', async () => {
    const wrapper = mountModal({
      task: buildTask('http', {
        latency_ms: 0,
        state: 'cold'
      }, [
        {
          backend: 'http://origin.example.test/healthz [127.0.0.1:8096]',
          address: '127.0.0.1:8096',
          summary: {
            sent: 5,
            succeeded: 5,
            failed: 0,
            loss_rate: 0,
            avg_latency_ms: 12.4,
            min_latency_ms: 10,
            max_latency_ms: 14,
            quality: '极佳'
          },
          adaptive: {
            preferred: true,
            latency_ms: 0,
            stability: 0.5,
            recent_succeeded: 0
          }
        }
      ])
    })
    await wrapper.get('.diagnostic-modal__section-title--toggle').trigger('click')

    const cardMetrics = wrapper.findAll('.diagnostic-backend-item__metrics .diagnostic-metric').map(metric => metric.text())
    expect(cardMetrics).toContain('延迟18 ms')
    expect(cardMetrics).toContain('成功3 / 3')

    await wrapper.get('.diagnostic-backend-item__toggle').trigger('click')

    expect(wrapper.text()).toContain('18 ms')
    const historyFactors = wrapper.findAll('.diagnostic-backend-item__details-grid .diagnostic-factor').map(factor => factor.text())
    expect(historyFactors).toContain('历史延迟-')
    expect(historyFactors).not.toContain('历史延迟18 ms')
    expect(historyFactors).not.toContain('历史延迟12.4 ms')
  })

  it('shows resolved child candidates even when only one address is resolved', async () => {
    const wrapper = mountModal({
      task: buildTask('http', {}, [
        {
          backend: 'http://origin.example.test/healthz [127.0.0.1:8096]',
          address: '127.0.0.1:8096',
          summary: {
            sent: 1,
            succeeded: 1,
            failed: 0,
            loss_rate: 0,
            avg_latency_ms: 12,
            min_latency_ms: 12,
            max_latency_ms: 12,
            quality: '极佳'
          },
          adaptive: {
            preferred: true,
            stability: 0.5,
            recent_succeeded: 0,
            recent_failed: 1,
            latency_ms: 0,
            performance_score: 0.92,
            sustained_throughput_bps: 1024 * 1024,
            state: 'cold',
            sample_confidence: 0.05,
            slow_start_active: false
          }
        }
      ])
    })
    await wrapper.get('.diagnostic-modal__section-title--toggle').trigger('click')

    expect(wrapper.text()).not.toContain('已解析候选')
    expect(wrapper.text()).not.toContain('127.0.0.1:8096')
    expect(wrapper.text()).not.toContain('恢复中')
    expect(wrapper.text()).not.toContain('80%')

    await wrapper.get('.diagnostic-backend-item__toggle').trigger('click')

    expect(wrapper.text()).toContain('已解析候选')
    expect(wrapper.text()).toContain('127.0.0.1:8096')
    expect(wrapper.text()).toContain('历史延迟 -')
    expect(wrapper.text()).toContain('稳定性 50%')
    expect(wrapper.text()).toContain('近24h成功 0')
    expect(wrapper.text()).not.toContain('近24h失败 1')
    expect(wrapper.text()).not.toContain('恢复中')
    expect(wrapper.text()).not.toContain('80%')
  })

  it('uses the preferred resolved child adaptive values for parent backend display fields', async () => {
    const wrapper = mountModal({
      task: buildTask('http', {
        stability: 0.5,
        recent_succeeded: 0,
        recent_failed: 0,
        latency_ms: 0,
        performance_score: 0,
        traffic_share_hint: 'cold'
      }, [
        {
          backend: 'https://origin.example.test/healthz [192.0.2.245:443]',
          address: '192.0.2.245:443',
          summary: {
            sent: 5,
            succeeded: 5,
            failed: 0,
            loss_rate: 0,
            avg_latency_ms: 176.6,
            min_latency_ms: 170,
            max_latency_ms: 185,
            quality: '良好'
          },
          adaptive: {
            preferred: true,
            stability: 1,
            recent_succeeded: 19,
            recent_failed: 1,
            latency_ms: 176.6,
            performance_score: 0.73,
            sustained_throughput_bps: 72.6 * 1024 * 1024,
            traffic_share_hint: 'normal',
            outlier: false
          }
        },
        {
          backend: 'https://origin.example.test/healthz [198.51.100.85:443]',
          address: '198.51.100.85:443',
          summary: {
            sent: 5,
            succeeded: 5,
            failed: 0,
            loss_rate: 0,
            avg_latency_ms: 217.6,
            min_latency_ms: 210,
            max_latency_ms: 225,
            quality: '一般'
          },
          adaptive: {
            preferred: false,
            stability: 1,
            recent_succeeded: 20,
            recent_failed: 0,
            latency_ms: 217.6,
            performance_score: 0.61,
            sustained_throughput_bps: 40 * 1024 * 1024,
            traffic_share_hint: 'normal',
            outlier: false
          }
        }
      ])
    })

    await wrapper.get('.diagnostic-modal__section-title--toggle').trigger('click')
    await wrapper.get('.diagnostic-backend-item__toggle').trigger('click')

    const parentFactorTexts = wrapper
      .findAll('.diagnostic-backend-item__details-grid .diagnostic-factor')
      .map(factor => factor.text())

    expect(parentFactorTexts).toContain('综合性能0.73')
    expect(parentFactorTexts).toContain('近24h成功19')
    expect(parentFactorTexts).toContain('近24h失败1')
    expect(parentFactorTexts).toContain('流量阶段主流量')
    expect(parentFactorTexts).not.toContain('综合性能0.00')
    expect(parentFactorTexts).not.toContain('流量阶段冷启动探索')
  })

  it('omits unavailable probe summary when real adaptive traffic history exists', async () => {
    const wrapper = mountModal({
      task: {
        ...buildTask('http'),
        result: {
          ...buildTask('http').result,
          backends: [
            {
              backend: 'https://origin.example.test',
              summary: {
                sent: 0,
                succeeded: 0,
                failed: 0,
                avg_latency_ms: 0,
                quality: '不可用'
              },
              adaptive: {
                preferred: true,
                stability: 1,
                recent_succeeded: 8,
                recent_failed: 0,
                latency_ms: 261.5,
                performance_score: 0.2,
                sustained_throughput_bps: 2 * 1024 * 1024,
                traffic_share_hint: 'normal',
                outlier: false
              },
              children: [
                {
                  backend: 'https://origin.example.test [origin.example.test:443]',
                  address: 'origin.example.test:443',
                  summary: {
                    sent: 0,
                    succeeded: 0,
                    failed: 0,
                    avg_latency_ms: 0,
                    quality: '不可用'
                  },
                  adaptive: {
                    preferred: true,
                    stability: 1,
                    recent_succeeded: 8,
                    recent_failed: 0,
                    latency_ms: 261.5
                  }
                }
              ]
            }
          ]
        }
      }
    })
    await wrapper.get('.diagnostic-modal__section-title--toggle').trigger('click')
    await wrapper.get('.diagnostic-backend-item__toggle').trigger('click')

    expect(wrapper.text()).not.toContain('本次测试 0 ms')
    expect(wrapper.text()).not.toContain('成功 0 / 0')
    expect(wrapper.text()).toContain('261.5 ms')
    expect(wrapper.text()).toContain('近24h成功8')
    expect(wrapper.text()).toContain('近24h成功 8')
    expect(wrapper.text()).toContain('2.0 MB/s')
  })

  it('uses resolved child probe data when parent backend summary is empty', async () => {
    const wrapper = mountModal({
      task: {
        ...buildTask('http'),
        result: {
          ...buildTask('http').result,
          backends: [
            {
              backend: 'https://origin.example.test',
              summary: {
                sent: 0,
                succeeded: 0,
                failed: 0,
                avg_latency_ms: 0,
                quality: '不可用'
              },
              adaptive: {
                preferred: true,
                stability: 1,
                recent_succeeded: 5,
                recent_failed: 0,
                latency_ms: 88
              },
              children: [
                {
                  backend: 'https://origin.example.test [192.0.2.245:443]',
                  address: '192.0.2.245:443',
                  summary: {
                    sent: 5,
                    succeeded: 5,
                    failed: 0,
                    loss_rate: 0,
                    avg_latency_ms: 91.4,
                    min_latency_ms: 84,
                    max_latency_ms: 103,
                    quality: '极佳'
                  },
                  adaptive: {
                    preferred: true,
                    stability: 1,
                    recent_succeeded: 5,
                    recent_failed: 0,
                    latency_ms: 91.4
                  }
                }
              ]
            }
          ]
        }
      }
    })
    await wrapper.get('.diagnostic-modal__section-title--toggle').trigger('click')

    const cardMetrics = wrapper.findAll('.diagnostic-backend-item__metrics .diagnostic-metric').map(metric => metric.text())
    expect(cardMetrics).toContain('延迟91.4 ms')
    expect(cardMetrics).toContain('成功5 / 5')
    expect(cardMetrics).toContain('失败0')
    expect(cardMetrics).toContain('质量极佳')
  })

  it('shows resolved ip separately in probe samples', async () => {
    const wrapper = mountModal({
      task: {
        ...buildTask('http'),
        result: {
          ...buildTask('http').result,
          samples: [
            {
              attempt: 1,
              backend: 'http://origin.example.test/healthz [127.0.0.1:8096]',
              address: '127.0.0.1:8096',
              success: true,
              latency_ms: 12
            }
          ]
        }
      }
    })

    const toggles = wrapper.findAll('.diagnostic-modal__section-title--toggle')
    await toggles[1].trigger('click')

    expect(wrapper.text()).toContain('http://origin.example.test/healthz')
    expect(wrapper.text()).toContain('127.0.0.1:8096')
  })

  it('renders relay hop latency when isolated timing is reported', () => {
    const wrapper = mountModal({
      task: {
        ...buildTask('http'),
        result: {
          ...buildTask('http').result,
          relay_paths: [
            {
              path: [1, 2],
              success: true,
              latency_ms: 12,
              hops: [
                {
                  from: 'client',
                  success: true,
                  to_listener_id: 1,
                  to_listener_name: 'Relay A',
                  to_agent_name: 'agent-a',
                  latency_ms: 7.2
                },
                {
                  success: true,
                  from_listener_id: 1,
                  from_listener_name: 'Relay A',
                  to: 'backend.example:8096',
                  latency_ms: 12
                }
              ]
            }
          ]
        }
      }
    })

    expect(wrapper.text()).not.toContain('undefined ms')
    expect(wrapper.text()).toContain('入口 → Relay A (agent-a)')
    expect(wrapper.text()).toContain('7.2 ms')
    expect(wrapper.text()).toContain('12 ms')
    expect(wrapper.text()).not.toContain('待测量')
  })

  it('hides opaque relay agent identifiers in hop labels', () => {
    const opaqueAgentID = '3c65c453649aa9f80adc5ee6727a7ba2'
    const wrapper = mountModal({
      task: {
        ...buildTask('http'),
        result: {
          ...buildTask('http').result,
          relay_paths: [
            {
              path: [1],
              success: true,
              latency_ms: 12,
              hops: [
                {
                  from: 'client',
                  success: true,
                  to_listener_id: 1,
                  to_listener_name: 'fastu9929',
                  to_agent_name: opaqueAgentID,
                  latency_ms: 7.2
                },
                {
                  success: true,
                  from_listener_id: 1,
                  from_listener_name: 'fastu9929',
                  from_agent_name: opaqueAgentID,
                  to: 'backend.example:8096',
                  latency_ms: 12
                }
              ]
            }
          ]
        }
      }
    })

    expect(wrapper.text()).toContain('入口 → fastu9929')
    expect(wrapper.text()).toContain('fastu9929 → 后端(backend.example:8096)')
    expect(wrapper.text()).not.toContain(opaqueAgentID)
  })

  it('prefers the provided node name over an opaque task agent id', () => {
    const opaqueAgentID = '31a37f180de98c927326c0eb614a38cb'
    const wrapper = mountModal({
      agentLabel: 'Edge Node A',
      task: {
        ...buildTask('http'),
        agent_id: opaqueAgentID
      }
    })

    expect(wrapper.text()).toContain('节点: Edge Node A')
    expect(wrapper.text()).not.toContain(opaqueAgentID)
  })

  it('renders a success conclusion above the stats', () => {
    const wrapper = mountModal()

    const conclusion = wrapper.get('.diagnostic-conclusion')
    expect(conclusion.classes()).toContain('diagnostic-conclusion--success')
    expect(conclusion.text()).toContain('HTTP 反代链路正常')
    expect(conclusion.text()).toContain('3 次探测全部成功')

    const modalChildren = Array.from(wrapper.get('.diagnostic-modal').element.children)
    const conclusionIndex = modalChildren.indexOf(conclusion.element)
    const statsIndex = modalChildren.indexOf(wrapper.get('.diagnostic-modal__stats').element)
    expect(conclusionIndex).toBeGreaterThanOrEqual(0)
    expect(statsIndex).toBeGreaterThan(conclusionIndex)
  })

  it('renders a backend failure conclusion with next-step suggestions', () => {
    const task = buildTask('http')
    const failedSummary = {
      sent: 3,
      succeeded: 1,
      failed: 2,
      loss_rate: 0.7,
      avg_latency_ms: 18,
      min_latency_ms: 10,
      max_latency_ms: 22,
      quality: '较差'
    }
    task.result.summary = failedSummary
    task.result.backends[0].summary = failedSummary
    const wrapper = mountModal({ task })

    const conclusion = wrapper.get('.diagnostic-conclusion')
    expect(conclusion.classes()).toContain('diagnostic-conclusion--danger')
    expect(conclusion.text()).toContain('后端探测失败')
    expect(conclusion.findAll('.diagnostic-conclusion__suggestions li').length).toBeGreaterThan(0)
  })

  it('renders a Relay failure conclusion for failed relay paths', () => {
    const task = buildTask('http')
    task.result.summary = { sent: 2, succeeded: 0, failed: 2, loss_rate: 1, quality: '不可用' }
    task.result.relay_paths = [{ path: [7], success: false, error: 'relay dial timeout' }]
    const wrapper = mountModal({ task })

    const conclusion = wrapper.get('.diagnostic-conclusion')
    expect(conclusion.classes()).toContain('diagnostic-conclusion--danger')
    expect(conclusion.text()).toContain('Relay 路径失败')
    expect(conclusion.text()).toContain('relay dial timeout')
  })

  it('renders the 无法定位 conclusion when no probe samples were collected', () => {
    const task = buildTask('http')
    task.result.summary = { sent: 0, succeeded: 0, failed: 0, loss_rate: 0, quality: '不可用' }
    const wrapper = mountModal({ task })

    const conclusion = wrapper.get('.diagnostic-conclusion')
    expect(conclusion.classes()).toContain('diagnostic-conclusion--warning')
    expect(conclusion.text()).toContain('无法定位')
  })

  it('keeps the raw task error and adds an execution failure conclusion', () => {
    const task = buildTask('http')
    task.state = 'failed'
    task.error = 'agent offline: task session closed'
    delete task.result
    const wrapper = mountModal({ task })

    expect(wrapper.get('.diagnostic-modal__error').text()).toContain('agent offline: task session closed')
    const conclusion = wrapper.get('.diagnostic-conclusion')
    expect(conclusion.classes()).toContain('diagnostic-conclusion--danger')
    expect(conclusion.text()).toContain('诊断执行失败')
    expect(conclusion.text()).toContain('agent offline: task session closed')
    expect(conclusion.findAll('.diagnostic-conclusion__suggestions li').length).toBeGreaterThan(0)
  })

  it('renders layered relay hop cells with mobile labels for long IPv6 targets', () => {
    const wrapper = mountModal({
      task: {
        ...buildTask('http'),
        result: {
          ...buildTask('http').result,
          relay_paths: [
            {
              path: [1],
              selected: true,
              success: true,
              latency_ms: 142,
              hops: [
                {
                  from: 'client',
                  success: true,
                  to_listener_id: 1,
                  to_listener_name: 'dmit-relay-us',
                  to_agent_name: 'dmit-us',
                  latency_ms: 48
                },
                {
                  success: true,
                  from_listener_id: 1,
                  from_listener_name: 'dmit-relay-us',
                  from_agent_name: 'dmit-us',
                  to: '[2606:4700:3036::6815:124]:443',
                  latency_ms: 142
                }
              ]
            }
          ]
        }
      }
    })

    const rows = wrapper.findAll('.diagnostic-table__row')
    expect(rows).toHaveLength(2)
    expect(rows[1].get('.diagnostic-table__cell--hop .diagnostic-table__hop-label').text()).toBe(
      'dmit-relay-us (dmit-us) → 后端([2606:4700:3036::6815:124]:443)'
    )
    expect(rows[1].get('.diagnostic-table__cell--status .diagnostic-table__mobile-label').text()).toBe('状态')
    expect(rows[1].get('.diagnostic-table__cell--latency .diagnostic-table__mobile-label').text()).toBe('延迟')
    expect(rows[1].get('.diagnostic-table__cell--quality .diagnostic-table__mobile-label').text()).toBe('质量')
    expect(rows[1].get('.diagnostic-table__cell--latency').text()).toContain('142 ms')
  })

  it('shows retry button when canRetry is true, disables it while probing, and emits retry when idle', async () => {
    const withoutRetry = mountModal()
    expect(withoutRetry.find('[data-test="diagnostic-retry"]').exists()).toBe(false)

    const wrapper = mountModal({
      canRetry: true,
      task: { state: 'running' }
    })
    const retryBtn = wrapper.get('[data-test="diagnostic-retry"]')
    expect(retryBtn.text()).toBe('重新诊断')
    expect(retryBtn.attributes('disabled')).toBeDefined()
    expect(wrapper.find('[data-test="diagnostic-copy-summary"]').exists()).toBe(false)

    await retryBtn.trigger('click')
    expect(wrapper.emitted('retry')).toBeUndefined()

    await wrapper.setProps({ task: buildTask('http') })
    const enabledRetry = wrapper.get('[data-test="diagnostic-retry"]')
    expect(enabledRetry.attributes('disabled')).toBeUndefined()
    await enabledRetry.trigger('click')
    expect(wrapper.emitted('retry')).toHaveLength(1)
  })

  it('copies a readable diagnostic summary including conclusion, latency, and relay path', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true
    })
    const successSpy = vi.spyOn(messageStore, 'success')

    const task = buildTask('http')
    task.result.relay_paths = [
      {
        path: [1],
        selected: true,
        success: true,
        latency_ms: 48,
        hops: [
          {
            from: 'client',
            success: true,
            to_listener_id: 1,
            to_listener_name: 'Relay A',
            to_agent_name: 'edge-1',
            latency_ms: 18
          },
          {
            success: true,
            from_listener_id: 1,
            from_listener_name: 'Relay A',
            from_agent_name: 'edge-1',
            to: '[2606:4700:3036::6815:124]:443',
            latency_ms: 48
          }
        ]
      }
    ]

    const wrapper = mountModal({
      ruleLabel: 'https://emby.example.com',
      endpointLabel: 'http://127.0.0.1:8096',
      agentLabel: 'Edge Node',
      task
    })

    const copyBtn = wrapper.get('[data-test="diagnostic-copy-summary"]')
    expect(copyBtn.text()).toBe('复制摘要')
    await copyBtn.trigger('click')
    await flushPromises()

    expect(writeText).toHaveBeenCalledTimes(1)
    const copiedText = writeText.mock.calls[0][0]
    expect(copiedText).toContain('[HTTP 规则诊断] https://emby.example.com')
    expect(copiedText).toContain('目标: http://127.0.0.1:8096')
    expect(copiedText).toContain('节点: Edge Node')
    expect(copiedText).toContain('结论: HTTP 反代链路正常：3 次探测全部成功')
    expect(copiedText).toContain('平均延迟: 18 ms')
    expect(copiedText).toContain('Relay 路径:')
    expect(copiedText).toContain('Relay A (edge-1) → 后端([2606:4700:3036::6815:124]:443)')
    expect(successSpy).toHaveBeenCalledWith('已复制诊断摘要')
    expect(wrapper.get('[data-test="diagnostic-copy-summary"]').text()).toBe('已复制摘要')
    successSpy.mockRestore()
  })

  it('renders copy, retry, and close actions in BaseModal #footer and sets preventClose while busy', async () => {
    const wrapper = mountModal({
      canRetry: true,
      task: { state: 'running' }
    })

    const modal = wrapper.findComponent({ name: 'BaseModal' })
    expect(modal.props('showFooter')).toBe(true)
    expect(modal.props('preventClose')).toBe(true)

    const footer = wrapper.get('.modal-footer-stub')
    expect(footer.find('[data-test="diagnostic-retry"]').exists()).toBe(true)
    expect(footer.find('[data-test="diagnostic-close"]').exists()).toBe(true)
    expect(footer.get('[data-test="diagnostic-close"]').attributes('disabled')).toBeDefined()

    await wrapper.setProps({ task: buildTask('http') })
    expect(modal.props('preventClose')).toBe(false)
    expect(footer.find('[data-test="diagnostic-copy-summary"]').exists()).toBe(true)
    const closeBtn = footer.get('[data-test="diagnostic-close"]')
    expect(closeBtn.attributes('disabled')).toBeUndefined()

    await closeBtn.trigger('click')
    expect(wrapper.emitted('update:modelValue')).toEqual([[false]])
  })
})
