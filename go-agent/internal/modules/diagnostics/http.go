package diagnostics

import (
	"context"
	"fmt"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay/relayplan"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay/relayroute"
	pluginrpc "github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/rpc"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type HTTPProberConfig struct {
	Attempts             int
	Timeout              time.Duration
	HTTPClient           *http.Client
	Cache                *model.Cache
	RelayProvider        relay.TLSMaterialProvider
	HTTPBackendProviders diagnosticHTTPBackendProviderResolver
}

type diagnosticHTTPBackendProviderResolver interface {
	Resolve(instanceID, providerID string) (diagnosticHTTPBackendProvider, bool)
}

type diagnosticHTTPBackendProvider interface {
	InstanceID() string
	ProviderID() string
	Generation() string
	Acquire() (io.Closer, error)
	RoundTrip(*http.Request, pluginrpc.HTTPBackendProviderAuthority) (*http.Response, error)
}

type rpcDiagnosticHTTPBackendProviderResolver struct {
	set *pluginrpc.HTTPBackendProviderSet
}

func (resolver rpcDiagnosticHTTPBackendProviderResolver) Resolve(instanceID, providerID string) (diagnosticHTTPBackendProvider, bool) {
	if resolver.set == nil {
		return nil, false
	}
	handle, found := resolver.set.Resolve(instanceID, providerID)
	if !found || handle == nil {
		return nil, false
	}
	return rpcDiagnosticHTTPBackendProvider{handle: handle}, true
}

type rpcDiagnosticHTTPBackendProvider struct {
	handle *pluginrpc.HTTPBackendProviderHandle
}

func (provider rpcDiagnosticHTTPBackendProvider) InstanceID() string {
	return provider.handle.InstanceID()
}

func (provider rpcDiagnosticHTTPBackendProvider) ProviderID() string {
	return provider.handle.ProviderID()
}

func (provider rpcDiagnosticHTTPBackendProvider) Generation() string {
	return provider.handle.Generation()
}

func (provider rpcDiagnosticHTTPBackendProvider) Acquire() (io.Closer, error) {
	return provider.handle.Acquire()
}

func (provider rpcDiagnosticHTTPBackendProvider) RoundTrip(request *http.Request, authority pluginrpc.HTTPBackendProviderAuthority) (*http.Response, error) {
	return provider.handle.RoundTrip(request, authority)
}

type HTTPProber struct {
	attempts             int
	timeout              time.Duration
	httpClient           *http.Client
	cache                *model.Cache
	relayProvider        relay.TLSMaterialProvider
	httpBackendProviders diagnosticHTTPBackendProviderResolver
}

type httpResolvedCandidate struct {
	label       string
	dialAddress string
	relayChain  []int
}

func NewHTTPProber(cfg HTTPProberConfig) *HTTPProber {
	if cfg.Attempts <= 0 {
		cfg.Attempts = 5
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 5 * time.Second
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: cfg.Timeout}
	}
	if cfg.Cache == nil {
		cfg.Cache = model.NewCache(model.BackendCacheConfig{})
	}
	return &HTTPProber{
		attempts:             cfg.Attempts,
		timeout:              cfg.Timeout,
		httpClient:           cfg.HTTPClient,
		cache:                cfg.Cache,
		relayProvider:        cfg.RelayProvider,
		httpBackendProviders: cfg.HTTPBackendProviders,
	}
}

