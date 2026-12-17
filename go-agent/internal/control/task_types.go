package control

const (
	TaskTypeDiagnoseHTTPRule         = "diagnose_http_rule"
	TaskTypeDiagnoseL4TCPRule        = "diagnose_l4_tcp_rule"
	TaskTypePKISecurityUpdate        = "pki_security_update"
	TaskTypePKIForceRotation         = "pki_force_rotation"
	TaskTypePluginCall               = "plugin.call"
	TaskTypePolicyStateList          = "policy.state.list"
	TaskTypePolicyStateDelete        = "policy.state.delete"
	TaskTypeProbeBackendReachability = "probe_backend_reachability"
	TaskTypeQueryAccessLogs          = "query_access_logs"
	TaskTypeQueryAgentLogs           = "query_agent_logs"
)

const (
	ProbeStatusConnected    = "connected"
	ProbeStatusHTTPStatus   = "http_status"
	ProbeStatusNetworkError = "network_error"
	ProbeStatusUntested     = "untested"
)

const (
	ProbeResultAgentID         = "agent_id"
	ProbeResultTarget          = "target"
	ProbeResultCheckedAt       = "checked_at"
	ProbeResultStatus          = "status"
	ProbeResultHTTPStatusCode  = "http_status_code"
	ProbeResultRelayListenerID = "relay_listener_id"
	ProbeResultError           = "error"
)
