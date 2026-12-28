package policy

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/observability"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/hostapi"
	"github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

const (
	maxGenerationStateEntries = 131072
	maxGenerationStateBytes   = 32 << 20
	maxInstanceStateEntries   = 32768
	maxInstanceStateBytes     = 8 << 20
	maxStateKeyBytes          = 256
	maxStateValueBytes        = 4096
)

type generationState struct {
	atomic *hostapi.AtomicState
}

func newGenerationState(clocks ...*hostapi.MonotonicClock) *generationState {
	var clock *hostapi.MonotonicClock
	if len(clocks) > 0 {
		clock = clocks[0]
	}
	state, err := hostapi.NewAtomicStateWithClock(hostapi.AtomicStateLimits{
		TotalEntries:     maxGenerationStateEntries,
		NamespaceEntries: maxInstanceStateEntries,
		TotalBytes:       maxGenerationStateBytes,
		NamespaceBytes:   maxInstanceStateBytes,
		KeyBytes:         maxStateKeyBytes,
		ValueBytes:       maxStateValueBytes,
	}, clock)
	if err != nil {
		panic(err)
	}
	return &generationState{atomic: state}
}

func (state *generationState) get(instanceID, key string) ([]byte, bool) {
	if state == nil || state.atomic == nil {
		return nil, false
	}
	return state.atomic.Get(instanceID, key)
}

func (state *generationState) listByPrefix(instanceID, prefix string, limit int) ([]hostapi.AtomicStateEntry, bool) {
	if state == nil || state.atomic == nil {
		return nil, false
	}
	return state.atomic.ListByPrefix(instanceID, prefix, limit)
}

func (state *generationState) delete(instanceID, key string) bool {
	if state == nil || state.atomic == nil {
		return false
	}
	return state.atomic.Delete(instanceID, key)
}

func (state *generationState) put(instanceID, key string, value []byte) error {
	if len(key) == 0 || len(key) > maxStateKeyBytes {
		return resourceExhausted("state-key-budget", "state key is missing or too large")
	}
	if len(value) > maxStateValueBytes {
		return resourceExhausted("state-value-budget", "state value is too large")
	}
	if state == nil || state.atomic == nil {
		return errors.New("generation state is unavailable")
	}
	if err := state.atomic.Put(instanceID, key, value); err != nil {
		return mapAtomicStateError(err)
	}
	return nil
}

func (state *generationState) compareAndSwap(instanceID, key string, expectedPresent bool, expectedValue, newValue []byte, ttl time.Duration) (bool, []byte, bool, error) {
	if len(key) == 0 || len(key) > maxStateKeyBytes {
		return false, nil, false, resourceExhausted("state-key-budget", "state key is missing or too large")
	}
	if len(expectedValue) > maxStateValueBytes || len(newValue) > maxStateValueBytes {
		return false, nil, false, resourceExhausted("state-value-budget", "state value is too large")
	}
	if state == nil || state.atomic == nil {
		return false, nil, false, errors.New("generation state is unavailable")
	}
	swapped, current, currentPresent, err := state.atomic.CompareAndSwapValue(instanceID, key, expectedPresent, expectedValue, newValue, ttl)
	if err != nil {
		return false, current, currentPresent, mapAtomicStateError(err)
	}
	return swapped, current, currentPresent, nil
}

func mapAtomicStateError(err error) error {
	if errors.Is(err, hostapi.ErrAtomicStateCapacity) {
		return resourceExhausted("state-capacity", "atomic state capacity exhausted")
	}
	if errors.Is(err, hostapi.ErrAtomicStateInvalid) {
		return resourceExhausted("state-key-budget", "state key or value exceeds its bound")
	}
	return err
}

