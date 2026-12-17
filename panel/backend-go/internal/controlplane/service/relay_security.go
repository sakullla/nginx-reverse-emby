package service

// TaskTypeProbeBackendReachability asks an agent to probe a backend (HTTP or,
// with mode=tcp, a TCP connect) or a relay listener.
const TaskTypeProbeBackendReachability = "probe_backend_reachability"

// AccessRelaySecurity reports whether relay listeners created for services
// can be secured (internal PKI mTLS) and how.
type AccessRelaySecurity struct {
	Ready     bool
	Mode      string
	Transport string
	Reason    string
}
