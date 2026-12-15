package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/revision"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

type FullSnapshotValidator struct{}

func (FullSnapshotValidator) Validate(_ context.Context, input revision.SnapshotValidation) error {
	if strings.TrimSpace(input.Target.AgentID) == "" {
		return revision.NewError(revision.ErrorCodeInvalidRequest, "snapshot target agent is required", nil)
	}
	snapshot := input.Snapshot
	if input.IntentSnapshot != nil {
		snapshot = *input.IntentSnapshot
	}
	if err := validateSnapshotCapabilities(input.Target, snapshot); err != nil {
		return err
	}
	if err := validateSnapshotDDNS(snapshot.DDNSConfig); err != nil {
		return err
	}
	if err := validateSnapshotDatasets(snapshot); err != nil {
		return err
	}
	if err := validateSnapshotResources(snapshot); err != nil {
		return err
	}
	if err := validateSnapshotReferences(input.Target, snapshot); err != nil {
		return err
	}
	return validateSnapshotListenerClaims(snapshot)
}

func validateSnapshotCapabilities(target revision.Target, snapshot storage.Snapshot) error {
	capabilities := make(map[string]struct{}, len(target.Capabilities))
	for _, capability := range target.Capabilities {
		capabilities[strings.ToLower(strings.TrimSpace(capability))] = struct{}{}
	}
	requiresEgress := false
	for _, profile := range snapshot.EgressProfiles {
		if !profile.Enabled {
			continue
		}
		requiresEgress = true
	}
	referenceRequiresEgress := func(profileID *int) bool {
		return profileID != nil
	}
	for _, rule := range snapshot.Rules {
		if !snapshotResourceBelongsToTarget(target.AgentID, rule.AgentID) {
			continue
		}
		requiresEgress = requiresEgress || referenceRequiresEgress(rule.EgressProfileID)
	}
	for _, rule := range snapshot.L4Rules {
		if !snapshotResourceBelongsToTarget(target.AgentID, rule.AgentID) {
			continue
		}
		requiresEgress = requiresEgress || referenceRequiresEgress(rule.EgressProfileID)
	}
	if requiresEgress {
		if _, ok := capabilities["egress_profiles"]; !ok {
			return revision.NewError(revision.ErrorCodeUnprocessable, "snapshot requires the egress_profiles capability", nil)
		}
	}
	if len(snapshot.PluginGenerations) > 0 {
		if _, ok := capabilities[storage.PluginGenerationCapability]; !ok {
			return revision.NewError(revision.ErrorCodeUnprocessable, "snapshot requires the plugin_generation_v1 capability", nil)
		}
		for _, generation := range snapshot.PluginGenerations {
			if strings.TrimSpace(generation.Target.ID) != strings.TrimSpace(target.AgentID) {
				return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("plugin generation %q belongs to Agent %q, not snapshot target %q", generation.InstanceID, generation.Target.ID, target.AgentID), nil)
			}
		}
	}
	return nil
}