func (p *HTTPProber) Diagnose(ctx context.Context, rule model.HTTPRule, relayListeners []model.RelayListener) (Report, error) {
	baseCache := p.cache
	cache := baseCache.Clone()
	candidates, err := httpCandidatesWithProviders(ctx, baseCache, rule, p.httpBackendProviders)
	if err != nil {
		return Report{}, err
	}
	if ruleUsesHTTPRelay(rule) {
		candidates, err = p.hydrateRelayCandidates(ctx, rule, relayListeners, candidates)
		if err != nil {
			return Report{}, err
		}
	}
	if len(candidates) == 0 {
		return Report{}, fmt.Errorf("no healthy backend candidates for %s", rule.FrontendURL)
	}
	reportCache := baseCache.Clone()

	samples := make([]Sample, 0, p.attempts*len(candidates))
	attempt := 0
	for candidateIndex, candidate := range candidates {
		for i := 0; i < p.attempts; i++ {
			attempt++
			sample, selectedRelayPath := p.probeCandidate(ctx, cache, attempt, rule, relayListeners, candidate)
			if len(selectedRelayPath) > 0 {
				candidate.relayChain = selectedRelayPath
				candidates[candidateIndex].relayChain = selectedRelayPath
			}
			samples = append(samples, sample)
		}
	}
	report := BuildReport("http", rule.ID, samples)
	report.Backends = buildHTTPAdaptiveReports(report.Backends, candidates, reportCache)
	applyCurrentHTTPThroughput(report.Backends, samples)
	if ruleUsesHTTPRelay(rule) && len(candidates) > 0 {
		probeTarget := httpRelayProbeTarget(candidates[0])
		paths, err := resolveDiagnosticHTTPRelayPaths(rule, relayListeners, probeTarget)
		if err != nil {
			return Report{}, err
		}
		relayReports, selectedPath, err := probeDiagnosticRelayPaths(ctx, "tcp", probeTarget, paths, p.relayProvider, p.cache, reportCache)
		if err != nil {
			return Report{}, err
		}
		report.RelayPaths = relayReports
		report.SelectedRelayPath = selectedPath
	}
	return report, nil
}

type httpProbeCandidate struct {
	targetURL             *url.URL
	backendLabel          string
	dialAddress           string
	backendObservationKey string
	configuredURL         string
	resolvedCandidates    []httpResolvedCandidate
	relayProbeTarget      string
	relayChain            []int
	relayPaths            []relayplan.Path
	provider              diagnosticHTTPBackendProvider
}

func (p *HTTPProber) probeCandidate(ctx context.Context, cache *model.Cache, attempt int, rule model.HTTPRule, relayListeners []model.RelayListener, candidate httpProbeCandidate) (Sample, []int) {
	start := time.Now()
	client, selectedAddress, err := p.clientForCandidate(rule, relayListeners, candidate)
	if err != nil {
		sample := FailureSample(attempt, candidate.backendLabel, err)
		sample.Address = candidate.dialAddress
		return sample, nil
	}

	reqCtx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	resolveSample := func(err error) Sample {
		selection := selectedAddress()
		actualAddress := resolveProbeAddress(candidate.dialAddress, selection.address)
		backendLabel := httpProbeLabelForAddress(candidate, actualAddress)
		sample := FailureSample(attempt, backendLabel, err)
		sample.Address = actualAddress
		return sample
	}

	resp, err := p.doProbeRequest(reqCtx, client, rule, candidate, http.MethodGet)
	if err != nil {
		if candidate.backendObservationKey != "" {
			cache.ObserveBackendFailure(candidate.backendObservationKey)
		}
		selection := selectedAddress()
		actualAddress := resolveProbeAddress(candidate.dialAddress, selection.address)
		relayChain := diagnosticRelayChainForObservation(nil, candidate.relayChain, selection.path)
		markDiagnosticAddressFailureAll(relayChain, actualAddress, persistentDiagnosticAddressCaches(cache, p.cache, relayChain)...)
		return resolveSample(err), selection.path
	}
	defer resp.Body.Close()
	headerLatency := time.Since(start)
	written, err := io.Copy(io.Discard, resp.Body)
	if err != nil {
		if candidate.backendObservationKey != "" {
			cache.ObserveBackendFailure(candidate.backendObservationKey)
		}
		selection := selectedAddress()
		actualAddress := resolveProbeAddress(candidate.dialAddress, selection.address)
		relayChain := diagnosticRelayChainForObservation(nil, candidate.relayChain, selection.path)
		markDiagnosticAddressFailureAll(relayChain, actualAddress, persistentDiagnosticAddressCaches(cache, p.cache, relayChain)...)
		return resolveSample(err), selection.path
	}
	totalDuration := time.Since(start)
	transferDuration := totalDuration - headerLatency
	if transferDuration < 0 {
		transferDuration = 0
	}
	if candidate.backendObservationKey != "" {
		cache.ObserveBackendSuccess(candidate.backendObservationKey, headerLatency, transferDuration, written)
	}
	selection := selectedAddress()
	actualAddress := resolveProbeAddress(candidate.dialAddress, selection.address)
	relayChain := diagnosticRelayChainForObservation(nil, candidate.relayChain, selection.path)
	observeDiagnosticAddressSuccessAll(relayChain, actualAddress, headerLatency, transferDuration, written, persistentDiagnosticAddressCaches(cache, p.cache, relayChain)...)

	sample := TransferSample(attempt, httpProbeLabelForAddress(candidate, actualAddress), totalDuration, resp.StatusCode, written, transferDuration)
	sample.Address = actualAddress
	return sample, selection.path
}

