package localagent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	goagentembedded "github.com/sakullla/nginx-reverse-emby/go-agent/embedded"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/secrets"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type Store interface {
	SnapshotStore
	RuntimeStateStore
	tunnelPKICredentialTargetStore
}

type localPluginArtifactResolver interface {
	ResolveLocalPluginGenerationArtifact(context.Context, storage.PluginGeneration) (string, error)
}

type localDatasetArtifactResolver interface {
	ResolveLocalDatasetArtifact(context.Context, storage.DatasetSnapshot) (string, error)
}

type tunnelPKICredentialTargetStore interface {
	LoadRelayListenerCredentialTargets(context.Context, string) ([]storage.RelayListener, error)
}

type embeddedRuntimeRunner interface {
	Run(context.Context) error
	SyncNow(context.Context) error
	ApplyRevision(context.Context, goagentembedded.Snapshot) error
	ApplyRevisionWithDrainTimeout(context.Context, goagentembedded.Snapshot, time.Duration) error
	DiagnoseSnapshot(context.Context, goagentembedded.Snapshot, goagentembedded.DiagnosticRequest) (map[string]any, error)
}

var newEmbeddedRuntime = func(cfg goagentembedded.Config, source goagentembedded.SyncSource, sink goagentembedded.StateSink) (embeddedRuntimeRunner, error) {
	return goagentembedded.New(cfg, source, sink)
}

type Runtime struct {
	source            *SyncSource
	sink              *StateSink
	runtime           embeddedRuntimeRunner
	agentID           string
	heartbeatInterval time.Duration
	credentials       tunnelCredentialStore
	credentialTargets tunnelPKICredentialTargetStore
	pluginArtifacts   localPluginArtifactResolver
	pkiMu             sync.RWMutex
	tunnelPKI         TunnelPKIService
	pkiReconcileMu    sync.Mutex
	now               func() time.Time
}

func NewRuntime(cfg config.Config, store Store) (*Runtime, error) {
	bridge := newSyncRequestBridge()
	source := newSyncSourceWithBridge(store, cfg.LocalAgentID, bridge)
	if secretStore, ok := store.(*storage.GormStore); ok {
		keyring, keyErr := secrets.KeyringFromEnvironment()
		if keyErr == nil {
			vault, vaultErr := secrets.NewVault(secretStore, keyring)
			if vaultErr != nil {
				return nil, vaultErr
			}
			if _, migrateErr := vault.MigrateToCurrentKey(context.Background()); migrateErr != nil {
				return nil, migrateErr
			}
			pluginService := service.NewPluginService(secretStore, filepath.Join(cfg.DataDir, "plugins", "packages"))
			pluginService.SetSecretVault(vault)
			source.SetPluginSecretSource(pluginService)
		} else if !errors.Is(keyErr, secrets.ErrKeyNotConfigured) {
			return nil, keyErr
		}
	}
	sink := newStateSinkWithBridge(store, cfg.LocalAgentID, bridge)

	runtime, err := newEmbeddedRuntime(
		embeddedConfig(cfg),
		syncSourceAdapter{source: source},
		stateSinkAdapter{sink: sink},
	)
	if err != nil {
		return nil, err
	}
	var credentials tunnelCredentialStore
	if owner, ok := runtime.(interface {
		TunnelCredentialStore() *goagentembedded.CredentialStore
	}); ok {
		credentials = owner.TunnelCredentialStore()
	}

	result := &Runtime{
		source: source, sink: sink, runtime: runtime,
		agentID: cfg.LocalAgentID, heartbeatInterval: cfg.HeartbeatInterval,
		credentials: credentials, credentialTargets: store, now: time.Now,
	}
	if resolver, ok := store.(localPluginArtifactResolver); ok {
		result.pluginArtifacts = resolver
	}
	return result, nil
}

func embeddedConfig(cfg config.Config) goagentembedded.Config {
	return goagentembedded.Config{
		AgentID: cfg.LocalAgentID, AgentName: cfg.LocalAgentName, DataDir: cfg.DataDir,
		ControlTransportMode: cfg.ControlTransportMode, ControlTransportPolicy: cfg.ControlTransportPolicy,
		HeartbeatInterval: cfg.HeartbeatInterval, DDNSIPProbeInterval: cfg.LocalAgentDDNSIPProbeInterval,
		HTTP3Enabled: cfg.LocalAgentHTTP3Enabled, TrafficStatsEnabled: cfg.LocalAgentTrafficStatsEnabled,
		TrafficStatsExplicit: cfg.LocalAgentTrafficStatsExplicit, CapabilityAudit: cfg.LocalAgentPluginCapabilityAudit,
		HTTPTransport: goagentembedded.HTTPTransportConfig{
			DialTimeout: cfg.LocalAgentHTTPTransport.DialTimeout, TLSHandshakeTimeout: cfg.LocalAgentHTTPTransport.TLSHandshakeTimeout,
			ResponseHeaderTimeout: cfg.LocalAgentHTTPTransport.ResponseHeaderTimeout, IdleConnTimeout: cfg.LocalAgentHTTPTransport.IdleConnTimeout,
			KeepAlive: cfg.LocalAgentHTTPTransport.KeepAlive, MaxConnsPerHost: cfg.LocalAgentHTTPTransport.MaxConnsPerHost,
			DisableHTTP2: cfg.LocalAgentHTTPTransport.DisableHTTP2,
		},
		HTTPResilience: goagentembedded.HTTPResilienceConfig{
			ResumeEnabled: cfg.LocalAgentHTTPResilience.ResumeEnabled, ResumeMaxAttempts: cfg.LocalAgentHTTPResilience.ResumeMaxAttempts,
			SameBackendRetryAttempts: cfg.LocalAgentHTTPResilience.SameBackendRetryAttempts,
		},
		BackendFailures:         goagentembedded.BackendFailureConfig{BackoffBase: cfg.LocalAgentBackendFailures.BackoffBase, BackoffLimit: cfg.LocalAgentBackendFailures.BackoffLimit},
		BackendFailuresExplicit: cfg.LocalAgentBackendFailuresExplicit,
		RelayTimeouts: goagentembedded.RelayTimeoutConfig{
			DialTimeout: cfg.LocalAgentRelayTimeouts.DialTimeout, HandshakeTimeout: cfg.LocalAgentRelayTimeouts.HandshakeTimeout,
			FrameTimeout: cfg.LocalAgentRelayTimeouts.FrameTimeout, IdleTimeout: cfg.LocalAgentRelayTimeouts.IdleTimeout,
		},
	}
}

