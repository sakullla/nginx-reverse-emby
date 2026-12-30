// Built-in Beginner Guide tabs and Beginner Glossary cards for HelpDrawer.
export default {
  help: {
    tabsAria: '帮助分类',
    tabs: {
      quickstart: '当前页面',
      glossary: '概念词典',
      troubleshooting: '故障排查'
    },
    pageNotesTitle: '本页说明',
    notesTitle: '功能说明',
    // Facts that used to sit behind "i" icons next to page titles.
    notes: {
      agentUpgradeGate: {
        title: '节点提示“需升级”时会怎样',
        body: '当节点版本低于当前服务协议要求时，面板会暂停向其下发新配置，原有最后生效的配置会继续运行。升级并重启节点 Agent 后，门控会自动解除并同步最新配置。'
      },
      alertMute: {
        title: '开启全局临时静默后有哪些影响',
        body: '临时静默会暂停所有渠道的自动告警推送，到期后自动恢复。静默期间仍可手动发送测试通知或重试失败记录。'
      },
      logTypes: {
        title: '三类日志有什么区别',
        body: '访问日志记录访客请求，可查看状态码和耗时。运行日志记录节点自身的事件，用来排查证书签发、配置同步等问题。操作审计记录谁在面板中改了什么。'
      },
      logLimit: {
        title: '为什么只看到一部分日志',
        body: '访问日志和运行日志每次从所选节点读取最近 {count} 条匹配记录，统计和翻页都在这 {count} 条内进行。要看更早的记录，请缩小时间范围。操作审计保存在面板中，可以逐页查看。'
      },
      certRenewal: {
        title: '证书会自动续期吗',
        body: '发布 HTTPS 网站时会自动签发证书，并在到期前自动续期。签发失败时服务不会改用 HTTP，可在证书页查看原因并重试。'
      },
      certUpload: {
        title: '什么时候需要手动添加证书',
        body: '需要通配符证书（*.example.com），或入口无法开放 80 端口时，新建证书并选择 DNS-01。已有的 PEM 证书可以直接上传。上传的证书不会自动续期，请在到期前手动更新。'
      },
      pkiRotation: {
        title: '节点间的内部证书需要手动更换吗',
        body: '不需要，系统会自动签发和轮换。「日常 CA 轮转」用于计划内更换信任根。「紧急 CA 轮转」只在信任根可能泄露时使用，可能中断节点连接。'
      },
      pkiArchive: {
        title: '轮转信任根之前要备份什么',
        body: '在内部 PKI 页的「受保护备份」中导出加密归档，它包含内部 CA 私钥和完整的面板数据库。面板不保存导出口令，丢失后无法恢复归档。该功能仅支持使用 SQLite 的面板。'
      },
      relayAuto: {
        title: '需要手动创建 Relay 监听器吗',
        body: '通常不需要。发布跨节点服务时，系统会复用匹配的监听器，没有可用的才自动创建。服务删除后，不再被引用的自动监听器会一并清理。'
      },
      relayManual: {
        title: '什么时候手动配置 Relay',
        body: '需要多跳中继、同一层多个监听器互为备用，或要指定端口、传输协议和信任方式时，先手动创建监听器，再到服务的高级设置中选用。仍被服务引用的监听器不能停用或删除。'
      },
      egress: {
        title: '节点怎样访问后端',
        body: '默认直连，不需要配置出口。要经过 SOCKS 或 HTTP 代理时，先创建出口，再到服务的高级设置中选用。仍被服务引用的出口不能停用或删除。'
      },
      pluginPublish: {
        title: '插件安装后还要做什么',
        body: '先把插件部署到节点。提供 HTTP 服务的插件还需要发布域名，访客才能打开。策略类插件要关联到需要保护的服务。'
      },
      pluginAttention: {
        title: '插件的“待处理”是什么意思',
        body: '表示插件尚未部署、尚未发布域名，或运行异常。打开插件详情可以看到下一步操作。'
      },
      pluginRepositories: {
        title: '插件仓库有什么用',
        body: '仓库是插件市场的来源。添加 Git 仓库并刷新后，其中的插件会出现在市场里。添加仓库不会安装插件，安装前请核对来源和所需权限。'
      }
    },
    glossaryPlaceholder: '搜索概念、示例和功能说明',
    glossaryCount: '找到 {count} 条说明',
    glossaryEmpty: '没有匹配的说明。试试“证书”“中继”或“备份”。',
    glossaryTitle: '核心概念一目了然',
    glossaryDesc: '不用背专业术语，每条用一句话讲清它在 NRE 里的作用。',
    glossaryJumpHint: '不确定“反向代理”“DNS-01”或“中继链”是什么意思？',
    glossaryJumpAction: '查看新手概念词典',
    glossary: {
      reverseProxy: {
        title: '反向代理（Reverse Proxy）',
        tag: '核心原理',
        summary: '访客访问你的域名时，NRE 在前面接管流量并转发给内网的真实应用，同时自动处理 HTTPS 加密。',
        example: 'https://emby.example.com → http://127.0.0.1:8096',
        cta: '发布一个网站服务'
      },
      webVsPort: {
        title: '网站服务（HTTP/HTTPS）vs 端口转发（L4）',
        tag: '怎么选',
        summary: '浏览器打开的网站和 Emby/Jellyfin 选「网站服务」（按域名分流）；游戏服、SSH、数据库选「端口转发」（直接按 TCP/UDP 端口转发）。',
        example: '网站：media.example.com · 端口：TCP 25565',
        cta: '去发布服务'
      },
      autoHttps: {
        title: '自动 HTTPS 与 DNS-01 泛域名证书',
        tag: '安全加密',
        summary: '单域名只要公网 80 端口可达即可自动申请证书；如果 80 端口被封，或想申请 *.example.com 泛域名，改用 DNS-01 验证。',
        example: '自动续期 · 支持 Let’s Encrypt / DNS-01',
        cta: '打开证书中心'
      },
      localVsRemote: {
        title: '本地节点 vs 远程节点',
        tag: '节点拓扑',
        summary: '面板自带「本地节点」可直接转发本机或局域网服务；如果要从公网 VPS 转发回家里的 NAS，只需在家里或 VPS 接入一台远程节点。',
        example: '入口节点（公网）↔ 服务侧节点（内网）',
        cta: '管理与接入节点'
      },
      relayChain: {
        title: '中继链（Relay Chain）',
        tag: '跨网穿透',
        summary: '当入口节点无法直接连到后端时，NRE 会自动通过中继监听器把流量加密串联到目标节点，通常无需手动创建监听器。',
        example: '访客 → 入口 VPS → 加密中继 → 家中应用',
        cta: '查看 Relay 监听器'
      }
    }
  }
}
