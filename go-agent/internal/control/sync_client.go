package control

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/observability"
	pluginpolicy "github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/policy"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
)

type Snapshot = model.Snapshot

var errHeartbeatRouteChanged = errors.New("heartbeat reply arrived over the superseded Agent control route")

// DDNSReporter exposes the DDNS module's extracted addresses so the heartbeat
// payload can carry them upstream without the control package depending on the
// ddns module. The reporter may perform a throttled refresh when it is due.
type DDNSReporter interface {
	LastSeenIPs(context.Context) (string, string)
}

// PolicyEventOutbox exposes bounded pending policy security events for
// heartbeat batching and post-authentication acknowledgement.
type PolicyEventOutbox interface {
	Snapshot(limit int) []model.PluginPolicyEventReport
	Acknowledge(events []model.PluginPolicyEventReport)
}

// BusinessMetricsReporter exposes per-rule HTTP and L4 business metrics for
// heartbeat reporting to the control plane Prometheus exporter.
type BusinessMetricsReporter interface {
	Snapshot(agentID string) model.AgentBusinessMetricsReport
}

type SyncClientConfig struct {
	MasterURL       string
	PublicMasterURL string
	AgentToken      string
	AgentID         string
	AgentName       string
	Capabilities    []string
	CurrentVersion  string
	Platform        string
	RuntimePackage  model.RuntimePackage
	// PluginCacheDir is the Agent-owned immutable policy artifact cache. Remote
	// snapshots are not returned to the runtime until every referenced artifact
	// has been downloaded and verified into this directory.
	PluginCacheDir string
	HTTPTransport  HTTPTransportConfig
	AgentTLS       *tls.Config
	AgentTransport *AgentControlTransport
	// DownloadRelayDial is used only for a panel-supplied download route.
	DownloadRelayDial DownloadRelayDialer
	// DDNSReporter supplies the agent's last-extracted IPv4/IPv6 for the
	// heartbeat. Nil when DDNS extraction is unavailable; the heartbeat then
	// omits the fields and the master retains any previously stored value.
	DDNSReporter DDNSReporter
	// PKIHeartbeatHandler consumes tunnel PKI control data on every heartbeat,
	// independently of ordinary runtime revision changes.
	PKIHeartbeatHandler PKIHeartbeatHandler
	// PolicyEventOutbox supplies pending policy security events to forward on
	// heartbeat. When nil, Sync falls back to the process default policy outbox.
	PolicyEventOutbox PolicyEventOutbox
	// BusinessMetricsReporter supplies per-rule HTTP/L4 business metrics snapshots
	// for heartbeat reporting. When nil, Sync falls back to the process default.
	BusinessMetricsReporter BusinessMetricsReporter
	// ArtifactInlineWait bounds how long PullRevision waits inline for plugin
	// artifact downloads before continuing them in the background so heartbeats
	// remain periodic on slow links. Defaults to 5s when non-positive.
	ArtifactInlineWait time.Duration
}

type SyncClient struct {
	cfg             SyncClientConfig
	client          *http.Client
	transport       *http.Transport
	download        atomic.Pointer[downloadRoute]
	artifactStageMu sync.Mutex
	artifactStage   *stagedRevisionArtifacts
	healthMu        sync.Mutex
	healthAck       map[healthTargetID]time.Time
}

type healthTargetID struct {
	service, backend int
	revision         int64
}

func healthID(s model.HealthObservation) healthTargetID {
	return healthTargetID{s.ServiceID, s.Backend, s.Revision}
}

// Match the public heartbeat handler's body limit. Reserve room for the
// complete non-health payload first, including PKI, plugin logs and metrics.
const maxHeartbeatBodyBytes = 8 << 20

