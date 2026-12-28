package policy

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/observability"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/hostapi"
	"github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

type GenerationEvaluator struct {
	datasets          *DatasetGeneration
	generationID      string
	policies          map[string]model.PluginPolicy
	webBodyLimits     map[string]int
	modules           ModuleEvaluator
	observer          observability.Observer
	state             *generationState
	clock             *hostapi.MonotonicClock
	capabilityAuditor hostapi.Auditor
	eventOutbox       *PolicyEventOutbox
}

func NewGenerationEvaluator(generationID string, definitions []model.PluginPolicy, modules ModuleEvaluator, observer observability.Observer) (*GenerationEvaluator, error) {
	generationID = strings.TrimSpace(generationID)
	if generationID == "" {
		return nil, errors.New("policy generation id is required")
	}
	policies := make(map[string]model.PluginPolicy, len(definitions))
	instances := make(StageDefinitions)
	var webBodyLimits map[string]int
	for _, definition := range definitions {
		cloned, err := validateAndClonePolicy(definition)
		if err != nil {
			return nil, fmt.Errorf("policy %q: %w", definition.ID, err)
		}
		if _, exists := policies[cloned.ID]; exists {
			return nil, fmt.Errorf("duplicate policy id %q", cloned.ID)
		}
		for _, stage := range cloned.Stages {
			added, err := instances.Add(stage)
			if err != nil {
				return nil, err
			}
			if added && supportsWebBodyLimit(stage) {
				if webBodyLimits == nil {
					webBodyLimits = make(map[string]int)
				}
				webBodyLimits[stage.InstanceID] = webBodyLimit(stage.Config, 8192)
			}
		}
		policies[cloned.ID] = cloned
	}
	if observer == nil {
		observer = observability.Default()
	}
	capabilityAuditor, _ := observer.(hostapi.Auditor)
	clock := hostapi.NewMonotonicClock()
	return &GenerationEvaluator{
		generationID:      generationID,
		policies:          policies,
		webBodyLimits:     webBodyLimits,
		modules:           modules,
		observer:          observer,
		state:             newGenerationState(clock),
		clock:             clock,
		capabilityAuditor: capabilityAuditor,
	}, nil
}

func (e *GenerationEvaluator) Evaluate(ctx context.Context, ref *model.PolicyRef, input Input) Decision {
	return e.evaluate(ctx, ref, input, nil)
}