func validatePluginDependencies(snapshot storage.Snapshot, httpIDs, l4IDs map[int]struct{}) error {
	providers := make(map[string]storage.PluginGeneration, len(snapshot.PluginGenerations))
	for _, generation := range snapshot.PluginGenerations {
		providers[generation.InstanceID] = generation
	}
	seen := make(map[string]struct{}, len(snapshot.PluginDependencies))
	for _, edge := range snapshot.PluginDependencies {
		if edge.Consumer.Kind != strings.TrimSpace(edge.Consumer.Kind) || edge.Consumer.ID != strings.TrimSpace(edge.Consumer.ID) || edge.Consumer.ResourceGroupID == "" || edge.Consumer.ResourceGroupID != strings.TrimSpace(edge.Consumer.ResourceGroupID) || !storage.ValidPluginDependencyConsumerVersion(edge.Consumer.Version) || edge.ProviderInstanceID != strings.TrimSpace(edge.ProviderInstanceID) || edge.Target.AgentID != strings.TrimSpace(edge.Target.AgentID) || edge.Target.ResourceGroupID != strings.TrimSpace(edge.Target.ResourceGroupID) {
			return revision.NewError(revision.ErrorCodeUnprocessable, "plugin dependency contains non-canonical text", nil)
		}
		consumerID, err := strconv.Atoi(edge.Consumer.ID)
		if err != nil || consumerID <= 0 || strconv.Itoa(consumerID) != edge.Consumer.ID {
			return revision.NewError(revision.ErrorCodeUnprocessable, "plugin dependency consumer id is invalid", err)
		}
		switch edge.Consumer.Kind {
		case storage.PluginDependencyConsumerHTTPRule:
			if _, ok := httpIDs[consumerID]; !ok {
				return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("plugin dependency HTTP consumer %d is missing", consumerID), nil)
			}
		case storage.PluginDependencyConsumerL4Rule:
			if _, ok := l4IDs[consumerID]; !ok {
				return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("plugin dependency L4 consumer %d is missing", consumerID), nil)
			}
		default:
			return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("plugin dependency consumer kind %q is unsupported", edge.Consumer.Kind), nil)
		}
		provider, ok := providers[edge.ProviderInstanceID]
		if !ok {
			return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("plugin dependency provider %q is missing", edge.ProviderInstanceID), nil)
		}
		if provider.Runtime.Kind != "rpc-service" || provider.Runtime.HostScope != "agent" || !storage.PluginDependencyConsumerSupportsExtensions(edge.Consumer.Kind, provider.ExtensionPoints) {
			return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("plugin dependency provider %q is incompatible with consumer kind %q", edge.ProviderInstanceID, edge.Consumer.Kind), nil)
		}
		if edge.Target.AgentID != provider.Target.ID || edge.Target.ResourceGroupID != provider.Target.ResourceGroupID || edge.Target.Version != provider.Target.Version || provider.Target.Kind != "agent" {
			return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("plugin dependency provider %q target is mismatched", edge.ProviderInstanceID), nil)
		}
		if edge.Consumer.ResourceGroupID != provider.Target.ResourceGroupID {
			return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("plugin dependency consumer %s %s belongs to another resource group", edge.Consumer.Kind, edge.Consumer.ID), nil)
		}
		key := edge.Consumer.Kind + "\x00" + edge.Consumer.ID + "\x00" + edge.ProviderInstanceID
		if _, duplicate := seen[key]; duplicate {
			return revision.NewError(revision.ErrorCodeConflict, fmt.Sprintf("plugin dependency for %s %s and provider %s is duplicated", edge.Consumer.Kind, edge.Consumer.ID, edge.ProviderInstanceID), nil)
		}
		seen[key] = struct{}{}
	}
	return nil
}

func validateSnapshotDDNS(config *storage.DDNSConfig) error {
	if config == nil || !config.Enabled {
		return nil
	}
	families := []struct {
		name   string
		family storage.DDNSFamily
	}{
		{name: "IPv4", family: config.IPv4},
		{name: "IPv6", family: config.IPv6},
	}
	for _, item := range families {
		if !item.family.Enabled {
			continue
		}
		switch item.family.Source {
		case "", "public_api":
		case "interface":
			if strings.TrimSpace(item.family.Interface) == "" {
				return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("DDNS %s interface is required", item.name), nil)
			}
		default:
			return revision.NewError(
				revision.ErrorCodeUnprocessable,
				fmt.Sprintf("DDNS %s source must be public_api or interface", item.name),
				nil,
			)
		}
	}
	return nil
}

func snapshotResourceBelongsToTarget(targetAgentID, resourceAgentID string) bool {
	resourceAgentID = strings.TrimSpace(resourceAgentID)
	return resourceAgentID == "" || resourceAgentID == strings.TrimSpace(targetAgentID)
}

