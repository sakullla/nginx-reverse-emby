// Service creation wizard strings (en-US).
export default {
  serviceWizard: {
    pageTitle: 'Publish New Service',
    pageDescription: 'Choose whether to publish a website or forward a port. The wizard plans routing and HTTPS certificates automatically.',
    backToServices: 'Back to Services',
    exitConfirmTitle: 'Discard this draft?',
    exitConfirmBody: 'No service will be created if you leave now, and your current inputs will be cleared.',
    exitStay: 'Keep Editing',
    exitLeave: 'Leave Wizard',
    steps: {
      type: 'Type & Template',
      backend: 'Backend & Nodes',
      entry: 'Entry Point',
      pathHttps: 'Path & HTTPS',
      confirm: 'Review Plan',
      progress: 'Publish Progress'
    },
    actions: {
      previous: 'Back',
      next: 'Continue',
      cancel: 'Cancel',
      previewAndContinue: 'Preview Plan & Continue',
      refreshPreview: 'Recalculate Plan',
      createService: 'Confirm & Publish Service',
      creating: 'Publishing…',
      viewService: 'View Service Details',
      createAnother: 'Publish Another Service',
      backToList: 'Back to Services',
      fixField: 'Edit Field',
      expandAdvanced: 'Customize Advanced Settings (Optional)',
      collapseAdvanced: 'Hide Advanced Settings'
    },
    typeStep: {
      heading: 'What kind of service are you publishing?',
      subtitle: 'Pick a service type first, or start from a common template with recommended defaults.',
      webTitle: 'Publish Website (HTTP / HTTPS)',
      webDescription: 'Expose a web app, media server, or dashboard behind a domain with automatic HTTPS.',
      webExamples: 'Examples: Emby / Jellyfin, NAS admin UI, blog, API gateway',
      portTitle: 'Forward Port (TCP / UDP)',
      portDescription: 'Forward a single port or port range to a private backend, with optional TLS SNI routing or proxy entry.',
      portExamples: 'Examples: SSH, game servers, databases, TLS SNI on 443, SOCKS/HTTP proxy',
      templatesHeading: 'Common Templates',
      templatesSubtitle: 'Click any template to prefill typical ports and options. You can change every setting in the next steps.',
      templateSelected: 'Selected',
      templates: {
        webEmby: {
          title: 'Emby / Jellyfin Media Server',
          desc: 'Defaults to port 8096 with HTTPS redirect and playback acceleration enabled.'
        },
        webNas: {
          title: 'NAS / Internal Web Panel',
          desc: 'Reverse-proxy an internal HTTP admin panel with automatic HTTPS certificate preparation.'
        },
        webSite: {
          title: 'Website / Blog / API',
          desc: 'Standard HTTPS website publishing with HTTP-to-HTTPS redirect and HTTP/3 options.'
        },
        webCustom: {
          title: 'Custom Web Service',
          desc: 'Start clean and fill in your backend URL and domain.'
        },
        portSsh: {
          title: 'SSH Remote Access (TCP)',
          desc: 'Expose an internal port 22 service via direct connection or automatic relay.'
        },
        portGameTcp: {
          title: 'Game Server (Single TCP Port)',
          desc: 'Example preset for Minecraft on TCP port 25565.'
        },
        portRange: {
          title: 'Continuous Port Range',
          desc: 'Forward up to 1,000 consecutive ports with offset or fixed backend port mapping.'
        },
        portDatabase: {
          title: 'Database (MySQL / PostgreSQL)',
          desc: 'Forward database port 3306 with automatic relay when crossing nodes.'
        },
        portTlsSni: {
          title: 'TLS SNI Multiplexing (Shared 443)',
          desc: 'Route TLS traffic by SNI hostname without terminating TLS, sharing port 443 across services.'
        },
        portProxy: {
          title: 'Proxy Entry (SOCKS / HTTP)',
          desc: 'Provide an authenticated SOCKS/HTTP proxy entry on the entry node.'
        }
      }
    },
    backendStep: {
      heading: 'Backend Target & Nodes',
      subtitle: 'Specify where the backend runs and which node accepts external traffic.',
      entryNodeLabel: 'Entry Node',
      entryNodeDesc: 'The public-facing node that clients connect to.',
      entryNodePlaceholder: 'Select entry node',
      serviceNodeLabel: 'Service Node',
      serviceNodeDesc: 'The node that reaches the backend. Leave empty or match the entry node for direct single-node forwarding.',
      serviceNodeSameAsEntry: 'Same as entry node (single node / direct)',
      localhostNoticeTitle: 'How localhost & private IPs work',
      localhostNoticeBody: 'Addresses like 127.0.0.1, localhost, or 192.168.x.x are always resolved on the service node, never accidentally routed to the entry node’s own loopback.',
      nodeOfflineWarning: 'The selected node is currently offline and cannot apply changes immediately.',
      nodeNeedsUpgradeWarning: 'The selected node requires an upgrade to support service protocol v2. Changes can be saved and will apply once upgraded.',
      proxyNoBackendTitle: 'Proxy entry mode does not require a fixed backend',
      proxyNoBackendBody: 'Clients choose their destination dynamically through the proxy. Configure the listening port and authentication in the next step.',
      nodeOnline: 'Online',
      nodeOffline: 'Offline',
      nodeNeedsUpgrade: 'Needs upgrade'
    },
    entryStep: {
      headingWeb: 'Configure Website Entry',
      subtitleWeb: 'Set the public URL and protocol clients will open.',
      headingPort: 'Configure Port Forwarding Entry',
      subtitlePort: 'Choose protocol, access mode, and listening port.',
      nameLabel: 'Service Name',
      nameDesc: 'Optional display name. Defaults to the entry domain or protocol and port.',
      namePlaceholderWeb: 'e.g. Emby Home Theater (optional)',
      namePlaceholderPort: 'e.g. Minecraft Server (optional)',
      portModeLabel: 'Access Mode',
      portModeDesc: 'Pick the port forwarding behavior that fits your scenario.',
      missingBackendAction: 'Edit Backend',
      portModes: {
        single: 'Single Port',
        singleDesc: 'Forward one public port to your backend.',
        range: 'Port Range',
        rangeDesc: 'Forward up to 1,000 consecutive ports.',
        tlsSni: 'TLS SNI Routing',
        tlsSniDesc: 'Route TLS connections by domain name and share port 443 safely.',
        proxy: 'Proxy Entry',
        proxyDesc: 'Expose an optional authenticated SOCKS/HTTP proxy listener.'
      }
    },
    pathHttpsStep: {
      heading: 'Routing Path & HTTPS',
      subtitle: 'Routing and HTTPS certificates are planned automatically—no manual relay listener setup needed.',
      httpsSectionTitle: 'HTTPS Certificate & Protocol',
      httpsAutoPrepareTitle: 'Automatic HTTPS Certificate Preparation',
      httpsAutoPrepareBody: 'The control plane reuses an existing matching certificate or issues a new one via HTTP-01 / DNS-01. Issuance failures never silently downgrade to HTTP.',
      httpOnlyNoticeTitle: 'Entry uses plain HTTP',
      httpOnlyNoticeBody: 'No TLS certificate is needed for an HTTP entry. Go back to switch the protocol to https:// if you want automatic HTTPS and HTTP/3.',
      advancedTitle: 'Advanced Settings (Optional)',
      advancedDesc: 'Expand if you need multi-backend load balancing, security headers, Basic Auth, PROXY Protocol, or custom multi-hop relay now. You can also adjust these anytime in Service Details.'
    },
    confirmStep: {
      heading: 'Review Publication Plan',
      subtitle: 'Calculated live by the control plane dry-run preview without modifying stored state.',
      loadingTitle: 'Calculating path and certificate plan…',
      loadingBody: 'Checking node readiness, entry conflicts, forwarding path, and certificate availability.',
      errorTitle: 'Please resolve the following issues before publishing',
      networkErrorTitle: 'Preview request failed',
      summaryTitle: 'Service Summary',
      entryLabel: 'Entry Point',
      kindLabel: 'Service Type',
      kindWeb: 'Website (HTTP/HTTPS)',
      kindPort: 'Port Forwarding (TCP/UDP)',
      nameLabel: 'Service Name',
      entryNodeLabel: 'Entry Node',
      serviceNodeLabel: 'Service Node',
      backendsLabel: 'Backends',
      backendsProxy: 'Dynamic proxy (no fixed backend)',
      planPathTitle: 'Forwarding Path Plan',
      pathModeLabel: 'Planned Path',
      pathSummaryLabel: 'Traffic Flow',
      dialNodeLabel: 'Node Dialing Backend',
      pathModes: {
        auto: 'Automatic',
        direct: 'Direct (no relay listener needed)',
        relay: 'Relay via Service Node',
        custom: 'Custom Multi-hop Relay'
      },
      udpUndeterminedTitle: 'UDP reachability cannot be probed automatically',
      udpUndeterminedBody: 'The direct path is selected by default. If the entry node cannot reach the backend directly, go back and choose Relay explicitly.',
      planListenerTitle: 'Relay Listener Plan',
      listenerActionLabel: 'Action',
      listenerAgentLabel: 'Listener Node',
      listenerEndpointLabel: 'Listener Endpoint',
      listenerSharedLabel: 'Ownership',
      listenerSharedYes: 'Shared listener (reused as-is, never modified)',
      listenerSharedNo: 'Service-managed dedicated listener',
      listenerActions: {
        create: 'Create new managed listener',
        reuse_dedicated: 'Reuse dedicated listener',
        reuse_shared: 'Reuse existing shared listener',
        explicit: 'Use selected listener'
      },
      planCertTitle: 'HTTPS Certificate Plan',
      certActionLabel: 'Certificate Action',
      certDomainLabel: 'Domain',
      certStateLabel: 'Current State',
      certIssuerLabel: 'Issuer Mode',
      certActions: {
        reuse: 'Reuse existing certificate',
        issue: 'Issue new certificate'
      },
      httpsRedirectLabel: 'HTTP → HTTPS Redirect',
      httpsRedirectDesc: 'Enabled by default as recommended; change it here to recalculate the plan and recheck port 80 conflicts.',
      httpsRedirectOn: 'Enabled ({status})',
      httpsRedirectOff: 'Disabled',
      warningsTitle: 'Warnings',
      noListenerNeeded: 'Entry node reaches the backend directly; no relay listener will be created.',
      readyBannerTitle: 'Preview passed — ready to publish',
      readyBannerBody: 'Click "Confirm & Publish Service" to save the service and push revisions to affected nodes.'
    },
    progressStep: {
      submittingTitle: 'Saving and dispatching service…',
      submittingBody: 'Persisting service configuration and allocating node revisions.',
      acceptedTitle: 'Service saved — waiting for nodes to apply',
      activeTitle: 'Service is live and active',
      blockedTitle: 'Service saved — waiting for node upgrade',
      degradedTitle: 'Service saved with warnings',
      failedTitle: 'Service publication failed',
      serviceIdLabel: 'Service ID',
      statusLabel: 'Current Status',
      accessUrlLabel: 'Access Address',
      operationLabel: 'Operation',
      nodesTitle: 'Node Apply Progress',
      nodeApplied: 'Applied',
      nodePending: 'Pending',
      nodeBlocked: 'Needs upgrade',
      nodeOffline: 'Offline',
      nodeFailed: 'Failed',
      portVerifyTitle: 'External Reachability Tip',
      portVerifyBody: 'Make sure the entry node firewall / security group allows the listening port, then verify connectivity from a client (e.g. nc / ssh / game client to {target}).',
      certHintTitle: 'HTTPS Certificate Tip',
      certHintBody: 'For newly issued certificates, ensure DNS points to the entry node and the validation port is reachable. You can track issuance or retry from Service Details.',
      backToConfirm: 'Back to Review'
    },
    validation: {
      entryAgentRequired: 'Please select an entry node',
      frontendUrlRequired: 'Enter a valid http:// or https:// frontend URL',
      backendUrlRequired: 'Add at least one valid http:// or https:// backend URL',
      portRequired: 'Enter a listening port between 1 and 65535',
      portRangeInvalid: 'End port must be >= start port and span at most 1,000 ports',
      sniRequired: 'TLS SNI mode requires at least one SNI hostname or default fallback enabled',
      udpSniUnsupported: 'TLS SNI routing is only supported for TCP',
      portBackendRequired: 'Add at least one valid backend host and port (1-65535)',
      proxyAuthUsernameRequired: 'Username is required when proxy authentication is enabled'
    }
  }
}
