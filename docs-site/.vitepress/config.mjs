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
    ['meta', { name: 'theme-color', content: '#2563eb' }],
    ['link', { rel: 'icon', href: `${base}favicon.ico`, sizes: 'any' }]
  ],
  locales: {
    root: {
      label: '简体中文',
      lang: 'zh-CN',
      title: 'Nginx-Reverse-Emby',
      description: '从自己的设备出发，配置 HTTPS、访问媒体库或转发游戏端口。',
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
          { text: '新手入门', link: '/getting-started/quickstart' },
          { text: '安装', link: '/getting-started/deploy' },
          { text: '管理服务', link: '/guides/services' },
          { text: '排障', link: '/operations/troubleshooting' },
          { text: '升级与运维', link: '/operations/upgrade-service-center' },
          { text: 'API', link: '/reference/api' }
        ],
        sidebar: [
          {
            text: '新手入门',
            items: [
              { text: '发布第一个服务', link: '/getting-started/quickstart' },
              { text: '安装与登录', link: '/getting-started/deploy' },
              { text: '打不开怎么办？', link: '/operations/troubleshooting' },
              { text: '核心概念', link: '/getting-started/core-concepts' }
            ]
          },
          {
            text: '发布与管理',
            items: [
              { text: '服务中心总览', link: '/guides/services' },
              { text: '发布网站或 API', link: '/guides/services-web' },
              { text: '转发游戏等端口', link: '/guides/services-port' },
              { text: '高级设置与字段参考', link: '/guides/services-advanced' },
              { text: 'Emby / Jellyfin 媒体服务', link: '/guides/emby-jellyfin' }
            ]
          },
          {
            text: '节点、证书与基础设施',
            collapsed: true,
            items: [
              { text: '节点管理（Agent）', link: '/guides/agents' },
              { text: '证书与 HTTPS', link: '/guides/certificates' },
              { text: '多 DNS 与 DDNS', link: '/guides/multi-dns-ddns' },
              { text: 'Relay 隧道（高级）', link: '/guides/relay' },
              { text: '出口 Profile（高级）', link: '/guides/egress-profiles' },
              { text: '流量统计与额度', link: '/guides/traffic-quota' }
            ]
          },
          {
            text: '插件、告警与可观测性',
            collapsed: true,
            items: [
              { text: '官方插件生态', link: '/guides/plugins' },
              { text: '告警通知中心', link: '/guides/alerts' },
              { text: '日志与 Prometheus 监控', link: '/guides/observability' }
            ]
          },
          {
            text: '参考',
            collapsed: true,
            items: [
              { text: '服务与控制面 API', link: '/reference/api' },
              { text: '架构与设计', link: '/reference/architecture' },
              { text: '环境变量速查', link: '/reference/environment-variables' },
              { text: 'Agent 同步协议与 Revision', link: '/reference/agent-revisions' },
              { text: 'Relay 协议内幕', link: '/reference/relay-internals' },
              { text: '流量统计原理', link: '/reference/traffic-accounting' },
              { text: '安全最佳实践', link: '/reference/security' },
              { text: '开发与构建', link: '/reference/development' }
            ]
          },
          {
            text: '运维与升级',
            collapsed: true,
            items: [
              { text: '服务中心升级与迁移指南', link: '/operations/upgrade-service-center' },
              { text: '备份与恢复', link: '/operations/backup-restore' },
              { text: '存储与节点迁移', link: '/operations/migration' },
              { text: '内部 PKI 运维', link: '/operations/internal-pki' },
              { text: 'Agent Generation 运维', link: '/operations/agent-generation' },
              { text: '独立 Agent 热升级', link: '/operations/agent-hot-upgrade' }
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
      description: 'Install the panel, publish a website or game port, and test access from a real client.',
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
          { text: 'Start', link: '/en/getting-started/quickstart' },
          { text: 'Install', link: '/en/getting-started/deploy' },
          { text: 'Services', link: '/en/guides/services' },
          { text: 'Troubleshoot', link: '/en/operations/troubleshooting' },
          { text: 'Upgrade', link: '/en/operations/upgrade-service-center' },
          { text: 'API', link: '/en/reference/api' }
        ],
        sidebar: [
          {
            text: 'Getting Started',
            items: [
              { text: 'Publish your first service', link: '/en/getting-started/quickstart' },
              { text: 'Install and sign in', link: '/en/getting-started/deploy' },
              { text: 'Can’t connect?', link: '/en/operations/troubleshooting' },
              { text: 'Core Concepts', link: '/en/getting-started/core-concepts' }
            ]
          },
          {
            text: 'Publish and manage',
            items: [
              { text: 'Service Center Overview', link: '/en/guides/services' },
              { text: 'Publish a website or API', link: '/en/guides/services-web' },
              { text: 'Forward a game or app port', link: '/en/guides/services-port' },
              { text: 'Advanced Settings & Field Reference', link: '/en/guides/services-advanced' },
              { text: 'Emby / Jellyfin Media Services', link: '/en/guides/emby-jellyfin' }
            ]
          },
          {
            text: 'Nodes, Certificates & Infrastructure',
            collapsed: true,
            items: [
              { text: 'Agent Nodes (Linux / macOS / Windows)', link: '/en/guides/agents' },
              { text: 'Certificates & ACME HTTPS', link: '/en/guides/certificates' },
              { text: 'Multi-DNS & DDNS', link: '/en/guides/multi-dns-ddns' },
              { text: 'Relay Tunnels (Advanced)', link: '/en/guides/relay' },
              { text: 'Egress Profiles (Advanced)', link: '/en/guides/egress-profiles' },
              { text: 'Traffic Accounting & Quotas', link: '/en/guides/traffic-quota' }
            ]
          },
          {
            text: 'Plugins, Alerts & Observability',
            collapsed: true,
            items: [
              { text: 'Official Plugin Ecosystem', link: '/en/guides/plugins' },
              { text: 'Alert Notification Center', link: '/en/guides/alerts' },
              { text: 'Logs & Prometheus Metrics', link: '/en/guides/observability' }
            ]
          },
          {
            text: 'Reference',
            collapsed: true,
            items: [
              { text: 'Service & Control Plane API', link: '/en/reference/api' },
              { text: 'Architecture & Design', link: '/en/reference/architecture' },
              { text: 'Environment Variables', link: '/en/reference/environment-variables' },
              { text: 'Agent Sync Protocol & Revisions', link: '/en/reference/agent-revisions' },
              { text: 'Relay Protocol Internals', link: '/en/reference/relay-internals' },
              { text: 'Traffic Accounting Internals', link: '/en/reference/traffic-accounting' },
              { text: 'Security Best Practices', link: '/en/reference/security' },
              { text: 'Development & Build', link: '/en/reference/development' }
            ]
          },
          {
            text: 'Operations & Upgrade',
            collapsed: true,
            items: [
              { text: 'Service Center Upgrade & Migration', link: '/en/operations/upgrade-service-center' },
              { text: 'Backup & Restore', link: '/en/operations/backup-restore' },
              { text: 'Storage & Agent Migration', link: '/en/operations/migration' },
              { text: 'Internal PKI Operations', link: '/en/operations/internal-pki' },
              { text: 'Agent Generation Operations', link: '/en/operations/agent-generation' },
              { text: 'Standalone Agent Hot Upgrade', link: '/en/operations/agent-hot-upgrade' }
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
    lineNumbers: true
  }
})
