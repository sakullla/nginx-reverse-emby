// Reusable service field & advanced editor strings (zh-CN).
export default {
  serviceFields: {
    common: {
      add: '添加',
      remove: '移除',
      moveUp: '上移',
      moveDown: '下移',
      inherit: '跟随默认',
      enabled: '开启',
      disabled: '关闭',
      customized: '已自定义',
      customizedCount: '已自定义 {count} 项',
      defaultSummary: '使用默认设置',
      none: '无',
      reset: '重置变更',
      saveChanges: '保存更改',
      reviewDiff: '查看变更并保存',
      confirmSave: '确认保存',
      noChanges: '暂无未保存的修改',
      linesHint: '每行一项，支持逗号分隔'
    },
    webEntry: {
      frontendUrl: '访问地址（域名与协议）',
      frontendUrlDesc: '外部浏览器访问该网站的完整地址，如 https://media.example.com。',
      frontendUrlPlaceholder: 'https://media.example.com',
      protocolAria: '访问协议',
      redirectLabel: '自动将 HTTP 跳转到 HTTPS',
      redirectDesc: '用户访问 http:// 时自动重定向到 https://（仅 HTTPS 入口且非 80 端口可用）。',
      redirectStatusLabel: '重定向状态码',
      redirectStatus301: '301 永久重定向（推荐）',
      redirectStatus308: '308 保留请求方法永久重定向',
      http3Label: 'HTTP/3（QUIC）',
      http3Desc: '仅 HTTPS 入口生效，可覆盖节点的默认 HTTP/3 开关。'
    },
    portEntry: {
      protocolLabel: '传输协议',
      protocolDesc: '选择转发 TCP 还是 UDP 流量。',
      listenModeLabel: '监听模式',
      listenModeTcp: '标准端口转发',
      listenModeTlsSni: 'TLS SNI 按域名分流（仅 TCP）',
      listenModeProxy: '代理入口（SOCKS / HTTP）',
      listenHostLabel: '监听地址',
      listenHostDesc: '默认 0.0.0.0 监听全部网卡，也可指定具体 IPv4/IPv6 地址。',
      listenHostPlaceholder: '0.0.0.0',
      listenPortLabel: '对外端口',
      listenPortStartLabel: '起始端口',
      listenPortEndLabel: '结束端口',
      listenPortRangeDesc: '端口段单条最多包含 1000 个端口（1-65535）。',
      rangeToggle: '转发连续端口段',
      backendPortModeLabel: '后端端口映射方式',
      backendPortModeDesc: '决定端口段内的每个外部端口如何映射到后端端口。',
      backendPortModeOffset: '按偏移量递增映射（推荐）',
      backendPortModeFixed: '全部映射到同一固定后端端口',
      sniHostsLabel: 'SNI 匹配域名',
      sniHostsDesc: '支持精确域名与前导通配符（如 *.media.example.com），不能填写 IP 地址。',
      sniHostsPlaceholder: 'stream.example.com\n*.media.example.com',
      sniDefaultLabel: '作为同端口未匹配域名的兜底路由',
      sniDefaultDesc: '同地址同端口下仅允许一个服务开启兜底路由。',
      proxyAuthTitle: '代理入口鉴权',
      proxyAuthEnable: '启用账号密码认证',
      proxyAuthDesc: '开启后连接该代理入口需要提供用户名和密码。',
      proxyAuthUsername: '用户名',
      proxyAuthPassword: '密码',
      proxyAuthPasswordEditPlaceholder: '留空以保留已保存的密码',
      proxyAuthPasswordNewPlaceholder: '输入代理认证密码',
      udpProxyNotice: '提示：UDP 代理入口要求同一地址与端口上已存在 TCP 代理入口。'
    },
    backends: {
      titleWeb: '后端地址',
      descWeb: '填写一个或多个上游 HTTP/HTTPS 地址，支持多后端负载均衡。',
      titlePort: '后端目标（主机与端口）',
      descPort: '填写上游服务的 IP/域名与端口，支持多后端负载均衡。',
      modeLabel: '后端来源',
      modeUrl: 'HTTP / HTTPS 地址',
      modePluginProvider: '插件提供者（Plugin Provider）',
      urlPlaceholder: 'http://127.0.0.1:8096',
      hostLabel: '后端主机',
      hostPlaceholder: '127.0.0.1 或内网域名',
      portLabel: '后端端口',
      portPlaceholder: '25565',
      pluginInstanceLabel: '插件实例 ID',
      pluginInstancePlaceholder: '例如：official-media-1',
      pluginProviderIdLabel: '提供者 ID',
      pluginProviderIdPlaceholder: '例如：default',
      addBackend: '添加后端',
      lbLabel: '负载均衡策略',
      lbDesc: '存在多个后端时如何分配流量。',
      lbAdaptive: '自适应（Adaptive，推荐）',
      lbRoundRobin: '轮询（Round Robin）',
      lbRandom: '随机（Random）'
    },
    basicAuth: {
      enableLabel: '启用 HTTP Basic Auth 访问密码',
      enableDesc: '访问该网站前要求浏览器输入用户名和密码。',
      realmLabel: '认证提示域（Realm）',
      realmPlaceholder: 'Restricted',
      usersLabel: '账号列表',
      usernamePlaceholder: '用户名',
      passwordPlaceholder: '密码',
      passwordKeepPlaceholder: '留空保留原密码',
      addUser: '添加账号',
      emptyUsers: '尚未添加 Basic Auth 账号'
    },
    headers: {
      requestTitle: '自定义请求头（转发至上游）',
      requestDesc: '在转发给后端的请求中附加或覆盖 HTTP Header。',
      addRequestHeader: '添加请求头',
      responseTitle: '自定义响应头（返回给客户端）',
      responseDesc: '对返回给浏览器的响应头执行设置、追加或删除操作。',
      addResponseHeader: '添加响应头',
      namePlaceholder: 'Header 名称',
      valuePlaceholder: 'Header 值',
      deleteNoValue: '删除操作无需填写值',
      opSet: '覆盖（set）',
      opAdd: '追加（add）',
      opDelete: '删除（delete）',
      emptyRequest: '未配置自定义请求头',
      emptyResponse: '未配置自定义响应头'
    },
    securityHeaders: {
      presetsLabel: '安全响应头预设',
      presetOff: '关闭',
      presetStandard: '标准推荐',
      presetStrict: '严格（含 Preload）',
      hstsLabel: '启用 HSTS（Strict-Transport-Security）',
      hstsDesc: '要求浏览器在指定时间内强制使用 HTTPS 访问。',
      hstsMaxAgeLabel: 'HSTS 有效期（秒）',
      hstsSubdomainsLabel: '包含子域名（includeSubDomains）',
      hstsPreloadLabel: '允许预加载（preload）',
      xFrameLabel: 'X-Frame-Options',
      xFrameNone: '不设置',
      xFrameSameOrigin: 'SAMEORIGIN（仅允许同源嵌入）',
      xFrameDeny: 'DENY（禁止页面被 iframe 嵌入）',
      referrerLabel: 'Referrer-Policy',
      referrerNone: '不设置'
    },
    cors: {
      enableLabel: '启用跨域响应头（CORS）',
      enableDesc: '为浏览器跨域请求自动返回 Access-Control-* 响应头。',
      allowOriginsLabel: '允许的来源（Allow-Origins）',
      allowOriginsPlaceholder: 'https://app.example.com',
      allowMethodsLabel: '允许的方法（Allow-Methods）',
      allowMethodsPlaceholder: 'GET, POST, PUT, DELETE, OPTIONS',
      allowHeadersLabel: '允许的请求头（Allow-Headers）',
      allowHeadersPlaceholder: 'Authorization, Content-Type',
      exposeHeadersLabel: '暴露的响应头（Expose-Headers）',
      exposeHeadersPlaceholder: 'X-Request-Id',
      allowCredentialsLabel: '允许携带凭据（Allow-Credentials）',
      allowCredentialsDesc: '开启时 Allow-Origins 不能包含通配符 *。',
      maxAgeLabel: '预检缓存时间（Max-Age，秒）'
    },
    upstream: {
      proxyRedirectLabel: '重写上游 302 / 307 重定向（Proxy Redirect）',
      proxyRedirectDesc: '自动将后端返回的跳转地址改写为对外访问域名，避免跳回内网地址。',
      passProxyHeadersLabel: '传递标准代理头（X-Forwarded-* / X-Real-IP）',
      passProxyHeadersDesc: '将真实客户端 IP 与协议透传给上游服务。',
      rillightLabel: 'Rillight 媒体播放与流式加速',
      rillightDesc: '针对 Emby / Jellyfin 等大流量流式媒体播放与断点恢复进行优化。',
      userAgentLabel: '自定义上游 User-Agent',
      userAgentDesc: '留空则透传客户端原始 User-Agent。',
      userAgentPresetLabel: '常用预设',
      userAgentPresetPass: '透传客户端（默认）',
      userAgentCustomPlaceholder: '自定义 User-Agent 字符串',
      trustedProxyLabel: '受信任代理网段（Trusted Proxy Ranges）',
      trustedProxyDesc: '仅信任来自这些 IP / CIDR 的 X-Forwarded-For 头（如 CDN 或前置反代）。',
      trustedProxyPlaceholder: '10.0.0.0/8\n192.168.0.0/16',
      tlsTitle: '上游 TLS 与 SNI',
      tlsInsecureLabel: '跳过上游自签名证书校验（Insecure Skip Verify）',
      tlsInsecureDesc: '仅在后端使用内网自签名 HTTPS 证书时开启。',
      tlsServerNameLabel: '上游 TLS SNI 主机名',
      tlsServerNamePlaceholder: 'origin.internal（留空则使用后端主机名）',
      timeoutsTitle: '上游超时（毫秒，0 表示默认）',
      timeoutDial: '建连超时（dial_ms）',
      timeoutTls: 'TLS 握手超时（tls_handshake_ms）',
      timeoutRespHeader: '响应头超时（response_header_ms）'
    },
    proxyProtocol: {
      udpDisabledNotice: 'PROXY Protocol 仅适用于 TCP 协议，UDP 服务不可用。',
      decodeLabel: '解码入站 PROXY Protocol（Decode）',
      decodeDesc: '从前置负载均衡器传入的 PROXY Protocol 头中还原真实客户端 IP。',
      sendLabel: '向上游发送 PROXY Protocol（Send）',
      sendDesc: '连接后端时附带 PROXY Protocol 头，要求后端明确支持解析。',
      trustedPeersLabel: '受信任来源网段（Trusted Peers）',
      trustedPeersDesc: '允许携带 PROXY Protocol 头的上游代理 IP 或 CIDR 列表。',
      trustedPeersPlaceholder: '10.0.0.0/8\n127.0.0.1/32'
    },
    routing: {
      pathModeLabel: '连接路径模式',
      pathModeDesc: '控制入口节点如何到达后端服务。',
      pathModes: {
        auto: '自动判断（推荐）',
        direct: '强制直连',
        relay: '自动单跳 Relay',
        custom: '自定义多跳 Relay'
      },
      relayPortLabel: '首选 Relay 监听端口（可选）',
      relayPortDesc: '仅在需要自动创建新监听器时生效，留空由系统自动分配。',
      relayHostLabel: '首选 Relay 公网地址（可选）',
      relayHostDesc: '留空时优先取服务侧节点已知公网地址。',
      relayHostPlaceholder: '例如：relay.example.com 或公网 IP',
      relayLayersLabel: '多跳 Relay 层级配置',
      relayLayersDesc: '每一跳可配置一个或多个监听器实现高可用，总展开路径不超过 32 条。',
      layerTitle: '第 {index} 跳',
      addLayer: '新增一跳',
      removeLayer: '删除此跳',
      listenerSelectPlaceholder: '选择监听器加入此跳',
      listenerIdPlaceholder: '输入监听器 ID 并回车',
      addListenerById: '添加 ID',
      noListenersHint: '当前暂无可选 Relay 监听器，可在「高级 → Relay 监听器」中创建，或直接输入监听器 ID。',
      relayObfsLabel: '启用 Relay 流量混淆（Obfs）',
      relayObfsDesc: '仅在使用 Relay 路径且为网站或 TCP 端口服务时可用。',
      egressLabel: '出口 Profile',
      egressDesc: '指定该服务连接上游或出网时使用的代理出口。',
      egressDefault: '直接出网（不使用出口 Profile）'
    },
    policyLogging: {
      policyIdLabel: 'WASM / 插件策略 ID',
      policyIdDesc: '绑定已发布的插件策略标识（如 waf、ip-policy）；留空表示不绑定。',
      policyIdPlaceholder: '例如：policy:official.waf:default',
      policyOverlayLabel: '策略覆盖配置（JSON Overlay，可选）',
      policyOverlayDesc: '对该服务生效的局部 JSON 覆盖参数（不超过 128 KiB）。',
      policyOverlayPlaceholder: '{ "mode": "block" }',
      policyOverlayInvalid: '策略覆盖必须是合法的 JSON',
      accessLogLabel: '访问日志记录',
      accessLogDesc: '控制该服务是否输出访问日志，可覆盖节点全局默认配置。',
      tagsLabel: '服务标签',
      tagsDesc: '用逗号或回车分隔多个标签，用于列表筛选与分类。',
      tagsPlaceholder: '例如：media, production',
      legacyUnmappedTitle: '保留的历史迁移字段（只读）',
      legacyUnmappedDesc: '以下字段来自旧版规则迁移，系统将原样保留以避免数据丢失：'
    },
    editor: {
      title: '服务高级设置',
      subtitle: '默认折叠以保持简洁；任何已偏离默认值的分组都会显示「已自定义」标记。',
      sections: {
        accessSecurity: {
          title: '访问控制与安全',
          desc: 'Basic Auth、安全响应头、受信任代理网段与 WASM/WAF 策略。'
        },
        headersCors: {
          title: '请求头、响应头与 CORS',
          desc: '自定义转发请求头、响应头改写与浏览器跨域策略。'
        },
        protocolPerf: {
          title: '协议、重定向与加速',
          desc: 'HTTP→HTTPS 跳转、HTTP/3、Rillight 流式加速、302/307 重写与 User-Agent。'
        },
        upstreamTimeouts: {
          title: '多后端、上游 TLS 与超时',
          desc: '多后端负载均衡、插件后端、上游证书校验/SNI 与三段超时。'
        },
        portEntryMode: {
          title: '入口协议、端口段、TLS SNI 与代理鉴权',
          desc: '修改监听协议、端口段偏移/固定映射、SNI 分流域名与代理入口账号。'
        },
        portBackends: {
          title: '多后端与负载均衡',
          desc: '配置多个后端主机端口及流量分发策略。'
        },
        proxyProtocol: {
          title: 'PROXY Protocol',
          desc: '配置入站解码、出站发送与受信任来源网段。'
        },
        routingRelay: {
          title: '路由、多跳 Relay 与出口 Profile',
          desc: '路径模式、自定义多跳 Relay 监听器、混淆开关与出口 Profile。'
        },
        loggingMeta: {
          title: '策略、访问日志与标签',
          desc: '策略绑定、访问日志开关、服务标签与迁移保留项。'
        }
      },
      cutover: {
        title: '入口切换方式',
        desc: '检测到入口域名、端口、协议或入口节点发生变化。',
        replace: '自动替换（默认）',
        replaceDesc: '新入口生效并就绪后自动停用旧入口；新入口失败时保留旧入口。',
        parallel: '平滑切换（并行观察）',
        parallelDesc: '新旧入口同时运行，待你在服务详情页手动确认后再停用旧入口。'
      },
      diff: {
        modalTitle: '确认配置变更',
        modalSubtitle: '提交前请核对以下字段改动。纯名称或标签变更不会触发节点重新下发。',
        fieldCol: '配置项',
        beforeCol: '变更前',
        afterCol: '变更后',
        empty: '未检测到字段变化。',
        metaOnlyNotice: '本次仅修改名称或标签，不会触发配置重新下发或证书重签。',
        entryChangeNotice: '本次修改了入口配置，保存后将按所选切换方式应用到相关节点。'
      }
    }
  }
}