func (p *HTTPProber) doProbeRequest(ctx context.Context, client *http.Client, rule model.HTTPRule, candidate httpProbeCandidate, method string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, candidate.targetURL.String(), nil)
	if err != nil {
		return nil, err
	}
	if rule.UserAgent != "" {
		req.Header.Set("User-Agent", rule.UserAgent)
	}
	for _, header := range rule.CustomHeaders {
		req.Header.Set(header.Name, header.Value)
	}
	if candidate.provider != nil {
		frontend, err := url.Parse(strings.TrimSpace(rule.FrontendURL))
		if err != nil || frontend.Scheme == "" || frontend.Host == "" {
			return nil, fmt.Errorf("frontend URL is required for plugin provider diagnostics")
		}
		lease, err := candidate.provider.Acquire()
		if err != nil {
			return nil, err
		}
		response, err := candidate.provider.RoundTrip(req, pluginrpc.HTTPBackendProviderAuthority{
			Scheme: frontend.Scheme,
			Host:   frontend.Host,
		})
		if err != nil {
			_ = lease.Close()
			return nil, err
		}
		pluginrpc.WrapHTTPBackendProviderResponseLease(req.Context(), response, lease)
		return response, nil
	}
	if ctx.Value(diagnosticScopeKey{}) == true {
		scoped := *client
		scoped.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		return scoped.Do(req)
	}
	return client.Do(req)
}

func httpCandidates(ctx context.Context, cache *model.Cache, rule model.HTTPRule) ([]httpProbeCandidate, error) {
	return httpCandidatesWithProviders(ctx, cache, rule, nil)
}