type requestHost struct {
	datasets          *DatasetGeneration
	checkFailure      string
	input             Input
	generationID      string
	instanceID        string
	policyID          string
	stage             model.PolicyStage
	state             *generationState
	observer          observability.Observer
	eventOutbox       *PolicyEventOutbox
	bufferEvents      bool
	signals           []policySignal
	pendingEvents     []model.PluginPolicyEventReport
	emittedEventIDs   []string
	clock             *hostapi.MonotonicClock
	authorizer        *hostapi.Authorizer
	capabilityAuditor hostapi.Auditor
}

func (host *requestHost) ReadField(ctx context.Context, name string) ([]byte, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "clock.monotonic_ns" {
		if err := host.authorizeCapability(ctx, pluginsdk.CapabilityPolicyMonotonicClock); err != nil {
			return nil, err
		}
		if host.clock == nil {
			host.clock = hostapi.NewMonotonicClock()
		}
		return []byte(strconv.FormatInt(host.clock.NowNanoseconds(), 10)), nil
	}
	if !host.granted(inspectScope(host.input.extensionPoint)) {
		return nil, permissionDenied("request field access is not granted")
	}
	if strings.HasPrefix(name, "source.") {
		if _, err := hostapi.NewTrustedSource(host.input.metadata.source, host.input.metadata.peer, string(host.input.metadata.kind), host.input.metadata.authorized); err != nil {
			return nil, permissionDenied("trusted source metadata is unavailable")
		}
		if err := host.authorizeCapability(ctx, pluginsdk.CapabilityPolicyTrustedSource); err != nil {
			return nil, err
		}
	}
	var value string
	switch name {
	case "source.ip":
		value = host.input.metadata.source.Addr().String()
	case "source.port":
		value = strconv.Itoa(int(host.input.metadata.source.Port()))
	case "source.kind":
		value = string(host.input.metadata.kind)
	case "source.peer_ip":
		value = host.input.metadata.peer.Addr().String()
	case "source.peer_port":
		value = strconv.Itoa(int(host.input.metadata.peer.Port()))
	case "body.complete":
		value = strconv.FormatBool(host.input.body.complete)
	case "body.skip_reason":
		value = string(host.input.body.skipReason)
	default:
		field, ok := host.input.fields[name]
		if !ok {
			return nil, nil
		}
		return clonePresentBytes(field), nil
	}
	return []byte(value), nil
}

func (host *requestHost) ReadNormalizedHTTP(ctx context.Context) (pluginsdk.PolicyNormalizedHTTP, error) {
	if host.input.extensionPoint != ExtensionHTTP || !host.granted("http.inspect") {
		return pluginsdk.PolicyNormalizedHTTP{}, permissionDenied("normalized HTTP access is not granted")
	}
	if _, err := hostapi.NewTrustedSource(host.input.metadata.source, host.input.metadata.peer, string(host.input.metadata.kind), host.input.metadata.authorized); err != nil {
		return pluginsdk.PolicyNormalizedHTTP{}, permissionDenied("trusted source metadata is unavailable")
	}
	if err := host.authorizeCapability(ctx, pluginsdk.CapabilityPolicyTrustedSource); err != nil {
		return pluginsdk.PolicyNormalizedHTTP{}, err
	}

	headerNames := make([]string, 0, len(host.input.fields))
	for name := range host.input.fields {
		if strings.HasPrefix(name, FieldRequestHeaderPrefix) {
			headerNames = append(headerNames, name)
		}
	}
	sort.Strings(headerNames)
	var headers []byte
	for _, name := range headerNames {
		if len(headers) != 0 {
			headers = append(headers, '\n')
		}
		headers = append(headers, strings.TrimPrefix(name, FieldRequestHeaderPrefix)...)
		headers = append(headers, ':')
		headers = append(headers, host.input.fields[name]...)
	}

	return pluginsdk.PolicyNormalizedHTTP{
		Path:                       clonePresentBytes(host.input.fields[FieldRequestPath]),
		Query:                      clonePresentBytes(host.input.fields[FieldRequestQuery]),
		Headers:                    headers,
		TrustedSource:              []byte(host.input.metadata.source.Addr().String()),
		TrustedSourceAuthenticated: host.input.metadata.authorized,
		BodyWindowComplete:         host.input.body.complete,
		BodyWindowLength:           uint32(len(host.input.body.prefix)),
		Method:                     clonePresentBytes(host.input.fields[FieldRequestMethod]),
	}, nil
}