func (e *GenerationEvaluator) evaluate(ctx context.Context, ref *model.PolicyRef, input Input, projectHTTP func(int) Input) Decision {
	if ctx == nil {
		ctx = context.Background()
	}
	if ref == nil || strings.TrimSpace(ref.ID) == "" {
		return Decision{Action: ActionAllow}
	}
	if !canonicalIdentity(ref.ID) {
		return unavailableDecision("", "invalid-policy-ref")
	}
	if e == nil || input.extensionPoint == "" {
		return unavailableDecision(strings.TrimSpace(ref.ID), "invalid-input")
	}
	policyID := strings.TrimSpace(ref.ID)
	definition, ok := e.policies[policyID]
	if !ok {
		e.observe(ctx, observability.PolicyRejection, "denied", model.PolicyStage{}, policyID, "missing-policy", 0)
		return unavailableDecision(policyID, "missing-policy")
	}
	if input.extensionPoint == ExtensionL4 && containsStage(definition.Stages, model.PolicyKindWAF) {
		e.observe(ctx, observability.PolicyRejection, "denied", model.PolicyStage{}, policyID, "waf-not-supported-on-l4", 0)
		return unavailableDecision(policyID, "waf-not-supported-on-l4")
	}
	if err := validateEntryModeBindings(ref, definition); err != nil {
		return unavailableDecision(policyID, "invalid-mode-binding")
	}
	envelope, err := resolveEntryOverlays(ref, definition)
	if err != nil {
		return unavailableDecision(policyID, "invalid-overlay")
	}

	decision := Decision{Action: ActionAllow, PolicyID: policyID}
	for index, stage := range definition.Stages {
		projection, modeErr := stageModeProjection(stage, ref)
		if modeErr != nil {
			return unavailableDecision(policyID, "invalid-mode-binding")
		}
		payload, overlayErr := selectedStageOverlay(envelope, projection)
		if overlayErr != nil {
			return unavailableDecision(policyID, "invalid-overlay")
		}
		// The integrated IP check can finish before the first upload byte.
		// Only prepare the full HTTP input once, after validating the selected
		// overlay and outside the guest deadline. Other stages keep the full
		// host window, including any rate stage preceding Web inspection.
		if projectHTTP != nil {
			if index == 0 && integratedIP(stage) {
				input = projectHTTP(0)
			} else {
				limit := MaxWAFHTTPBodyWindowBytes
				if stage.Kind == model.PolicyKindWAF {
					if configured := e.webBodyLimits[stage.InstanceID]; configured > 0 {
						limit = webBodyLimit(payload, configured)
					}
				}
				input = projectHTTP(limit)
				projectHTTP = nil
			}
		}
		typed := projection.Settings.Handling != pluginsdk.PolicyModeHandlingLegacy
		requestHost := &requestHost{
			input:             input,
			datasets:          e.datasets,
			generationID:      e.generationID,
			instanceID:        stage.InstanceID,
			policyID:          definition.ID,
			stage:             stage,
			state:             e.state,
			observer:          e.observer,
			eventOutbox:       e.eventOutbox,
			bufferEvents:      true,
			clock:             e.clock,
			capabilityAuditor: e.capabilityAuditor,
		}
		deadline := time.Duration(stage.ResourceBudget.TimeoutMS) * time.Millisecond
		stageCtx, cancel := context.WithTimeout(ctx, deadline)
		started := time.Now()
		var response ModuleResponse
		var err error
		preflight := input.preflightFailure
		if !input.metadata.authorized && preflight == "" {
			preflight = "source-unavailable"
		}
		if preflight != "" {
			if !typed {
				cancel()
				if preflight == "source-unavailable" {
					preflight = "invalid-source"
				}
				return unavailableDecision(policyID, preflight)
			}
			requestHost.checkFailure = preflight
		} else if !containsString(stage.ExtensionPoints, input.extensionPoint) {
			err = RuntimeError("extension-point-unavailable", nil)
		} else if e.modules == nil {
			err = RuntimeError("runtime-unavailable", nil)
		} else {
			response, err = e.modules.Evaluate(stageCtx, ModuleRequest{
				GenerationID:   e.generationID,
				PolicyID:       stage.PolicyID,
				PolicyKind:     stage.Kind,
				InstanceID:     stage.InstanceID,
				ExtensionPoint: input.extensionPoint,
				RequestID:      input.requestID,
				Payload:        payload,
				Budget:         stage.ResourceBudget,
				Host:           requestHost,
			})
		}
		cancel()
		var payloadToFlush []byte
		if err == nil && len(response.Payload) > 0 {
			payloadToFlush = response.Payload
		}
		duration := time.Since(started)
		requestHost.flushSignals(ctx)
		if typed {
			check := pluginsdk.PolicyCheckResult{Outcome: pluginsdk.PolicyCheckAllow}
			if requestHost.checkFailure != "" {
				check = pluginsdk.PolicyCheckResult{Outcome: pluginsdk.PolicyCheckError, Failure: requestHost.checkFailure}
			} else if err != nil {
				check = pluginsdk.PolicyCheckResult{Outcome: pluginsdk.PolicyCheckError, Failure: "guest-failure"}
				if failureKind(err) == FailureBudget {
					check.Failure = "budget-exceeded"
				}
			} else if response.Action == ActionDeny {
				check.Outcome = pluginsdk.PolicyCheckDeny
			} else if response.Action != ActionAllow {
				check = pluginsdk.PolicyCheckResult{Outcome: pluginsdk.PolicyCheckError, Failure: "invalid-result"}
			}
			applied, modeErr := pluginsdk.ApplyPolicyMode(projection, check, decision.Action == ActionDeny)
			if modeErr != nil {
				return unavailableDecision(policyID, "invalid-mode-result")
			}
			// Keep the raw guest action for diagnostics. The disposition must
			// describe what the host actually did after applying entry mode.
			disposition := string(ActionAllow)
			if applied.Denied {
				disposition = string(ActionDeny)
			} else if applied.WouldDeny || applied.CheckFailed {
				disposition = string(ActionObserve)
			}
			detail, hasDetail, emittedEventID := requestHost.flushPolicyEventsWithDisposition(payloadToFlush, disposition)
			decision.Observed = decision.Observed || applied.WouldDeny || applied.CheckFailed
			decision.Degraded = decision.Degraded || applied.CheckFailed
			if applied.CheckFailed {
				decision.Reason = applied.Failure
				e.observe(ctx, observability.PolicyDegraded, "check-failed", stage, policyID, applied.Failure, duration)
			} else {
				e.observe(ctx, observability.PolicyEvaluation, map[bool]string{true: "would-deny", false: "checked"}[applied.WouldDeny], stage, policyID, "", duration)
			}
			if applied.Denied {
				status := denyStatus(input.extensionPoint, stage.Kind)
				reason := "policy-deny"
				if applied.CheckFailed {
					status = unavailableStatus(decision)
					reason = applied.Failure
				}
				result := Decision{Action: ActionDeny, StatusCode: status, Stage: stage.Kind, PolicyID: policyID, Reason: reason, Observed: decision.Observed, Degraded: decision.Degraded}
				if !applied.CheckFailed {
					applyPolicyDecisionMeta(&result, input.extensionPoint, detail, hasDetail, emittedEventID, input.requestID)
				}
				e.observe(ctx, observability.PolicyRejection, "denied", stage, policyID, reason, duration)
				return result
			}
			continue
		}
		detail, hasDetail, emittedEventID := requestHost.flushPolicyEvents(payloadToFlush)
		if err != nil {
			failed := e.handleFailure(ctx, definition.ID, stage, failureKind(err), failureCode(err), decision, duration)
			if failed.Action == ActionDeny {
				return failed
			}
			decision = failed
			continue
		}
		if !response.Action.valid() {
			failed := e.handleFailure(ctx, definition.ID, stage, FailureRuntime, "invalid-action", decision, duration)
			if failed.Action == ActionDeny {
				return failed
			}
			decision = failed
			continue
		}

		outcome := map[Action]string{ActionAllow: "allowed", ActionDeny: "denied", ActionObserve: "observed"}[response.Action]
		e.observe(ctx, observability.PolicyEvaluation, outcome, stage, definition.ID, "", duration)

		switch response.Action {
		case ActionDeny:
			status := denyStatus(input.extensionPoint, stage.Kind)
			result := Decision{Action: ActionDeny, StatusCode: status, Stage: stage.Kind, PolicyID: definition.ID, Reason: "policy-deny", Observed: decision.Observed, Degraded: decision.Degraded}
			applyPolicyDecisionMeta(&result, input.extensionPoint, detail, hasDetail, emittedEventID, input.requestID)
			e.observe(ctx, observability.PolicyRejection, "denied", stage, definition.ID, "policy-deny", duration)
			return result
		case ActionObserve:
			decision.Observed = true
		}
	}
	return decision
}