func httpCandidatesWithProviders(ctx context.Context, cache *model.Cache, rule model.HTTPRule, providers diagnosticHTTPBackendProviderResolver) ([]httpProbeCandidate, error) {
	rawBackends := rule.Backends
	if len(rawBackends) == 0 {
		return nil, fmt.Errorf("backends[].url is required")
	}

	placeholders := make([]model.Candidate, 0, len(rawBackends))
	indicesByID := make(map[string][]int, len(rawBackends))
	parsed := make([]*url.URL, 0, len(rawBackends))
	providerHandles := make([]diagnosticHTTPBackendProvider, 0, len(rawBackends))
	for i, entry := range rawBackends {
		if entry.Kind == pluginsdk.HTTPBackendKindPluginProvider {
			if entry.PluginProvider == nil || providers == nil {
				return nil, fmt.Errorf("plugin backend provider diagnostics are unavailable")
			}
			handle, found := providers.Resolve(entry.PluginProvider.InstanceID, entry.PluginProvider.ProviderID)
			if !found || handle == nil {
				return nil, fmt.Errorf("plugin backend provider is unavailable")
			}
			target := pluginrpc.ProviderSyntheticURL(entry.PluginProvider.InstanceID, entry.PluginProvider.ProviderID)
			parsed = append(parsed, target)
			providerHandles = append(providerHandles, handle)
			id := pluginrpc.ProviderObservationKey(entry.PluginProvider.InstanceID, entry.PluginProvider.ProviderID)
			placeholders = append(placeholders, model.Candidate{Address: id})
			indicesByID[id] = append(indicesByID[id], i)
			continue
		}
		target, err := url.Parse(strings.TrimSpace(entry.URL))
		if err != nil {
			return nil, err
		}
		parsed = append(parsed, target)
		providerHandles = append(providerHandles, nil)
		id := model.StableBackendID(strings.TrimSpace(entry.URL))
		placeholders = append(placeholders, model.Candidate{Address: id})
		indicesByID[id] = append(indicesByID[id], i)
	}

	scope := strings.ToLower(strings.TrimSpace(rule.FrontendURL))
	ordered := cache.Order(scope, rule.LoadBalancing.Strategy, placeholders)
	out := make([]httpProbeCandidate, 0, len(rawBackends))
	var lastResolveErr error
	nextIndex := make(map[string]int, len(indicesByID))
	for _, placeholder := range ordered {
		idx := nextIndex[placeholder.Address]
		nextIndex[placeholder.Address] = idx + 1
		indices := indicesByID[placeholder.Address]
		if idx >= len(indices) {
			continue
		}
		target := parsed[indices[idx]]
		provider := providerHandles[indices[idx]]
		if provider != nil {
			label := fmt.Sprintf("插件提供商 %s / %s @ %s", provider.InstanceID(), provider.ProviderID(), provider.Generation())
			observationKey := pluginrpc.ProviderObservationKey(provider.InstanceID(), provider.ProviderID())
			out = append(out, httpProbeCandidate{
				targetURL:             target,
				backendLabel:          label,
				dialAddress:           label,
				backendObservationKey: observationKey,
				configuredURL:         label,
				resolvedCandidates: []httpResolvedCandidate{{
					label: label, dialAddress: label,
				}},
				provider: provider,
			})
			continue
		}
		if ruleUsesHTTPRelay(rule) {
			// Preserve the configured host for relay chains so the final hop resolves DNS.
			dialAddress := httpProbeTargetAddress(target)
			if cache.IsInBackoff(model.RelayBackoffKeyForLayers(nil, rule.RelayLayers, dialAddress)) {
				continue
			}
			clone := *target
			resolvedChildren := []httpResolvedCandidate{{
				label:       clone.String(),
				dialAddress: dialAddress,
			}}
			out = append(out, httpProbeCandidate{
				targetURL:             &clone,
				backendLabel:          clone.String(),
				dialAddress:           dialAddress,
				backendObservationKey: model.BackendObservationKey(scope, model.StableBackendID(clone.String())),
				configuredURL:         clone.String(),
				resolvedCandidates:    resolvedChildren,
				relayProbeTarget:      dialAddress,
			})
			continue
		}
		endpoint := model.Endpoint{
			Host: target.Hostname(),
			Port: httpPortWithDefault(target),
		}
		resolved, err := cache.Resolve(ctx, endpoint)
		if err != nil {
			lastResolveErr = err
			continue
		}
		resolved = cache.PreferResolvedCandidates(resolved)
		resolvedChildren := make([]httpResolvedCandidate, 0, len(resolved))
		for _, candidate := range resolved {
			if cache.IsInBackoff(candidate.Address) {
				continue
			}
			clone := *target
			resolvedChildren = append(resolvedChildren, httpResolvedCandidate{
				label:       probeBackendLabel(&clone, candidate.Address),
				dialAddress: candidate.Address,
			})
		}
		for _, child := range resolvedChildren {
			clone := *target
			out = append(out, httpProbeCandidate{
				targetURL:             &clone,
				backendLabel:          child.label,
				dialAddress:           child.dialAddress,
				backendObservationKey: model.BackendObservationKey(scope, model.StableBackendID(clone.String())),
				configuredURL:         clone.String(),
				resolvedCandidates:    append([]httpResolvedCandidate(nil), resolvedChildren...),
			})
		}
	}
	if len(out) == 0 && lastResolveErr != nil {
		return nil, fmt.Errorf("resolve backend candidates: %w", lastResolveErr)
	}
	return out, nil
}

