export default {
  ruleWorkbench: {
    createTitle: '新建 HTTP 规则',
    editTitle: '编辑 HTTP 规则',
    copyTitle: '复制 HTTP 规则',
    flow: {
      ariaLabel: '实时流量路径预览',
      entry: '访问入口',
      policy: '策略与中转',
      backend: '目标后端',
      directForward: '直连转发',
      httpToHttps: 'HTTP→HTTPS',
      http3: 'HTTP/3',
      basicAuth: 'Basic Auth',
      securityPlugin: '安全插件',
      securityHeaders: '安全头',
      cors: 'CORS',
      responseHeaders: '响应头',
      upstreamTuning: '回源调优',
      relayHops: 'Relay {count} 跳',
      egress: '出口 Profile',
      pluginBackend: '插件后端',
      backendsCount: '{count} 个后端',
      emptyEntry: '填写入口域名或地址',
      emptyBackend: '填写目标后端地址',
      jumpHint: '点击跳转到「{section}」模块'
    },
    presets: {
      label: '场景预设',
      hint: '仅填充推荐选项，不覆盖已输入的域名与后端',
      httpsSite: 'HTTPS 站点',
      httpsSiteDesc: 'HTTPS 入口 + HTTP 自动跳转 + 防点击劫持',
      mediaServer: 'Emby / 媒体服',
      mediaServerDesc: 'HTTPS + Rillight 播放加速 + 透传客户端 IP',
      intranetHttp: '内网 HTTP',
      intranetHttpDesc: 'HTTP 入口 + 轻量直连转发',
      applied: '已应用「{name}」预设'
    },
    core: {
      title: '基础配置',
      entryLabel: '访问入口',
      backendsLabel: '目标后端',
      addBackend: '添加后端',
      httpsOptions: 'HTTPS 选项',
      redirectHttps: 'HTTP 自动跳转 HTTPS',
      http3: 'HTTP/3 (QUIC)',
      statusAndTags: '状态与标签'
    },
    sections: {
      security: {
        title: '访问安全与防护',
        summary: '配置 HTTP Basic Auth 认证与官方安全防护插件（WAF / IP 策略 / 限流）'
      },
      headers: {
        title: '安全头、CORS 与自定义响应头',
        summary: '配置 HSTS、防点击劫持、跨域策略（CORS）与响应头增删改'
      },
      upstream: {
        title: '回源与代理调优',
        summary: '配置 Rillight 加速、客户端 IP 透传、负载均衡、上游 TLS、超时、UA 与自定义请求头'
      },
      routing: {
        title: '中转链路、出口与日志',
        summary: '配置 Relay 多跳中转链路、隐私增强、网络出口 Profile 与代理访问日志'
      }
    }
  }
}
