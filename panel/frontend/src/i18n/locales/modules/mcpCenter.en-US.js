export default {
  mcpCenter: {
    denied: 'Only system administrators can manage AI and MCP client grants.',
    beginnerTip: {
      title: 'Optional: connect Claude Code, Cursor, or Codex for AI-assisted ops',
      desc: 'Leave this off if you do not use AI coding assistants. When enabled, you can issue scoped read-only credentials so AI tools inspect services, nodes, and logs safely without your admin token.'
    },
    errors: {
      forbidden: 'Permission denied. Review your role permissions and grant scope.',
      invalidScope: 'Check the grant scope and format. Existing permissions and boundaries cannot be expanded when restricting.',
      requestFailed: 'Request failed. Check control plane connectivity and storage.',
      loadOptionsFallback: 'Some resource lists could not be loaded. You can still enter IDs manually below.',
      invalidAuditServiceId: 'Service ID must be a positive integer.',
      invalidAuditTimeRange: 'Start time must be earlier than end time.',
      checkTimeout: 'Endpoint check timed out after 10s. Verify control plane reachability, reverse proxy timeouts and TLS handshake.',
      check401: '401 Unauthorized: credential is invalid, expired/rotated, or a reverse proxy overrode the Authorization header.',
      check403: '403 Forbidden: verify HTTPS (or loopback), Origin policy, and that the client grant permits this access.',
      check404: '404 Not Found: verify the global MCP switch is enabled and your reverse proxy forwards /mcp intact.',
      checkNetwork: 'Network error: unable to reach /mcp. Check service availability, TLS certificate and redirect configuration.',
      checkFailed: 'Endpoint check failed. Verify HTTPS, Origin, Bearer credential and reverse proxy path.'
    },
    hero: {
      subtitle: 'Connect external AI tools via MCP with dedicated least-privilege credentials and full audit logging.',
      enabled: 'Enabled',
      disabled: 'Disabled',
      globalSwitchReadOnly: 'Toggling the global MCP switch requires full permissions (*). You can still review setup guides, manage your own clients, and inspect audit logs.',
      endpointLabel: 'MCP endpoint',
      quickConnectLabel: 'Quick connect command (Claude Code)',
      quickConnectHint: 'Export NRE_MCP_TOKEN in your shell first, then run this command. See the setup guide below for Cursor, Codex, VS Code, and other clients.',
      checkEndpoint: 'Test endpoint',
      checking: 'Testing…',
      endpointReachable: 'Endpoint is reachable and enforcing Bearer authentication.',
      secureHttps: 'HTTPS secure origin',
      secureLoopback: 'Loopback local origin',
      insecureTitle: 'Unencrypted remote HTTP origin detected',
      insecureBody: 'Issuing or rotating MCP credentials requires HTTPS or a loopback address. Put the panel behind HTTPS (preserving the /mcp path) before issuing credentials.',
      metrics: {
        activeClients: 'Active clients',
        inactiveClients: 'Revoked / expired',
        toolsCount: 'MCP tools',
        recentCalls: 'Audit records'
      }
    },
    actions: {
      read: 'Read-only (services/alerts/channels/nodes/certs/bots)',
      logs: 'Redacted logs',
      diagnose: 'Run diagnostics',
      preview: 'Offline preview',
      create: 'Create service',
      update: 'Update config',
      enable: 'Enable service',
      disable: 'Disable service',
      retry: 'Retry sync',
      cutover: 'Entry cutover',
      restore: 'Restore history'
    },
    actionGroups: {
      observation: 'Read-only observation',
      diagnostics: 'Diagnostics & preview',
      mutations: 'Configuration changes (write)'
    },
    scope: {
      service_ids: {
        label: 'Service scope',
        placeholder: 'Search service name, domain or enter IDs (e.g. 12, 34)',
        manualPlaceholder: 'Comma-separated service IDs, e.g. 12, 34',
        hint: 'Restrict access to specific services. Set services or resource groups; setting both intersects them.'
      },
      resource_groups: {
        label: 'Resource groups',
        placeholder: 'Search resource group name or ID',
        manualPlaceholder: 'Comma-separated resource group IDs, e.g. default',
        hint: 'Restrict access to specific resource groups. Required when Create service is granted.'
      },
      agent_ids: {
        label: 'Node scope',
        placeholder: 'Search node name or ID',
        manualPlaceholder: 'Comma-separated node IDs, e.g. local, edge-1',
        hint: 'Diagnostics, previews and write operations require explicit allowed nodes.'
      },
      domains: {
        label: 'Allowed entry domains',
        placeholder: 'Type a domain and press Enter, e.g. *.example.com',
        hint: 'Supports exact hostnames or wildcard prefixes (e.g. media.example.com, *.example.com).'
      },
      ports: {
        label: 'Allowed entry ports',
        placeholder: 'Type a port or range and press Enter, e.g. 8000-8100',
        hint: 'Single port or range (1–65535), e.g. 8096, 8000-8100.'
      },
      destinations: {
        label: 'Backend destinations',
        placeholder: 'Type host:port or CIDR:port and press Enter',
        hint: 'Restrict upstream targets to explicit hosts or CIDRs with ports, e.g. 127.0.0.1:8096, 10.0.0.0/24:8000-8100.'
      }
    },
    wizard: {
      title: 'Client setup guide',
      description: 'Pick your AI client to copy a ready-to-use configuration snippet. Credentials are always passed via NRE_MCP_TOKEN and never written in plaintext.',
      envBadge: 'Env var: NRE_MCP_TOKEN',
      envExportLabel: 'Step 1: Export your token in the shell',
      configLabel: 'Configuration snippet',
      stepsTitle: 'Setup steps',
      troubleshootTitle: 'Common errors',
      codes: {
        c401: '401 Unauthorized: check that NRE_MCP_TOKEN is exported, restart the client, and verify the grant has not expired or rotated.',
        c403: '403 Forbidden: verify HTTPS (or loopback), Origin policy, and that the grant permits the requested action and scope.',
        c404: '404 Not Found: verify the global MCP switch is enabled and your reverse proxy forwards /mcp intact.'
      },
      clients: {
        claudeCode: {
          label: 'Claude Code',
          fileHint: 'CLI / .mcp.json',
          step1: 'Export your dedicated credential in the shell: export NRE_MCP_TOKEN="<your-token>".',
          step2: 'Run the command below to register NRE as an HTTP MCP server, or add it to .mcp.json.',
          step3: 'Run /mcp in Claude Code to verify connectivity and discovered tools.'
        },
        claudeDesktop: {
          label: 'Claude Desktop',
          fileHint: 'claude_desktop_config.json',
          step1: 'Expose NRE_MCP_TOKEN in your environment before launching Claude Desktop.',
          step2: 'Merge the JSON snippet below into mcpServers inside claude_desktop_config.json.',
          step3: 'Quit and reopen Claude Desktop to load the NRE MCP tools.'
        },
        cursor: {
          label: 'Cursor',
          fileHint: '.cursor/mcp.json',
          step1: 'Export NRE_MCP_TOKEN in the environment used to start Cursor.',
          step2: 'Add the snippet below to your workspace .cursor/mcp.json or global MCP config.',
          step3: 'Refresh MCP servers in Cursor Settings -> MCP to confirm tool discovery.'
        },
        codex: {
          label: 'Codex',
          fileHint: '~/.codex/config.toml',
          step1: 'Set NRE_MCP_TOKEN in the environment where Codex runs.',
          step2: 'Append the TOML block below to ~/.codex/config.toml.',
          step3: 'Restart Codex to start invoking authorized NRE MCP tools.'
        },
        vscode: {
          label: 'VS Code',
          fileHint: '.vscode/mcp.json',
          step1: 'Create or open .vscode/mcp.json in your workspace and paste the Streamable HTTP config below.',
          step2: 'VS Code will prompt securely for NRE_MCP_TOKEN on first connect without saving it in plaintext.',
          step3: 'Enable the nre server in Copilot Chat agent mode.'
        },
        windsurf: {
          label: 'Windsurf',
          fileHint: '~/.codeium/windsurf/mcp_config.json',
          step1: 'Export NRE_MCP_TOKEN in your system or shell environment.',
          step2: 'Open Windsurf mcp_config.json and merge the server entry below.',
          step3: 'Refresh MCP tools in Cascade to verify the connection.'
        },
        genericHttp: {
          label: 'Generic HTTP',
          fileHint: 'Streamable HTTP JSON-RPC',
          step1: 'Any MCP client supporting Streamable HTTP (protocol 2025-11-25) can connect directly.',
          step2: 'Send Authorization: Bearer $NRE_MCP_TOKEN and Accept: application/json, text/event-stream.',
          step3: 'Send initialize and notifications/initialized, then call tools/list to discover visible tools.'
        }
      }
    },
    catalog: {
      title: 'Available tools & prompts',
      description: 'Review all exposed MCP tools, required permissions, and copyable operational prompts.',
      searchPlaceholder: 'Search tool name, purpose, or permission…',
      countBadge: '{count} tools',
      categories: {
        all: 'All',
        readonly: 'Read-only',
        diagnostics: 'Diagnostics',
        mutations: 'Changes'
      },
      risk: {
        readonly: 'Read-only',
        network: 'Network probe',
        write: 'Direct write'
      },
      permissionLabel: 'Permission',
      emptyTools: 'No matching MCP tools found.',
      promptTitle: 'Starter prompts',
      promptDesc: 'Copy into Claude, Cursor, or Codex to run structured checks or safe changes.',
      copyPrompt: 'Copy prompt',
      copiedPrompt: 'Prompt copied',
      prompts: {
        inspectHealth: {
          title: 'Inspect unhealthy services, nodes & recent alerts',
          desc: 'Pure read-only health sweep across services, nodes, certificates and alerts.',
          body: 'Using NRE MCP read-only tools (services_list, nodes_list, certificates_list, alerts_list), summarize any degraded/failed services, offline or unsynced nodes, certificates expiring within 30 days, and recent alert deliveries from the last 24 hours. Prioritize findings without making any changes.'
        },
        inspectNotifications: {
          title: 'Audit Telegram bots & alert channels',
          desc: 'Inspect managed bot status and alert channel health, then run a read-only getMe probe on failing bots.',
          body: 'Use telegram_bots_list, alert_channels_list and alerts_list to audit all managed Telegram bots (mode, runtime health and recent errors) plus configured alert channels and recent delivery failures. For any bot reporting errors, run a read-only telegram_bot_test getMe probe and summarize actionable remediation steps without changing any configuration.'
        },
        diagnoseBackend: {
          title: 'Root-cause a service backend failure',
          desc: 'Combine service details, redacted logs, alerts and live diagnostics.',
          body: 'Find the target service_id with services_list, then inspect service_get, alerts_list, service_logs and run service_diagnose (polling diagnosis_get). Determine whether the fault is on the entry node, forwarding path, TLS certificate or upstream backend, and suggest verifiable fixes.'
        },
        safeChange: {
          title: 'Preview offline before applying a service change',
          desc: 'Follow the read -> offline preview -> plan_token + request_id mutation workflow.',
          body: 'Call service_get to inspect the current service config and version, then run service_preview to compute an offline plan and show me the impact and plan_token. Only after I confirm, apply the change with that plan_token and a unique request_id, and report the receipt_id for audit and history rollback.'
        }
      },
      tools: {
        services_list: 'Search visible web and port services with query, tag, kind, status and pagination filters.',
        service_get: 'Inspect service version, nodes, certificate, traffic, health and paged backends.',
        service_history: 'Read safe historical change summaries and restorable versions for a service.',
        alerts_list: 'List scoped recent alert deliveries without exposing channel configs or secrets.',
        alert_channels_list: 'List alert channel summaries, redacted targets, cooldowns, subscribed event counts and recent delivery health without credentials.',
        telegram_bots_list: 'List managed Telegram bot status, runtime mode, health, binding counts and alert references without tokens or chat details.',
        telegram_bot_test: 'Run a read-only getMe connectivity probe for a managed Telegram bot returning redacted identity and latency without changing config or sending messages.',
        nodes_list: 'Inspect visible node online state, version, capabilities and revision sync status.',
        certificates_list: 'Inspect visible certificate health, remaining days and service bindings (no PEM or private keys).',
        operation_get: 'Look up a write operation initiated by this client using request_id or operation_id/receipt_id.',
        service_logs: 'Read bounded, sanitized access and runtime logs by RFC3339 time window.',
        service_diagnose: 'Dispatch a constrained connectivity and upstream health probe for a service.',
        diagnosis_get: 'Read status and structured results of a service diagnostic task.',
        service_preview: 'Preview the impact of create, update, or lifecycle actions without changing configuration.',
        service_create: 'Publish a new web or port service inside the granted resource group and network bounds.',
        service_update: 'Apply incremental field updates directly with audit trail and version history.',
        service_enable: 'Enable an existing service and push configuration to target nodes.',
        service_disable: 'Disable a service and stop publishing (active connections may close).',
        service_retry: 'Retry syncing the current service configuration to nodes.',
        service_migrate: 'Migrate the service entry node using parallel or replace cutover mode.',
        cutover_complete: 'Complete a parallel cutover and retire the previous entry node.',
        cutover_cancel: 'Cancel an in-progress parallel cutover and retain the original entry.',
        service_restore: 'Apply an accessible historical service configuration as a new change.'
      }
    },
    clients: {
      title: 'Client grants',
      description: 'Each AI client uses a dedicated Bearer credential. Effective access is always the intersection of the grant and the issuer’s current permissions and quotas.',
      addBtn: 'New client',
      emptyEnabledTitle: 'No AI client grants yet',
      emptyEnabledDesc: 'Create a least-privilege client (starts read-only) to connect Claude, Cursor or Codex in under a minute.',
      emptyDisabledTitle: 'MCP server is currently disabled',
      emptyDisabledDesc: 'Enable the global switch above to issue or rotate credentials. Audit records remain searchable while disabled.',
      states: {
        enabled: 'Enabled',
        paused: 'Paused',
        expired: 'Expired',
        revoked: 'Revoked'
      },
      effectiveActions: 'Effective actions',
      noEffectiveActions: 'No active actions',
      lastUsed: 'Last used',
      neverUsed: 'Never used',
      expires: 'Expires',
      neverExpires: 'Never expires',
      expiresInDays: '{days}d left',
      expiresInHours: '{hours}h left',
      expiresSoon: 'Expiring soon',
      issuer: 'Issuer',
      quotas: 'Quotas',
      rpmUnit: '{count} req/min',
      diagUnit: '{count} concurrent checks',
      scopeSummary: 'Grant scope',
      servicesCount: '{count} services',
      groupsCount: '{count} groups',
      nodesCount: '{count} nodes',
      domainsCount: '{count} domains',
      portsCount: '{count} port ranges',
      destinationsCount: '{count} destinations',
      toggleScopeShow: 'Inspect full scope',
      toggleScopeHide: 'Hide scope details',
      auditBtn: 'Audit log',
      restrictBtn: 'Restrict',
      rotateBtn: 'Rotate',
      revokeBtn: 'Revoke',
      confirmRotateTitle: 'Rotate credential · {name}',
      confirmRotateMessage: 'A new credential will be issued immediately and the previous credential will stop working at once.',
      confirmRevokeTitle: 'Revoke access · {name}',
      confirmRevokeMessage: 'This client will immediately lose all access and its credential cannot be restored.'
    },
    grant: {
      createTitle: 'New MCP client',
      restrictTitle: 'Restrict client access',
      createSubtitle: 'Pick a role preset and narrow visible resources to grant least-privilege access.',
      restrictSubtitle: 'Restrictions can only remove actions, narrow resource or network scope, shorten expiry, or lower limits.',
      nameLabel: 'Client name',
      namePlaceholder: 'e.g. Claude Code / Cursor Ops',
      presetsTitle: 'Role presets',
      presetsDesc: 'Start from a common role and fine-tune individual permissions below.',
      presets: {
        readonly: {
          title: 'Read-only',
          badge: 'Recommended',
          desc: 'Inspect services, alerts, nodes, certificates, and history without probes or changes.'
        },
        diagnostics: {
          title: 'Diagnostics',
          badge: 'With probes',
          desc: 'Adds redacted logs, live diagnostics, and change previews on top of read-only access.'
        },
        operations: {
          title: 'Operations',
          badge: 'With writes',
          desc: 'Allows enable/disable, updates, retries, and history restore without service creation or cutover.'
        },
        restrictedAdmin: {
          title: 'Scoped Admin',
          badge: 'Elevated',
          desc: 'Full lifecycle access including creation and entry cutover within strict scope boundaries.'
        }
      },
      actionsTitle: 'Allowed actions',
      writeWarningTitle: 'Write permissions selected',
      writeWarningBody: 'Changes within this grant apply directly to nodes without a manual approval prompt. Every change is audited and restorable from service history. Keep service, node and destination boundaries tight.',
      scopeTitle: 'Visible resource scope',
      scopeDesc: 'Specify services or resource groups. When both are set, only the intersection is accessible.',
      visualPickerSearch: 'Filter options…',
      loadingOptions: 'Loading resources…',
      manualMode: 'Manual ID input',
      noMatches: 'No matching items',
      selectedCount: '{count} selected',
      networkTitle: 'Network & target boundaries',
      networkDesc: 'Diagnostics, previews and write actions require explicit allowed nodes, entry domains or ports, and backend destinations.',
      networkOptionalNote: 'Only read-only or log actions are selected, so network boundaries are optional.',
      autoFillBtn: 'Auto-fill boundaries from selected services',
      autoFillSuccess: 'Extracted node, entry and backend boundaries from {count} selected service(s).',
      autoFillEmpty: 'Select at least one loaded service above before auto-filling boundaries.',
      autoFillNoBoundary: 'No new boundary values could be derived from the selected services.',
      tagAddPlaceholder: 'Type a value and press Enter or comma',
      tagAddBtn: 'Add',
      tagRemoveAria: 'Remove {value}',
      invalidTagPrefix: 'Invalid: ',
      invalidDomain: 'Invalid domain (use example.com or *.example.com; IP literals are not allowed)',
      invalidPort: 'Invalid port or range (1–65535, e.g. 8096 or 8000-8100)',
      invalidDestination: 'Invalid destination (use host:port, [IPv6]:port or CIDR:port)',
      quotasTitle: 'Rate quotas & expiry',
      rpmLabel: 'Requests per minute (RPM)',
      rpmHint: '1–6000, recommended 60',
      maxDiagLabel: 'Concurrent diagnostics',
      maxDiagHint: '1–16, recommended 2',
      expiryTitle: 'Credential expiry',
      expiryPresets: {
        h24: '24 hours',
        d7: '7 days',
        d30: '30 days',
        d90: '90 days',
        never: 'No expiry',
        custom: 'Custom'
      },
      expiryCustomLabel: 'Custom expiry (local time)',
      restrictNotice: 'Restriction rules: you may only remove actions, narrow scope, shorten expiry or reduce limits. Issue a new client to broaden access.',
      saveCreate: 'Issue credential',
      saveRestrict: 'Save restrictions',
      validation: {
        nameAndAction: 'Enter a client name and select at least one action.',
        scopeRequired: 'Select at least one service or resource group.',
        serviceIdsPositive: 'Service IDs must be positive integers.',
        createNeedsGroup: 'Creation requires at least one resource group.',
        networkRequired: 'Diagnostics, previews and writes require nodes, backend destinations and allowed entry domains or ports.',
        invalidDomain: 'Invalid entry domain: {value}',
        invalidPort: 'Invalid entry port: {value}',
        invalidDestination: 'Invalid backend destination: {value}',
        futureExpiry: 'Choose a future expiry time.',
        limitsRange: 'Check limits: RPM must be 1–6000 and concurrent diagnostics 1–16.',
        cannotExpand: 'Restrictions cannot expand actions, resource/network scope, limits or expiry.'
      }
    },
    issued: {
      title: 'Save this one-time credential now',
      subtitle: 'This plaintext Bearer token is shown only once and cleared from memory when closed.',
      warning: 'Store it in a secret manager or client environment right away. Never paste it into chat prompts or commit it to Git.',
      tokenLabel: 'Dedicated Bearer credential (shown once)',
      envCmdLabel: 'Shell environment export command',
      envCmdHint: 'Run this in the shell launching your AI client; config snippets reference NRE_MCP_TOKEN.',
      clientPreviewTitle: 'Client configuration preview (no plaintext secret)',
      clientPreviewDesc: 'Switch clients to copy a safe snippet that only references NRE_MCP_TOKEN.',
      verifyTitle: 'Test connection',
      verifyDesc: 'Run a real MCP handshake and fetch visible tools using this one-time token (without panel cookies).',
      verifyBtn: 'Test connection & tools',
      verifying: 'Testing connection…',
      protocolLabel: 'Negotiated protocol',
      visibleToolsLabel: 'Visible tools for this credential ({count})',
      verifyNoTools: 'Handshake succeeded, but no tools are visible for this grant.',
      savedBtn: 'I have saved it — close and clear token'
    },
    audit: {
      title: 'Audit log',
      description: 'Records every tool call, policy decision, trace ID, and before/after diff. Remains available even when MCP is disabled.',
      disabledNote: 'Global MCP is disabled, but audit history and service version restore links remain available.',
      clientLabel: 'Client',
      allClients: 'All clients',
      manualClientOption: 'Enter historical client ID…',
      manualClientPlaceholder: 'Historical or deleted client ID (e.g. cli_...)',
      serviceIdLabel: 'Service ID',
      serviceIdPlaceholder: 'e.g. 12',
      operationIdLabel: 'Operation / Receipt ID',
      operationIdPlaceholder: 'operation_id / receipt_id',
      actionLabel: 'Action',
      allActions: 'All actions',
      adminActions: {
        issue: 'Issue client',
        restrict: 'Restrict grant',
        rotate: 'Rotate credential',
        revoke: 'Revoke grant',
        revoke_issuer: 'Revoke issuer clients',
        settings: 'Global switch change',
        admin: 'Admin operation'
      },
      statusLabel: 'Status',
      allStatuses: 'All statuses',
      statuses: {
        ok: 'Success (ok)',
        saved: 'Saved (saved)',
        accepted: 'Accepted (accepted)',
        committed: 'Committed (committed)',
        valid: 'Preview valid (valid)',
        replayed: 'Replayed (replayed)',
        issued: 'Issued (issued)',
        completed: 'Completed (completed)',
        enabled: 'Enabled (enabled)',
        disabled: 'Disabled (disabled)',
        revoked: 'Revoked (revoked)',
        permission_denied: 'Permission denied (permission_denied)',
        invalid_arguments: 'Invalid arguments (invalid_arguments)',
        conflict: 'Conflict (conflict)',
        rate_limited: 'Rate limited (rate_limited)',
        failed: 'Failed (failed)',
        unavailable: 'Unavailable (unavailable)',
        result_unknown: 'Result unknown (result_unknown)'
      },
      timeRangeLabel: 'Time range',
      timePresets: {
        all: 'All time',
        h1: 'Last 1h',
        h24: 'Last 24h',
        d7: 'Last 7d',
        custom: 'Custom'
      },
      fromLabel: 'From',
      toLabel: 'To',
      searchBtn: 'Search',
      resetBtn: 'Reset',
      totalResults: '{total} records',
      pageInfo: 'Page {page} / {totalPages}',
      prev: 'Previous',
      next: 'Next',
      empty: 'No matching MCP audit records.',
      viewDetail: 'Inspect',
      restoreShort: 'Service history & restore',
      detailTitle: 'Audit log details',
      detailSubtitle: 'Inspect invocation metadata, trace IDs, and configuration changes.',
      meta: {
        tool: 'Tool',
        action: 'Action',
        decision: 'Decision',
        status: 'Status',
        client: 'Client',
        actor: 'Actor / Issuer',
        time: 'Timestamp',
        service: 'Service'
      },
      traceTitle: 'Trace IDs',
      receiptId: 'Receipt ID',
      operationId: 'Operation ID',
      sourceReceiptId: 'Source Receipt ID',
      fieldsTitle: 'Modified fields',
      diffTitle: 'Before -> After comparison',
      before: 'Before',
      after: 'After',
      noDiff: 'No before/after configuration snapshot for this record.',
      restoreLink: 'Open service #{id} history & restore'
    }
  }
}