func buildHTTPAdaptiveReports(reports []BackendReport, candidates []httpProbeCandidate, cache *model.Cache) []BackendReport {
	configuredChildren := make(map[string][]httpResolvedCandidate)
	configuredKeys := make(map[string]string)
	configuredRelayChains := make(map[string][]int)
	configuredChildRelayChains := make(map[string]map[string][]int)
	configuredSummary := make(map[string]model.ObservationSummary)
	sharedConfiguredKeys := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.configuredURL == "" {
			continue
		}
		if existing := configuredChildren[candidate.configuredURL]; len(candidate.resolvedCandidates) > len(existing) {
			configuredChildren[candidate.configuredURL] = append([]httpResolvedCandidate(nil), candidate.resolvedCandidates...)
		}
		if _, ok := configuredKeys[candidate.configuredURL]; !ok {
			configuredKeys[candidate.configuredURL] = candidate.backendObservationKey
			if candidate.backendObservationKey != "" {
				sharedConfiguredKeys = append(sharedConfiguredKeys, candidate.backendObservationKey)
			}
		}
		if _, ok := configuredRelayChains[candidate.configuredURL]; !ok {
			configuredRelayChains[candidate.configuredURL] = append([]int(nil), candidate.relayChain...)
		}
		if candidate.dialAddress != "" && len(candidate.relayChain) > 0 {
			childRelayChains := configuredChildRelayChains[candidate.configuredURL]
			if childRelayChains == nil {
				childRelayChains = make(map[string][]int)
				configuredChildRelayChains[candidate.configuredURL] = childRelayChains
			}
			childRelayChains[candidate.dialAddress] = append([]int(nil), candidate.relayChain...)
		}
	}
	sharedConfiguredSummary := cache.SummariesWithSharedThroughput(sharedConfiguredKeys)
	for configuredURL, key := range configuredKeys {
		if summary, ok := sharedConfiguredSummary[key]; ok {
			configuredSummary[configuredURL] = summary
			continue
		}
		configuredSummary[configuredURL] = cache.Summary(key)
	}

	reportByLabel := make(map[string]BackendReport, len(reports))
	for _, report := range reports {
		reportByLabel[report.Backend] = report
	}

	preferredConfigured := preferredObservationKey(configuredSummary)

	annotated := make([]BackendReport, 0, len(reports))
	seenConfigured := make(map[string]struct{}, len(reports))
	for _, report := range reports {
		configured := report.Backend
		if idx := strings.Index(configured, " ["); idx > 0 {
			configured = configured[:idx]
		}
		children := configuredChildren[configured]
		if len(children) == 0 {
			isPreferred := configured == preferredConfigured
			report.Adaptive = adaptiveSummaryFromObservation(configuredSummary[configured], isPreferred, preferredReason(isPreferred), adaptiveSummaryOptions{
				includeThroughput:   true,
				includeHTTPInsights: true,
			})
			annotated = append(annotated, report)
			continue
		}
		if _, ok := seenConfigured[configured]; ok {
			continue
		}
		seenConfigured[configured] = struct{}{}
		isPreferred := configured == preferredConfigured
		parent := BackendReport{
			Backend: configured,
			Address: "",
			Summary: mergeChildSummaries(children, reportByLabel),
			Adaptive: adaptiveSummaryFromObservation(configuredSummary[configured], isPreferred, preferredReason(isPreferred), adaptiveSummaryOptions{
				includeThroughput:   true,
				includeHTTPInsights: true,
			}),
			Children: make([]BackendReport, 0, len(children)),
		}
		childAddresses := make([]string, 0, len(children))
		for _, child := range children {
			childAddresses = append(childAddresses, child.dialAddress)
		}
		childSummaryKeys := make([]string, 0, len(children))
		relayChain := configuredRelayChains[configured]
		childRelayChains := configuredChildRelayChains[configured]
		for _, childAddress := range childAddresses {
			childSummaryKeys = append(childSummaryKeys, diagnosticAddressKey(diagnosticChildRelayChain(childRelayChains, childAddress, relayChain), childAddress))
		}
		childSummaries := cache.SummariesWithSharedThroughput(childSummaryKeys)
		preferredChildKey := preferredObservationKey(childSummaries)
		for index, child := range children {
			childReport := reportByLabel[child.label]
			childSummaryKey := diagnosticAddressKey(diagnosticChildRelayChain(childRelayChains, child.dialAddress, relayChain), child.dialAddress)
			childSummary, ok := childSummaries[childSummaryKey]
			if !ok {
				childSummary = cache.Summary(childSummaryKey)
			}
			if len(children) == 1 && !observationSummaryHasHistory(childSummary) {
				if configuredHistory := configuredSummary[configured]; observationSummaryHasHistory(configuredHistory) {
					childSummary = configuredHistory
				}
			}
			isPreferredChild := childSummaryKey == preferredChildKey
			if len(childSummaries) == 0 {
				isPreferredChild = index == 0
			}
			parent.Children = append(parent.Children, BackendReport{
				Backend: child.label,
				Address: child.dialAddress,
				Summary: childReport.Summary,
				Adaptive: adaptiveSummaryFromObservation(childSummary, isPreferredChild, preferredReason(isPreferredChild), adaptiveSummaryOptions{
					includeThroughput:   true,
					includeHTTPInsights: true,
				}),
			})
		}
		annotated = append(annotated, parent)
	}
	return annotated
}