func validateSnapshotResources(snapshot storage.Snapshot) error {
	if err := validatePluginGenerations(snapshot); err != nil {
		return err
	}
	httpIDs := map[int]struct{}{}
	frontends := map[string]int{}
	for _, rule := range snapshot.Rules {
		if rule.ID <= 0 {
			return revision.NewError(revision.ErrorCodeUnprocessable, "HTTP snapshot rule id must be positive", nil)
		}
		if _, exists := httpIDs[rule.ID]; exists {
			return revision.NewError(revision.ErrorCodeConflict, fmt.Sprintf("HTTP snapshot rule id %d is duplicated", rule.ID), nil)
		}
		httpIDs[rule.ID] = struct{}{}
		frontend, err := canonicalSnapshotFrontend(rule.FrontendURL)
		if err != nil {
			return err
		}
		if existingID, exists := frontends[frontend]; exists {
			return revision.NewError(
				revision.ErrorCodeConflict,
				fmt.Sprintf("HTTP frontend %q is shared by rules %d and %d", frontend, existingID, rule.ID),
				nil,
			)
		}
		frontends[frontend] = rule.ID
		if len(rule.Backends) == 0 {
			return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("HTTP rule %d has no backend", rule.ID), nil)
		}
		if err := pluginsdk.ValidateHTTPBackends(rule.Backends); err != nil {
			return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("HTTP rule %d has an invalid canonical backend", rule.ID), err)
		}
	}

	l4IDs := map[int]struct{}{}
	for _, rule := range snapshot.L4Rules {
		if rule.ID <= 0 {
			return revision.NewError(revision.ErrorCodeUnprocessable, "L4 snapshot rule id must be positive", nil)
		}
		if _, exists := l4IDs[rule.ID]; exists {
			return revision.NewError(revision.ErrorCodeConflict, fmt.Sprintf("L4 snapshot rule id %d is duplicated", rule.ID), nil)
		}
		l4IDs[rule.ID] = struct{}{}
		protocol := strings.ToLower(strings.TrimSpace(rule.Protocol))
		if protocol != "tcp" && protocol != "udp" {
			return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("L4 rule %d has unsupported protocol %q", rule.ID, rule.Protocol), nil)
		}
		if rule.ListenPort < 1 || rule.ListenPort > 65535 {
			return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("L4 rule %d has an invalid listen port", rule.ID), nil)
		}
		listenMode := strings.ToLower(strings.TrimSpace(rule.ListenMode))
		if listenMode == "" {
			listenMode = "tcp"
		}
		switch listenMode {
		case "tcp", "proxy":
		case "tls_sni":
			if protocol != "tcp" {
				return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("L4 rule %d listen_mode=tls_sni requires protocol tcp", rule.ID), nil)
			}
		default:
			return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("L4 rule %d has unsupported listen_mode %q", rule.ID, rule.ListenMode), nil)
		}
		portEnd := rule.ListenPortEnd
		if portEnd < 0 || portEnd > 65535 {
			return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("L4 rule %d has an invalid listen_port_end", rule.ID), nil)
		}
		if portEnd == rule.ListenPort {
			portEnd = 0
		}
		if portEnd > 0 {
			if portEnd < rule.ListenPort {
				return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("L4 rule %d listen_port_end must be >= listen_port", rule.ID), nil)
			}
			if portEnd-rule.ListenPort+1 > maxL4PortRangeCount {
				return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("L4 rule %d listen port range exceeds %d ports", rule.ID, maxL4PortRangeCount), nil)
			}
			if listenMode == "proxy" || listenMode == "tls_sni" {
				return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("L4 rule %d listen_mode=%s does not support port ranges", rule.ID, listenMode), nil)
			}
		}
		backendPortMode := strings.ToLower(strings.TrimSpace(rule.BackendPortMode))
		switch backendPortMode {
		case "", "offset", "fixed":
		default:
			return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("L4 rule %d has unsupported backend_port_mode %q", rule.ID, rule.BackendPortMode), nil)
		}
		proxyEntry := listenMode == "proxy"
		if len(rule.Backends) == 0 && !proxyEntry {
			return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("L4 rule %d has no backend", rule.ID), nil)
		}
		if listenMode == "tls_sni" {
			if len(rule.SNIHosts) == 0 && !rule.SNIDefault {
				return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("L4 rule %d listen_mode=tls_sni requires sni_hosts or sni_default", rule.ID), nil)
			}
			for _, host := range rule.SNIHosts {
				if _, err := normalizeL4SNIHost(host); err != nil {
					return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("L4 rule %d has an invalid sni host %q", rule.ID, host), err)
				}
			}
		}
		span := 0
		if portEnd > rule.ListenPort {
			span = portEnd - rule.ListenPort
		}
		effectivePortMode := backendPortMode
		if span > 0 && effectivePortMode == "" {
			effectivePortMode = "offset"
		}
		for _, backend := range rule.Backends {
			if strings.TrimSpace(backend.Host) == "" || backend.Port < 1 || backend.Port > 65535 {
				return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("L4 rule %d has an invalid backend", rule.ID), nil)
			}
			if span > 0 && effectivePortMode == "offset" && backend.Port+span > 65535 {
				return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("L4 rule %d offset backend port exceeds 65535", rule.ID), nil)
			}
		}
	}
	if err := validatePluginDependencies(snapshot, httpIDs, l4IDs); err != nil {
		return err
	}
	if err := validateHTTPProviderDependencyOwnership(snapshot); err != nil {
		return err
	}

	if err := validateUniqueSnapshotIDs("relay listener", relaySnapshotIDs(snapshot.RelayListeners)); err != nil {
		return err
	}
	if err := validateUniqueSnapshotIDs("egress profile", egressSnapshotIDs(snapshot.EgressProfiles)); err != nil {
		return err
	}
	for _, profile := range snapshot.EgressProfiles {
		if err := validateSnapshotEgressProfile(profile); err != nil {
			return err
		}
	}
	certificateIDs := make([]int, 0, len(snapshot.Certificates))
	for _, row := range snapshot.Certificates {
		certificateIDs = append(certificateIDs, row.ID)
	}
	if err := validateUniqueSnapshotIDs("certificate material", certificateIDs); err != nil {
		return err
	}
	policyIDs := make([]int, 0, len(snapshot.CertificatePolicies))
	for _, row := range snapshot.CertificatePolicies {
		policyIDs = append(policyIDs, row.ID)
	}
	if err := validateUniqueSnapshotIDs("certificate policy", policyIDs); err != nil {
		return err
	}
	return nil
}

