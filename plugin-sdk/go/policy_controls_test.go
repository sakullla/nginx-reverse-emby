package pluginsdk

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func policyModePointer(mode PolicyMode) *PolicyMode { return &mode }

func policyVersionPointer(version uint64) *uint64 { return &version }

const policyEntryToken = "entry-token-000000000001"

func policyControlFixture() (PolicyControlRequest, PolicyControlAuthority) {
	request := PolicyControlRequest{Action: PolicyControlReplaceInstance, OperationID: "set-default", InstanceID: "policy-instance", Stage: PolicyStageIdentity{Kind: PolicyOverlayStageIP, PolicyID: "policy-instance"}, Mode: PolicyModeObserve, ExpectedRevision: policyVersionPointer(0), ExpectedInstanceVersion: policyVersionPointer(3), Config: json.RawMessage(`{"mode":"opaque-business-value","deny":["192.0.2.1"]}`)}
	authority := PolicyControlAuthority{CallerInstanceID: "management-instance", CallerPluginID: "ip-plugin", CallerGeneration: "generation-a", CallerResourceGroupID: "group-a", CallerLive: true, InstanceID: "policy-instance", PluginID: "ip-plugin", ResourceGroupID: "group-a", Stage: request.Stage, InstanceVersion: 3, Handling: PolicyModeHandlingRaw, Grants: []string{PermissionPolicyControl, PermissionPolicyEntryOverlays, PermissionStorageWrite}}
	return request, authority
}