// Keep each target's replay together with its fresh sample. Oldest confirmed
// targets go first, so a full packet never starves the tail of a large node.
func (c *SyncClient) healthBatch(samples []model.HealthObservation, available int) []model.HealthObservation {
	c.healthMu.Lock()
	defer c.healthMu.Unlock()
	pending := make(map[healthTargetID][]model.HealthObservation)
	for _, sample := range samples {
		key := healthID(sample)
		if _, ok := pending[key]; !ok {
			pending[key] = nil
		}
		if sample.CheckedAt.After(c.healthAck[key]) {
			pending[key] = append(pending[key], sample)
		}
	}
	for key := range c.healthAck {
		if _, active := pending[key]; !active {
			delete(c.healthAck, key)
		}
	}
	var keys []healthTargetID
	for key, group := range pending {
		if len(group) > 0 {
			keys = append(keys, key)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if !c.healthAck[a].Equal(c.healthAck[b]) {
			return c.healthAck[a].Before(c.healthAck[b])
		}
		if a.service != b.service {
			return a.service < b.service
		}
		if a.backend != b.backend {
			return a.backend < b.backend
		}
		return a.revision < b.revision
	})
	available -= len(`"health":[],`)
	var batch []model.HealthObservation
	for _, key := range keys {
		group := pending[key]
		encoded, err := json.Marshal(group)
		if err != nil {
			continue
		}
		// Replace the two brackets with at most one separator.
		size := len(encoded) - 1
		if size > available {
			continue
		}
		batch = append(batch, group...)
		available -= size
	}
	return batch
}

func (c *SyncClient) acknowledgeHealth(samples []model.HealthObservation) {
	c.healthMu.Lock()
	defer c.healthMu.Unlock()
	if c.healthAck == nil {
		c.healthAck = make(map[healthTargetID]time.Time)
	}
	for _, s := range samples {
		key := healthID(s)
		if s.CheckedAt.After(c.healthAck[key]) {
			c.healthAck[key] = s.CheckedAt
		}
	}
}

type SyncRequest struct {
	// RevisionMode leaves plugin preparation to the authenticated revision pull.
	// Heartbeats must still deliver an Agent update when new plugin permissions
	// cannot be understood by the currently running binary.
	RevisionMode              bool
	CurrentRevision           int
	LastApplyRevision         int
	LastApplyStatus           string
	LastApplyMessage          string
	Stats                     map[string]any
	StatsPresent              bool
	ManagedCertificateReports []model.ManagedCertificateReport
	LastSeenIPv4              string
	LastSeenIPv6              string
	PluginStatuses            []model.PluginRuntimeStatus
	PluginLogs                []model.PluginRuntimeLogReport
	PluginLogsAcknowledged    func() error
	PolicyEvents              []model.PluginPolicyEventReport
	PolicyEventsAcknowledged  func() error
	BusinessMetrics           *model.AgentBusinessMetricsReport
	RuntimePackageSHA256      string
	PackageStaging            bool
}

func NewSyncClient(cfg SyncClientConfig, httpClient *http.Client) *SyncClient {
	cfg.MasterURL = strings.TrimRight(cfg.MasterURL, "/")
	cfg.MasterURL = normalizeMasterBaseURL(cfg.MasterURL)
	cfg.PublicMasterURL = normalizeMasterBaseURL(cfg.PublicMasterURL)
	if cfg.PublicMasterURL == "" {
		cfg.PublicMasterURL = cfg.MasterURL
	}
	if httpClient != nil {
		return &SyncClient{cfg: cfg, client: httpClient}
	}
	if cfg.AgentTransport != nil {
		return &SyncClient{cfg: cfg, client: &http.Client{
			Transport: cfg.AgentTransport, Timeout: 60 * time.Second,
			CheckRedirect: cfg.AgentTransport.checkRedirect,
		}}
	}
	transport := newHTTPTransport(cfg.HTTPTransport, cfg.AgentTLS)
	client := &http.Client{
		Transport: transport,
		Timeout:   60 * time.Second,
	}
	if cfg.AgentTLS != nil {
		client.CheckRedirect = disallowControlRedirects
	}
	return &SyncClient{cfg: cfg, client: client, transport: transport}
}

func (c *SyncClient) RefreshConnections() {
	c.discardConnections()
}

