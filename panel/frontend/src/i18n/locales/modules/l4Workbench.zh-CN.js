export default {
  l4Workbench: {
    createTitle: '新建 L4 规则',
    editTitle: '编辑 L4 规则',
    copyTitle: '复制 L4 规则',
    flow: {
      ariaLabel: '实时转发路径预览',
      listen: '监听入口',
      pipeline: '策略与中转',
      target: '转发目标',
      directForward: '直连转发',
      proxyExit: '代理出口',
      proxyAuth: '入口认证',
      proxyProtocol: 'PROXY Protocol',
      securityPlugin: '安全插件',
      relayHops: 'Relay {count} 跳',
      egress: '出口 Profile',
      backendsCount: '{count} 个后端',
      emptyListen: '填写监听端口',
      emptyTarget: '填写目标后端地址',
      jumpHint: '点击跳转到「{section}」模块'
    },
    mode: {
      label: '工作模式',
      tcp: {
        title: '端口转发',
        desc: '将 TCP / UDP 单端口或连续端口段直接转发到目标后端'
      },
      tlsSni: {
        title: 'TLS SNI 分流',
        desc: '不解密证书，按 TLS 握手域名将流量路由至不同后端',
        tcpOnlyBadge: '仅 TCP'
      },
      proxy: {
        title: '代理入口',
        desc: '提供 SOCKS / HTTP 代理入口，按需启用账号密码认证（无需后端）'
      }
    },
    core: {
      listenTitle: '监听入口',
      portRangeToggle: '启用连续端口段',
      sniTitle: 'TLS SNI 分流配置',
      proxyAuthTitle: '代理入口认证',
      udpProxyHint: 'UDP 代理入口需配合同主机同端口的 TCP 代理规则（SOCKS5 UDP Associate）使用。',
      backendsTitle: '目标后端',
      statusAndTags: '状态与标签'
    },
    sections: {
      proxyProtocol: {
        title: 'PROXY Protocol',
        summary: '配置接收 PROXY Protocol、向上游透传及可信代理来源列表（仅 TCP）'
      },
      security: {
        title: '安全防护插件',
        summary: '绑定官方安全策略（IP 策略 / 限流）以保护四层入口'
      },
      routing: {
        title: '中转链路、出口与日志',
        summary: '配置 Relay 转发链路、负载均衡、网络出口 Profile 与代理访问日志'
      }
    }
  }
}