func validatePluginGenerations(snapshot storage.Snapshot) error {
	instanceIDs := make(map[string]struct{}, len(snapshot.PluginGenerations))
	generationIDs := make(map[string]struct{}, len(snapshot.PluginGenerations))
	for _, generation := range snapshot.PluginGenerations {
		if strings.TrimSpace(generation.InstanceID) == "" || strings.TrimSpace(generation.PluginID) == "" || strings.TrimSpace(generation.PluginVersion) == "" {
			return revision.NewError(revision.ErrorCodeUnprocessable, "plugin generation identity is incomplete", nil)
		}
		if _, exists := instanceIDs[generation.InstanceID]; exists {
			return revision.NewError(revision.ErrorCodeConflict, fmt.Sprintf("plugin instance %q has duplicate generations", generation.InstanceID), nil)
		}
		instanceIDs[generation.InstanceID] = struct{}{}
		if !storage.ValidPluginGenerationDigest(generation.ID) || !storage.ValidPluginGenerationDigest(generation.PackageDigest) || !storage.ValidPluginGenerationDigest(generation.Artifact.SHA256) {
			return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("plugin generation %q has an invalid digest", generation.InstanceID), nil)
		}
		if _, exists := generationIDs[generation.ID]; exists {
			return revision.NewError(revision.ErrorCodeConflict, fmt.Sprintf("plugin generation %q is duplicated", generation.ID), nil)
		}
		generationIDs[generation.ID] = struct{}{}
		expectedID, err := storage.PluginGenerationIdentity(generation)
		if err != nil || !strings.EqualFold(expectedID, generation.ID) {
			return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("plugin generation %q identity is invalid", generation.InstanceID), err)
		}
		if generation.Revision != snapshot.Revision {
			return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("plugin generation %q revision differs from its snapshot", generation.InstanceID), nil)
		}
		if generation.Runtime.HostScope != "agent" || (generation.Runtime.Kind != "wasm-policy" && generation.Runtime.Kind != "rpc-service") || strings.TrimSpace(generation.Runtime.ABI) == "" || strings.TrimSpace(generation.Runtime.Entry) == "" {
			return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("plugin generation %q runtime is invalid", generation.InstanceID), nil)
		}
		if generation.OperationID == "" || generation.Artifact.ArtifactID == "" || generation.Artifact.PackageIdentity == "" || generation.Artifact.RelativePath != generation.Runtime.Entry || generation.Artifact.SizeBytes <= 0 || generation.Artifact.LocalPath != "" || !generation.Artifact.SignatureVerified || generation.Artifact.SignerKeyID == "" || !storage.ValidPluginGenerationDigest(generation.Artifact.SignerFingerprint) {
			return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("plugin generation %q artifact is invalid", generation.InstanceID), nil)
		}
		if generation.Runtime.Kind == "rpc-service" && (generation.Artifact.GOOS == "" || generation.Artifact.GOARCH == "") {
			return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("plugin generation %q RPC artifact platform is missing", generation.InstanceID), nil)
		}
		var config map[string]json.RawMessage
		if err := json.Unmarshal(generation.Config, &config); err != nil || config == nil {
			return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("plugin generation %q config must be an object", generation.InstanceID), err)
		}
		if generation.Target.Kind != "agent" || strings.TrimSpace(generation.Target.ID) == "" || strings.TrimSpace(generation.Target.ResourceGroupID) == "" || generation.Target.Version != generation.ConfigVersion {
			return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("plugin generation %q target binding is invalid", generation.InstanceID), nil)
		}
		if generation.ConfigVersion == 0 || generation.ResourceBudget.TimeoutMS <= 0 || generation.ResourceBudget.MemoryBytes <= 0 || generation.ResourceBudget.Concurrency <= 0 || generation.ResourceBudget.InputBytes <= 0 || generation.ResourceBudget.OutputBytes <= 0 || generation.ResourceBudget.CPUMillis < 0 || generation.ResourceBudget.Restarts < 0 {
			return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("plugin generation %q resource budget is invalid", generation.InstanceID), nil)
		}
		if strings.TrimSpace(generation.FailurePolicy.OnError) == "" || strings.TrimSpace(generation.FailurePolicy.OnBudget) == "" || strings.TrimSpace(generation.FailurePolicy.Restart) == "" || strings.TrimSpace(generation.FailurePolicy.CoreFallback) == "" {
			return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("plugin generation %q failure policy is incomplete", generation.InstanceID), nil)
		}
		for _, grant := range generation.Grants {
			if strings.TrimSpace(grant.Name) == "" {
				return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("plugin generation %q has an empty grant", generation.InstanceID), nil)
			}
		}
		hasProviderExtension := slices.Contains(generation.ExtensionPoints, pluginsdk.ExtensionHTTPBackendProvider)
		if hasProviderExtension != (len(generation.HTTPBackendProviders) > 0) {
			return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("plugin generation %q provider descriptors are inconsistent", generation.InstanceID), nil)
		}
		if hasProviderExtension {
			if !slices.Contains(generation.RequiredFeatures, pluginsdk.RPCFeatureHTTPBackendProviderV1) {
				return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("plugin generation %q lacks the HTTP backend provider RPC feature", generation.InstanceID), nil)
			}
			if err := pluginsdk.ValidateHTTPBackendProviderDescriptors(generation.HTTPBackendProviders); err != nil {
				return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("plugin generation %q provider descriptors are invalid", generation.InstanceID), err)
			}
		}
		for _, handle := range generation.SecretHandles {
			if strings.TrimSpace(handle.ID) == "" || handle.Version == 0 || !storage.ValidPluginGenerationDigest(handle.Digest) {
				return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("plugin generation %q has an invalid secret handle", generation.InstanceID), nil)
			}
		}
	}
	return nil
}