func (r *Runtime) Start(ctx context.Context) error {
	if !r.tunnelPKIConfigured() {
		return r.runtime.Run(ctx)
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go r.runTunnelPKIReconciler(runCtx)
	return r.runtime.Run(runCtx)
}

func (r *Runtime) SyncNow(ctx context.Context) error {
	return r.runtime.SyncNow(ctx)
}

func (r *Runtime) CapabilityAuditStatus() goagentembedded.CapabilityAuditStatus {
	if r == nil || r.runtime == nil {
		return goagentembedded.CapabilityAuditStatus{}
	}
	owner, ok := r.runtime.(interface {
		CapabilityAuditStatus() goagentembedded.CapabilityAuditStatus
	})
	if !ok {
		return goagentembedded.CapabilityAuditStatus{}
	}
	return owner.CapabilityAuditStatus()
}

func (r *Runtime) GenerationDrainSnapshot() goagentembedded.GenerationDrainSnapshot {
	if r == nil || r.runtime == nil {
		return goagentembedded.GenerationDrainSnapshot{}
	}
	reader, ok := r.runtime.(interface {
		GenerationDrainSnapshot() goagentembedded.GenerationDrainSnapshot
	})
	if !ok {
		return goagentembedded.GenerationDrainSnapshot{}
	}
	return reader.GenerationDrainSnapshot()
}

func (r *Runtime) ApplyRevision(ctx context.Context, snapshot Snapshot) error {
	return r.ApplyRevisionWithDrainTimeout(ctx, snapshot, 0)
}

func (r *Runtime) ApplyRevisionWithDrainTimeout(ctx context.Context, snapshot Snapshot, drainTimeout time.Duration) error {
	if r == nil || r.runtime == nil {
		return errors.New("embedded runtime is not initialized")
	}
	if snapshotRequiresTunnelPKI(snapshot) && r.tunnelPKIConfigured() {
		if err := r.ReconcileTunnelPKI(ctx); err != nil {
			return fmt.Errorf("reconcile embedded tunnel PKI before revision apply: %w", err)
		}
	}
	materialized, err := r.materializeLocalPluginGenerations(ctx, snapshot)
	if err != nil {
		return err
	}
	if lease, ok := ctx.Value(localRuntimeLeaseContextKey{}).(service.RemoteRevisionLease); ok {
		ctx = goagentembedded.WithRuntimeGenerationBinder(ctx, func(bindCtx context.Context, binding goagentembedded.RuntimeGenerationBinding) error {
			if lease.AgentID != r.agentID || lease.Revision != binding.Revision || r.source == nil {
				return errors.New("embedded runtime identity does not match the approved lease")
			}
			binder, ok := r.source.pluginSecrets.(interface {
				BindLocalPluginRuntimeGeneration(context.Context, string, service.RemoteRevisionStart) error
			})
			if !ok {
				return errors.New("embedded runtime generation binding is unavailable")
			}
			return binder.BindLocalPluginRuntimeGeneration(bindCtx, r.agentID, service.RemoteRevisionStart{
				AgentID: r.agentID, Revision: lease.Revision, RetryCycle: lease.RetryCycle, Attempt: lease.Attempt, LeaseID: lease.LeaseID,
				GenerationID: embeddedGenerationID(lease), RuntimeGenerationID: binding.GenerationID, RuntimeSnapshotHash: binding.SnapshotHash,
			})
		})
	}
	return r.runtime.ApplyRevisionWithDrainTimeout(ctx, toEmbeddedSnapshot(materialized), drainTimeout)
}

func (r *Runtime) RevokePluginGeneration(ctx context.Context, request goagentembedded.PluginGenerationRevokeRequest) error {
	if r == nil || r.runtime == nil || request.Validate() != nil {
		return errors.New("embedded plugin generation revocation is invalid")
	}
	runner, ok := r.runtime.(interface {
		RevokePluginGeneration(context.Context, goagentembedded.PluginGenerationRevokeRequest) error
	})
	if !ok {
		return errors.New("embedded plugin generation revocation is unavailable")
	}
	return runner.RevokePluginGeneration(ctx, request)
}

func (r *Runtime) materializeLocalPluginGenerations(ctx context.Context, snapshot Snapshot) (Snapshot, error) {
	var resolver localDatasetArtifactResolver
	if r.source != nil {
		resolver, _ = r.source.store.(localDatasetArtifactResolver)
	}
	var err error
	snapshot, err = materializeLocalDatasets(ctx, resolver, snapshot)
	if err != nil {
		return Snapshot{}, err
	}
	if len(snapshot.PluginGenerations) == 0 {
		return snapshot, nil
	}
	if r.pluginArtifacts == nil {
		return Snapshot{}, errors.New("embedded plugin artifact resolver is unavailable")
	}
	snapshot.PluginGenerations = append([]storage.PluginGeneration(nil), snapshot.PluginGenerations...)
	for index := range snapshot.PluginGenerations {
		artifactPath, err := r.pluginArtifacts.ResolveLocalPluginGenerationArtifact(ctx, snapshot.PluginGenerations[index])
		if err != nil {
			return Snapshot{}, fmt.Errorf("materialize embedded plugin generation %q: %w", snapshot.PluginGenerations[index].InstanceID, err)
		}
		snapshot.PluginGenerations[index].Artifact.LocalPath = artifactPath
	}
	return snapshot, nil
}

func snapshotRequiresTunnelPKI(snapshot Snapshot) bool {
	for _, listener := range snapshot.RelayListeners {
		if listener.Enabled && strings.EqualFold(strings.TrimSpace(listener.TLSMode), "pki_mtls") {
			return true
		}
	}
	return false
}

func (r *Runtime) SyncSource() *SyncSource {
	return r.source
}

func (r *Runtime) StateSink() *StateSink {
	return r.sink
}

func (r *Runtime) Call(ctx context.Context, pluginID, name string, payload json.RawMessage) (json.RawMessage, error) {
	if r == nil || r.runtime == nil {
		return nil, errors.New("plugin execution instance is unavailable")
	}
	caller, ok := r.runtime.(interface {
		Call(context.Context, string, string, json.RawMessage) (json.RawMessage, error)
	})
	if !ok {
		return nil, errors.New("plugin execution instance is unavailable")
	}
	return caller.Call(ctx, pluginID, name, payload)
}

func (r *Runtime) DiagnoseSnapshot(ctx context.Context, snapshot Snapshot, envelope service.TaskEnvelope) (map[string]any, error) {
	if r == nil || r.runtime == nil {
		return nil, errors.New("embedded runtime is not initialized")
	}
	ruleID, err := taskRuleID(envelope.Payload)
	if err != nil {
		return nil, err
	}
	materialized, err := r.materializeLocalPluginGenerations(ctx, snapshot)
	if err != nil {
		return nil, err
	}
	return r.runtime.DiagnoseSnapshot(ctx, toEmbeddedSnapshot(materialized), goagentembedded.DiagnosticRequest{
		TaskType: envelope.Type,
		RuleID:   ruleID,
	})
}

type syncSourceAdapter struct {
	source *SyncSource
}

func (a syncSourceAdapter) Sync(ctx context.Context, request goagentembedded.SyncRequest) (goagentembedded.Snapshot, error) {
	snapshot, err := a.source.Sync(ctx, fromEmbeddedSyncRequest(request))
	if err != nil {
		return goagentembedded.Snapshot{}, err
	}
	// This heartbeat snapshot is not an approved candidate. The embedded bridge
	// selects its explicit approved snapshot after telemetry synchronization.
	// Materialization belongs to ApplyRevision/DiagnoseSnapshot, so an unrelated
	// broken desired index cannot prevent applying a retained valid revision.
	if len(request.PluginLogs) > 0 && request.PluginLogsAcknowledged != nil {
		if err := request.PluginLogsAcknowledged(); err != nil {
			return goagentembedded.Snapshot{}, err
		}
	}
	if len(request.PolicyEvents) > 0 && request.PolicyEventsAcknowledged != nil {
		if err := request.PolicyEventsAcknowledged(); err != nil {
			return goagentembedded.Snapshot{}, err
		}
	}
	return toEmbeddedSnapshot(snapshot), nil
}

func (a syncSourceAdapter) RedeemPluginSecrets(ctx context.Context, request goagentembedded.PluginSecretRedemptionRequest) ([]goagentembedded.PluginRedeemedSecret, error) {
	if a.source == nil || a.source.pluginSecrets == nil {
		return nil, errors.New("embedded plugin secret redemption is unavailable")
	}
	handles := make([]storage.PluginGenerationSecretHandle, len(request.Handles))
	for index, handle := range request.Handles {
		handles[index] = storage.PluginGenerationSecretHandle{ID: handle.ID, Version: handle.Version, Digest: handle.Digest, Purpose: handle.Purpose}
	}
	response, err := a.source.pluginSecrets.RedeemAgentPluginSecrets(ctx, a.source.agentID, service.PluginSecretRedemptionRequest{Revision: request.Revision, GenerationID: request.GenerationID, InstanceID: request.InstanceID, PluginID: request.PluginID, OperationID: request.OperationID, PackageDigest: request.PackageDigest, ArtifactDigest: request.ArtifactDigest, Handles: handles})
	if err != nil {
		return nil, err
	}
	result := make([]goagentembedded.PluginRedeemedSecret, len(response.Secrets))
	for index, secret := range response.Secrets {
		result[index] = goagentembedded.PluginRedeemedSecret{ID: secret.ID, Version: secret.Version, Digest: secret.Digest, Purpose: secret.Purpose, Value: secret.Value}
	}
	return result, nil
}

func (a syncSourceAdapter) RedeemScopedPluginSecret(ctx context.Context, request goagentembedded.PluginSecretRedemptionRequest) (json.RawMessage, error) {
	if a.source == nil || a.source.pluginSecrets == nil || request.Validate() != nil || len(request.Scoped) == 0 || len(request.Handles) != 0 {
		return nil, errors.New("embedded scoped secret redemption is unavailable")
	}
	response, err := a.source.pluginSecrets.RedeemAgentPluginSecrets(ctx, a.source.agentID, service.PluginSecretRedemptionRequest{
		Revision: request.Revision, GenerationID: request.GenerationID, RuntimeGenerationID: request.RuntimeGenerationID, InstanceID: request.InstanceID,
		PluginID: request.PluginID, OperationID: request.OperationID, PackageDigest: request.PackageDigest, ArtifactDigest: request.ArtifactDigest, Scoped: request.Scoped,
	})
	if err != nil || len(response.Scoped) == 0 || len(response.Secrets) != 0 {
		return nil, errors.New("embedded scoped secret redemption failed")
	}
	return response.Scoped, nil
}

type stateSinkAdapter struct {
	sink *StateSink
}

func (a stateSinkAdapter) Save(ctx context.Context, state goagentembedded.RuntimeState) error {
	return a.sink.Save(ctx, fromEmbeddedRuntimeState(state))
}

func toEmbeddedSnapshot(snapshot Snapshot) goagentembedded.Snapshot {
	embedded := goagentembedded.Snapshot{
		Datasets:           toEmbeddedDatasets(snapshot.Datasets),
		DesiredVersion:     snapshot.DesiredVersion,
		Revision:           snapshot.Revision,
		PluginGenerations:  toEmbeddedPluginGenerations(snapshot.PluginGenerations),
		PluginDependencies: toEmbeddedPluginDependencies(snapshot.PluginDependencies),
		PluginPolicies:     toEmbeddedPluginPolicies(snapshot.PluginPolicies),
		AgentConfig: goagentembedded.AgentConfig{
			OutboundProxyURL:     snapshot.AgentConfig.OutboundProxyURL,
			TrafficStatsInterval: snapshot.AgentConfig.TrafficStatsInterval,
			TrafficStatsEnabled:  snapshot.AgentConfig.TrafficStatsEnabled,
			TrafficBlocked:       snapshot.AgentConfig.TrafficBlocked,
			TrafficBlockReason:   snapshot.AgentConfig.TrafficBlockReason,
		},
	}
	if snapshot.VersionPackage != nil {
		embedded.VersionPackage = &goagentembedded.VersionPackage{
			URL:      snapshot.VersionPackage.URL,
			SHA256:   snapshot.VersionPackage.SHA256,
			Platform: snapshot.VersionPackage.Platform,
			Filename: snapshot.VersionPackage.Filename,
			Size:     snapshot.VersionPackage.Size,
		}
	}
	if snapshot.DDNSConfig != nil {
		embedded.DDNSConfig = &goagentembedded.DDNSExtractConfig{
			Enabled: snapshot.DDNSConfig.Enabled,
			Domain:  snapshot.DDNSConfig.Domain,
			IPv4: goagentembedded.DDNSFamily{
				Enabled: snapshot.DDNSConfig.IPv4.Enabled, Source: snapshot.DDNSConfig.IPv4.Source,
				Interface: snapshot.DDNSConfig.IPv4.Interface,
			},
			IPv6: goagentembedded.DDNSFamily{
				Enabled: snapshot.DDNSConfig.IPv6.Enabled, Source: snapshot.DDNSConfig.IPv6.Source,
				Interface: snapshot.DDNSConfig.IPv6.Interface,
			},
		}
	}
	// Snapshot rules are already runtime-filtered by storage. Their backend
	// types intentionally omit Enabled, so every included rule must remain
	// enabled when it crosses into the embedded agent model.
	embedded.Rules = make([]goagentembedded.HTTPRule, 0, len(snapshot.Rules))
	for _, rule := range snapshot.Rules {
		embedded.Rules = append(embedded.Rules, goagentembedded.HTTPRule{
			HealthCheck:          rule.HealthCheck,
			ID:                   rule.ID,
			AgentID:              rule.AgentID,
			Enabled:              true,
			FrontendURL:          rule.FrontendURL,
			Backends:             toEmbeddedHTTPBackends(rule.Backends),
			LoadBalancing:        goagentembedded.LoadBalancing{Strategy: rule.LoadBalancing.Strategy},
			ProxyRedirect:        rule.ProxyRedirect,
			RillightAcceleration: rule.RillightAcceleration,
			PassProxyHeaders:     rule.PassProxyHeaders,
			UserAgent:            rule.UserAgent,
			CustomHeaders:        toEmbeddedHTTPHeaders(rule.CustomHeaders),
			EgressProfileID:      copyOptionalInt(rule.EgressProfileID),
			TrustedProxyRanges:   append([]string(nil), rule.TrustedProxyRanges...),
			PolicyRef:            toEmbeddedPolicyRef(rule.PolicyRef),
			RedirectHTTPToHTTPS:  rule.RedirectHTTPToHTTPS,
			RedirectHTTPStatus:   rule.RedirectHTTPStatus,
			HTTP3Enabled:         copyOptionalBool(rule.HTTP3Enabled),
			BasicAuth:            toEmbeddedHTTPBasicAuth(rule.BasicAuth),
			ResponseHeaders:      toEmbeddedHTTPResponseHeaders(rule.ResponseHeaders),
			SecurityHeaders:      toEmbeddedHTTPSecurityHeaders(rule.SecurityHeaders),
			CORS:                 toEmbeddedHTTPCORSConfig(rule.CORS),
			UpstreamTLS:          toEmbeddedHTTPUpstreamTLS(rule.UpstreamTLS),
			Timeouts:             toEmbeddedHTTPTimeouts(rule.Timeouts),
			AccessLogEnabled:     copyOptionalBool(rule.AccessLogEnabled),
			RelayLayers:          cloneRelayLayers(rule.RelayLayers),
			RelayObfs:            rule.RelayObfs,
			Revision:             rule.Revision,
		})
	}
	embedded.L4Rules = make([]goagentembedded.L4Rule, 0, len(snapshot.L4Rules))
	for _, rule := range snapshot.L4Rules {
		embedded.L4Rules = append(embedded.L4Rules, goagentembedded.L4Rule{
			HealthCheck:     rule.HealthCheck,
			ID:              rule.ID,
			AgentID:         rule.AgentID,
			Enabled:         true,
			Name:            rule.Name,
			Protocol:        rule.Protocol,
			ListenHost:      rule.ListenHost,
			ListenPort:      rule.ListenPort,
			ListenPortEnd:   rule.ListenPortEnd,
			BackendPortMode: rule.BackendPortMode,
			Backends:        toEmbeddedL4Backends(rule.Backends),
			LoadBalancing:   goagentembedded.LoadBalancing{Strategy: rule.LoadBalancing.Strategy},
			Tuning:          toEmbeddedL4Tuning(rule.Tuning),
			RelayLayers:     cloneRelayLayers(rule.RelayLayers),
			RelayObfs:       rule.RelayObfs,
			ListenMode:      rule.ListenMode,
			SNIHosts:        append([]string(nil), rule.SNIHosts...),
			SNIDefault:      rule.SNIDefault,
			EgressProfileID: copyOptionalInt(rule.EgressProfileID),
			ProxyEntryAuth: goagentembedded.L4ProxyEntryAuth{
				Enabled:  rule.ProxyEntryAuth.Enabled,
				Username: rule.ProxyEntryAuth.Username,
				Password: rule.ProxyEntryAuth.Password,
			},
			PolicyRef:        toEmbeddedPolicyRef(rule.PolicyRef),
			AccessLogEnabled: copyOptionalBool(rule.AccessLogEnabled),
			Revision:         rule.Revision,
		})
	}
	embedded.RelayListeners = make([]goagentembedded.RelayListener, 0, len(snapshot.RelayListeners))
	for _, listener := range snapshot.RelayListeners {
		embedded.RelayListeners = append(embedded.RelayListeners, goagentembedded.RelayListener{
			ID:                      listener.ID,
			AgentID:                 listener.AgentID,
			AgentName:               listener.AgentName,
			Name:                    listener.Name,
			ListenHost:              listener.ListenHost,
			BindHosts:               append([]string(nil), listener.BindHosts...),
			ListenPort:              listener.ListenPort,
			PublicHost:              listener.PublicHost,
			PublicPort:              listener.PublicPort,
			Enabled:                 listener.Enabled,
			CertificateID:           copyOptionalInt(listener.CertificateID),
			TLSMode:                 listener.TLSMode,
			TransportMode:           listener.TransportMode,
			AllowTransportFallback:  listener.AllowTransportFallback,
			RelayAcceleration:       listener.RelayAcceleration,
			ObfsMode:                listener.ObfsMode,
			PinSet:                  toEmbeddedRelayPins(listener.PinSet),
			TrustedCACertificateIDs: append([]int(nil), listener.TrustedCACertificateIDs...),
			AllowSelfSigned:         listener.AllowSelfSigned,
			PKIIdentityID:           listener.PKIIdentityID,
			PKIIdentityState:        listener.PKIIdentityState,
			PKICertificateID:        listener.PKICertificateID,
			Tags:                    append([]string(nil), listener.Tags...),
			Revision:                listener.Revision,
		})
	}
	copyEmbeddedEgressProfiles(&embedded, snapshot.EgressProfiles)
	embedded.Certificates = make([]goagentembedded.ManagedCertificateBundle, 0, len(snapshot.Certificates))
	for _, bundle := range snapshot.Certificates {
		embedded.Certificates = append(embedded.Certificates, goagentembedded.ManagedCertificateBundle{
			ID:            bundle.ID,
			Domain:        bundle.Domain,
			Revision:      bundle.Revision,
			CertPEM:       bundle.CertPEM,
			KeyPEM:        bundle.KeyPEM,
			ListenerBound: bundle.ListenerBound,
		})
	}
	embedded.CertificatePolicies = make([]goagentembedded.ManagedCertificatePolicy, 0, len(snapshot.CertificatePolicies))
	for _, policy := range snapshot.CertificatePolicies {
		embedded.CertificatePolicies = append(embedded.CertificatePolicies, goagentembedded.ManagedCertificatePolicy{
			ID:          policy.ID,
			Domain:      policy.Domain,
			Enabled:     policy.Enabled,
			Scope:       policy.Scope,
			IssuerMode:  policy.IssuerMode,
			Status:      policy.Status,
			LastIssueAt: policy.LastIssueAt,
			LastError:   policy.LastError,
			ACMEInfo: goagentembedded.ManagedCertificateACMEInfo{
				MainDomain: policy.ACMEInfo.MainDomain,
				KeyLength:  policy.ACMEInfo.KeyLength,
				SANDomains: policy.ACMEInfo.SANDomains,
				Profile:    policy.ACMEInfo.Profile,
				CA:         policy.ACMEInfo.CA,
				Created:    policy.ACMEInfo.Created,
				Renew:      policy.ACMEInfo.Renew,
			},
			Tags:            append([]string(nil), policy.Tags...),
			Revision:        policy.Revision,
			Usage:           policy.Usage,
			CertificateType: policy.CertificateType,
			SelfSigned:      policy.SelfSigned,
		})
	}
	return embedded
}

func toEmbeddedDatasets(values []storage.DatasetSnapshot) []goagentembedded.DatasetSnapshot {
	if values == nil {
		return nil
	}
	result := make([]goagentembedded.DatasetSnapshot, len(values))
	for i, value := range values {
		result[i] = goagentembedded.DatasetSnapshot{Version: value.Version, Artifact: goagentembedded.DatasetArtifact{ID: value.Artifact.ID, Kind: value.Artifact.Kind, SHA256: value.Artifact.SHA256, SizeBytes: value.Artifact.SizeBytes, LocalPath: value.Artifact.LocalPath}}
		encoded, _ := json.Marshal(value.Bindings)
		_ = json.Unmarshal(encoded, &result[i].Bindings)
	}
	return result
}

func materializeLocalDatasets(ctx context.Context, resolver localDatasetArtifactResolver, snapshot Snapshot) (Snapshot, error) {
	if len(snapshot.Datasets) == 0 {
		return snapshot, nil
	}
	if resolver == nil {
		return Snapshot{}, errors.New("embedded dataset artifact resolver is unavailable")
	}
	snapshot.Datasets = append([]storage.DatasetSnapshot(nil), snapshot.Datasets...)
	for i, entry := range snapshot.Datasets {
		path, err := resolver.ResolveLocalDatasetArtifact(ctx, entry)
		if err != nil {
			return Snapshot{}, fmt.Errorf("materialize embedded dataset: %w", err)
		}
		snapshot.Datasets[i].Artifact.LocalPath = path
	}
	return snapshot, nil
}

func toEmbeddedPolicyRef(ref *storage.PolicyRef) *goagentembedded.PolicyRef {
	if ref == nil {
		return nil
	}
	result := &goagentembedded.PolicyRef{
		ID:             ref.ID,
		Overlay:        append(json.RawMessage(nil), ref.Overlay...),
		OverlayFormat:  ref.OverlayFormat,
		LegacyPolicyID: ref.LegacyPolicyID,
	}
	if encoded, err := json.Marshal(ref.StageModes); err == nil {
		_ = json.Unmarshal(encoded, &result.StageModes)
	}
	return result
}

func toEmbeddedL4Tuning(tuning storage.L4Tuning) goagentembedded.L4Tuning {
	result := goagentembedded.L4Tuning{
		ProxyProtocol: goagentembedded.L4ProxyProtocolTuning{
			Decode:       tuning.ProxyProtocol.Decode,
			Send:         tuning.ProxyProtocol.Send,
			TrustedPeers: append([]string(nil), tuning.ProxyProtocol.TrustedPeers...),
		},
	}
	if tuning.IPACL != nil || tuning.Limits != nil {
		if encoded, err := json.Marshal(tuning); err == nil {
			_ = json.Unmarshal(encoded, &result)
		}
	}
	return result
}

func copyOptionalBool(v *bool) *bool {
	if v == nil {
		return nil
	}
	c := *v
	return &c
}

func toEmbeddedHTTPBasicAuth(auth *storage.HTTPBasicAuth) *goagentembedded.HTTPBasicAuth {
	if auth == nil {
		return nil
	}
	out := &goagentembedded.HTTPBasicAuth{
		Enabled: auth.Enabled,
		Realm:   auth.Realm,
	}
	if len(auth.Users) > 0 {
		out.Users = make([]goagentembedded.HTTPBasicAuthUser, len(auth.Users))
		for i, u := range auth.Users {
			out.Users[i] = goagentembedded.HTTPBasicAuthUser{
				Username:     u.Username,
				PasswordHash: u.PasswordHash,
			}
		}
	}
	return out
}

func toEmbeddedHTTPResponseHeaders(headers []storage.HTTPResponseHeader) []goagentembedded.HTTPResponseHeader {
	if len(headers) == 0 {
		return nil
	}
	out := make([]goagentembedded.HTTPResponseHeader, len(headers))
	for i, h := range headers {
		out[i] = goagentembedded.HTTPResponseHeader{
			Name:      h.Name,
			Value:     h.Value,
			Operation: h.Operation,
		}
	}
	return out
}

func toEmbeddedHTTPSecurityHeaders(sec *storage.HTTPSecurityHeaders) *goagentembedded.HTTPSecurityHeaders {
	if sec == nil {
		return nil
	}
	return &goagentembedded.HTTPSecurityHeaders{
		HSTS:                  sec.HSTS,
		HSTSMaxAge:            sec.HSTSMaxAge,
		HSTSIncludeSubDomains: sec.HSTSIncludeSubDomains,
		HSTSPreload:           sec.HSTSPreload,
		XFrameOptions:         sec.XFrameOptions,
		ReferrerPolicy:        sec.ReferrerPolicy,
	}
}

func toEmbeddedHTTPCORSConfig(cors *storage.HTTPCORSConfig) *goagentembedded.HTTPCORSConfig {
	if cors == nil {
		return nil
	}
	return &goagentembedded.HTTPCORSConfig{
		Enabled:          cors.Enabled,
		AllowOrigins:     append([]string(nil), cors.AllowOrigins...),
		AllowMethods:     append([]string(nil), cors.AllowMethods...),
		AllowHeaders:     append([]string(nil), cors.AllowHeaders...),
		ExposeHeaders:    append([]string(nil), cors.ExposeHeaders...),
		AllowCredentials: cors.AllowCredentials,
		MaxAge:           cors.MaxAge,
	}
}

func toEmbeddedHTTPUpstreamTLS(tlsCfg *storage.HTTPUpstreamTLS) *goagentembedded.HTTPUpstreamTLS {
	if tlsCfg == nil {
		return nil
	}
	return &goagentembedded.HTTPUpstreamTLS{
		InsecureSkipVerify: tlsCfg.InsecureSkipVerify,
		ServerName:         tlsCfg.ServerName,
	}
}

func toEmbeddedHTTPTimeouts(timeouts *storage.HTTPTimeouts) *goagentembedded.HTTPTimeouts {
	if timeouts == nil {
		return nil
	}
	return &goagentembedded.HTTPTimeouts{
		DialMs:           timeouts.DialMs,
		TLSHandshakeMs:   timeouts.TLSHandshakeMs,
		ResponseHeaderMs: timeouts.ResponseHeaderMs,
	}
}

func toEmbeddedPluginPolicies(policies []storage.PluginPolicy) []goagentembedded.PluginPolicy {
	if policies == nil {
		return nil
	}
	data, err := json.Marshal(policies)
	if err != nil {
		return nil
	}
	var embedded []goagentembedded.PluginPolicy
	if err := json.Unmarshal(data, &embedded); err != nil {
		return nil
	}
	return embedded
}

func toEmbeddedPluginGenerations(generations []storage.PluginGeneration) []goagentembedded.PluginGeneration {
	if generations == nil {
		return nil
	}
	data, err := json.Marshal(generations)
	if err != nil {
		return nil
	}
	var embedded []goagentembedded.PluginGeneration
	if err := json.Unmarshal(data, &embedded); err != nil {
		return nil
	}
	return embedded
}

func toEmbeddedPluginDependencies(dependencies []storage.PluginDependencyEdge) []goagentembedded.PluginDependencyEdge {
	if dependencies == nil {
		return nil
	}
	data, err := json.Marshal(dependencies)
	if err != nil {
		return nil
	}
	var embedded []goagentembedded.PluginDependencyEdge
	if err := json.Unmarshal(data, &embedded); err != nil {
		return nil
	}
	return embedded
}

func copyEmbeddedEgressProfiles(embedded *goagentembedded.Snapshot, profiles []storage.EgressProfile) {
	data, err := json.Marshal(profiles)
	if err != nil {
		return
	}
	_ = json.Unmarshal(data, &embedded.EgressProfiles)
}

func fromEmbeddedRuntimeState(state goagentembedded.RuntimeState) RuntimeState {
	copyValue := RuntimeState{
		NodeID:          state.NodeID,
		CurrentRevision: state.CurrentRevision,
		Status:          state.Status,
	}
	if data, err := json.Marshal(state.PluginStatuses); err == nil {
		_ = json.Unmarshal(data, &copyValue.PluginStatuses)
	}
	if state.Metadata == nil {
		return copyValue
	}

	copyValue.Metadata = make(map[string]string, len(state.Metadata))
	for key, value := range state.Metadata {
		copyValue.Metadata[key] = value
	}
	return copyValue
}

func fromEmbeddedSyncRequest(request goagentembedded.SyncRequest) SyncRequest {
	statsPresent := request.StatsPresent || len(request.Stats) > 0
	copyValue := SyncRequest{
		CurrentRevision:   request.CurrentRevision,
		LastApplyRevision: request.LastApplyRevision,
		LastApplyStatus:   request.LastApplyStatus,
		LastApplyMessage:  request.LastApplyMessage,
		LastSeenIPv4:      request.LastSeenIPv4,
		LastSeenIPv6:      request.LastSeenIPv6,
		StatsPresent:      statsPresent,
	}
	if data, err := json.Marshal(request.PluginStatuses); err == nil {
		_ = json.Unmarshal(data, &copyValue.PluginStatuses)
	}
	if data, err := json.Marshal(request.PluginLogs); err == nil {
		_ = json.Unmarshal(data, &copyValue.PluginLogs)
	}
	if len(request.PolicyEvents) > 0 {
		if data, err := json.Marshal(request.PolicyEvents); err == nil {
			_ = json.Unmarshal(data, &copyValue.PolicyEvents)
		}
	}
	if statsPresent {
		if data, err := json.Marshal(request.Stats); err == nil {
			var stats map[string]any
			if json.Unmarshal(data, &stats) == nil {
				copyValue.Stats = stats
			}
		}
	}
	if len(request.ManagedCertificateReports) == 0 {
		return copyValue
	}

	copyValue.ManagedCertificateReports = make([]storage.ManagedCertificateReport, 0, len(request.ManagedCertificateReports))
	for _, report := range request.ManagedCertificateReports {
		copyValue.ManagedCertificateReports = append(copyValue.ManagedCertificateReports, storage.ManagedCertificateReport{
			ID:              report.ID,
			Domain:          report.Domain,
			Status:          report.Status,
			LastIssueAt:     report.LastIssueAt,
			LastError:       report.LastError,
			MaterialHash:    report.MaterialHash,
			NotAfter:        report.NotAfter,
			NextRetryAtUnix: report.NextRetryAtUnix,
			RetryCount:      report.RetryCount,
			BackoffClass:    report.BackoffClass,
			ACMEInfo: storage.ManagedCertificateACMEInfo{
				MainDomain: report.ACMEInfo.MainDomain,
				KeyLength:  report.ACMEInfo.KeyLength,
				SANDomains: report.ACMEInfo.SANDomains,
				Profile:    report.ACMEInfo.Profile,
				CA:         report.ACMEInfo.CA,
				Created:    report.ACMEInfo.Created,
				Renew:      report.ACMEInfo.Renew,
			},
			UpdatedAt: report.UpdatedAt,
		})
	}
	return copyValue
}

func cloneRelayLayers(layers [][]int) [][]int {
	if layers == nil {
		return nil
	}
	cloned := make([][]int, len(layers))
	for i, layer := range layers {
		cloned[i] = append([]int(nil), layer...)
	}
	return cloned
}

func toEmbeddedHTTPBackends(backends []storage.HTTPBackend) []goagentembedded.HTTPBackend {
	if len(backends) == 0 {
		return nil
	}
	embedded := make([]goagentembedded.HTTPBackend, 0, len(backends))
	for _, backend := range backends {
		copyValue := goagentembedded.HTTPBackend{Kind: backend.Kind, URL: backend.URL}
		if backend.PluginProvider != nil {
			provider := *backend.PluginProvider
			copyValue.PluginProvider = &provider
		}
		embedded = append(embedded, copyValue)
	}
	return embedded
}

func toEmbeddedHTTPHeaders(headers []storage.HTTPHeader) []goagentembedded.HTTPHeader {
	if len(headers) == 0 {
		return nil
	}
	embedded := make([]goagentembedded.HTTPHeader, 0, len(headers))
	for _, header := range headers {
		embedded = append(embedded, goagentembedded.HTTPHeader{Name: header.Name, Value: header.Value})
	}
	return embedded
}

func toEmbeddedL4Backends(backends []storage.L4Backend) []goagentembedded.L4Backend {
	if len(backends) == 0 {
		return nil
	}
	embedded := make([]goagentembedded.L4Backend, 0, len(backends))
	for _, backend := range backends {
		embedded = append(embedded, goagentembedded.L4Backend{Host: backend.Host, Port: backend.Port})
	}
	return embedded
}

func toEmbeddedRelayPins(pins []storage.RelayPin) []goagentembedded.RelayPin {
	if len(pins) == 0 {
		return nil
	}
	embedded := make([]goagentembedded.RelayPin, 0, len(pins))
	for _, pin := range pins {
		embedded = append(embedded, goagentembedded.RelayPin{Type: pin.Type, Value: pin.Value})
	}
	return embedded
}

func copyOptionalInt(value *int) *int {
	if value == nil {
		return nil
	}
	copyValue := *value
	return &copyValue
}

func (r *Runtime) ControlMigrationReadiness(ctx context.Context, listeners []storage.RelayListener) (service.AgentControlMigrationReport, error) {
	runtime, ok := r.runtime.(interface {
		ControlMigrationReadiness(context.Context, ...goagentembedded.RelayListener) (goagentembedded.AgentControlMigrationReport, error)
	})
	if !ok {
		return service.AgentControlMigrationReport{}, errors.New("embedded transport readiness is unavailable")
	}
	report, err := runtime.ControlMigrationReadiness(ctx, toEmbeddedSnapshot(storage.Snapshot{RelayListeners: listeners}).RelayListeners...)
	return report, err
}

func (r *Runtime) ActivateStrictControlMigration(ctx context.Context) error {
	runtime, ok := r.runtime.(interface {
		ActivateStrictControlMigration(context.Context) error
	})
	if !ok {
		return errors.New("embedded strict transport activation is unavailable")
	}
	return runtime.ActivateStrictControlMigration(ctx)
}

func (r *Runtime) HandleLogTask(ctx context.Context, taskType string, payload map[string]any) (map[string]any, error) {
	if r != nil && r.runtime != nil {
		if handler, ok := r.runtime.(interface {
			HandleLogTask(context.Context, string, map[string]any) (map[string]any, error)
		}); ok {
			return handler.HandleLogTask(ctx, taskType, payload)
		}
	}
	var fallback *goagentembedded.Runtime
	return fallback.HandleLogTask(ctx, taskType, payload)
}

func (r *Runtime) HandlePolicyStateTask(ctx context.Context, taskType string, payload map[string]any) (map[string]any, error) {
	if r != nil && r.runtime != nil {
		if handler, ok := r.runtime.(interface {
			HandlePolicyStateTask(context.Context, string, map[string]any) (map[string]any, error)
		}); ok {
			return handler.HandlePolicyStateTask(ctx, taskType, payload)
		}
	}
	var fallback *goagentembedded.Runtime
	return fallback.HandlePolicyStateTask(ctx, taskType, payload)
}