func (host *requestHost) ReadBodyWindow(_ context.Context, offset, length uint32) ([]byte, error) {
	if !host.granted(inspectScope(host.input.extensionPoint)) {
		return nil, permissionDenied("request body access is not granted")
	}
	if length == 0 || uint64(offset) >= uint64(len(host.input.body.prefix)) {
		return nil, nil
	}
	end := uint64(offset) + uint64(length)
	if end > uint64(len(host.input.body.prefix)) {
		end = uint64(len(host.input.body.prefix))
	}
	return append([]byte(nil), host.input.body.prefix[int(offset):int(end)]...), nil
}

func (host *requestHost) StateGet(ctx context.Context, key string) ([]byte, bool, error) {
	if !host.granted("policy.read") {
		return nil, false, permissionDenied("policy state read is not granted")
	}
	// nre:policy/v1 shipped StateGet under policy.read. A signed declaration of
	// policy.atomic-state is the additive feature negotiation which opts a
	// package into the stronger dual declaration/grant/audit boundary; packages
	// without that declaration retain the v1 authorization contract.
	if host.declaresCapability(pluginsdk.CapabilityPolicyAtomicState) {
		if err := host.authorizeCapability(ctx, pluginsdk.CapabilityPolicyAtomicState); err != nil {
			return nil, false, err
		}
	}
	if len(key) == 0 || len(key) > maxStateKeyBytes {
		return nil, false, resourceExhausted("state-key-budget", "state key is missing or too large")
	}
	if host.state == nil {
		return nil, false, errors.New("generation state is unavailable")
	}
	value, ok := host.state.get(host.instanceID, key)
	return value, ok, nil
}

func (host *requestHost) StatePut(ctx context.Context, key string, value []byte) error {
	if !host.granted("policy.write") {
		return permissionDenied("policy state write is not granted")
	}
	if host.declaresCapability(pluginsdk.CapabilityPolicyAtomicState) {
		if err := host.authorizeCapability(ctx, pluginsdk.CapabilityPolicyAtomicState); err != nil {
			return err
		}
	}
	if host.state == nil {
		return errors.New("generation state is unavailable")
	}
	return host.state.put(host.instanceID, key, value)
}

func (host *requestHost) MonotonicNow(ctx context.Context) (uint64, error) {
	if err := host.authorizeCapability(ctx, pluginsdk.CapabilityPolicyMonotonicClock); err != nil {
		return 0, err
	}
	if host.clock == nil {
		host.clock = hostapi.NewMonotonicClock()
	}
	now := host.clock.NowNanoseconds()
	if now < 0 {
		return 0, nil
	}
	return uint64(now), nil
}

func (host *requestHost) StateCompareAndSwap(ctx context.Context, request pluginsdk.PolicyStateCASRequest) (pluginsdk.PolicyStateCASResponse, error) {
	if err := host.authorizeCapability(ctx, pluginsdk.CapabilityPolicyAtomicState); err != nil {
		return pluginsdk.PolicyStateCASResponse{}, err
	}
	if host.state == nil {
		return pluginsdk.PolicyStateCASResponse{}, errors.New("generation state is unavailable")
	}
	var ttl time.Duration
	if request.TTLMilliseconds > 0 {
		const maxMillis = uint64(math.MaxInt64 / int64(time.Millisecond))
		ms := request.TTLMilliseconds
		if ms > maxMillis {
			ms = maxMillis
		}
		ttl = time.Duration(ms) * time.Millisecond
	}
	swapped, current, currentPresent, err := host.state.compareAndSwap(
		host.instanceID,
		request.Key,
		request.ExpectedPresent,
		request.ExpectedValue,
		request.NewValue,
		ttl,
	)
	if err != nil {
		return pluginsdk.PolicyStateCASResponse{}, err
	}
	return pluginsdk.PolicyStateCASResponse{
		Swapped:        swapped,
		CurrentPresent: currentPresent,
		CurrentValue:   current,
	}, nil
}