func (e *GenerationEvaluator) handleFailure(ctx context.Context, policyID string, stage model.PolicyStage, kind FailureKind, reason string, prior Decision, duration time.Duration) Decision {
	eventName := observability.PolicyDegraded
	if kind == FailureBudget {
		eventName = observability.PolicyBudget
	}
	e.observe(ctx, eventName, map[FailureKind]string{FailureBudget: "exhausted", FailureRuntime: "degraded"}[kind], stage, policyID, reason, duration)
	failureAction := stage.FailurePolicy.OnError
	if kind == FailureBudget {
		failureAction = stage.FailurePolicy.OnBudget
	}
	if failureAction == "fail-closed" {
		e.observe(ctx, observability.PolicyRejection, "denied", stage, policyID, reason, duration)
		return Decision{Action: ActionDeny, StatusCode: unavailableStatus(prior), Stage: stage.Kind, PolicyID: policyID, Reason: reason, Degraded: true, Observed: prior.Observed}
	}
	prior.Action = ActionAllow
	prior.PolicyID = policyID
	prior.Degraded = true
	prior.Reason = reason
	return prior
}

func (e *GenerationEvaluator) observe(ctx context.Context, name, outcome string, stage model.PolicyStage, policyID, reason string, duration time.Duration) {
	if e == nil || e.observer == nil {
		return
	}
	observeEvent(ctx, e.observer, observability.Event{
		Name: name, Outcome: outcome, GenerationID: e.generationID, Duration: duration,
		PluginID: stage.PluginID, InstanceID: stage.InstanceID, PolicyID: policyID,
		PolicyStage: string(stage.Kind), Reason: reason, NodeLocal: stage.Kind == model.PolicyKindRate,
	})
}