func preferredObservationKey(summaries map[string]model.ObservationSummary) string {
	preferred := ""
	var best model.ObservationSummary
	for key, summary := range summaries {
		if preferred == "" || compareObservationSummary(summary, best) > 0 {
			preferred = key
			best = summary
		}
	}
	return preferred
}

func compareObservationSummary(left, right model.ObservationSummary) int {
	if left.InBackoff != right.InBackoff {
		if !left.InBackoff {
			return 1
		}
		return -1
	}
	if left.Stability != right.Stability {
		if left.Stability > right.Stability {
			return 1
		}
		return -1
	}
	if left.PerformanceScore != right.PerformanceScore {
		if left.PerformanceScore > right.PerformanceScore {
			return 1
		}
		return -1
	}
	return 0
}

func observationSummaryHasHistory(summary model.ObservationSummary) bool {
	return summary.RecentSucceeded > 0 ||
		summary.RecentFailed > 0 ||
		summary.HasLatency ||
		summary.HasBandwidth ||
		summary.InBackoff
}

func mergeChildSummaries(children []httpResolvedCandidate, reports map[string]BackendReport) Summary {
	summaries := make([]Summary, 0, len(children))
	for _, child := range children {
		report, ok := reports[child.label]
		if !ok {
			continue
		}
		summaries = append(summaries, report.Summary)
	}
	return mergeBackendSummaries("http", summaries)
}

type adaptiveSummaryOptions struct {
	includeThroughput   bool
	includeHTTPInsights bool
}

func adaptiveSummaryFromObservation(summary model.ObservationSummary, preferred bool, reason string, options adaptiveSummaryOptions) *AdaptiveSummary {
	latencyMS := 0.0
	if summary.HasLatency {
		latencyMS = roundMetric(float64(summary.Latency) / float64(time.Millisecond))
	}
	adaptive := &AdaptiveSummary{
		Preferred:        preferred,
		Stability:        roundMetric(summary.Stability),
		RecentSucceeded:  summary.RecentSucceeded,
		RecentFailed:     summary.RecentFailed,
		LatencyMS:        latencyMS,
		State:            summary.State,
		SampleConfidence: roundMetric(summary.SampleConfidence),
		SlowStartActive:  summary.SlowStartActive,
		TrafficShareHint: summary.TrafficShareHint,
	}
	if options.includeHTTPInsights {
		adaptive.Reason = reason
		adaptive.PerformanceScore = roundMetric(summary.PerformanceScore)
		adaptive.Outlier = summary.Outlier
	}
	if options.includeThroughput && summary.HasBandwidth {
		adaptive.SustainedThroughputBps = roundMetric(summary.Bandwidth)
	}
	return adaptive
}

func applyCurrentHTTPThroughput(reports []BackendReport, samples []Sample) {
	throughputByBackend := currentThroughputByBackend(samples)
	for i := range reports {
		applyCurrentHTTPThroughputToReport(&reports[i], throughputByBackend)
	}
}

func applyCurrentHTTPThroughputToReport(report *BackendReport, throughputByBackend map[string]float64) float64 {
	maxThroughput := throughputByBackend[report.Backend]
	for i := range report.Children {
		childThroughput := applyCurrentHTTPThroughputToReport(&report.Children[i], throughputByBackend)
		if childThroughput > maxThroughput {
			maxThroughput = childThroughput
		}
	}
	if maxThroughput > 0 && report.Adaptive != nil && report.Adaptive.SustainedThroughputBps <= 0 {
		report.Adaptive.SustainedThroughputBps = roundMetric(maxThroughput)
	}
	return maxThroughput
}