func (c *SyncClient) Sync(ctx context.Context, request SyncRequest) (Snapshot, error) {
	// The DDNS module is the source of truth for the agent's extracted IPs.
	// It is consulted here (on the caller's heartbeat goroutine) so the data
	// does not have to be threaded through BuildSyncPlan; the reporter is a
	// non-blocking cache read.
	if c.cfg.DDNSReporter != nil {
		ipv4, ipv6 := c.cfg.DDNSReporter.LastSeenIPs(ctx)
		request.LastSeenIPv4 = ipv4
		request.LastSeenIPv6 = ipv6
	}
	if len(request.PolicyEvents) == 0 {
		if c.cfg.PolicyEventOutbox != nil {
			if pending := c.cfg.PolicyEventOutbox.Snapshot(model.MaxPolicyEventsPerHeartbeat); len(pending) > 0 {
				sent := model.ClonePluginPolicyEventReports(pending)
				request.PolicyEvents = sent
				request.PolicyEventsAcknowledged = func() error {
					c.cfg.PolicyEventOutbox.Acknowledge(sent)
					return nil
				}
			}
		} else if pending := pluginpolicy.SnapshotPolicyEvents(model.MaxPolicyEventsPerHeartbeat); len(pending) > 0 {
			sent := model.ClonePluginPolicyEventReports(pending)
			request.PolicyEvents = sent
			request.PolicyEventsAcknowledged = func() error {
				pluginpolicy.AcknowledgePolicyEvents(sent)
				return nil
			}
		}
	}
	if request.BusinessMetrics == nil {
		reporter := c.cfg.BusinessMetricsReporter
		if reporter == nil {
			reporter = observability.DefaultBusinessMetrics()
		}
		if reporter != nil {
			snapshot := reporter.Snapshot(c.cfg.AgentID)
			request.BusinessMetrics = &snapshot
		}
	}
	snapshot, err := c.syncHeartbeat(ctx, request)
	if errors.Is(err, errHeartbeatRouteChanged) {
		return c.syncHeartbeat(ctx, request)
	}
	return snapshot, err
}