func validateHTTPProviderDependencyOwnership(snapshot storage.Snapshot) error {
	providers := make(map[string]storage.PluginGeneration, len(snapshot.PluginGenerations))
	for _, generation := range snapshot.PluginGenerations {
		providers[generation.InstanceID] = generation
	}
	expected := make(map[string]struct{})
	for _, rule := range snapshot.Rules {
		for _, backend := range rule.Backends {
			if backend.Kind == pluginsdk.HTTPBackendKindPluginProvider && backend.PluginProvider != nil {
				expected[strconv.Itoa(rule.ID)+"\x00"+backend.PluginProvider.InstanceID] = struct{}{}
			}
		}
	}
	actual := make(map[string]struct{})
	for _, edge := range snapshot.PluginDependencies {
		provider, found := providers[edge.ProviderInstanceID]
		if edge.Consumer.Kind != storage.PluginDependencyConsumerHTTPRule || !found || !slices.Contains(provider.ExtensionPoints, pluginsdk.ExtensionHTTPBackendProvider) {
			continue
		}
		key := edge.Consumer.ID + "\x00" + edge.ProviderInstanceID
		if _, derived := expected[key]; derived {
			actual[key] = struct{}{}
			continue
		}
		if !slices.Contains(provider.ExtensionPoints, "http.request") && !slices.Contains(provider.ExtensionPoints, "http.response") {
			return revision.NewError(revision.ErrorCodeUnprocessable, "HTTP backend provider dependency has no owning relationship", nil)
		}
	}
	for key := range expected {
		if _, found := actual[key]; !found {
			return revision.NewError(revision.ErrorCodeUnprocessable, "HTTP backend provider relationship is missing its derived dependency", nil)
		}
	}
	return nil
}