func validateAndClonePolicy(policy model.PluginPolicy) (model.PluginPolicy, error) {
	if !canonicalIdentity(policy.ID) {
		return model.PluginPolicy{}, errors.New("id is missing or non-canonical")
	}
	if policy.Revision <= 0 {
		return model.PluginPolicy{}, errors.New("revision must be positive")
	}
	if len(policy.Stages) == 0 || len(policy.Stages) > 3 {
		return model.PluginPolicy{}, errors.New("chain must contain one to three stages")
	}
	cloned := policy
	cloned.Stages = make([]model.PolicyStage, len(policy.Stages))
	lastOrder := -1
	for index, stage := range policy.Stages {
		order := stageOrder(stage.Kind)
		if order < 0 || order <= lastOrder {
			return model.PluginPolicy{}, errors.New("stages must be unique and ordered ip, rate, waf")
		}
		lastOrder = order
		if err := validateStage(stage); err != nil {
			return model.PluginPolicy{}, fmt.Errorf("stage %s: %w", stage.Kind, err)
		}
		cloned.Stages[index] = cloneStage(stage)
	}
	return cloned, nil
}

func validateStage(stage model.PolicyStage) error {
	if stage.PolicySettings != nil {
		if stage.PolicySettings.Validate() != nil || stage.PolicySettings.Settings.EntryMode != nil {
			return errors.New("invalid trusted instance policy settings")
		}
	}
	identities := []struct{ name, value string }{
		{"policy id", stage.PolicyID}, {"plugin id", stage.PluginID}, {"plugin version", stage.PluginVersion},
		{"instance id", stage.InstanceID}, {"package digest", stage.PackageDigest}, {"artifact path", stage.ArtifactPath},
		{"artifact digest", stage.ArtifactDigest}, {"signer key id", stage.SignerKeyID}, {"signer fingerprint", stage.SignerFingerprint},
	}
	for _, identity := range identities {
		if err := pluginsdk.ValidatePolicyIdentity(identity.value); err != nil {
			return fmt.Errorf("%s is missing or non-canonical: %w", identity.name, err)
		}
	}
	if err := pluginsdk.ValidatePolicyIdentity(stage.ResourceGroupID); err != nil {
		return fmt.Errorf("resource group id is missing or non-canonical: %w", err)
	}
	declared, err := canonicalScopeSet("declared scope", stage.DeclaredScopes)
	if err != nil {
		return err
	}
	granted, err := canonicalScopeSet("granted scope", stage.GrantedScopes)
	if err != nil {
		return err
	}
	for scope := range granted {
		if _, ok := declared[scope]; !ok {
			return fmt.Errorf("granted scope %q is absent from signed declarations", scope)
		}
	}
	if !stage.SignatureVerified {
		return errors.New("artifact signature verification evidence is required")
	}
	if stage.ABI != model.PolicyABIV1 {
		return fmt.Errorf("unsupported ABI %q", stage.ABI)
	}
	if len(stage.ExtensionPoints) == 0 {
		return errors.New("extension points are required")
	}
	for _, point := range stage.ExtensionPoints {
		if point != ExtensionHTTP && point != ExtensionL4 {
			return fmt.Errorf("unsupported extension point %q", point)
		}
		if stage.Kind == model.PolicyKindWAF && point != ExtensionHTTP {
			return errors.New("waf only supports http.request")
		}
	}
	if err := ValidatePolicyResourceBudget(stage.ResourceBudget); err != nil {
		return fmt.Errorf("resource budget exceeds the policy host contract: %w", err)
	}
	if !validFailureAction(stage.FailurePolicy.OnError, true) || !validFailureAction(stage.FailurePolicy.OnBudget, false) ||
		stage.FailurePolicy.Restart != "never" || stage.FailurePolicy.CoreFallback != "preserve" {
		return errors.New("failure policy is outside the policy isolation allowlist")
	}
	return nil
}

