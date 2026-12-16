export default {
  ruleWorkbench: {
    createTitle: 'New HTTP Rule',
    editTitle: 'Edit HTTP Rule',
    copyTitle: 'Copy HTTP Rule',
    flow: {
      ariaLabel: 'Live traffic flow preview',
      entry: 'Entry Point',
      policy: 'Policy & Relay',
      backend: 'Upstream Backend',
      directForward: 'Direct Forward',
      httpToHttps: 'HTTP→HTTPS',
      http3: 'HTTP/3',
      basicAuth: 'Basic Auth',
      securityPlugin: 'Security Plugin',
      securityHeaders: 'Security Headers',
      cors: 'CORS',
      responseHeaders: 'Response Headers',
      upstreamTuning: 'Upstream Tuning',
      relayHops: 'Relay {count} hop(s)',
      egress: 'Egress Profile',
      pluginBackend: 'Plugin Backend',
      backendsCount: '{count} backend(s)',
      emptyEntry: 'Enter frontend domain or URL',
      emptyBackend: 'Enter target backend URL',
      jumpHint: 'Click to jump to "{section}"'
    },
    presets: {
      label: 'Quick Presets',
      hint: 'Applies recommended options without overwriting your domain or backends',
      httpsSite: 'HTTPS Website',
      httpsSiteDesc: 'HTTPS entry + HTTP redirect + X-Frame-Options',
      mediaServer: 'Emby / Media Server',
      mediaServerDesc: 'HTTPS + Rillight acceleration + Forward client IP',
      intranetHttp: 'Intranet HTTP',
      intranetHttpDesc: 'HTTP entry + lightweight direct forwarding',
      applied: 'Applied "{name}" preset'
    },
    core: {
      title: 'Core Configuration',
      entryLabel: 'Frontend Entry',
      backendsLabel: 'Target Backends',
      addBackend: 'Add Backend',
      httpsOptions: 'HTTPS Options',
      redirectHttps: 'Redirect HTTP to HTTPS',
      http3: 'HTTP/3 (QUIC)',
      statusAndTags: 'Status & Tags'
    },
    sections: {
      security: {
        title: 'Access Security & Protection',
        summary: 'Configure HTTP Basic Auth and official security plugins (WAF / IP Policy / Rate Limit)'
      },
      headers: {
        title: 'Security Headers, CORS & Response Headers',
        summary: 'Configure HSTS, clickjacking protection, CORS policies, and custom response headers'
      },
      upstream: {
        title: 'Upstream & Proxy Tuning',
        summary: 'Configure Rillight acceleration, client IP headers, load balancing, upstream TLS, timeouts, UA, and request headers'
      },
      routing: {
        title: 'Relay Chain, Egress & Logging',
        summary: 'Configure multi-hop Relay chain, privacy obfuscation, egress profile, and access logging'
      }
    }
  }
}