func (host *requestHost) EmitEvent(ctx context.Context, event pluginsdk.PolicySecurityEvent) error {
	if !host.granted("event.emit") {
		return permissionDenied("policy event emission is not granted")
	}
	if err := event.Validate(); err != nil {
		return err
	}
	if event.Code == pluginsdk.PolicySecurityEventCodeIPCheckFailure || event.Code == pluginsdk.PolicySecurityEventCodeRoutingFailure {
		reason := "guest-failure"
		switch event.Reason {
		case pluginsdk.PolicySecurityEventReasonSourceUnauthenticated:
			reason = "source-unavailable"
		case pluginsdk.PolicySecurityEventReasonDatasetUnavailable:
			reason = "dataset-unavailable"
		case pluginsdk.PolicySecurityEventReasonClassificationMissing:
			reason = "classification-missing"
		case pluginsdk.PolicySecurityEventReasonBudgetExceeded:
			reason = "budget-exceeded"
		case pluginsdk.PolicySecurityEventReasonRevoked:
			reason = "revoked"
		}
		host.checkFailure = reason
	}
	host.signal(ctx, policySignal{security: event})
	host.recordPolicyEvent(event)
	return nil
}

func (host *requestHost) recordPolicyEvent(event pluginsdk.PolicySecurityEvent) {
	if host == nil || strings.TrimSpace(host.stage.PluginID) == "" {
		return
	}
	outbox := host.eventOutbox
	if outbox == nil {
		outbox = defaultPolicyEventOutbox
	}
	reason := ""
	if event.Reason != pluginsdk.PolicySecurityEventReasonNone {
		reason = event.Reason.String()
	}
	domainSource := ""
	if event.DomainSource != pluginsdk.PolicyDomainSourceUnspecified {
		domainSource = event.DomainSource.String()
	}
	ruleID := ""
	if event.RuleIndex > 0 {
		ruleID = strconv.FormatUint(uint64(event.RuleIndex), 10)
	}
	sourceAddr := ""
	if host.input.metadata.source.Addr().IsValid() {
		sourceAddr = host.input.metadata.source.Addr().Unmap().String()
	}
	action := event.Action.String()
	report := model.PluginPolicyEventReport{
		PluginID:            host.stage.PluginID,
		InstanceID:          host.instanceID,
		GenerationID:        host.generationID,
		PolicyID:            host.policyID,
		EntryID:             host.input.entryID,
		Site:                string(host.input.fields[FieldRequestHost]),
		Path:                string(host.input.fields[FieldRequestPath]),
		Method:              string(host.input.fields[FieldRequestMethod]),
		SourceAddress:       sourceAddr,
		Code:                event.Code.String(),
		Action:              action,
		Disposition:         action,
		Reason:              reason,
		DomainSource:        domainSource,
		RuleIndex:           event.RuleIndex,
		RuleID:              ruleID,
		RequestID:           host.input.requestID,
		DatasetIndex:        event.DatasetIndex,
		ClassificationIndex: event.ClassificationIndex,
		OutboundIndex:       event.OutboundIndex,
		CreatedAt:           time.Now().UTC(),
	}
	if host.bufferEvents {
		host.pendingEvents = append(host.pendingEvents, report)
		return
	}
	eventID := outbox.Enqueue(report)
	if eventID != "" {
		host.emittedEventIDs = append(host.emittedEventIDs, eventID)
	}
}

func (host *requestHost) flushPolicyEvents(payload []byte) (policyEventPayloadDetail, bool, string) {
	return host.flushPolicyEventsWithDisposition(payload, "")
}

