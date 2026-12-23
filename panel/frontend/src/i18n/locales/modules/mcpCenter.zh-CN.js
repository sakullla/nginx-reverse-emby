export default {
  mcpCenter: {
    denied: '只有系统管理员可管理 AI 与 MCP 客户端授权。',
    beginnerTip: {
      title: '可选功能：让 Claude Code / Cursor / Codex 安全协助排查与运维',
      desc: '如果你不使用 AI 编程工具，保持关闭即可。开启后可为 AI 客户端签发只读凭据，自动汇总故障服务、节点状态与日志，无需暴露面板管理员 Token。'
    },
    errors: {
      forbidden: '没有权限，请核对角色授权与访问范围。',
      invalidScope: '请检查授权范围与参数格式；缩权模式下已有权限与范围不能扩大。',
      requestFailed: '请求失败，请检查控制面连接与存储状态。',
      loadOptionsFallback: '部分可选资源未能加载，仍可使用下方手动输入模式填写 ID。',
      invalidAuditServiceId: '服务 ID 必须为正整数。',
      invalidAuditTimeRange: '开始时间不能晚于结束时间。',
      checkTimeout: '连接检查超时（10 秒）：请检查控制面网络可达性、反代超时配置及 TLS 握手。',
      check401: '401 未认证：凭据无效、已过期或已轮换，或前置反代覆盖了 Authorization 鉴权头。',
      check403: '403 已拒绝：请检查是否使用 HTTPS（或本机回环）、Origin 来源策略以及客户端授权范围。',
      check404: '404 未找到：请检查全局 MCP 开关是否已启用，以及前置反代是否正确透传 /mcp 路径。',
      checkNetwork: '网络请求失败：无法连接 /mcp 端点，请检查控制面运行状态、TLS 证书与重定向配置。',
      checkFailed: '连接检查失败：请核对 HTTPS、Origin 来源、Bearer 凭据及反代路径。'
    },
    hero: {
      subtitle: '通过 MCP 协议接入外部 AI 工具，按独立凭据分配最小权限并记录每次调用。',
      enabled: '已启用',
      disabled: '已关闭',
      globalSwitchReadOnly: '切换全局 MCP 开关需要全部权限（*）。你仍可查看接入指引、管理自己签发的客户端及查阅调用记录。',
      endpointLabel: 'MCP 端点地址',
      quickConnectLabel: '一键注册命令（Claude Code 示例）',
      quickConnectHint: '先在终端导出 NRE_MCP_TOKEN，再执行上方命令即可接入；下方客户端指引提供 Cursor / Codex / VS Code 等全部模板。',
      checkEndpoint: '检查连通性',
      checking: '检查中…',
      endpointReachable: '端点可达，已启用 Bearer 凭据鉴权。',
      secureHttps: 'HTTPS 安全连接',
      secureLoopback: '本机回环安全环境',
      insecureTitle: '当前处于非加密远程 HTTP 环境',
      insecureBody: '签发或轮换 MCP 凭据要求通过 HTTPS 或本机回环地址访问。请为控制面配置反代 HTTPS（并保留 /mcp 路径透传）后再签发凭据。',
      metrics: {
        activeClients: '活跃客户端',
        inactiveClients: '已停用 / 过期',
        toolsCount: '可用 MCP 工具',
        recentCalls: '审计记录'
      }
    },
    actions: {
      read: '只读观测（服务/告警/渠道/节点/证书/Bot）',
      logs: '脱敏日志',
      diagnose: '主动诊断',
      preview: '离线预览',
      create: '创建服务',
      update: '修改配置',
      enable: '启用服务',
      disable: '停用服务',
      retry: '重试同步',
      cutover: '入口切换',
      restore: '恢复历史版本'
    },
    actionGroups: {
      observation: '观测只读',
      diagnostics: '诊断与预览',
      mutations: '配置变更（写操作）'
    },
    scope: {
      service_ids: {
        label: '服务范围',
        placeholder: '搜索服务名称、域名或输入 ID（如 12, 34）',
        manualPlaceholder: '输入逗号分隔的服务 ID，例如 12, 34',
        hint: '限定可访问的具体服务。服务与资源组至少设置其一；两者同时设置时取交集。'
      },
      resource_groups: {
        label: '资源组范围',
        placeholder: '搜索资源组名称或 ID',
        manualPlaceholder: '输入逗号分隔的资源组 ID，例如 default',
        hint: '限定可访问的资源组。启用「创建服务」时必须指定资源组。'
      },
      agent_ids: {
        label: '节点范围',
        placeholder: '搜索节点名称或 ID',
        manualPlaceholder: '输入逗号分隔的节点 ID，例如 local, edge-1',
        hint: '诊断、预览与写入操作必须限定可执行节点。'
      },
      domains: {
        label: '允许的入口域名',
        placeholder: '输入域名后按回车，如 *.example.com',
        hint: '支持精确域名或通配符前缀（如 media.example.com、*.example.com）。'
      },
      ports: {
        label: '允许的入口端口',
        placeholder: '输入端口或区间后按回车，如 8000-8100',
        hint: '支持单端口或范围（1–65535），如 8096、8000-8100。'
      },
      destinations: {
        label: '后端目的范围',
        placeholder: '输入 host:port 或 CIDR:port 后按回车',
        hint: '仅允许指向指定主机/网段与端口，如 127.0.0.1:8096、10.0.0.0/24:8000-8100。'
      }
    },
    wizard: {
      title: '客户端接入指引',
      description: '选择你使用的 AI 客户端复制配置片段。凭据始终通过环境变量 NRE_MCP_TOKEN 传入，切勿明文写入配置文件或提交至代码仓库。',
      envBadge: '环境变量：NRE_MCP_TOKEN',
      envExportLabel: '步骤 1：在终端注入凭据环境变量',
      configLabel: '配置片段',
      stepsTitle: '接入步骤',
      troubleshootTitle: '常见错误排查',
      codes: {
        c401: '401 未认证：检查 NRE_MCP_TOKEN 环境变量是否生效、客户端是否已重启，以及凭据是否过期或被轮换。',
        c403: '403 已拒绝：检查是否使用 HTTPS（或本机回环）、Origin 来源策略，以及客户端授权是否包含对应操作与范围。',
        c404: '404 未找到：检查全局 MCP 开关是否已启用，以及前置反向代理是否正确透传 /mcp 路径。'
      },
      clients: {
        claudeCode: {
          label: 'Claude Code',
          fileHint: '命令行 / .mcp.json',
          step1: '先在终端导出环境变量：export NRE_MCP_TOKEN="你的专用凭据"。',
          step2: '执行下方命令将 NRE 注册为用户级或项目级 HTTP MCP 服务，或写入 .mcp.json。',
          step3: '在 Claude Code 中运行 /mcp 确认连接状态与可见工具列表。'
        },
        claudeDesktop: {
          label: 'Claude Desktop',
          fileHint: 'claude_desktop_config.json',
          step1: '通过系统环境或 mcp-remote 代理注入 NRE_MCP_TOKEN 环境变量。',
          step2: '将下方配置合并到 claude_desktop_config.json 的 mcpServers 字段。',
          step3: '完全退出并重新打开 Claude Desktop 即可在工具菜单看到 NRE 工具。'
        },
        cursor: {
          label: 'Cursor',
          fileHint: '.cursor/mcp.json',
          step1: '在启动 Cursor 的 Shell 或系统环境中配置 NRE_MCP_TOKEN。',
          step2: '在工作区 .cursor/mcp.json 或全局 MCP 设置中添加下方配置。',
          step3: '在 Cursor Settings → MCP 中点击刷新，确认绿灯与工具列表。'
        },
        codex: {
          label: 'Codex',
          fileHint: '~/.codex/config.toml',
          step1: '在运行 Codex 的环境中设置 NRE_MCP_TOKEN 环境变量。',
          step2: '将下方 TOML 片段追加至 ~/.codex/config.toml。',
          step3: '重启 Codex 后即可直接调用授权范围内的 NRE MCP 工具。'
        },
        vscode: {
          label: 'VS Code',
          fileHint: '.vscode/mcp.json',
          step1: '在工作区创建或打开 .vscode/mcp.json，写入下方 Streamable HTTP 配置。',
          step2: '首次连接时 VS Code 会安全提示输入 NRE_MCP_TOKEN（不会明文落盘）。',
          step3: '在 Copilot Chat 代理模式中启用 nre 工具集即可使用。'
        },
        windsurf: {
          label: 'Windsurf',
          fileHint: '~/.codeium/windsurf/mcp_config.json',
          step1: '在系统环境中设置 NRE_MCP_TOKEN 环境变量。',
          step2: '打开 Windsurf MCP 配置文件 mcp_config.json 并加入下方服务器项。',
          step3: '在 Cascade 面板刷新 MCP 工具列表以验证连通性。'
        },
        genericHttp: {
          label: '通用 HTTP',
          fileHint: 'Streamable HTTP JSON-RPC',
          step1: '任何支持 MCP Streamable HTTP（协议 2025-11-25）的客户端均可直接接入。',
          step2: '请求头附带 Authorization: Bearer $NRE_MCP_TOKEN 与 Accept: application/json, text/event-stream。',
          step3: '先发送 initialize 与 notifications/initialized，再调用 tools/list 发现可用工具。'
        }
      }
    },
    catalog: {
      title: '可用工具与提示词',
      description: '查看当前控制面开放的 MCP 工具、所需权限与影响级别，并可直接复制常用运维提示词。',
      searchPlaceholder: '搜索工具名称、用途或权限…',
      countBadge: '{count} 个工具',
      categories: {
        all: '全部',
        readonly: '只读查看',
        diagnostics: '诊断排查',
        mutations: '配置变更'
      },
      risk: {
        readonly: '只读',
        network: '网络探测',
        write: '直接变更'
      },
      permissionLabel: '所需权限',
      emptyTools: '未找到匹配的 MCP 工具。',
      promptTitle: '常用运维提示词',
      promptDesc: '复制后粘贴到 Claude、Cursor 或 Codex 对话中，快速开始巡检或变更。',
      copyPrompt: '复制提示词',
      copiedPrompt: '已复制提示词',
      prompts: {
        inspectHealth: {
          title: '巡检异常服务、节点与近期告警',
          desc: '纯只读巡检，快速汇总故障服务、离线节点、临期证书与失败告警。',
          body: '请使用 NRE MCP 只读工具依次检查 services_list、nodes_list、certificates_list 与 alerts_list，按严重程度汇总异常服务、离线或配置同步失败的节点、30 天内到期的证书以及最近 24 小时内的告警记录，并给出优先处理建议（不要执行任何变更操作）。'
        },
        inspectNotifications: {
          title: '巡检 Telegram Bot 与告警通知渠道',
          desc: '只读盘点托管 Bot 在线态与通知渠道健康，并对异常 Bot 发起无副作用连通自检。',
          body: '请依次调用 telegram_bots_list、alert_channels_list 与 alerts_list 盘点所有托管 Telegram Bot 的运行模式、在线状态与错误摘要，以及各通知渠道的启用状态和近期投递失败记录；如发现状态异常或报错的托管 Bot，可使用 telegram_bot_test 做只读 getMe 连通自检并汇总排查建议（不要修改任何配置）。'
        },
        diagnoseBackend: {
          title: '定位某服务后端故障原因',
          desc: '结合服务详情、脱敏日志、近期告警与主动诊断，输出根因分析。',
          body: '请先调用 services_list 确认目标服务的 service_id，再读取 service_get、alerts_list、service_logs 与 service_diagnose（及 diagnosis_get）结果，结合节点状态判断故障位于入口节点、转发链路、TLS 证书还是后端上游，并给出可验证的排查与修复建议。'
        },
        safeChange: {
          title: '先离线预览再安全调整服务配置',
          desc: '严格遵循“读取版本 → 离线预览 → 携带 plan_token 与 request_id 变更”的安全闭环。',
          body: '请先使用 service_get 获取目标服务当前配置与 version，随后调用 service_preview 生成离线变更预览并向我展示影响面与 plan_token；仅在我确认后，再使用相同的 plan_token 与唯一的 request_id 执行变更，并回报回执 ID（receipt_id）以便审计与随时通过历史版本恢复。'
        }
      },
      tools: {
        services_list: '检索授权可见的 Web/端口服务列表，支持按关键词、标签、类型与状态分页筛选。',
        service_get: '查看单个服务的版本、节点、证书、流量、健康状态与分页后端明细。',
        service_history: '读取服务的安全变更历史摘要与可恢复版本列表。',
        alerts_list: '查询授权范围内的近期告警投递记录（不含渠道配置与密钥）。',
        alert_channels_list: '只读分页查询通知渠道概览、脱敏目标、冷却周期、订阅事件数与近期投递健康态（不含任何密钥或明文凭据）。',
        telegram_bots_list: '只读分页查询托管 Telegram Bot 状态、运行模式、在线健康态、白名单数与告警引用（不含 Token 或会话私密明细）。',
        telegram_bot_test: '对指定托管 Telegram Bot 发起无副作用只读连通性自检（getMe），返回脱敏身份与延迟，不修改配置或发消息。',
        nodes_list: '查询授权可见节点的在线状态、版本、能力与配置同步进度（脱敏投影）。',
        certificates_list: '查询授权可见公网证书的健康状态、到期剩余天数与关联服务（绝不返回私钥或 PEM）。',
        operation_get: '按 request_id 或 operation_id/receipt_id 查询本客户端发起的写入任务进度。',
        service_logs: '按 RFC3339 时间范围分页读取受控脱敏后的服务访问与诊断日志。',
        service_diagnose: '对指定服务的配置目标发起受控网络连通性与上游探测任务。',
        diagnosis_get: '查询已发起服务诊断任务的执行状态与结构化诊断结果。',
        service_preview: '预览新建、修改或启停操作的影响范围，不直接修改配置。',
        service_create: '在指定资源组与边界内发布新的 Web 或端口服务（需携带唯一 request_id）。',
        service_update: '增量修改服务配置字段，变更直接生效并留痕可回滚。',
        service_enable: '启用已存在的服务并下发至关联节点。',
        service_disable: '停用服务并停止对外发布（可能中断现有连接）。',
        service_retry: '使用相同配置重新尝试向节点下发并同步服务。',
        service_migrate: '使用并行或替换模式迁移服务的入口节点。',
        cutover_complete: '完成并行迁移并下线旧入口（可能中断旧入口连接）。',
        cutover_cancel: '取消进行中的并行入口迁移并保持原入口。',
        service_restore: '将可访问的历史版本配置作为一次新变更重新应用。'
      }
    },
    clients: {
      title: '客户端授权管理',
      description: '每个 AI 客户端使用独立 Bearer 凭据，实际生效能力始终取「客户端授权 ∩ 签发人当前权限与配额」的交集。',
      addBtn: '添加客户端',
      emptyEnabledTitle: '尚未签发 AI 客户端凭据',
      emptyEnabledDesc: '创建一个最小权限客户端（默认只读观测），即可在 1 分钟内连接 Claude、Cursor 或 Codex。',
      emptyDisabledTitle: 'MCP 服务当前已关闭',
      emptyDisabledDesc: '启用顶部全局开关后即可签发与轮换凭据；关闭期间仍可完整查阅历史审计记录。',
      states: {
        enabled: '已启用',
        paused: '已暂停',
        expired: '已到期',
        revoked: '已撤销'
      },
      effectiveActions: '实际生效操作',
      noEffectiveActions: '当前无生效操作',
      lastUsed: '最近使用',
      neverUsed: '尚未使用',
      expires: '有效期',
      neverExpires: '永不过期',
      expiresInDays: '剩余 {days} 天',
      expiresInHours: '剩余 {hours} 小时',
      expiresSoon: '即将到期',
      issuer: '签发人',
      quotas: '配额限制',
      rpmUnit: '{count} 次/分',
      diagUnit: '{count} 并发诊断',
      scopeSummary: '授权范围',
      servicesCount: '{count} 个服务',
      groupsCount: '{count} 个资源组',
      nodesCount: '{count} 个节点',
      domainsCount: '{count} 个域名',
      portsCount: '{count} 个端口段',
      destinationsCount: '{count} 个目的范围',
      toggleScopeShow: '展开完整范围',
      toggleScopeHide: '收起范围详情',
      auditBtn: '调用记录',
      restrictBtn: '缩权',
      rotateBtn: '轮换凭据',
      revokeBtn: '撤销',
      confirmRotateTitle: '轮换凭据 · {name}',
      confirmRotateMessage: '轮换后将立即签发新凭据，原凭据会即刻失效且无法恢复。',
      confirmRevokeTitle: '撤销授权 · {name}',
      confirmRevokeMessage: '撤销后该客户端将立即失去全部访问权限，原凭据即刻失效且不可撤销。'
    },
    grant: {
      createTitle: '新建 MCP 客户端',
      restrictTitle: '缩小客户端权限',
      createSubtitle: '选择角色预设并限定可见资源范围，按需授予最小权限。',
      restrictSubtitle: '缩权仅支持移除操作、收窄资源或网络范围、缩短有效期或降低配额。',
      nameLabel: '客户端名称',
      namePlaceholder: '例如：Claude Code / Cursor 运维助手',
      presetsTitle: '角色预设',
      presetsDesc: '选择常见角色快速填充推荐权限与配额，随后可按需微调。',
      presets: {
        readonly: {
          title: '只读查看',
          badge: '推荐起步',
          desc: '查看服务、告警、节点、证书与变更历史，不发起探测或修改配置。'
        },
        diagnostics: {
          title: '排查诊断',
          badge: '含探测',
          desc: '在只读基础上增加脱敏日志、主动诊断与变更预览。'
        },
        operations: {
          title: '日常运维',
          badge: '含写入',
          desc: '允许启停、修改配置、重试同步与版本恢复，不支持新建服务或切换入口。'
        },
        restrictedAdmin: {
          title: '受限运维管理员',
          badge: '高权限',
          desc: '在限定范围内拥有完整生命周期权限（含创建服务与入口切换）。'
        }
      },
      actionsTitle: '操作权限',
      writeWarningTitle: '已勾选配置变更（写操作）权限',
      writeWarningBody: '授权范围内的写操作会直接生效并下发至节点（无二次人工审批弹窗），所有变更均写入审计日志并可通过服务版本历史恢复。请务必收紧服务、节点与目的边界。',
      scopeTitle: '可见资源范围',
      scopeDesc: '至少选择服务或资源组之一；两者同时设置时仅允许同时命中的交集资源。',
      visualPickerSearch: '输入关键词筛选…',
      loadingOptions: '正在加载资源列表…',
      manualMode: '手动输入 / ID 列表',
      noMatches: '无匹配项',
      selectedCount: '已选 {count} 项',
      networkTitle: '网络与目标边界',
      networkDesc: '诊断、预览与写入操作必须显式指定允许的节点、入口域名或端口以及后端目的范围。',
      networkOptionalNote: '当前仅勾选了只读/日志操作，网络边界为可选项；如需后续诊断或变更可提前配置。',
      autoFillBtn: '按已选服务自动填充边界',
      autoFillSuccess: '已从 {count} 个已选服务提取节点、入口与后端边界。',
      autoFillEmpty: '请先在上方选择至少一个已加载的服务，再执行自动填充。',
      autoFillNoBoundary: '所选服务未包含可自动推导的新边界项（或已全部包含）。',
      tagAddPlaceholder: '输入值后按回车或逗号添加',
      tagAddBtn: '添加',
      tagRemoveAria: '移除 {value}',
      invalidTagPrefix: '格式有误：',
      invalidDomain: '域名格式无效（支持 example.com 或 *.example.com，不可为 IP）',
      invalidPort: '端口格式无效（支持 1–65535 单端口或 start-end 区间）',
      invalidDestination: '目的格式无效（需 host:port、[IPv6]:port 或 CIDR:port）',
      quotasTitle: '速率配额与有效期',
      rpmLabel: '每分钟请求上限（RPM）',
      rpmHint: '范围 1–6000，推荐 60',
      maxDiagLabel: '并发诊断任务上限',
      maxDiagHint: '范围 1–16，推荐 2',
      expiryTitle: '凭据有效期',
      expiryPresets: {
        h24: '24 小时',
        d7: '7 天',
        d30: '30 天',
        d90: '90 天',
        never: '永不过期',
        custom: '自定义时间'
      },
      expiryCustomLabel: '自定义到期时间（本地时间）',
      restrictNotice: '缩权校验：仅可移除既有操作、缩小资源与网络范围、提前到期时间或调低配额；如需扩权请签发新客户端。',
      saveCreate: '签发凭据',
      saveRestrict: '保存缩权配置',
      validation: {
        nameAndAction: '请填写客户端名称并至少选择一个允许的操作。',
        scopeRequired: '请至少指定一个服务或资源组。',
        serviceIdsPositive: '服务 ID 必须为正整数。',
        createNeedsGroup: '勾选「创建服务」时必须指定至少一个资源组。',
        networkRequired: '诊断、预览和写入操作需要填写节点、后端目的范围以及至少一个入口域名或端口。',
        invalidDomain: '入口域名格式不正确：{value}',
        invalidPort: '入口端口格式不正确：{value}',
        invalidDestination: '后端目的范围格式不正确：{value}',
        futureExpiry: '到期时间必须晚于当前时间。',
        limitsRange: '请核对配额范围：RPM 需为 1–6000，并发诊断需为 1–16。',
        cannotExpand: '缩权模式下不能扩大既有操作、资源/网络范围、配额或延长到期时间。'
      }
    },
    issued: {
      title: '请立即保存一次性凭据',
      subtitle: '此明文 Bearer 凭据仅在当前弹窗展示一次，关闭后将从内存彻底清除。',
      warning: '请立即存入密码管理器或客户端环境变量。切勿将明文凭据粘贴进 AI 聊天内容或硬编码提交到 Git 仓库。',
      tokenLabel: '专用 Bearer 凭据（仅显示一次）',
      envCmdLabel: 'Shell 环境变量导出命令',
      envCmdHint: '在运行 AI 客户端的终端中执行，配置片段会自动引用 NRE_MCP_TOKEN。',
      clientPreviewTitle: '客户端配置预览（不含明文凭据）',
      clientPreviewDesc: '切换客户端复制安全配置模板，模板仅引用环境变量 NRE_MCP_TOKEN。',
      verifyTitle: '在线测试连接',
      verifyDesc: '使用当前一次性凭据发起真实 MCP 握手并拉取可用工具列表（不携带面板 Cookie）。',
      verifyBtn: '测试连接与工具',
      verifying: '正在测试连接…',
      protocolLabel: '协商协议版本',
      visibleToolsLabel: '该凭据实际可见工具（{count}）',
      verifyNoTools: '握手成功，但当前授权下暂无可见工具。',
      savedBtn: '我已妥善保存，关闭并清除内存凭据'
    },
    audit: {
      title: '调用审计记录',
      description: '记录每次 MCP 工具调用、策略结果、操作追踪与变更前后对比。关闭全局开关后仍可随时查阅与恢复版本。',
      disabledNote: '当前 MCP 全局开关已关闭，但历史审计查询与服务版本恢复入口依然保持可用。',
      clientLabel: '客户端',
      allClients: '全部客户端',
      manualClientOption: '手动输入历史 ID…',
      manualClientPlaceholder: '输入已删除或历史客户端 ID（如 cli_...）',
      serviceIdLabel: '服务 ID',
      serviceIdPlaceholder: '如 12',
      operationIdLabel: '操作 / 回执 ID',
      operationIdPlaceholder: 'operation_id / receipt_id',
      actionLabel: '操作类型',
      allActions: '全部操作',
      adminActions: {
        issue: '签发客户端',
        restrict: '缩小授权',
        rotate: '轮换凭据',
        revoke: '撤销授权',
        revoke_issuer: '签发人全部撤销',
        settings: '全局开关变更',
        admin: '管理操作'
      },
      statusLabel: '执行状态',
      allStatuses: '全部状态',
      statuses: {
        ok: '成功 (ok)',
        saved: '已保存 (saved)',
        accepted: '已受理 (accepted)',
        committed: '已提交 (committed)',
        valid: '预览有效 (valid)',
        replayed: '幂等重放 (replayed)',
        issued: '已签发 (issued)',
        completed: '已完成 (completed)',
        enabled: '已启用 (enabled)',
        disabled: '已关闭 (disabled)',
        revoked: '已撤销 (revoked)',
        permission_denied: '权限拒绝 (permission_denied)',
        invalid_arguments: '参数无效 (invalid_arguments)',
        conflict: '版本/请求冲突 (conflict)',
        rate_limited: '触发限流 (rate_limited)',
        failed: '执行失败 (failed)',
        unavailable: '服务不可用 (unavailable)',
        result_unknown: '结果未知 (result_unknown)'
      },
      timeRangeLabel: '时间范围',
      timePresets: {
        all: '全部时间',
        h1: '近 1 小时',
        h24: '近 24 小时',
        d7: '近 7 天',
        custom: '自定义'
      },
      fromLabel: '开始时间',
      toLabel: '结束时间',
      searchBtn: '查询',
      resetBtn: '重置筛选',
      totalResults: '共 {total} 条记录',
      pageInfo: '第 {page} / {totalPages} 页',
      prev: '上一页',
      next: '下一页',
      empty: '暂无匹配的 MCP 审计记录。',
      viewDetail: '查看详情',
      restoreShort: '服务历史与恢复',
      detailTitle: '调用记录详情',
      detailSubtitle: '查看调用上下文、操作追踪与配置变更前后对比。',
      meta: {
        tool: '调用工具',
        action: '权限操作',
        decision: '策略决策',
        status: '执行状态',
        client: '调用客户端',
        actor: '签发人 / 操作者',
        time: '记录时间',
        service: '关联服务'
      },
      traceTitle: '操作追踪',
      receiptId: '回执 ID (Receipt)',
      operationId: '操作 ID (Operation)',
      sourceReceiptId: '源回执 ID (Source Receipt)',
      fieldsTitle: '涉及修改字段',
      diffTitle: '变更前后对比',
      before: '变更前 (Before)',
      after: '变更后 (After)',
      noDiff: '本次调用无配置变更前后快照。',
      restoreLink: '前往服务 #{id} 版本历史与恢复'
    }
  }
}