func currentThroughputByBackend(samples []Sample) map[string]float64 {
	weightedBytes := make(map[string]float64)
	weightedSeconds := make(map[string]float64)
	for _, sample := range samples {
		if !sample.Success || strings.TrimSpace(sample.Backend) == "" || sample.BytesRead <= 0 || sample.ThroughputBps <= 0 {
			continue
		}
		seconds := float64(sample.BytesRead) / sample.ThroughputBps
		if seconds <= 0 {
			continue
		}
		weightedBytes[sample.Backend] += float64(sample.BytesRead)
		weightedSeconds[sample.Backend] += seconds
	}
	throughput := make(map[string]float64, len(weightedBytes))
	for backend, bytesRead := range weightedBytes {
		seconds := weightedSeconds[backend]
		if seconds > 0 {
			throughput[backend] = bytesRead / seconds
		}
	}
	return throughput
}

func preferredReason(preferred bool) string {
	if !preferred {
		return ""
	}
	return "performance_higher"
}

func probeBackendLabel(target *url.URL, dialAddress string) string {
	if target == nil {
		return dialAddress
	}

	if strings.EqualFold(httpProbeTargetAddress(target), dialAddress) {
		return target.String()
	}
	return fmt.Sprintf("%s [%s]", target.String(), dialAddress)
}

func httpProbeTargetAddress(target *url.URL) string {
	if target == nil {
		return ""
	}
	if target.Port() != "" {
		return target.Host
	}
	return net.JoinHostPort(target.Hostname(), strconv.Itoa(httpPortWithDefault(target)))
}

func (p *HTTPProber) hydrateRelayCandidates(ctx context.Context, rule model.HTTPRule, relayListeners []model.RelayListener, candidates []httpProbeCandidate) ([]httpProbeCandidate, error) {
	if !ruleUsesHTTPRelay(rule) || len(candidates) == 0 {
		return candidates, nil
	}
	if p.relayProvider == nil {
		return nil, fmt.Errorf("relay provider is required")
	}

	out := make([]httpProbeCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		hydrated := candidate
		probeTarget := httpRelayProbeTarget(candidate)
		paths, err := resolveDiagnosticHTTPRelayPaths(rule, relayListeners, probeTarget)
		if err != nil {
			return nil, err
		}
		hydrated.relayPaths = paths
		hydrated.relayProbeTarget = probeTarget
		if len(paths) > 0 {
			hydrated.relayChain = append([]int(nil), paths[0].IDs...)
		}
		if len(paths) > 1 {
			out = append(out, hydrated)
			continue
		}
		targets, resolved, err := hydrateDiagnosticRelayResolvedTargets(ctx, p.cache, candidate.dialAddress, hydrated.relayPaths, hydrated.relayChain, p.relayProvider)
		if err == nil && resolved {
			keptResolved := make([]httpResolvedCandidate, 0, len(targets))
			for _, target := range targets {
				keptResolved = append(keptResolved, httpResolvedCandidate{
					label:       probeBackendLabel(candidate.targetURL, target.Address),
					dialAddress: target.Address,
					relayChain:  target.RelayChain,
				})
			}
			for index, resolved := range keptResolved {
				expanded := hydrated
				expanded.resolvedCandidates = append([]httpResolvedCandidate(nil), keptResolved...)
				expanded.backendLabel = resolved.label
				expanded.dialAddress = resolved.dialAddress
				expanded.relayChain = append([]int(nil), resolved.relayChain...)
				expanded.relayPaths = append([]relayplan.Path(nil), targets[index].RelayPaths...)
				out = append(out, expanded)
			}
			continue
		}
		out = append(out, hydrated)
	}
	return out, nil
}

func httpRelayProbeTarget(candidate httpProbeCandidate) string {
	if candidate.relayProbeTarget != "" {
		return candidate.relayProbeTarget
	}
	return candidate.dialAddress
}

func resolveProbeAddress(fallback string, selected string) string {
	if trimmed := strings.TrimSpace(selected); trimmed != "" {
		return trimmed
	}
	return fallback
}