func (host *requestHost) flushPolicyEventsWithDisposition(payload []byte, disposition string) (policyEventPayloadDetail, bool, string) {
	var (
		detail    policyEventPayloadDetail
		hasDetail bool
	)
	if len(payload) > 0 {
		detail, hasDetail = parsePolicyEventPayload(payload)
	}
	if host == nil {
		return detail, hasDetail, ""
	}
	outbox := host.eventOutbox
	if outbox == nil {
		outbox = defaultPolicyEventOutbox
	}
	if len(host.pendingEvents) > 0 {
		pending := host.pendingEvents
		host.pendingEvents = nil
		for index := range pending {
			if hasDetail {
				applyPolicyEventDetail(&pending[index], detail)
			}
			if disposition != "" {
				pending[index].Disposition = disposition
			}
			eventID := outbox.Enqueue(pending[index])
			if eventID != "" {
				host.emittedEventIDs = append(host.emittedEventIDs, eventID)
			}
		}
	} else if !host.bufferEvents && hasDetail && len(host.emittedEventIDs) > 0 {
		outbox.Enrich(host.emittedEventIDs, detail)
	}
	firstEventID := ""
	if len(host.emittedEventIDs) > 0 {
		firstEventID = host.emittedEventIDs[0]
	}
	return detail, hasDetail, firstEventID
}

func (host *requestHost) enrichPolicyEvents(payload []byte) {
	_, _, _ = host.flushPolicyEvents(payload)
}

func (host *requestHost) AddMetric(ctx context.Context, name string, delta int64) error {
	if !host.granted("event.emit") {
		return permissionDenied("policy metric emission is not granted")
	}
	name = canonicalSignalName(name)
	if _, ok := observability.PolicyGuestMetric(name); !ok {
		return errors.New("policy metric name is not in the host catalog")
	}
	host.signal(ctx, policySignal{metric: name, delta: delta})
	return nil
}

func (host *requestHost) granted(scope string) bool {
	if host == nil || scope == "" {
		return false
	}
	for _, granted := range host.stage.GrantedScopes {
		if granted == scope {
			return true
		}
	}
	return false
}

func (host *requestHost) declaresCapability(capability pluginsdk.HostCapability) bool {
	if host == nil {
		return false
	}
	for _, declared := range host.stage.DeclaredScopes {
		if declared == string(capability) {
			return true
		}
	}
	return false
}

func (host *requestHost) authorizeCapability(ctx context.Context, capability pluginsdk.HostCapability) error {
	if host == nil {
		return permissionDenied("plugin Host API is unavailable")
	}
	if host.authorizer == nil {
		quota, _ := hostapi.NewCallQuota(128)
		actor := pluginsdk.HostActor{ID: host.stage.PluginID, ResourceGroupID: host.stage.ResourceGroupID}
		target := pluginsdk.HostTarget{Kind: "plugin.instance", ID: host.instanceID, ResourceGroupID: host.stage.ResourceGroupID}
		host.authorizer = &hostapi.Authorizer{
			PluginID: host.stage.PluginID, InstanceID: host.instanceID, Generation: host.generationID,
			Declared: capabilityProjection(host.stage.DeclaredScopes), Granted: capabilityProjection(host.stage.GrantedScopes),
			Actor: actor, ActorCapabilities: capabilityProjection(host.stage.GrantedScopes), Targets: []pluginsdk.HostTarget{target},
			Quota: quota, Auditor: host.capabilityAuditor,
		}
	}
	call := pluginsdk.HostCapabilityCall{
		PluginID: host.stage.PluginID, InstanceID: host.instanceID, Generation: host.generationID,
		Capability: capability, Actor: host.authorizer.Actor, Target: host.authorizer.Targets[0], QuotaMetric: "host.calls", QuotaUnits: 1,
	}
	if err := host.authorizer.Authorize(ctx, call); err != nil {
		return permissionDenied("plugin Host API capability is denied")
	}
	return nil
}