func (c *SyncClient) syncHeartbeat(ctx context.Context, request SyncRequest) (Snapshot, error) {
	var pkiState PKIHeartbeatState
	if c.cfg.PKIHeartbeatHandler != nil {
		var err error
		pkiState, err = c.cfg.PKIHeartbeatHandler.PrepareHeartbeat(ctx)
		if err != nil {
			return Snapshot{}, fmt.Errorf("prepare PKI heartbeat: %w", err)
		}
	}
	payload := struct {
		Name                      string                             `json:"name"`
		AgentID                   string                             `json:"agent_id"`
		Capabilities              []string                           `json:"capabilities"`
		CurrentRevision           int                                `json:"current_revision"`
		LastApplyRevision         int                                `json:"last_apply_revision"`
		LastApplyStatus           string                             `json:"last_apply_status"`
		LastApplyMessage          string                             `json:"last_apply_message"`
		Stats                     *map[string]any                    `json:"stats,omitempty"`
		ManagedCertificateReports []model.ManagedCertificateReport   `json:"managed_certificate_reports"`
		LastSeenIPv4              string                             `json:"last_seen_ipv4,omitempty"`
		LastSeenIPv6              string                             `json:"last_seen_ipv6,omitempty"`
		Version                   string                             `json:"version"`
		Platform                  string                             `json:"platform"`
		RuntimePackage            model.RuntimePackage               `json:"runtime_package"`
		PKISecurityAck            *model.PKISecurityAcknowledgement  `json:"pki_security_ack,omitempty"`
		PKIEnrollmentRequests     []model.PKIEnrollmentRequest       `json:"pki_enrollment_requests,omitempty"`
		ControlMigration          *model.AgentControlMigrationReport `json:"control_migration,omitempty"`
		PluginStatuses            []model.PluginRuntimeStatus        `json:"plugin_statuses,omitempty"`
		PluginLogs                []model.PluginRuntimeLogReport     `json:"plugin_logs,omitempty"`
		PolicyEvents              []model.PluginPolicyEventReport    `json:"policy_events,omitempty"`
		BusinessMetrics           *model.AgentBusinessMetricsReport  `json:"business_metrics,omitempty"`
	}{
		Name:             c.cfg.AgentName,
		AgentID:          c.cfg.AgentID,
		Capabilities:     append([]string(nil), c.cfg.Capabilities...),
		Version:          c.cfg.CurrentVersion,
		Platform:         c.cfg.Platform,
		RuntimePackage:   overlayRuntimePackage(c.cfg.RuntimePackage, request),
		PKISecurityAck:   pkiState.SecurityAcknowledgement,
		ControlMigration: pkiState.ControlMigration,
		PKIEnrollmentRequests: append(
			[]model.PKIEnrollmentRequest(nil), pkiState.EnrollmentRequests...,
		),
	}
	payload.CurrentRevision = request.CurrentRevision
	payload.LastApplyRevision = request.LastApplyRevision
	payload.LastApplyStatus = request.LastApplyStatus
	payload.LastApplyMessage = request.LastApplyMessage
	if request.StatsPresent || request.Stats != nil {
		stats := request.Stats
		payload.Stats = &stats
	}
	payload.ManagedCertificateReports = request.ManagedCertificateReports
	payload.LastSeenIPv4 = request.LastSeenIPv4
	payload.LastSeenIPv6 = request.LastSeenIPv6
	payload.PluginStatuses = append([]model.PluginRuntimeStatus(nil), request.PluginStatuses...)
	payload.PluginLogs = model.ClonePluginRuntimeLogReports(request.PluginLogs)
	payload.PolicyEvents = model.ClonePluginPolicyEventReports(request.PolicyEvents)
	payload.BusinessMetrics = model.CloneAgentBusinessMetricsReport(request.BusinessMetrics)

	var samples []model.HealthObservation
	if payload.BusinessMetrics != nil {
		samples = payload.BusinessMetrics.Health
		payload.BusinessMetrics.Health = nil
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return Snapshot{}, err
	}
	if payload.BusinessMetrics != nil {
		batch := c.healthBatch(samples, maxHeartbeatBodyBytes-len(data))
		if len(batch) > 0 {
			payload.BusinessMetrics.Health = batch
			data, err = json.Marshal(payload)
			if err != nil {
				return Snapshot{}, err
			}
		}
	}

	endpoint := c.cfg.MasterURL + "/api/agents/heartbeat"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return Snapshot{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-agent-token", c.cfg.AgentToken)

	resp, err := c.client.Do(httpReq)
	if err != nil {
		c.discardConnections()
		return Snapshot{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		c.discardResponseConnections(resp)
		return Snapshot{}, fmt.Errorf("heartbeat failed: %s", resp.Status)
	}
	tunneled := tunneledAgentResponse(resp)
	if c.supersededHeartbeat(tunneled) {
		return Snapshot{}, errHeartbeatRouteChanged
	}

	var reply struct {
		Sync json.RawMessage `json:"sync"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&reply); err != nil {
		return Snapshot{}, err
	}
	if len(reply.Sync) == 0 {
		if c.supersededHeartbeat(tunneled) {
			return Snapshot{}, errHeartbeatRouteChanged
		}
		c.setDownloadRelay(nil)
		if err := acknowledgePluginLogs(request); err != nil {
			return Snapshot{}, err
		}
		if err := acknowledgePolicyEvents(request); err != nil {
			return Snapshot{}, err
		}
		return Snapshot{}, nil
	}

	var syncFields map[string]json.RawMessage
	if err := json.Unmarshal(reply.Sync, &syncFields); err != nil {
		return Snapshot{}, err
	}
	hasPKIReply := false
	for _, key := range []string{"pki_security", "pki_security_v2", "pki_credentials", "pki_status", "control_migration", "control_migration_relay_listeners"} {
		if _, ok := syncFields[key]; ok {
			hasPKIReply = true
			break
		}
	}
	if hasPKIReply {
		if c.cfg.PKIHeartbeatHandler == nil {
			return Snapshot{}, errors.New("heartbeat returned PKI state without an execution-plane handler")
		}
		var pkiReply PKIHeartbeatReply
		if err := json.Unmarshal(reply.Sync, &pkiReply); err != nil {
			return Snapshot{}, fmt.Errorf("decode PKI heartbeat: %w", err)
		}
		pkiReply.Tunneled = tunneled
		if raw, present := syncFields["pki_security_v2"]; present {
			var modern model.PKISecuritySnapshot
			if err := json.Unmarshal(raw, &modern); err != nil {
				return Snapshot{}, fmt.Errorf("decode version-two PKI heartbeat: %w", err)
			}
			if modern.FormatVersion != pkicrypto.SnapshotV2 {
				return Snapshot{}, errors.New("version-two PKI heartbeat has an invalid snapshot format")
			}
			pkiReply.Security = &modern
		}
		if err := c.cfg.PKIHeartbeatHandler.ApplyHeartbeat(ctx, pkiReply); err != nil {
			return Snapshot{}, fmt.Errorf("apply PKI heartbeat: %w", err)
		}
		if pkiReply.Status != nil && strings.EqualFold(strings.TrimSpace(pkiReply.Status.Status), "degraded") {
			// Degraded preparation cannot prove that listeners were removed.
			// Dropping the field keeps the previous listeners instead of fencing them.
			delete(syncFields, "relay_listeners")
		}
	}
	if c.supersededHeartbeat(tunneled) {
		// The verified offer can change the route while processing this reply.
		// Fetch business state and acknowledge logs over the new route.
		return Snapshot{}, errHeartbeatRouteChanged
	}
	if payload.BusinessMetrics != nil && string(syncFields["health_ack"]) == "true" {
		c.acknowledgeHealth(payload.BusinessMetrics.Health)
	}
	snapshotPayload := reply.Sync
	sanitized := false
	for _, key := range []string{"version_package", "pki_security", "pki_security_v2", "pki_credentials", "pki_status", "control_migration", "control_migration_relay_listeners"} {
		if _, ok := syncFields[key]; ok {
			delete(syncFields, key)
			sanitized = true
		}
	}
	if sanitized {
		var err error
		snapshotPayload, err = json.Marshal(syncFields)
		if err != nil {
			return Snapshot{}, err
		}
	}

	var snapshot Snapshot
	if err := json.Unmarshal(snapshotPayload, &snapshot); err != nil {
		return Snapshot{}, err
	}
	var syncMeta struct {
		DownloadRelay      *model.RelayListener  `json:"download_relay"`
		VersionPackageURL  string                `json:"version_package"`
		VersionPackageMeta *model.VersionPackage `json:"version_package_meta"`
		VersionSHA256      string                `json:"version_sha256"`
		SnapshotDigest     string                `json:"snapshot_digest"`
	}
	if err := json.Unmarshal(reply.Sync, &syncMeta); err != nil {
		return Snapshot{}, err
	}
	// The route applies to this very heartbeat's packages and artifacts, even
	// if there is no new runtime revision or the previous one is still staging.
	c.setDownloadRelay(syncMeta.DownloadRelay)
	snapshot.VersionPackage = normalizeVersionPackage(
		syncMeta.VersionPackageMeta,
		syncMeta.VersionPackageURL,
		syncMeta.VersionSHA256,
	)
	if !request.RevisionMode {
		if err := c.preparePluginArtifacts(ctx, &snapshot, snapshot.Revision, syncMeta.SnapshotDigest); err != nil {
			return Snapshot{}, err
		}
	}
	resolveRevisionPackageURL(c.cfg.PublicMasterURL, snapshot.VersionPackage)
	// Dataset preparation belongs to the revision lease path, where a failed
	// candidate can be reported without confusing it with an applied revision.
	for i := range snapshot.Datasets {
		snapshot.Datasets[i].Artifact.LocalPath = ""
	}
	if err := acknowledgePluginLogs(request); err != nil {
		return Snapshot{}, err
	}
	if err := acknowledgePolicyEvents(request); err != nil {
		return Snapshot{}, err
	}

	if request.RevisionMode && snapshot.Revision > 0 {
		c.cancelStaleArtifactStage(int64(snapshot.Revision))
	}
	return snapshot, nil
}

func (c *SyncClient) supersededHeartbeat(tunneled bool) bool {
	return !tunneled && c.cfg.AgentTransport != nil && c.cfg.AgentTransport.selected()
}

func overlayRuntimePackage(base model.RuntimePackage, request SyncRequest) model.RuntimePackage {
	if sha := strings.TrimSpace(request.RuntimePackageSHA256); sha != "" {
		base.SHA256 = sha
	}
	base.Staging = request.PackageStaging
	return base
}

func acknowledgePluginLogs(request SyncRequest) error {
	if len(request.PluginLogs) == 0 || request.PluginLogsAcknowledged == nil {
		return nil
	}
	return request.PluginLogsAcknowledged()
}

func acknowledgePolicyEvents(request SyncRequest) error {
	if len(request.PolicyEvents) == 0 || request.PolicyEventsAcknowledged == nil {
		return nil
	}
	return request.PolicyEventsAcknowledged()
}

func (c *SyncClient) PullRevision(ctx context.Context) (model.RevisionPull, error) {
	if pull, handled, err := c.pollStagedRevisionArtifacts(ctx); handled {
		return pull, err
	}
	var envelope struct {
		Revision struct {
			HasUpdate       bool                 `json:"has_update"`
			DesiredRevision int64                `json:"desired_revision"`
			Lease           *model.RevisionLease `json:"lease,omitempty"`
			Snapshot        json.RawMessage      `json:"snapshot,omitempty"`
		} `json:"revision"`
	}
	if err := c.doRevisionRequest(ctx, "/api/agent-revisions/pull", nil, &envelope); err != nil {
		return model.RevisionPull{}, err
	}
	pull := model.RevisionPull{
		HasUpdate:       envelope.Revision.HasUpdate,
		DesiredRevision: envelope.Revision.DesiredRevision,
		Lease:           envelope.Revision.Lease,
	}
	if !pull.HasUpdate {
		return pull, nil
	}
	if pull.Lease == nil || len(envelope.Revision.Snapshot) == 0 || bytes.Equal(envelope.Revision.Snapshot, []byte("null")) {
		return model.RevisionPull{}, errors.New("revision pull returned an incomplete update")
	}
	if err := validateRevisionLeaseMetadata(*pull.Lease, pull.DesiredRevision, time.Now().UTC()); err != nil {
		return model.RevisionPull{}, err
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(envelope.Revision.Snapshot))
	if !strings.EqualFold(digest, pull.Lease.SnapshotDigest) {
		return model.RevisionPull{}, errors.New("revision snapshot digest does not match lease")
	}
	var snapshot model.Snapshot
	if err := json.Unmarshal(envelope.Revision.Snapshot, &snapshot); err != nil {
		return model.RevisionPull{}, fmt.Errorf("decode revision snapshot: %w", err)
	}
	if !snapshot.HasFullRevisionPayload() {
		return model.RevisionPull{}, errors.New("revision pull snapshot is not a full snapshot")
	}
	if snapshot.Revision != pull.Lease.Revision || snapshot.DesiredVersion != pull.Lease.DesiredVersion {
		return model.RevisionPull{}, errors.New("revision pull snapshot identity does not match lease")
	}
	if agentID := strings.TrimSpace(c.cfg.AgentID); agentID != "" && strings.TrimSpace(pull.Lease.AgentID) != agentID {
		return model.RevisionPull{}, errors.New("revision pull lease belongs to a different agent")
	}
	// Resolve only after authenticating the immutable wire payload. The updater
	// requires an absolute URL, while the verified digest must remain the digest
	// issued by the control plane for the root-relative snapshot value.
	resolveRevisionPackageURL(c.cfg.PublicMasterURL, snapshot.VersionPackage)
	return c.stageRevisionArtifacts(ctx, pull, snapshot, digest)
}

func resolveRevisionPackageURL(masterURL string, pkg *model.VersionPackage) {
	if pkg == nil {
		return
	}
	raw := strings.TrimSpace(pkg.URL)
	if !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") {
		return
	}
	base, baseErr := url.Parse(strings.TrimRight(strings.TrimSpace(masterURL), "/") + "/")
	reference, referenceErr := url.Parse(raw)
	if baseErr != nil || referenceErr != nil || base.Scheme == "" || base.Host == "" || reference.IsAbs() || reference.Host != "" {
		return
	}
	prefix := strings.TrimRight(base.Path, "/")
	if prefix != "" && reference.Path != prefix && !strings.HasPrefix(reference.Path, prefix+"/") {
		reference.RawPath = strings.TrimRight(base.EscapedPath(), "/") + reference.EscapedPath()
		reference.Path = prefix + reference.Path
	}
	pkg.URL = base.ResolveReference(reference).String()
}

func validateRevisionLeaseMetadata(lease model.RevisionLease, desiredRevision int64, now time.Time) error {
	if lease.DeadlineAt.IsZero() || !now.Before(lease.DeadlineAt) {
		return errors.New("revision lease deadline is missing or expired")
	}
	if lease.ApplyTimeoutSeconds <= 0 || lease.DrainTimeoutSeconds <= 0 {
		return errors.New("revision lease timeout metadata must be positive")
	}
	if strings.TrimSpace(lease.AgentID) == "" || lease.Revision <= 0 || lease.Revision != desiredRevision ||
		lease.RetryCycle < 0 || lease.Attempt <= 0 || strings.TrimSpace(lease.LeaseID) == "" ||
		strings.TrimSpace(lease.SnapshotDigest) == "" {
		return errors.New("revision lease identity is inconsistent")
	}
	return nil
}

func (c *SyncClient) StartRevision(ctx context.Context, input model.RevisionStart) error {
	return c.doRevisionRequest(ctx, "/api/agent-revisions/"+strconv.FormatInt(input.Revision, 10)+"/start", input, nil)
}

func (c *SyncClient) ReportRevision(ctx context.Context, input model.RevisionReport) error {
	return c.doRevisionRequest(ctx, "/api/agent-revisions/"+strconv.FormatInt(input.Revision, 10)+"/report", input, nil)
}

// RedeemPluginSecrets exchanges an authenticated, generation-fenced handle
// set for transient values. Response bodies and values are deliberately never
// copied into returned errors.
func (c *SyncClient) RedeemPluginSecrets(ctx context.Context, input model.PluginSecretRedemptionRequest) ([]model.PluginRedeemedSecret, error) {
	if c == nil || c.client == nil || ctx == nil {
		return nil, errors.New("plugin secret redemption client is unavailable")
	}
	if err := input.Validate(); err != nil {
		return nil, err
	}
	data, err := json.Marshal(input)
	if err != nil {
		return nil, errors.New("encode plugin secret redemption request")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.MasterURL+"/api/agent-plugin-secrets/redeem", bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("create plugin secret redemption request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-agent-token", c.cfg.AgentToken)
	resp, err := c.client.Do(req)
	if err != nil {
		c.discardConnections()
		return nil, errors.New("plugin secret redemption transport failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		c.discardResponseConnections(resp)
		return nil, fmt.Errorf("plugin secret redemption failed with status %d", resp.StatusCode)
	}
	var output model.PluginSecretRedemptionResponse
	decoder := json.NewDecoder(io.LimitReader(resp.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&output); err != nil {
		return nil, errors.New("decode plugin secret redemption response")
	}
	var trailing any
	if decoder.Decode(&trailing) != io.EOF {
		return nil, errors.New("decode plugin secret redemption response")
	}
	if output.Secrets == nil {
		return nil, errors.New("plugin secret redemption response is incomplete")
	}
	return output.Secrets, nil
}

func (c *SyncClient) doRevisionRequest(ctx context.Context, path string, input any, output any) error {
	var body io.Reader
	if input != nil {
		data, err := json.Marshal(input)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.MasterURL+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-agent-token", c.cfg.AgentToken)
	resp, err := c.client.Do(req)
	if err != nil {
		c.discardConnections()
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		c.discardResponseConnections(resp)
		message, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return newRevisionRequestError(path, resp.Status, resp.StatusCode, message)
	}
	if output == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(output)
}

func (c *SyncClient) discardResponseConnections(resp *http.Response) {
	if c.cfg.AgentTransport != nil && (resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden) &&
		tunneledAgentResponse(resp) {
		// An active HTTP/2 stream can keep a rejected connection eligible for
		// reuse. Retire the pool so the next request establishes current TLS.
		c.cfg.AgentTransport.RotateConnections()
		return
	}
	c.discardConnections()
}

func (c *SyncClient) discardConnections() {
	c.RefreshDownloadConnections()
	if c.cfg.AgentTransport != nil {
		c.cfg.AgentTransport.CloseIdleConnections()
	} else if c.transport != nil {
		c.transport.CloseIdleConnections()
	}
}

func normalizeVersionPackage(pkg *model.VersionPackage, rawURL, rawSHA256 string) *model.VersionPackage {
	if pkg != nil {
		copyValue := *pkg
		if copyValue.URL == "" {
			copyValue.URL = rawURL
		}
		if copyValue.SHA256 == "" {
			copyValue.SHA256 = rawSHA256
		}
		if copyValue.URL == "" && copyValue.SHA256 == "" && copyValue.Platform == "" && copyValue.Filename == "" && copyValue.Size == 0 {
			return nil
		}
		return &copyValue
	}
	if rawURL == "" && rawSHA256 == "" {
		return nil
	}
	return &model.VersionPackage{
		URL:    rawURL,
		SHA256: rawSHA256,
	}
}