func validateSnapshotEgressProfile(profile storage.EgressProfile) error {
	profileType := strings.ToLower(strings.TrimSpace(profile.Type))
	invalidPayload := func(message string, cause error) error {
		return revision.NewError(
			revision.ErrorCodeUnprocessable,
			fmt.Sprintf("egress profile %d %s", profile.ID, message),
			cause,
		)
	}

	switch profileType {
	case "direct":
		if strings.TrimSpace(profile.ProxyURL) != "" {
			return invalidPayload("direct type cannot include proxy_url", nil)
		}
	case "socks":
		if err := requireEgressProxyURLScheme(profile.ProxyURL, "socks", "socks5", "socks5h"); err != nil {
			return invalidPayload("has invalid socks proxy_url", err)
		}
	case "http":
		if err := requireEgressProxyURLScheme(profile.ProxyURL, "http"); err != nil {
			return invalidPayload("has invalid HTTP proxy_url", err)
		}
	default:
		return invalidPayload("type must be direct, socks, or http", nil)
	}
	return nil
}

func validateSnapshotReferences(target revision.Target, snapshot storage.Snapshot) error {
	relays := map[int]storage.RelayListener{}
	for _, listener := range snapshot.RelayListeners {
		relays[listener.ID] = listener
	}
	egress := map[int]storage.EgressProfile{}
	for _, profile := range snapshot.EgressProfiles {
		egress[profile.ID] = profile
	}
	type certificateReference struct {
		enabled bool
		usable  bool
	}
	certificates := map[int]certificateReference{}
	for _, certificate := range snapshot.Certificates {
		certificates[certificate.ID] = certificateReference{enabled: true, usable: true}
	}
	for _, policy := range snapshot.CertificatePolicies {
		reference := certificates[policy.ID]
		if policy.Enabled {
			reference.enabled = true
			if !isMasterIssuedSnapshotCertificate(policy.IssuerMode) {
				reference.usable = true
			}
		}
		certificates[policy.ID] = reference
	}

	for _, rule := range snapshot.Rules {
		if err := validateSnapshotTargetResourceOwner("HTTP rule", rule.ID, target.AgentID, rule.AgentID); err != nil {
			return err
		}
		if err := validateRelayLayerReferences("HTTP rule", rule.ID, rule.RelayLayers, relays); err != nil {
			return err
		}
		if err := validateEgressReference("HTTP rule", rule.ID, rule.EgressProfileID, egress); err != nil {
			return err
		}
	}
	for _, rule := range snapshot.L4Rules {
		if err := validateSnapshotTargetResourceOwner("L4 rule", rule.ID, target.AgentID, rule.AgentID); err != nil {
			return err
		}
		if err := validateRelayLayerReferences("L4 rule", rule.ID, rule.RelayLayers, relays); err != nil {
			return err
		}
		if err := validateEgressReference("L4 rule", rule.ID, rule.EgressProfileID, egress); err != nil {
			return err
		}
	}
	for _, listener := range snapshot.RelayListeners {
		listenerAgentID := strings.TrimSpace(listener.AgentID)
		if listenerAgentID == "" {
			listenerAgentID = strings.TrimSpace(target.AgentID)
		}
		if listener.CertificateID != nil {
			reference, found := certificates[*listener.CertificateID]
			if !found {
				return revision.NewError(revision.ErrorCodeNotFound, fmt.Sprintf("relay listener %d references missing certificate %d", listener.ID, *listener.CertificateID), nil)
			}
			if !reference.enabled {
				return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("relay listener %d references disabled certificate %d", listener.ID, *listener.CertificateID), nil)
			}
			if !reference.usable {
				return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("relay listener %d references unavailable certificate %d", listener.ID, *listener.CertificateID), nil)
			}
		}
		for _, certificateID := range listener.TrustedCACertificateIDs {
			reference, found := certificates[certificateID]
			if !found {
				return revision.NewError(revision.ErrorCodeNotFound, fmt.Sprintf("relay listener %d references missing trusted CA %d", listener.ID, certificateID), nil)
			}
			if !reference.enabled {
				return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("relay listener %d references disabled trusted CA %d", listener.ID, certificateID), nil)
			}
			if !reference.usable {
				return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("relay listener %d references unavailable trusted CA %d", listener.ID, certificateID), nil)
			}
		}
	}
	return nil
}

func validateSnapshotTargetResourceOwner(kind string, resourceID int, targetAgentID, resourceAgentID string) error {
	if snapshotResourceBelongsToTarget(targetAgentID, resourceAgentID) {
		return nil
	}
	return revision.NewError(
		revision.ErrorCodeUnprocessable,
		fmt.Sprintf("%s %d belongs to agent %q, not snapshot target %q", kind, resourceID, strings.TrimSpace(resourceAgentID), strings.TrimSpace(targetAgentID)),
		nil,
	)
}