func capabilityProjection(scopes []string) []pluginsdk.HostCapability {
	result := make([]pluginsdk.HostCapability, 0, len(scopes))
	for _, scope := range scopes {
		capability := pluginsdk.HostCapability(scope)
		if capability.Validate() != nil {
			continue
		}
		found := false
		for _, existing := range result {
			found = found || existing == capability
		}
		if !found {
			result = append(result, capability)
		}
	}
	return result
}

func inspectScope(extensionPoint string) string {
	if extensionPoint == ExtensionHTTP {
		return "http.inspect"
	}
	if extensionPoint == ExtensionL4 {
		return "l4.inspect"
	}
	return ""
}

func permissionDenied(message string) error {
	return &pluginsdk.RuntimeError{Code: pluginsdk.ErrorPermissionDenied, Message: message}
}

func resourceExhausted(code, message string) error {
	return BudgetErrorFor(pluginsdk.BudgetDimensionState, code, &pluginsdk.RuntimeError{Code: pluginsdk.ErrorResourceExhausted, Message: message})
}

// Hold only validated guest values until evaluation returns. A slow logger
// (including first-use local time initialization) must not consume the
// guest's execution deadline. Keep delivery synchronous and in call order.
type policySignal struct {
	security pluginsdk.PolicySecurityEvent
	metric   string
	delta    int64
}

func (host *requestHost) signal(ctx context.Context, signal policySignal) {
	if host == nil || host.observer == nil {
		return
	}
	if !host.bufferEvents {
		host.observe(ctx, signal)
		return
	}
	// Bound temporary storage even for a guest repeatedly emitting metrics.
	// Excess batches apply backpressure without dropping observations.
	if len(host.signals) == 128 {
		host.flushSignals(ctx)
	}
	host.signals = append(host.signals, signal)
}

func (host *requestHost) flushSignals(ctx context.Context) {
	for _, signal := range host.signals {
		host.observe(ctx, signal)
	}
	host.signals = host.signals[:0]
}

func (host *requestHost) observe(ctx context.Context, signal policySignal) {
	event := observability.Event{Outcome: "observed"}
	if signal.metric != "" {
		event.Name, event.Reason = observability.PolicyHostMetric, signal.metric
		event.GuestMetric, event.MetricDelta = signal.metric, signal.delta
	} else {
		event.Name, event.Reason = observability.PolicyHostEvent, signal.security.Code.String()
		event.SecurityCode, event.SecurityAction = event.Reason, signal.security.Action.String()
		event.SecurityTemplate = signal.security.Template()
	}
	event.PluginID = host.stage.PluginID
	event.InstanceID = host.instanceID
	event.GenerationID = host.generationID
	event.PolicyID = host.policyID
	event.PolicyStage = string(host.stage.Kind)
	event.RequestID = host.input.requestID
	event.Source = host.input.metadata.source.Addr().String()
	event.SourceKind = string(host.input.metadata.kind)
	event.NodeLocal = host.stage.Kind == model.PolicyKindRate
	observeEvent(ctx, host.observer, event)
}

func canonicalSignalName(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > 96 {
		return ""
	}
	for _, char := range value {
		if (char >= 'a' && char <= 'z') || (char >= '0' && char <= '9') || char == '.' || char == '-' || char == '_' {
			continue
		}
		return ""
	}
	if strings.Contains(value, "token") || strings.Contains(value, "secret") || strings.Contains(value, "password") || strings.Contains(value, "payload") {
		return ""
	}
	return value
}

func (host *requestHost) String() string {
	return fmt.Sprintf("policy host %s/%s", host.policyID, host.instanceID)
}

var (
	_ Host                               = (*requestHost)(nil)
	_ pluginsdk.PolicyMonotonicClockHost = (*requestHost)(nil)
	_ pluginsdk.PolicyAtomicStateHost    = (*requestHost)(nil)
)