func httpProbeLabelForAddress(candidate httpProbeCandidate, address string) string {
	for _, resolved := range candidate.resolvedCandidates {
		if strings.EqualFold(resolved.dialAddress, address) {
			return resolved.label
		}
	}
	if address != "" {
		return probeBackendLabel(candidate.targetURL, address)
	}
	return candidate.backendLabel
}

type diagnosticRelaySelection struct {
	address string
	path    []int
}

func (p *HTTPProber) clientForCandidate(rule model.HTTPRule, relayListeners []model.RelayListener, candidate httpProbeCandidate) (*http.Client, func() diagnosticRelaySelection, error) {
	baseTransport, ok := p.httpClient.Transport.(*http.Transport)
	if !ok || baseTransport == nil {
		baseTransport = http.DefaultTransport.(*http.Transport).Clone()
	} else {
		baseTransport = baseTransport.Clone()
	}
	selected := diagnosticRelaySelection{}

	if ruleUsesHTTPRelay(rule) {
		if p.relayProvider == nil {
			return nil, nil, fmt.Errorf("relay provider is required")
		}
		paths := candidate.relayPaths
		if len(paths) == 0 {
			var err error
			paths, err = resolveDiagnosticHTTPRelayPaths(rule, relayListeners, candidate.dialAddress)
			if err != nil {
				return nil, nil, err
			}
		}
		racer := relayplan.Racer{Dialer: diagnosticRelayPathDialer{provider: p.relayProvider}, Cache: p.cache, Concurrency: 3, MaxPaths: 32}
		baseTransport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
			requestPaths := cloneDiagnosticRelayPaths(paths)
			for i := range requestPaths {
				requestPaths[i].Key = relayplan.PathKey("relay_path", requestPaths[i].IDs, candidate.dialAddress)
			}
			result, err := racer.Race(ctx, relayplan.Request{
				Network: network,
				Target:  candidate.dialAddress,
				Paths:   requestPaths,
			})
			if err != nil {
				return nil, err
			}
			selected = diagnosticRelaySelection{
				address: result.DialResult.SelectedAddress,
				path:    append([]int(nil), result.Selected.IDs...),
			}
			return result.Conn, nil
		}
	} else {
		dialer := &net.Dialer{Timeout: p.timeout}
		baseTransport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, candidate.dialAddress)
		}
	}

	return &http.Client{
		Timeout:   p.timeout,
		Transport: baseTransport,
	}, func() diagnosticRelaySelection {
		return selected
	}, nil
}

func httpPortWithDefault(target *url.URL) int {
	if target == nil {
		return 0
	}
	if port := target.Port(); port != "" {
		value, _ := strconv.Atoi(port)
		return value
	}
	if strings.EqualFold(target.Scheme, "https") {
		return 443
	}
	return 80
}

func ruleUsesHTTPRelay(rule model.HTTPRule) bool {
	return len(rule.RelayLayers) > 0
}

func resolveHTTPRelayHops(rule model.HTTPRule, relayListeners []model.RelayListener) ([]relay.Hop, error) {
	paths, err := resolveDiagnosticHTTPRelayPaths(rule, relayListeners, "")
	if err != nil || len(paths) == 0 {
		return nil, err
	}
	return paths[0].Hops, nil
}

func resolveDiagnosticHTTPRelayPaths(rule model.HTTPRule, relayListeners []model.RelayListener, target string) ([]relayplan.Path, error) {
	return resolveDiagnosticRelayPaths(fmt.Sprintf("http rule %q", rule.FrontendURL), nil, rule.RelayLayers, relayListeners, target)
}

type diagnosticRelayPathDialer struct {
	provider relay.TLSMaterialProvider
}

func (d diagnosticRelayPathDialer) DialPath(ctx context.Context, req relayplan.Request, path relayplan.Path) (net.Conn, relay.DialResult, error) {
	return diagnosticRelayDialWithResult(ctx, req.Network, req.Target, path.Hops, d.provider, req.Options...)
}

func cloneDiagnosticRelayPaths(paths []relayplan.Path) []relayplan.Path {
	return relayroute.ClonePaths(paths)
}
