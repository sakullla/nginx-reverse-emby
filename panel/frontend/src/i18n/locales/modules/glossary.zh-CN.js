// Built-in Beginner Guide tabs and Beginner Glossary cards for HelpDrawer.
export default {
  help: {
    tabsAria: '帮助分类',
    tabs: {
      quickstart: '当前页面与上手',
      glossary: '新手概念词典',
      troubleshooting: '故障排查'
    },
    glossaryTitle: '核心概念一目了然',
    glossaryDesc: '不用背专业术语，每张卡片用一句话讲清它在 NRE 里的作用。',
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