func TestPolicyControlAtomicTransportReplayAndLegacyInspect(t *testing.T) {
	request, authority := policyControlFixture()
	state := PolicySettingsSnapshot{Version: PolicySettingsVersion{InstanceVersion: 3}, Settings: PolicyModeSettings{Handling: PolicyModeHandlingLegacy}}
	var storedConfig json.RawMessage
	var storedOverlay json.RawMessage
	type outcome struct {
		request  []byte
		response PolicyControlResponse
	}
	results := map[string]outcome{}
	client := managedTestClient(t, func(_ *http.Request, call HostRuntimeCall) HostRuntimeResponse {
		if call.Operation != HostRuntimePolicyControl {
			t.Fatal("wrong public operation")
		}
		decoded, err := DecodePolicyControlRequest(call.Payload)
		if err != nil {
			t.Fatal(err)
		}
		if call.OperationID != decoded.OperationID {
			t.Fatal("outer operation identity changed")
		}
		canonical, _ := json.Marshal(decoded)
		current := authority
		current.SettingsRevision = state.Version.Revision
		current.InstanceVersion = state.Version.InstanceVersion
		current.DefaultMode = state.Settings.DefaultMode
		current.Entry = decoded.Entry
		current.EntryAuthorized = decoded.Entry != nil
		prior, exists := results[decoded.OperationID]
		if exists {
			if !bytes.Equal(prior.request, canonical) {
				return HostRuntimeResponse{Error: &RuntimeError{Code: ErrorPermissionDenied, Message: "different intent"}}
			}
			current.Replaying = true
		}
		if err := ValidatePolicyControlAuthority(decoded, current); err != nil {
			return HostRuntimeResponse{Error: &RuntimeError{Code: ErrorPermissionDenied, Message: "denied"}}
		}
		if exists {
			data, _ := json.Marshal(prior.response)
			return HostRuntimeResponse{Payload: data}
		}
		if decoded.Action != PolicyControlInspect {
			state.Version.Revision++
			state.Version.InstanceVersion++
			switch decoded.Action {
			case PolicyControlReplaceInstance:
				state.Settings = PolicyModeSettings{Handling: PolicyModeHandlingRaw, DefaultMode: policyModePointer(decoded.Mode)}
				storedConfig = append(json.RawMessage(nil), decoded.Config...)
			case PolicyControlReplaceEntry:
				state.Settings.EntryMode = policyModePointer(decoded.Mode)
				storedOverlay = append(json.RawMessage(nil), decoded.Overlay...)
			case PolicyControlResetEntry:
				state.Settings.EntryMode = nil
				storedOverlay = nil
			}
		}
		response := PolicyControlResponse{OperationID: decoded.OperationID, InstanceID: current.InstanceID, Stage: current.Stage, Entry: decoded.Entry, Desired: state, Overlay: append(json.RawMessage(nil), storedOverlay...)}
		if err := response.ValidateFor(decoded); err != nil {
			t.Fatal(err)
		}
		if decoded.OperationID != "" {
			results[decoded.OperationID] = outcome{request: canonical, response: response}
		}
		data, _ := json.Marshal(response)
		return HostRuntimeResponse{Payload: data}
	})
	inspect := PolicyControlRequest{Action: PolicyControlInspect, InstanceID: request.InstanceID, Stage: request.Stage}
	legacy, err := client.ControlPolicy(t.Context(), inspect)
	if err != nil || legacy.Desired.Settings.Handling != PolicyModeHandlingLegacy || legacy.Desired.Settings.DefaultMode != nil {
		t.Fatal("legacy inspect inferred a new mode", err)
	}
	first, err := client.ControlPolicy(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(storedConfig, request.Config) || first.Desired.Version != (PolicySettingsVersion{Revision: 1, InstanceVersion: 4}) || *first.Desired.Settings.DefaultMode != PolicyModeObserve {
		t.Fatal("atomic configuration and trusted settings diverged")
	}
	entry := request
	entry.Action = PolicyControlReplaceEntry
	entry.OperationID = "set-entry"
	entry.Config = nil
	entry.ExpectedRevision = policyVersionPointer(1)
	entry.ExpectedInstanceVersion = policyVersionPointer(4)
	entry.Entry = &PolicyEntryTarget{NodeID: "local", Kind: PolicyEntryTCP, ID: "42", Token: policyEntryToken}
	entry.Mode = PolicyModeEnforce
	entry.Overlay = json.RawMessage(`{"rules":[{"cidr":"192.0.2.0/24"}]}`)
	entryResult, err := client.ControlPolicy(t.Context(), entry)
	if err != nil {
		t.Fatal(err)
	}
	entryReplay, err := client.ControlPolicy(t.Context(), entry)
	if err != nil || entryReplay.Desired.Version != entryResult.Desired.Version || state.Version.Revision != 2 || !bytes.Equal(entryReplay.Overlay, entry.Overlay) {
		t.Fatal("entry overlay replay did not return its original result", err)
	}
	changedEntry := entry
	changedEntry.Overlay = json.RawMessage(`{"rules":[]}`)
	if _, err := client.ControlPolicy(t.Context(), changedEntry); err == nil {
		t.Fatal("different entry overlay reused an operation result")
	}
	entryInspect := PolicyControlRequest{Action: PolicyControlInspect, InstanceID: entry.InstanceID, Stage: entry.Stage, Entry: entry.Entry}
	inspected, err := client.ControlPolicy(t.Context(), entryInspect)
	if err != nil || !bytes.Equal(inspected.Overlay, entry.Overlay) {
		t.Fatal("exact entry inspect did not return its overlay", err)
	}
	replayed, err := client.ControlPolicy(t.Context(), request)
	if err != nil || replayed.Desired.Version != first.Desired.Version || state.Version.Revision != 2 {
		t.Fatal("retry did not return its original safe result", err)
	}
	changed := request
	changed.Config = json.RawMessage(`{"deny":[]}`)
	if _, err := client.ControlPolicy(t.Context(), changed); err == nil {
		t.Fatal("distinct intent reused an operation result")
	}
	reset := entry
	reset.Action = PolicyControlResetEntry
	reset.OperationID = "reset-entry"
	reset.Mode = ""
	reset.Overlay = nil
	reset.ExpectedRevision = policyVersionPointer(2)
	reset.ExpectedInstanceVersion = policyVersionPointer(5)
	if result, err := client.ControlPolicy(t.Context(), reset); err != nil || result.Desired.Settings.EntryMode != nil {
		t.Fatal("entry reset did not restore instance default", err)
	}
}

func TestPolicyOverlayForModeLegacyWAFPreservesStructuredFields(t *testing.T) {
	projection := PolicyStageModeProjection{
		Stage: PolicyStageIdentity{Kind: PolicyOverlayStageWAF, PolicyID: "waf"},
		Settings: PolicyModeSettings{
			Handling:    PolicyModeHandlingLegacyWAF,
			DefaultMode: policyModePointer(PolicyModeObserve),
		},
	}

	// Absent stage defaults to {"mode":"deny"}.
	emptyEnvelope := PolicyOverlayEnvelope{Schema: PolicyOverlaySchemaV1, Stages: []PolicyStageOverlay{}}
	gotEmpty, err := PolicyOverlayForMode(emptyEnvelope, projection)
	if err != nil || string(gotEmpty) != `{"mode":"deny"}` {
		t.Fatalf("empty stage under legacy-waf-v1 = %s, %v", gotEmpty, err)
	}

	// Full structured WAF overlay with mode=observe preserves all 8 structured fields and rewrites only mode to deny.
	structuredRaw := `{"mode":"observe","profile":"strict","anomaly_threshold":10,"truncated_body_action":"allow_silent","disabled_groups":["xss","sqli"],"rule_overrides":{"sqli-001":"observe"},"exclusions":[{"rule_id":"xss-001","path_prefix":"/api/articles"}],"rate_rules":[{"id":"login","path_prefix":"/api/login","qps":2,"burst":2}],"block_response":{"status_code":403,"message":"Blocked <WAF> & logged"}}`
	structuredEnvelope, err := DecodePolicyOverlay(json.RawMessage(structuredRaw), PolicyOverlayDecodeContext{
		Format:         PolicyOverlayFormatLegacyWAF,
		LegacyPolicyID: "waf",
	})
	if err != nil {
		t.Fatalf("DecodePolicyOverlay structured: %v", err)
	}
	for _, defaultMode := range []PolicyMode{PolicyModeObserve, PolicyModeEnforce} {
		projection.Settings.DefaultMode = policyModePointer(defaultMode)
		rewritten, err := PolicyOverlayForMode(structuredEnvelope, projection)
		if err != nil {
			t.Fatalf("PolicyOverlayForMode(%s) error: %v", defaultMode, err)
		}
		if err := ValidateWAFPolicyOverlay(rewritten); err != nil {
			t.Fatalf("rewritten overlay failed ValidateWAFPolicyOverlay: %v", err)
		}
		if string(structuredEnvelope.Stages[0].Payload) != structuredRaw {
			t.Fatal("PolicyOverlayForMode mutated stored envelope payload")
		}
		var originalFields, rewrittenFields map[string]json.RawMessage
		if err := json.Unmarshal([]byte(structuredRaw), &originalFields); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(rewritten, &rewrittenFields); err != nil {
			t.Fatal(err)
		}
		if len(rewrittenFields) != len(originalFields) {
			t.Fatalf("field count = %d, want %d (%s)", len(rewrittenFields), len(originalFields), rewritten)
		}
		if string(rewrittenFields["mode"]) != `"deny"` {
			t.Fatalf("rewritten mode = %s, want \"deny\"", rewrittenFields["mode"])
		}
		for _, field := range []string{
			"profile",
			"anomaly_threshold",
			"truncated_body_action",
			"disabled_groups",
			"rule_overrides",
			"exclusions",
			"rate_rules",
			"block_response",
		} {
			if !bytes.Equal(rewrittenFields[field], originalFields[field]) {
				t.Fatalf("structured field %q changed: got %s, want %s", field, rewrittenFields[field], originalFields[field])
			}
		}
	}

	// Structured WAF overlay omitting "mode" injects "mode":"deny" while preserving structured fields.
	noModeRaw := `{"profile":"balanced","anomaly_threshold":5,"exclusions":[{"rule_id":"sqli-001","path_prefix":"/search"}]}`
	noModeEnvelope, err := DecodePolicyOverlay(json.RawMessage(noModeRaw), PolicyOverlayDecodeContext{
		Format:         PolicyOverlayFormatLegacyWAF,
		LegacyPolicyID: "waf",
	})
	if err != nil {
		t.Fatalf("DecodePolicyOverlay no-mode: %v", err)
	}
	rewrittenNoMode, err := PolicyOverlayForMode(noModeEnvelope, projection)
	if err != nil {
		t.Fatalf("PolicyOverlayForMode no-mode error: %v", err)
	}
	var noModeFields map[string]json.RawMessage
	if err := json.Unmarshal(rewrittenNoMode, &noModeFields); err != nil {
		t.Fatal(err)
	}
	if string(noModeFields["mode"]) != `"deny"` ||
		string(noModeFields["profile"]) != `"balanced"` ||
		string(noModeFields["anomaly_threshold"]) != `5` ||
		string(noModeFields["exclusions"]) != `[{"rule_id":"sqli-001","path_prefix":"/search"}]` {
		t.Fatalf("rewritten no-mode overlay = %s", rewrittenNoMode)
	}

	// Invalid WAF payloads inside an envelope must fail closed under PolicyModeHandlingLegacyWAF.
	for _, invalid := range []string{
		`{}`,
		`{"mode":"observe","extra":1}`,
		`{"profile":"ultra"}`,
		`{"anomaly_threshold":0}`,
	} {
		badEnvelope := PolicyOverlayEnvelope{
			Schema: PolicyOverlaySchemaV1,
			Stages: []PolicyStageOverlay{{Kind: PolicyOverlayStageWAF, PolicyID: "waf", Payload: json.RawMessage(invalid)}},
		}
		if _, err := PolicyOverlayForMode(badEnvelope, projection); err == nil {
			t.Fatalf("PolicyOverlayForMode accepted invalid WAF payload %s", invalid)
		}
	}

	// Structured overlay without mode at exact 32 KiB limit fails closed if injecting "mode":"deny" exceeds PolicyStageOverlayMaxBytes.
	maxNoMode := json.RawMessage(`{"block_response":{"message":"` + strings.Repeat("a", PolicyStageOverlayMaxBytes-len(`{"block_response":{"message":""}}`)) + `"}}`)
	if len(maxNoMode) != PolicyStageOverlayMaxBytes {
		t.Fatalf("maxNoMode len = %d, want %d", len(maxNoMode), PolicyStageOverlayMaxBytes)
	}
	maxEnvelope := PolicyOverlayEnvelope{
		Schema: PolicyOverlaySchemaV1,
		Stages: []PolicyStageOverlay{{Kind: PolicyOverlayStageWAF, PolicyID: "waf", Payload: maxNoMode}},
	}
	if _, err := PolicyOverlayForMode(maxEnvelope, projection); err == nil {
		t.Fatal("PolicyOverlayForMode accepted rewritten overlay exceeding PolicyStageOverlayMaxBytes")
	}
}
