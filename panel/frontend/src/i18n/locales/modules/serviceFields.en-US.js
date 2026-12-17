// Reusable service field & advanced editor strings (en-US).
export default {
  serviceFields: {
    common: {
      add: 'Add',
      remove: 'Remove',
      moveUp: 'Move Up',
      moveDown: 'Move Down',
      inherit: 'Inherit default',
      enabled: 'Enabled',
      disabled: 'Disabled',
      customized: 'Customized',
      customizedCount: '{count} customized',
      defaultSummary: 'Using defaults',
      none: 'None',
      reset: 'Reset Changes',
      saveChanges: 'Save Changes',
      reviewDiff: 'Review Diff & Save',
      confirmSave: 'Confirm & Save',
      noChanges: 'No unsaved changes',
      linesHint: 'One item per line, or comma-separated'
    },
    webEntry: {
      frontendUrl: 'Frontend URL (Protocol & Domain)',
      frontendUrlDesc: 'The full URL clients open in their browser, e.g. https://media.example.com.',
      frontendUrlPlaceholder: 'https://media.example.com',
      protocolAria: 'Frontend protocol',
      redirectLabel: 'Redirect HTTP to HTTPS',
      redirectDesc: 'Automatically redirect http:// traffic to https:// (HTTPS entries not on port 80 only).',
      redirectStatusLabel: 'Redirect Status Code',
      redirectStatus301: '301 Moved Permanently (Recommended)',
      redirectStatus308: '308 Permanent Redirect (Preserve Method)',
      http3Label: 'HTTP/3 (QUIC)',
      http3Desc: 'Applies to HTTPS entries only; overrides the node default.'
    },
    portEntry: {
      protocolLabel: 'Protocol',
      protocolDesc: 'Choose TCP or UDP transport.',
      listenModeLabel: 'Listen Mode',
      listenModeTcp: 'Standard Port Forwarding',
      listenModeTlsSni: 'TLS SNI Routing (TCP only)',
      listenModeProxy: 'Proxy Entry (SOCKS / HTTP)',
      listenHostLabel: 'Listen Host',
      listenHostDesc: 'Defaults to 0.0.0.0 (all interfaces), or bind a specific IPv4/IPv6 address.',
      listenHostPlaceholder: '0.0.0.0',
      listenPortLabel: 'Public Port',
      listenPortStartLabel: 'Start Port',
      listenPortEndLabel: 'End Port',
      listenPortRangeDesc: 'A port range may span up to 1,000 ports (1–65535).',
      rangeToggle: 'Forward a continuous port range',
      backendPortModeLabel: 'Backend Port Mapping',
      backendPortModeDesc: 'Controls how each public port in the range maps to the backend port.',
      backendPortModeOffset: 'Offset mapping (increment per port, recommended)',
      backendPortModeFixed: 'Fixed mapping (all ports target the same backend port)',
      sniHostsLabel: 'SNI Hostnames',
      sniHostsDesc: 'Exact hostnames or leading wildcards (e.g. *.media.example.com). IP addresses are not allowed.',
      sniHostsPlaceholder: 'stream.example.com\n*.media.example.com',
      sniDefaultLabel: 'Use as default fallback for unmatched SNI hostnames',
      sniDefaultDesc: 'Only one service may claim the default fallback on the same host and port.',
      proxyAuthTitle: 'Proxy Entry Authentication',
      proxyAuthEnable: 'Require username and password',
      proxyAuthDesc: 'Clients connecting to the proxy entry must authenticate with these credentials.',
      proxyAuthUsername: 'Username',
      proxyAuthPassword: 'Password',
      proxyAuthPasswordEditPlaceholder: 'Leave blank to keep stored password',
      proxyAuthPasswordNewPlaceholder: 'Enter proxy password',
      udpProxyNotice: 'Note: A UDP proxy entry requires an existing TCP proxy entry on the same host and port.'
    },
    backends: {
      titleWeb: 'Backend Targets',
      descWeb: 'One or more upstream HTTP/HTTPS URLs with optional load balancing.',
      titlePort: 'Backend Targets (Host & Port)',
      descPort: 'One or more upstream hostnames or IPs and ports.',
      modeLabel: 'Backend Source',
      modeUrl: 'HTTP / HTTPS URLs',
      modePluginProvider: 'Plugin Provider',
      urlPlaceholder: 'http://127.0.0.1:8096',
      hostLabel: 'Backend Host',
      hostPlaceholder: '127.0.0.1 or internal hostname',
      portLabel: 'Backend Port',
      portPlaceholder: '25565',
      pluginInstanceLabel: 'Plugin Instance ID',
      pluginInstancePlaceholder: 'e.g. official-media-1',
      pluginProviderIdLabel: 'Provider ID',
      pluginProviderIdPlaceholder: 'e.g. default',
      addBackend: 'Add Backend',
      lbLabel: 'Load Balancing Strategy',
      lbDesc: 'How traffic is distributed when multiple backends are configured.',
      lbAdaptive: 'Adaptive (Recommended)',
      lbRoundRobin: 'Round Robin',
      lbRandom: 'Random'
    },
    basicAuth: {
      enableLabel: 'Enable HTTP Basic Auth',
      enableDesc: 'Require a browser username and password before serving this website.',
      realmLabel: 'Authentication Realm',
      realmPlaceholder: 'Restricted',
      usersLabel: 'Users',
      usernamePlaceholder: 'Username',
      passwordPlaceholder: 'Password',
      passwordKeepPlaceholder: 'Leave blank to keep current password',
      addUser: 'Add User',
      emptyUsers: 'No Basic Auth users added yet'
    },
    headers: {
      requestTitle: 'Custom Request Headers (to Upstream)',
      requestDesc: 'Attach or override HTTP headers sent to backend servers.',
      addRequestHeader: 'Add Request Header',
      responseTitle: 'Custom Response Headers (to Client)',
      responseDesc: 'Set, append, or remove HTTP headers returned to browsers.',
      addResponseHeader: 'Add Response Header',
      namePlaceholder: 'Header Name',
      valuePlaceholder: 'Header Value',
      deleteNoValue: 'No value needed when deleting',
      opSet: 'Set',
      opAdd: 'Add',
      opDelete: 'Delete',
      emptyRequest: 'No custom request headers configured',
      emptyResponse: 'No custom response headers configured'
    },
    securityHeaders: {
      presetsLabel: 'Security Header Presets',
      presetOff: 'Off',
      presetStandard: 'Standard',
      presetStrict: 'Strict (with Preload)',
      hstsLabel: 'Enable HSTS (Strict-Transport-Security)',
      hstsDesc: 'Instruct browsers to always connect via HTTPS for the configured duration.',
      hstsMaxAgeLabel: 'HSTS Max-Age (seconds)',
      hstsSubdomainsLabel: 'Include subdomains (includeSubDomains)',
      hstsPreloadLabel: 'Allow preload list (preload)',
      xFrameLabel: 'X-Frame-Options',
      xFrameNone: 'Not set',
      xFrameSameOrigin: 'SAMEORIGIN (same origin framing only)',
      xFrameDeny: 'DENY (disallow all iframe embedding)',
      referrerLabel: 'Referrer-Policy',
      referrerNone: 'Not set'
    },
    cors: {
      enableLabel: 'Enable CORS Headers',
      enableDesc: 'Automatically respond with Access-Control-* headers for cross-origin browser requests.',
      allowOriginsLabel: 'Allow Origins',
      allowOriginsPlaceholder: 'https://app.example.com',
      allowMethodsLabel: 'Allow Methods',
      allowMethodsPlaceholder: 'GET, POST, PUT, DELETE, OPTIONS',
      allowHeadersLabel: 'Allow Headers',
      allowHeadersPlaceholder: 'Authorization, Content-Type',
      exposeHeadersLabel: 'Expose Headers',
      exposeHeadersPlaceholder: 'X-Request-Id',
      allowCredentialsLabel: 'Allow Credentials',
      allowCredentialsDesc: 'Cannot be combined with a wildcard "*" origin.',
      maxAgeLabel: 'Preflight Max-Age (seconds)'
    },
    upstream: {
      proxyRedirectLabel: 'Rewrite 302 / 307 Redirects (Proxy Redirect)',
      proxyRedirectDesc: 'Rewrite upstream Location headers to the public entry domain instead of leaking internal hosts.',
      passProxyHeadersLabel: 'Pass Proxy Headers (X-Forwarded-* / X-Real-IP)',
      passProxyHeadersDesc: 'Forward client IP and original scheme headers to the backend.',
      rillightLabel: 'Rillight Media & Streaming Acceleration',
      rillightDesc: 'Optimize large streaming media playback and stream resume for Emby / Jellyfin.',
      userAgentLabel: 'Custom Upstream User-Agent',
      userAgentDesc: 'Leave empty to forward the client User-Agent unchanged.',
      userAgentPresetLabel: 'Preset',
      userAgentPresetPass: 'Forward client header (default)',
      userAgentCustomPlaceholder: 'Custom User-Agent string',
      trustedProxyLabel: 'Trusted Proxy Ranges',
      trustedProxyDesc: 'CIDR or IP ranges trusted to supply X-Forwarded-For headers (e.g. CDN or front proxy).',
      trustedProxyPlaceholder: '10.0.0.0/8\n192.168.0.0/16',
      tlsTitle: 'Upstream TLS & SNI',
      tlsInsecureLabel: 'Skip Upstream Certificate Verification',
      tlsInsecureDesc: 'Enable only when the backend uses an internal self-signed HTTPS certificate.',
      tlsServerNameLabel: 'Upstream TLS SNI Hostname',
      tlsServerNamePlaceholder: 'origin.internal (defaults to backend host)',
      timeoutsTitle: 'Upstream Timeouts (ms, 0 = default)',
      timeoutDial: 'Dial Timeout (dial_ms)',
      timeoutTls: 'TLS Handshake (tls_handshake_ms)',
      timeoutRespHeader: 'Response Header (response_header_ms)'
    },
    proxyProtocol: {
      udpDisabledNotice: 'PROXY Protocol is only available for TCP services.',
      decodeLabel: 'Decode Inbound PROXY Protocol',
      decodeDesc: 'Extract the real client IP from PROXY Protocol headers sent by an upstream load balancer.',
      sendLabel: 'Send PROXY Protocol to Upstream',
      sendDesc: 'Prepend a PROXY Protocol header when connecting to the backend (backend must support it).',
      trustedPeersLabel: 'Trusted Peer Ranges',
      trustedPeersDesc: 'IP or CIDR ranges allowed to send inbound PROXY Protocol headers.',
      trustedPeersPlaceholder: '10.0.0.0/8\n127.0.0.1/32'
    },
    routing: {
      pathModeLabel: 'Routing Path Mode',
      pathModeDesc: 'Choose how traffic travels from the entry node to the backend.',
      pathModes: {
        auto: 'Automatic (Recommended)',
        direct: 'Force Direct',
        relay: 'Automatic Single-Hop Relay',
        custom: 'Custom Multi-Hop Relay'
      },
      relayPortLabel: 'Preferred Relay Listen Port (Optional)',
      relayPortDesc: 'Used only when creating a new managed listener; leave empty for automatic assignment.',
      relayHostLabel: 'Preferred Relay Public Host (Optional)',
      relayHostDesc: 'Defaults to the service node’s known public host when empty.',
      relayHostPlaceholder: 'e.g. relay.example.com or public IP',
      relayLayersLabel: 'Multi-Hop Relay Layers',
      relayLayersDesc: 'Add one or more listeners per hop for failover. Expanded paths cannot exceed 32.',
      layerTitle: 'Hop {index}',
      addLayer: 'Add Hop',
      removeLayer: 'Remove Hop',
      listenerSelectPlaceholder: 'Pick a listener for this hop',
      listenerIdPlaceholder: 'Enter listener ID',
      addListenerById: 'Add ID',
      noListenersHint: 'No relay listeners available yet. Create one under Advanced → Relay Listeners or enter a listener ID.',
      relayObfsLabel: 'Enable Relay Obfuscation (Obfs)',
      relayObfsDesc: 'Available only when using relay layers on web or TCP port services.',
      egressLabel: 'Egress Profile',
      egressDesc: 'Select an outbound proxy profile for reaching the backend.',
      egressDefault: 'Direct outbound (no egress profile)'
    },
    policyLogging: {
      policyIdLabel: 'WASM / Plugin Policy ID',
      policyIdDesc: 'Attach a published plugin policy identity (e.g. WAF or rate limit); leave empty for none.',
      policyIdPlaceholder: 'e.g. policy:official.waf:default',
      policyOverlayLabel: 'Policy JSON Overlay (Optional)',
      policyOverlayDesc: 'Per-service JSON override payload (up to 128 KiB).',
      policyOverlayPlaceholder: '{ "mode": "block" }',
      policyOverlayInvalid: 'Policy overlay must be valid JSON',
      accessLogLabel: 'Access Logging',
      accessLogDesc: 'Control access log emission for this service; overrides the node default.',
      tagsLabel: 'Tags',
      tagsDesc: 'Comma or Enter separated labels for filtering and grouping.',
      tagsPlaceholder: 'e.g. media, production',
      legacyUnmappedTitle: 'Preserved Legacy Migration Fields (Read-only)',
      legacyUnmappedDesc: 'These fields were preserved verbatim during rule migration so no data is lost:'
    },
    editor: {
      title: 'Advanced Service Settings',
      subtitle: 'Collapsed by default for clarity. Any section modified from defaults displays a "Customized" badge.',
      sections: {
        accessSecurity: {
          title: 'Access Control & Security',
          desc: 'Basic Auth, security headers, trusted proxy ranges, and WASM/WAF policy.'
        },
        headersCors: {
          title: 'Request/Response Headers & CORS',
          desc: 'Custom upstream request headers, response header mutations, and CORS.'
        },
        protocolPerf: {
          title: 'Protocol, Redirects & Performance',
          desc: 'HTTP→HTTPS redirect, HTTP/3, Rillight acceleration, 302/307 rewrite, and User-Agent.'
        },
        upstreamTimeouts: {
          title: 'Backends, Upstream TLS & Timeouts',
          desc: 'Multi-backend load balancing, plugin providers, upstream TLS/SNI, and timeouts.'
        },
        portEntryMode: {
          title: 'Entry Protocol, Port Range, TLS SNI & Proxy Auth',
          desc: 'Listen protocol, port range offset/fixed mapping, SNI routing, and proxy credentials.'
        },
        portBackends: {
          title: 'Multi-Backend & Load Balancing',
          desc: 'Configure multiple host:port backends and distribution strategy.'
        },
        proxyProtocol: {
          title: 'PROXY Protocol',
          desc: 'Inbound decode, outbound send, and trusted peer CIDRs.'
        },
        routingRelay: {
          title: 'Routing, Multi-Hop Relay & Egress Profile',
          desc: 'Path mode, custom relay layers, obfuscation, and outbound egress profile.'
        },
        loggingMeta: {
          title: 'Policy, Access Logging & Tags',
          desc: 'Policy binding, access log override, service tags, and legacy preserved fields.'
        }
      },
      cutover: {
        title: 'Entry Cutover Mode',
        desc: 'Entry domain, port, protocol, or entry node has changed.',
        replace: 'Automatic Replace (Default)',
        replaceDesc: 'Retire the old entry automatically once the new entry is live; keeps the old entry if the new one fails.',
        parallel: 'Smooth Cutover (Parallel)',
        parallelDesc: 'Keep both old and new entries running until you manually confirm retirement in Service Details.'
      },
      diff: {
        modalTitle: 'Review Configuration Changes',
        modalSubtitle: 'Verify the changes below before saving. Name or tag-only changes do not re-push revisions.',
        fieldCol: 'Field',
        beforeCol: 'Before',
        afterCol: 'After',
        empty: 'No field differences detected.',
        metaOnlyNotice: 'Only name or tags changed; no node revision or certificate renewal will be triggered.',
        entryChangeNotice: 'Entry configuration changed; nodes will apply the update using the selected cutover mode.'
      }
    }
  }
}