func cloneStage(stage model.PolicyStage) model.PolicyStage { return model.ClonePolicyStage(stage) }

func canonicalScopeSet(name string, scopes []string) (map[string]struct{}, error) {
	result := make(map[string]struct{}, len(scopes))
	for _, scope := range scopes {
		if err := pluginsdk.ValidatePolicyIdentity(scope); err != nil {
			return nil, fmt.Errorf("%s %q is non-canonical: %w", name, scope, err)
		}
		if _, duplicate := result[scope]; duplicate {
			return nil, fmt.Errorf("%s %q is duplicated", name, scope)
		}
		result[scope] = struct{}{}
	}
	return result, nil
}

func validFailureAction(action string, allowDegraded bool) bool {
	return action == "fail-open" || action == "fail-closed" || (allowDegraded && action == "degraded")
}

func canonicalIdentity(value string) bool {
	return pluginsdk.ValidatePolicyIdentity(value) == nil
}

func stageOrder(kind model.PolicyKind) int {
	switch kind {
	case model.PolicyKindIP:
		return 0
	case model.PolicyKindRate:
		return 1
	case model.PolicyKindWAF:
		return 2
	default:
		return -1
	}
}

func containsStage(stages []model.PolicyStage, kind model.PolicyKind) bool {
	for _, stage := range stages {
		if stage.Kind == kind {
			return true
		}
	}
	return false
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func failureCode(err error) string {
	var evaluationError *EvaluationError
	if errors.As(err, &evaluationError) && strings.TrimSpace(evaluationError.Code) != "" {
		if code := canonicalSignalName(evaluationError.Code); code != "" {
			return code
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "deadline"
	}
	return "runtime-error"
}

func unavailableDecision(policyID, reason string) Decision {
	return Decision{Action: ActionDeny, StatusCode: 503, PolicyID: policyID, Reason: reason, Degraded: true}
}

func denyStatus(extensionPoint string, kind model.PolicyKind) int {
	if extensionPoint != ExtensionHTTP {
		return 0
	}
	if kind == model.PolicyKindRate {
		return 429
	}
	return 403
}

func unavailableStatus(Decision) int { return 503 }

func applyPolicyDecisionMeta(decision *Decision, extensionPoint string, detail policyEventPayloadDetail, hasDetail bool, emittedEventID, requestID string) {
	if decision == nil {
		return
	}
	if emittedEventID != "" {
		decision.EventID = emittedEventID
	} else if trimmed := strings.TrimSpace(requestID); trimmed != "" {
		decision.EventID = trimmed
	}
	if !hasDetail || extensionPoint != ExtensionHTTP {
		return
	}
	if isAllowedPolicyDenyStatus(detail.StatusCode) {
		decision.StatusCode = detail.StatusCode
	}
	if detail.RetryAfter > 0 && (decision.StatusCode == 429 || decision.StatusCode == 503) {
		retryAfter := detail.RetryAfter
		const maxRetryAfterSeconds = 365 * 24 * 3600
		if retryAfter > maxRetryAfterSeconds {
			retryAfter = maxRetryAfterSeconds
		}
		decision.RetryAfterSec = retryAfter
	}
	if msg := sanitizePolicyEventField(detail.BlockMessage, maxPolicyEventBlockMessageBytes); msg != "" {
		decision.ResponseMessage = msg
	}
}

func isAllowedPolicyDenyStatus(code int) bool {
	switch code {
	case 400, 403, 406, 429, 451:
		return true
	default:
		return false
	}
}

func (e *GenerationEvaluator) ListPolicyState(instanceID, prefix string, limit int) ([]hostapi.AtomicStateEntry, bool, error) {
	if e == nil || e.state == nil {
		return nil, false, errors.New("policy generation state is unavailable")
	}
	if err := pluginsdk.ValidatePolicyIdentity(instanceID); err != nil {
		return nil, false, fmt.Errorf("policy state instance id: %w", err)
	}
	if err := validatePolicyStateKey(prefix, true); err != nil {
		return nil, false, fmt.Errorf("policy state list prefix: %w", err)
	}
	if limit <= 0 {
		limit = pluginsdk.PolicyStateManageMaxListLimit
	}
	if limit > pluginsdk.PolicyStateManageMaxListLimit {
		return nil, false, fmt.Errorf("policy state list limit must be within 1..%d", pluginsdk.PolicyStateManageMaxListLimit)
	}
	entries, truncated := e.state.listByPrefix(instanceID, prefix, limit)
	return entries, truncated, nil
}

func (e *GenerationEvaluator) DeletePolicyState(instanceID, key string) (bool, error) {
	if e == nil || e.state == nil {
		return false, errors.New("policy generation state is unavailable")
	}
	if err := pluginsdk.ValidatePolicyIdentity(instanceID); err != nil {
		return false, fmt.Errorf("policy state instance id: %w", err)
	}
	if err := validatePolicyStateKey(key, false); err != nil {
		return false, fmt.Errorf("policy state delete key: %w", err)
	}
	return e.state.delete(instanceID, key), nil
}

func validatePolicyStateKey(value string, allowBarePrefix bool) error {
	if value == "" || value != strings.TrimSpace(value) || len(value) > pluginsdk.PolicyStateManageMaxKeyBytes || strings.ContainsAny(value, " \t\r\n\x00") {
		return errors.New("key is invalid")
	}
	if !strings.HasPrefix(value, pluginsdk.PolicyStateManageAllowedKeyPrefix) {
		return fmt.Errorf("key must start with %q", pluginsdk.PolicyStateManageAllowedKeyPrefix)
	}
	if !allowBarePrefix && len(value) == len(pluginsdk.PolicyStateManageAllowedKeyPrefix) {
		return errors.New("key must include a suffix after the allowed prefix")
	}
	return nil
}

var _ Evaluator = (*GenerationEvaluator)(nil)

func (e *GenerationEvaluator) EvaluateAdmissionFailure(ctx context.Context, ref *model.PolicyRef, extension, entryID, reason string) Decision {
	return e.Evaluate(ctx, ref, NewFailedAdmissionInput(extension, "admission-failure", entryID, reason))
}
func AdmissionFailure(ctx context.Context, evaluator Evaluator, ref *model.PolicyRef, extension, entryID, reason string) Decision {
	if handler, ok := evaluator.(interface {
		EvaluateAdmissionFailure(context.Context, *model.PolicyRef, string, string, string) Decision
	}); ok {
		return handler.EvaluateAdmissionFailure(ctx, ref, extension, entryID, reason)
	}
	if reason == "source-unavailable" {
		reason = "invalid-source"
	}
	return unavailableDecision(ref.ID, reason)
}
