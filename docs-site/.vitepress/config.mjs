import { defineConfig } from 'vitepress'

const base = process.env.VITEPRESS_BASE || '/nginx-reverse-emby/'

export default defineConfig({
  title: 'Nginx-Reverse-Emby',
  base,
  cleanUrls: true,
  sitemap: {
    hostname: 'https://sakullla.github.io/nginx-reverse-emby/'
  },
  lastUpdated: true,
  head: [
    ['meta', { name: 'theme-color', content: '#1d4ed8' }],
    ['link', { rel: 'icon', href: `${base}favicon.ico`, sizes: 'any' }]
  ],
  locales: {
    root: {
      label: '简体中文',
      lang: 'zh-CN',
      title: 'Nginx-Reverse-Emby',
      description: '开源、轻量、纯 Go 驱动的反向代理与多节点端口转发面板 —— 5 分钟为 Emby / Jellyfin、网站或游戏服配置自动 HTTPS。',
      themeConfig: {
        outline: {
          label: '本页目录'
        },
        docFooter: {
          prev: '上一页',
          next: '下一页'
        },
        darkModeSwitchLabel: '外观',
        lightModeSwitchTitle: '切换到浅色模式',
        darkModeSwitchTitle: '切换到深色模式',
        sidebarMenuLabel: '菜单',
        returnToTopLabel: '返回顶部',
        langMenuLabel: '切换语言',
        nav: [
          { text: '快速开始', link: '/getting-started/quickstart' },
          { text: '实战指南', link: '/guides/emby-jellyfin' },
          { text: '部署与运维', link: '/getting-started/deploy' },
          { text: '排障 FAQ', link: '/operations/troubleshooting' },
          { text: '参考文档', link: '/reference/environment-variables' }
        ],
        sidebar: [
          {
            text: '快速开始',
            items: [
              { text: '5 分钟快速上手', link: '/getting-started/quickstart' },
              { text: '安装与部署', link: '/getting-started/deploy' },
              { text: '核心概念（图解）', link: '/getting-started/core-concepts' }
            ]
          },
          {
            text: '分步实战指南',
            items: [
              { text: 'Emby / Jellyfin 媒体反代实战', link: '/guides/emby-jellyfin' },
              { text: '服务中心总览', link: '/guides/services' },
              { text: 'HTTP / HTTPS 网站服务', link: '/guides/services-web' },
              { text: 'L4 端口转发（TCP / UDP / SNI）', link: '/guides/services-port' },
              { text: '自动 HTTPS 与 ACME 证书', link: '/guides/certificates' },
              { text: '多节点 Agent 接入', link: '/guides/agents' },
              { text: '多跳中继与 Relay 隧道', link: '/guides/relay' },
              { text: '告警通知（Telegram / Webhook）', link: '/guides/alerts' },
              { text: '多 DNS 与 DDNS', link: '/guides/multi-dns-ddns' },
              { text: '官方插件生态', link: '/guides/plugins' },
              { text: '流量统计与额度', link: '/guides/traffic-quota' },
              { text: '日志与 Prometheus 监控', link: '/guides/observability' },
              { text: '出口 Profile（高级）', link: '/guides/egress-profiles' },
              { text: '高级设置与字段参考', link: '/guides/services-advanced' }
            ]
          },
          {
            text: '部署与运维',
            collapsed: false,
            items: [
              { text: '备份与恢复', link: '/operations/backup-restore' },
              { text: '服务中心升级与迁移', link: '/operations/upgrade-service-center' },
              { text: '存储与节点迁移', link: '/operations/migration' },
              { text: '内部 PKI 运维', link: '/operations/internal-pki' },
              { text: 'Agent Generation 运维', link: '/operations/agent-generation' },
              { text: '独立 Agent 热升级', link: '/operations/agent-hot-upgrade' }
            ]
          },
          {
            text: '排障与常见问题',
            items: [
              { text: '排障指南与新手 FAQ', link: '/operations/troubleshooting' }
            ]
          },
          {
            text: '参考文档',
            collapsed: true,
            items: [
              { text: '环境变量速查', link: '/reference/environment-variables' },
              { text: '架构与设计', link: '/reference/architecture' },
              { text: '服务与控制面 API / MCP', link: '/reference/api' },
              { text: '安全最佳实践', link: '/reference/security' },
              { text: 'Agent 同步协议与 Revision', link: '/reference/agent-revisions' },
              { text: 'Relay 协议内幕', link: '/reference/relay-internals' },
              { text: '流量统计原理', link: '/reference/traffic-accounting' },
              { text: '开发与构建', link: '/reference/development' }
            ]
          }
        ],
        footer: {
          message: '基于 GNU General Public License v3.0 发布。',
          copyright: 'Copyright © Nginx-Reverse-Emby contributors'
        }
      }
    },
    en: {
      label: 'English',
      lang: 'en-US',
      link: '/en/',
      title: 'Nginx-Reverse-Emby',
      description: 'Open-source, pure-Go reverse proxy and multi-node port forwarding panel — get a working Emby/Jellyfin or web proxy with auto HTTPS in 5 minutes.',
      themeConfig: {
        outline: {
          label: 'On this page'
        },
        docFooter: {
          prev: 'Previous page',
          next: 'Next page'
        },
        darkModeSwitchLabel: 'Appearance',
        lightModeSwitchTitle: 'Switch to light theme',
        darkModeSwitchTitle: 'Switch to dark theme',
        sidebarMenuLabel: 'Menu',
        returnToTopLabel: 'Return to top',
        langMenuLabel: 'Change language',
        nav: [
          { text: 'Quick Start', link: '/en/getting-started/quickstart' },
          { text: 'Guides', link: '/en/guides/emby-jellyfin' },
          { text: 'Operations', link: '/en/getting-started/deploy' },
          { text: 'Troubleshooting', link: '/en/operations/troubleshooting' },
          { text: 'Reference', link: '/en/reference/environment-variables' }
        ],
        sidebar: [
          {
            text: 'Quick Start',
            items: [
              { text: '5-Minute Quick Start', link: '/en/getting-started/quickstart' },
              { text: 'Install & Deploy', link: '/en/getting-started/deploy' },
              { text: 'Core Concepts (Visual)', link: '/en/getting-started/core-concepts' }
            ]
          },
          {
            text: 'Step-by-Step Guides',
            items: [
              { text: 'First Emby / Jellyfin Proxy', link: '/en/guides/emby-jellyfin' },
              { text: 'Service Center Overview', link: '/en/guides/services' },
              { text: 'HTTP / HTTPS Web Services', link: '/en/guides/services-web' },
              { text: 'L4 Port Forwarding (TCP/UDP/SNI)', link: '/en/guides/services-port' },
              { text: 'Auto SSL & ACME Certificates', link: '/en/guides/certificates' },
              { text: 'Multi-Node Agents', link: '/en/guides/agents' },
              { text: 'Relay Chains & Tunnels', link: '/en/guides/relay' },
              { text: 'Alerts (Telegram / Webhook)', link: '/en/guides/alerts' },
              { text: 'Multi-DNS & DDNS', link: '/en/guides/multi-dns-ddns' },
              { text: 'Official Plugin Ecosystem', link: '/en/guides/plugins' },
              { text: 'Traffic Accounting & Quotas', link: '/en/guides/traffic-quota' },
              { text: 'Logs & Prometheus Metrics', link: '/en/guides/observability' },
              { text: 'Egress Profiles (Advanced)', link: '/en/guides/egress-profiles' },
              { text: 'Advanced Field Reference', link: '/en/guides/services-advanced' }
            ]
          },
          {
            text: 'Deployment & Operations',
            collapsed: false,
            items: [
              { text: 'Backup & Restore', link: '/en/operations/backup-restore' },
              { text: 'Service Center Upgrade & Migration', link: '/en/operations/upgrade-service-center' },
              { text: 'Storage & Agent Migration', link: '/en/operations/migration' },
              { text: 'Internal PKI Operations', link: '/en/operations/internal-pki' },
              { text: 'Agent Generation Operations', link: '/en/operations/agent-generation' },
              { text: 'Standalone Agent Hot Upgrade', link: '/en/operations/agent-hot-upgrade' }
            ]
          },
          {
            text: 'Troubleshooting & FAQ',
            items: [
              { text: 'Troubleshooting & Newbie FAQ', link: '/en/operations/troubleshooting' }
            ]
          },
          {
            text: 'Reference',
            collapsed: true,
            items: [
              { text: 'Environment Variables', link: '/en/reference/environment-variables' },
              { text: 'Architecture & Design', link: '/en/reference/architecture' },
              { text: 'Service & Control Plane API / MCP', link: '/en/reference/api' },
              { text: 'Security Best Practices', link: '/en/reference/security' },
              { text: 'Agent Sync Protocol & Revisions', link: '/en/reference/agent-revisions' },
              { text: 'Relay Protocol Internals', link: '/en/reference/relay-internals' },
              { text: 'Traffic Accounting Internals', link: '/en/reference/traffic-accounting' },
              { text: 'Development & Build', link: '/en/reference/development' }
            ]
          }
        ],
        footer: {
          message: 'Released under the GNU General Public License v3.0.',
          copyright: 'Copyright © Nginx-Reverse-Emby contributors'
        }
      }
    }
  },
  themeConfig: {
    logo: '/favicon.ico',
    siteTitle: 'Nginx-Reverse-Emby',
    search: {
      provider: 'local',
      options: {
        locales: {
          root: {
            translations: {
              button: {
                buttonText: '搜索',
                buttonAriaLabel: '搜索文档'
              },
              modal: {
                displayDetails: '显示详细列表',
                resetButtonTitle: '清除搜索',
                backButtonTitle: '关闭搜索',
                noResultsText: '没有找到结果',
                footer: {
                  selectText: '选择',
                  selectKeyAriaLabel: 'Enter',
                  navigateText: '切换',
                  navigateUpKeyAriaLabel: '上箭头',
                  navigateDownKeyAriaLabel: '下箭头',
                  closeText: '关闭',
                  closeKeyAriaLabel: 'Escape'
                }
              }
            }
          },
          en: {
            translations: {
              button: {
                buttonText: 'Search',
                buttonAriaLabel: 'Search docs'
              },
              modal: {
                displayDetails: 'Display detailed list',
                resetButtonTitle: 'Reset search',
                backButtonTitle: 'Close search',
                noResultsText: 'No results found',
                footer: {
                  selectText: 'to select',
                  selectKeyAriaLabel: 'Enter',
                  navigateText: 'to navigate',
                  navigateUpKeyAriaLabel: 'Up arrow',
                  navigateDownKeyAriaLabel: 'Down arrow',
                  closeText: 'to close',
                  closeKeyAriaLabel: 'Escape'
                }
              }
            }
          }
        }
      }
    },
    socialLinks: [
      { icon: 'github', link: 'https://github.com/sakullla/nginx-reverse-emby' }
    ]
  },
  markdown: {
    lineNumbers: true,
    config(md) {
      const defaultFence = md.renderer.rules.fence
      md.renderer.rules.fence = (tokens, idx, options, env, self) => {
        const token = tokens[idx]
        if (token.info.trim() === 'mermaid') {
          const encoded = encodeURIComponent(token.content.trim())
          return `<MermaidBlock code="${encoded}" />\n`
        }
        return defaultFence ? defaultFence(tokens, idx, options, env, self) : self.renderToken(tokens, idx, options)
      }
    }
  }
})