type snapshotListenerClaim struct {
	network    string
	host       string
	portStart  int
	portEnd    int
	owner      string
	tlsSNI     bool
	sniHosts   []string
	sniDefault bool
}

func snapshotSNIRoutesConflict(aHosts []string, aDefault bool, bHosts []string, bDefault bool) bool {
	if aDefault && bDefault {
		return true
	}
	if len(aHosts) == 0 || len(bHosts) == 0 {
		return false
	}
	seen := make(map[string]struct{}, len(aHosts))
	for _, host := range aHosts {
		seen[strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))] = struct{}{}
	}
	for _, host := range bHosts {
		if _, ok := seen[strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))]; ok {
			return true
		}
	}
	return false
}

func validateSnapshotListenerClaims(snapshot storage.Snapshot) error {
	claims := make([]snapshotListenerClaim, 0)
	for _, rule := range snapshot.Rules {
		claim, err := snapshotHTTPListenerClaim(rule)
		if err != nil {
			return err
		}
		claims = append(claims, claim)
	}
	for _, rule := range snapshot.L4Rules {
		network := strings.ToLower(strings.TrimSpace(rule.Protocol))
		if network != "tcp" && network != "udp" {
			return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("L4 rule %d has unsupported protocol %q", rule.ID, rule.Protocol), nil)
		}
		portStart := rule.ListenPort
		portEnd := rule.ListenPortEnd
		if portEnd <= 0 {
			portEnd = portStart
		}
		tlsSNI := network == "tcp" && strings.EqualFold(strings.TrimSpace(rule.ListenMode), "tls_sni")
		claims = append(claims, snapshotListenerClaim{
			network:    network,
			host:       rule.ListenHost,
			portStart:  portStart,
			portEnd:    portEnd,
			owner:      fmt.Sprintf("L4 rule %d", rule.ID),
			tlsSNI:     tlsSNI,
			sniHosts:   rule.SNIHosts,
			sniDefault: rule.SNIDefault,
		})
	}
	for _, listener := range snapshot.RelayListeners {
		if !listener.Enabled {
			continue
		}
		network := "tcp"
		switch strings.ToLower(strings.TrimSpace(listener.TransportMode)) {
		case "", "tls_tcp":
		case "quic":
			network = "udp"
		default:
			return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("relay listener %d has unsupported transport %q", listener.ID, listener.TransportMode), nil)
		}
		hosts := append([]string(nil), listener.BindHosts...)
		if len(hosts) == 0 {
			hosts = []string{listener.ListenHost}
		}
		for _, host := range hosts {
			claims = append(claims, snapshotListenerClaim{
				network:   network,
				host:      host,
				portStart: listener.ListenPort,
				portEnd:   listener.ListenPort,
				owner:     fmt.Sprintf("relay listener %d", listener.ID),
			})
		}
	}
	for i := range claims {
		claims[i].host = normalizeSnapshotListenHost(claims[i].host)
		if claims[i].portStart < 1 || claims[i].portStart > 65535 || claims[i].portEnd < claims[i].portStart || claims[i].portEnd > 65535 {
			return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("%s has an invalid listen port", claims[i].owner), nil)
		}
		for j := 0; j < i; j++ {
			if claims[i].owner == claims[j].owner || claims[i].network != claims[j].network {
				continue
			}
			if claims[i].portStart > claims[j].portEnd || claims[j].portStart > claims[i].portEnd {
				continue
			}
			if !snapshotHostsOverlap(claims[i].host, claims[j].host) {
				continue
			}
			if claims[i].tlsSNI && claims[j].tlsSNI &&
				claims[i].host == claims[j].host &&
				claims[i].portStart == claims[i].portEnd &&
				claims[j].portStart == claims[j].portEnd &&
				claims[i].portStart == claims[j].portStart {
				if !snapshotSNIRoutesConflict(claims[i].sniHosts, claims[i].sniDefault, claims[j].sniHosts, claims[j].sniDefault) {
					continue
				}
				return revision.NewError(
					revision.ErrorCodeConflict,
					fmt.Sprintf("%s conflicts with %s on tls_sni %s %s:%d", claims[i].owner, claims[j].owner, claims[i].network, claims[i].host, claims[i].portStart),
					nil,
				)
			}
			return revision.NewError(
				revision.ErrorCodeConflict,
				fmt.Sprintf("%s conflicts with %s on %s %s", claims[i].owner, claims[j].owner, claims[i].network, formatL4ListenSpec(claims[i].host, claims[i].portStart, claims[i].portEnd)),
				nil,
			)
		}
	}
	return nil
}

