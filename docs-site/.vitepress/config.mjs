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
      description: '通用 HTTP/HTTPS 反代 + L4 TCP/UDP 转发控制面板：自动证书、官方插件生态、多 DNS、告警与可观测性。',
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
          { text: '操作指南', link: '/guides/http-rules' },
          { text: '插件与运维', link: '/guides/plugins' },
          { text: '参考', link: '/reference/architecture' },
          { text: 'GitHub', link: 'https://github.com/sakullla/nginx-reverse-emby' }
        ],
        sidebar: [
          {
            text: '新手入门',
            items: [
              { text: '快速开始', link: '/getting-started/quickstart' },
              { text: '部署指南', link: '/getting-started/deploy' },
              { text: '核心概念', link: '/getting-started/core-concepts' }
            ]
          },
          {
            text: '代理与服务',
            items: [
              { text: '统一服务（Services）', link: '/guides/services' },
              { text: 'HTTP / HTTPS 反向代理', link: '/guides/http-rules' },
              { text: 'L4 端口转发与 SNI', link: '/guides/l4-rules' },
              { text: 'Emby / Jellyfin 反代', link: '/guides/emby-jellyfin' },
              { text: '出口 Profile 与 Relay', link: '/guides/egress-profiles' },
              { text: 'Relay 隧道', link: '/guides/relay' }
            ]
          },
          {
            text: '证书、DNS 与节点',
            items: [
              { text: '证书与 HTTPS', link: '/guides/certificates' },
              { text: '多 DNS 与 DDNS', link: '/guides/multi-dns-ddns' },
              { text: 'Agent 节点管理', link: '/guides/agents' },
              { text: '流量额度', link: '/guides/traffic-quota' }
            ]
          },
          {
            text: '插件、告警与可观测性',
            items: [
              { text: '官方插件生态', link: '/guides/plugins' },
              { text: '告警通知中心', link: '/guides/alerts' },
              { text: '日志与 Prometheus 监控', link: '/guides/observability' }
            ]
          },
          {
            text: '参考',
            items: [
              { text: '架构与设计', link: '/reference/architecture' },
              { text: '环境变量速查', link: '/reference/environment-variables' },
              { text: 'Agent revision API', link: '/reference/agent-revisions' },
              { text: 'Relay 协议内幕', link: '/reference/relay-internals' },
              { text: '流量统计原理', link: '/reference/traffic-accounting' },
              { text: '安全最佳实践', link: '/reference/security' },
              { text: '开发与构建', link: '/reference/development' }
            ]
          },
          {
            text: '运维',
            items: [
              { text: '内部 PKI 升级', link: '/operations/internal-pki' },
              { text: '备份与恢复', link: '/operations/backup-restore' },
              { text: '数据迁移', link: '/operations/migration' },
              { text: 'Agent generation', link: '/operations/agent-generation' },
              { text: 'Agent 热升级', link: '/operations/agent-hot-upgrade' },
              { text: '排障指南', link: '/operations/troubleshooting' }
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
      description: 'General-purpose HTTP/HTTPS reverse proxy & L4 TCP/UDP forwarding control plane: auto HTTPS, official plugins, Multi-DNS, alerts, and observability.',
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
          { text: 'Getting Started', link: '/en/getting-started/quickstart' },
          { text: 'Guides', link: '/en/guides/http-rules' },
          { text: 'Plugins & Ops', link: '/en/guides/plugins' },
          { text: 'Reference', link: '/en/reference/environment-variables' },
          { text: 'GitHub', link: 'https://github.com/sakullla/nginx-reverse-emby' }
        ],
        sidebar: [
          {
            text: 'Getting Started',
            items: [
              { text: 'Quick Start', link: '/en/getting-started/quickstart' },
              { text: 'Deployment Guide', link: '/en/getting-started/deploy' },
              { text: 'Core Concepts', link: '/en/getting-started/core-concepts' }
            ]
          },
          {
            text: 'Proxy & Services',
            items: [
              { text: 'Unified Services', link: '/en/guides/services' },
              { text: 'HTTP / HTTPS Reverse Proxy', link: '/en/guides/http-rules' },
              { text: 'L4 Forwarding & TLS SNI', link: '/en/guides/l4-rules' },
              { text: 'Egress Profiles & Relay Mesh', link: '/en/guides/egress-profiles' },
              { text: 'Relay Tunnels', link: '/en/guides/relay' }
            ]
          },
          {
            text: 'Certificates, DNS & Nodes',
            items: [
              { text: 'Certificates & ACME HTTPS', link: '/en/guides/certificates' },
              { text: 'Multi-DNS & DDNS', link: '/en/guides/multi-dns-ddns' },
              { text: 'Agent Nodes (Linux / macOS / Windows)', link: '/en/guides/agents' },
              { text: 'Traffic Accounting & Quotas', link: '/en/guides/traffic-quota' }
            ]
          },
          {
            text: 'Plugins, Alerts & Observability',
            items: [
              { text: 'Official Plugin Ecosystem', link: '/en/guides/plugins' },
              { text: 'Alert Notification Center', link: '/en/guides/alerts' },
              { text: 'Logs & Prometheus Metrics', link: '/en/guides/observability' }
            ]
          },
          {
            text: 'Reference & Operations',
            items: [
              { text: 'Environment Variables', link: '/en/reference/environment-variables' },
              { text: 'Backup, Security & Troubleshooting', link: '/en/operations/troubleshooting' }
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