func snapshotHTTPListenerClaim(rule storage.HTTPRule) (snapshotListenerClaim, error) {
	parsed, err := url.Parse(strings.TrimSpace(rule.FrontendURL))
	if err != nil || parsed.Host == "" {
		return snapshotListenerClaim{}, revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("HTTP rule %d has an invalid frontend", rule.ID), err)
	}
	scheme := strings.ToLower(strings.TrimSpace(parsed.Scheme))
	port := 0
	if rawPort := parsed.Port(); rawPort != "" {
		port, err = strconv.Atoi(rawPort)
		if err != nil {
			return snapshotListenerClaim{}, revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("HTTP rule %d has an invalid frontend port", rule.ID), err)
		}
	} else {
		switch scheme {
		case "http":
			port = 80
		case "https":
			port = 443
		default:
			return snapshotListenerClaim{}, revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("HTTP rule %d has an unsupported frontend scheme", rule.ID), nil)
		}
	}
	return snapshotListenerClaim{
		network: "tcp", host: "0.0.0.0", portStart: port, portEnd: port,
		owner: fmt.Sprintf("HTTP %s ingress", scheme),
	}, nil
}

func isMasterIssuedSnapshotCertificate(mode string) bool {
	mode = strings.ToLower(strings.TrimSpace(mode))
	return mode == "" || mode == "master_cf_dns"
}

func canonicalSnapshotFrontend(raw string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", revision.NewError(revision.ErrorCodeUnprocessable, "HTTP frontend URL is invalid", err)
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	parsed.Host = strings.ToLower(parsed.Host)
	return strings.TrimSuffix(parsed.String(), "/"), nil
}

func validateUniqueSnapshotIDs(kind string, ids []int) error {
	seen := map[int]struct{}{}
	for _, id := range ids {
		if id <= 0 {
			return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("%s id must be positive", kind), nil)
		}
		if _, exists := seen[id]; exists {
			return revision.NewError(revision.ErrorCodeConflict, fmt.Sprintf("%s id %d is duplicated", kind, id), nil)
		}
		seen[id] = struct{}{}
	}
	return nil
}

func relaySnapshotIDs(rows []storage.RelayListener) []int {
	ids := make([]int, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	return ids
}

func egressSnapshotIDs(rows []storage.EgressProfile) []int {
	ids := make([]int, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	return ids
}

func validateRelayLayerReferences(kind string, resourceID int, layers [][]int, relays map[int]storage.RelayListener) error {
	for _, layer := range layers {
		for _, relayID := range layer {
			listener, found := relays[relayID]
			if !found {
				return revision.NewError(revision.ErrorCodeNotFound, fmt.Sprintf("%s %d references missing relay listener %d", kind, resourceID, relayID), nil)
			}
			if !listener.Enabled {
				return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("%s %d references disabled relay listener %d", kind, resourceID, relayID), nil)
			}
		}
	}
	return nil
}

func validateEgressReference(kind string, resourceID int, profileID *int, profiles map[int]storage.EgressProfile) error {
	if profileID == nil {
		return nil
	}
	profile, found := profiles[*profileID]
	if !found {
		return revision.NewError(revision.ErrorCodeNotFound, fmt.Sprintf("%s %d references missing egress profile %d", kind, resourceID, *profileID), nil)
	}
	if !profile.Enabled {
		return revision.NewError(revision.ErrorCodeUnprocessable, fmt.Sprintf("%s %d references disabled egress profile %d", kind, resourceID, *profileID), nil)
	}
	return nil
}

func normalizeSnapshotListenHost(host string) string {
	host = strings.TrimSpace(strings.Trim(host, "[]"))
	if host == "" || host == "*" {
		return "0.0.0.0"
	}
	if parsed := net.ParseIP(host); parsed != nil {
		return parsed.String()
	}
	return strings.ToLower(host)
}

func snapshotHostsOverlap(left, right string) bool {
	if left == right {
		return true
	}
	return isSnapshotWildcardHost(left) || isSnapshotWildcardHost(right)
}

func isSnapshotWildcardHost(host string) bool {
	return host == "0.0.0.0" || host == "::"
}
