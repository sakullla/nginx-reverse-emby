//go:build !integration

package wasm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/policy"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"

	"github.com/sakullla/nginx-reverse-emby/plugin-sdk/go/compatfixture"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

var testWASMHeader = []byte{0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00}

func TestWASMHostEmitEventAcceptsOnlyFixedWireEnums(t *testing.T) {
	message, err := newPolicyMessage("EmitEventRequest")
	if err != nil {
		t.Fatal(err)
	}
	message.Set(policyField(message, "code"), protoreflect.ValueOfEnum(protoreflect.EnumNumber(pluginsdk.PolicySecurityEventCodeWAFRuleMatch)))
	message.Set(policyField(message, "action"), protoreflect.ValueOfEnum(protoreflect.EnumNumber(pluginsdk.PolicySecurityEventActionDeny)))
	encoded, err := (proto.MarshalOptions{Deterministic: true}).Marshal(message)
	if err != nil {
		t.Fatal(err)
	}
	host := &eventCapturePolicyHost{}
	if _, status, _ := dispatchHost(context.Background(), host, pluginsdk.PolicyHostEmitEvent, encoded); status != pluginsdk.PolicyStatusOK {
		t.Fatalf("fixed event status=%d, want OK", status)
	}
	if host.event.Code != pluginsdk.PolicySecurityEventCodeWAFRuleMatch || host.event.Action != pluginsdk.PolicySecurityEventActionDeny {
		t.Fatalf("host event=%+v", host.event)
	}

	message.Set(policyField(message, "action"), protoreflect.ValueOfEnum(200))
	encoded, err = (proto.MarshalOptions{Deterministic: true}).Marshal(message)
	if err != nil {
		t.Fatal(err)
	}
	if _, status, _ := dispatchHost(context.Background(), host, pluginsdk.PolicyHostEmitEvent, encoded); status != pluginsdk.PolicyStatusInvalidArgument {
		t.Fatalf("unknown guest event enum status=%d, want invalid argument", status)
	}

	headerSecret := "actual-header-secret-7c993"
	bodySecret := "actual-body-secret-1fa26"
	legacyPayload := []byte(`{"rule_id":"` + headerSecret + `","action":"deny","summary":"` + bodySecret + `"}`)
	legacyWire := append([]byte{0x0a, byte(len("waf.hit"))}, []byte("waf.hit")...)
	legacyWire = append(legacyWire, 0x12, byte(len(legacyPayload)))
	legacyWire = append(legacyWire, legacyPayload...)
	if _, status, _ := dispatchHost(context.Background(), host, pluginsdk.PolicyHostEmitEvent, legacyWire); status != pluginsdk.PolicyStatusInvalidArgument {
		t.Fatalf("legacy free-text guest event status=%d, want invalid argument", status)
	}
	if host.calls != 1 {
		t.Fatalf("host event calls=%d, legacy/unknown event reached host", host.calls)
	}
}

func TestWASMHostNormalizedHTTPSnapshotUsesOneFixedResponse(t *testing.T) {
	host := &normalizedHTTPPolicyHost{snapshot: pluginsdk.PolicyNormalizedHTTP{
		Path: []byte("/items"), Query: []byte("q=1"), Headers: []byte("user-agent:test"),
		TrustedSource: []byte("198.51.100.10"), TrustedSourceAuthenticated: true, BodyWindowComplete: true,
		BodyWindowLength: 17, Method: []byte("DELETE"),
	}}
	encoded, status, _ := dispatchHost(t.Context(), host, pluginsdk.PolicyHostReadNormalizedHTTP, nil)
	if status != pluginsdk.PolicyStatusOK || host.calls != 1 {
		t.Fatalf("snapshot status=%d calls=%d", status, host.calls)
	}
	message, err := decodePolicyMessage("NormalizedHTTPResponse", encoded)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(messageBytes(message, "path")); got != "/items" {
		t.Fatalf("snapshot path = %q", got)
	}
	if got := string(messageBytes(message, "headers")); got != "user-agent:test" {
		t.Fatalf("snapshot headers = %q", got)
	}
	if got := string(messageBytes(message, "method")); got != "DELETE" {
		t.Fatalf("snapshot method = %q, want DELETE", got)
	}
	if uint64(len(encoded)) != normalizedHTTPResponseSize(host.snapshot) {
		t.Fatalf("encoded size = %d, normalizedHTTPResponseSize = %d", len(encoded), normalizedHTTPResponseSize(host.snapshot))
	}
	if !messageBool(message, "trusted_source_authenticated") || !messageBool(message, "body_window_complete") {
		t.Fatal("snapshot booleans were not preserved")
	}
	if got := messageUint32(message, "body_window_length"); got != 17 {
		t.Fatalf("snapshot body length = %d", got)
	}
	if _, status, _ := dispatchHost(t.Context(), &testPolicyHost{}, pluginsdk.PolicyHostReadNormalizedHTTP, nil); status != pluginsdk.PolicyStatusIncompatibleABI {
		t.Fatalf("legacy host snapshot status=%d, want incompatible ABI", status)
	}
}

type atomicClockPolicyHost struct {
	testPolicyHost
	now uint64
	err error
	cas func(context.Context, pluginsdk.PolicyStateCASRequest) (pluginsdk.PolicyStateCASResponse, error)
}

func (h *atomicClockPolicyHost) MonotonicNow(context.Context) (uint64, error) {
	return h.now, h.err
}

func (h *atomicClockPolicyHost) StateCompareAndSwap(ctx context.Context, req pluginsdk.PolicyStateCASRequest) (pluginsdk.PolicyStateCASResponse, error) {
	return h.cas(ctx, req)
}

func TestWASMHostMonotonicNowAndStateCASDispatch(t *testing.T) {
	host := &atomicClockPolicyHost{
		now: 9876543210,
		cas: func(_ context.Context, req pluginsdk.PolicyStateCASRequest) (pluginsdk.PolicyStateCASResponse, error) {
			if req.Key != "rl:1" || req.ExpectedPresent || string(req.NewValue) != "tok1" || req.TTLMilliseconds != 5000 {
				t.Fatalf("unexpected CAS request: %+v", req)
			}
			return pluginsdk.PolicyStateCASResponse{
				Swapped:        true,
				CurrentPresent: true,
				CurrentValue:   []byte("tok1"),
			}, nil
		},
	}

	encodedNow, status, _ := dispatchHost(t.Context(), host, pluginsdk.PolicyHostMonotonicNow, nil)
	if status != pluginsdk.PolicyStatusOK {
		t.Fatalf("monotonic_now status = %d", status)
	}
	nowMsg, err := decodePolicyMessage("MonotonicNowResponse", encodedNow)
	if err != nil {
		t.Fatal(err)
	}
	if got := messageUint64(nowMsg, "nanoseconds"); got != 9876543210 {
		t.Fatalf("monotonic_now nanoseconds = %d, want 9876543210", got)
	}
	if _, status, _ := dispatchHost(t.Context(), host, pluginsdk.PolicyHostMonotonicNow, []byte{0x08, 0x01}); status != pluginsdk.PolicyStatusInvalidArgument {
		t.Fatalf("non-empty monotonic_now request status = %d, want invalid argument", status)
	}
	if _, status, _ := dispatchHost(t.Context(), &testPolicyHost{}, pluginsdk.PolicyHostMonotonicNow, nil); status != pluginsdk.PolicyStatusIncompatibleABI {
		t.Fatalf("legacy host monotonic_now status = %d, want incompatible ABI", status)
	}

	casReqMsg, err := newPolicyMessage("StateCompareAndSwapRequest")
	if err != nil {
		t.Fatal(err)
	}
	casReqMsg.Set(policyField(casReqMsg, "key"), protoreflect.ValueOfString("rl:1"))
	setMessageBool(casReqMsg, "expected_present", false)
	setMessageBytes(casReqMsg, "new_value", []byte("tok1"))
	casReqMsg.Set(policyField(casReqMsg, "ttl_ms"), protoreflect.ValueOfUint64(5000))
	encodedReq, err := (proto.MarshalOptions{Deterministic: true}).Marshal(casReqMsg)
	if err != nil {
		t.Fatal(err)
	}
	encodedResp, status, _ := dispatchHost(t.Context(), host, pluginsdk.PolicyHostStateCAS, encodedReq)
	if status != pluginsdk.PolicyStatusOK {
		t.Fatalf("state_cas status = %d", status)
	}
	casRespMsg, err := decodePolicyMessage("StateCompareAndSwapResponse", encodedResp)
	if err != nil {
		t.Fatal(err)
	}
	if !messageBool(casRespMsg, "swapped") || !messageBool(casRespMsg, "current_present") || string(messageBytes(casRespMsg, "current_value")) != "tok1" {
		t.Fatalf("state_cas response mismatch: swapped=%v present=%v val=%q",
			messageBool(casRespMsg, "swapped"), messageBool(casRespMsg, "current_present"), string(messageBytes(casRespMsg, "current_value")))
	}
	if _, status, _ := dispatchHost(t.Context(), &testPolicyHost{}, pluginsdk.PolicyHostStateCAS, encodedReq); status != pluginsdk.PolicyStatusIncompatibleABI {
		t.Fatalf("legacy host state_cas status = %d, want incompatible ABI", status)
	}

	// Verify a compiled WASM guest importing both additive functions runs cleanly.
	wasmBytes, err := compatfixture.PolicyV1GuestWASMWithOptionalImports(pluginsdk.PolicyHostMonotonicNow, pluginsdk.PolicyHostStateCAS)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(wasmBytes)
	artifact, err := AcceptVerifiedArtifact(wasmBytes, hex.EncodeToString(digest[:]), true)
	if err != nil {
		t.Fatal(err)
	}
	rt, err := NewRuntime(t.Context(), RuntimeOptions{MaxMemoryPages: 16})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close(context.Background())
	gen, err := rt.CompileGeneration(t.Context(), artifact, GenerationConfig{
		ID:          "gen-cas-clock",
		InitRequest: compatfixture.CanonicalPolicyV1InitRequest(),
		Budget:      Budget{MaxMemoryPages: 16, MaxConcurrency: 2, Timeout: time.Second},
	})
	if err != nil {
		t.Fatalf("CompileGeneration() with monotonic_now + state_cas failed: %v", err)
	}
	if err := gen.Ready(t.Context()); err != nil {
		t.Fatalf("Ready() failed: %v", err)
	}
	if _, err := gen.Evaluate(t.Context(), &testPolicyHost{}, compatfixture.CanonicalPolicyV1EvaluateRequest()); err != nil {
		t.Fatalf("Evaluate() failed: %v", err)
	}
}

func TestWASMVerifiedBoundaryAndGenerationReuse(t *testing.T) {
	wasmBytes := compatfixture.PolicyV1GuestWASM()
	digest := sha256.Sum256(wasmBytes)
	if _, err := AcceptVerifiedArtifact(wasmBytes, hex.EncodeToString(digest[:]), false); err == nil {
		t.Fatal("accepted an artifact without a verified signature")
	}
	if _, err := AcceptVerifiedArtifact(wasmBytes, string(make([]byte, 64)), true); err == nil {
		t.Fatal("accepted a mismatched artifact digest")
	}
	artifact, err := AcceptVerifiedArtifact(wasmBytes, hex.EncodeToString(digest[:]), true)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	runtime, err := NewRuntime(ctx, RuntimeOptions{MaxMemoryPages: 16})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runtime.Close(context.Background()) })
	generation, err := runtime.CompileGeneration(ctx, artifact, GenerationConfig{
		ID:          "generation-1",
		InitRequest: compatfixture.CanonicalPolicyV1InitRequest(),
		Budget:      Budget{MaxMemoryPages: 16, MaxConcurrency: 1, Timeout: time.Second},
	})
	if err != nil {
		t.Fatal(err)
	}
	host := &testPolicyHost{}
	for index := 0; index < 2; index++ {
		response, err := generation.Evaluate(ctx, host, compatfixture.CanonicalPolicyV1EvaluateRequest())
		if err != nil {
			t.Fatal(err)
		}
		if err := pluginsdk.ValidatePolicyEvaluateResponseFrame(response); err != nil {
			t.Fatal(err)
		}
	}
	generation.mu.Lock()
	created := generation.created
	idle := len(generation.idle)
	generation.mu.Unlock()
	if created != 1 || idle != 1 {
		t.Fatalf("generation pool created=%d idle=%d, want one reused instance", created, idle)
	}
	if host.readFieldCalls != 4 {
		t.Fatalf("host read calls=%d, want two bounded retries per evaluation", host.readFieldCalls)
	}
}

func TestPolicyStageArtifactIntegrityPrecedesImportValidation(t *testing.T) {
	wasmBytes := compatfixture.PolicyV1GuestWASM()
	digest := sha256.Sum256(wasmBytes)
	stage := model.PolicyStage{
		ArtifactDigest:    hex.EncodeToString(digest[:]),
		SignatureVerified: true,
		ResourceBudget:    model.PolicyResourceBudget{MemoryBytes: 16 * int64(pluginsdk.WASMPageSizeBytes)},
	}
	validationCalls := 0
	validator := func(got []byte, _ int64, _, _, _ []string) error {
		validationCalls++
		if !bytes.Equal(got, wasmBytes) {
			t.Fatal("import validator did not receive the accepted artifact bytes")
		}
		return nil
	}

	corrupted := append([]byte(nil), wasmBytes...)
	corrupted[len(corrupted)-1] ^= 0xff
	if _, err := verifyPolicyStageArtifact(stage, corrupted, nil, validator); err == nil || !strings.Contains(err.Error(), "digest mismatch") {
		t.Fatalf("corrupted artifact error = %v, want digest mismatch", err)
	}
	if validationCalls != 0 {
		t.Fatalf("corrupted artifact reached import validation %d time(s)", validationCalls)
	}

	if _, err := verifyPolicyStageArtifact(stage, wasmBytes, nil, validator); err != nil {
		t.Fatalf("verified artifact rejected: %v", err)
	}
	if validationCalls != 1 {
		t.Fatalf("verified artifact validation calls = %d, want 1", validationCalls)
	}
}

func TestWASMGenerationConcurrencyBudgetAndDrain(t *testing.T) {
	artifact := verifiedFixture(t)
	events := make(chan Event, 8)
	ctx := context.Background()
	runtime, err := NewRuntime(ctx, RuntimeOptions{MaxMemoryPages: 16, Observer: ObserverFunc(func(event Event) { events <- event })})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runtime.Close(context.Background()) })
	generation, err := runtime.CompileGeneration(ctx, artifact, GenerationConfig{
		ID:          "bounded-generation",
		InitRequest: compatfixture.CanonicalPolicyV1InitRequest(),
		Budget:      Budget{MaxMemoryPages: 16, MaxConcurrency: 1, Timeout: time.Second},
	})
	if err != nil {
		t.Fatal(err)
	}
	host := &testPolicyHost{entered: make(chan struct{}), release: make(chan struct{})}
	firstDone := make(chan error, 1)
	go func() {
		_, evaluateErr := generation.Evaluate(ctx, host, compatfixture.CanonicalPolicyV1EvaluateRequest())
		firstDone <- evaluateErr
	}()
	<-host.entered
	if _, err := generation.Evaluate(ctx, &testPolicyHost{}, compatfixture.CanonicalPolicyV1EvaluateRequest()); !IsCode(err, ErrorConcurrencyBudget) {
		t.Fatalf("second evaluation error=%v, want concurrency budget", err)
	}
	close(host.release)
	if err := <-firstDone; err != nil {
		t.Fatal(err)
	}
	if err := generation.Drain(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := generation.Evaluate(ctx, &testPolicyHost{}, compatfixture.CanonicalPolicyV1EvaluateRequest()); !IsCode(err, ErrorGenerationDraining) {
		t.Fatalf("post-drain evaluation error=%v, want draining", err)
	}
	generation.mu.Lock()
	created := generation.created
	generation.mu.Unlock()
	if created != 0 {
		t.Fatalf("drained generation retains %d instances", created)
	}
	select {
	case event := <-events:
		if event.Code != ErrorConcurrencyBudget {
			t.Fatalf("first observed event=%+v, want concurrency budget", event)
		}
	default:
		t.Fatal("budget failure was not observable")
	}
}

func TestWASMEvaluateDeadlineCoversNonTerminatingReset(t *testing.T) {
	events := make(chan Event, 4)
	ctx := context.Background()
	runtime, err := NewRuntime(ctx, RuntimeOptions{
		MaxMemoryPages: 16,
		Observer:       ObserverFunc(func(event Event) { events <- event }),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runtime.Close(context.Background()) })
	generation, err := runtime.CompileGeneration(ctx, verifiedArtifactFromBytes(t, policyFixtureWithResetBody(t,
		[]byte{0x00, 0x03, 0x40, 0x0c, 0x00, 0x0b, 0x41, 0x00, 0x0b},
	)), GenerationConfig{
		ID:          "non-terminating-reset",
		InitRequest: compatfixture.CanonicalPolicyV1InitRequest(),
		Budget:      Budget{MaxMemoryPages: 16, MaxConcurrency: 1, Timeout: 10 * time.Millisecond},
	})
	if err != nil {
		t.Fatalf("compile non-terminating reset fixture: %v: %v", err, errors.Unwrap(err))
	}

	started := time.Now()
	if _, err := generation.Evaluate(ctx, &testPolicyHost{}, compatfixture.CanonicalPolicyV1EvaluateRequest()); !IsCode(err, ErrorDeadline) {
		t.Fatalf("evaluate error=%v, want deadline", err)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("non-terminating reset held the request for %s", elapsed)
	}
	generation.mu.Lock()
	created, idle := generation.created, len(generation.idle)
	generation.mu.Unlock()
	if created != 0 || idle != 0 {
		t.Fatalf("timed-out reset retained created=%d idle=%d instances", created, idle)
	}
	found := false
	for len(events) > 0 {
		if event := <-events; event.Operation == "evaluate" && event.Code == ErrorDeadline {
			found = true
		}
	}
	if !found {
		t.Fatal("reset timeout was not observed as an evaluate deadline")
	}
}

func TestWASMRejectsForbiddenCapabilitiesAndMemory(t *testing.T) {
	fixture := compatfixture.PolicyV1GuestWASM()
	withStart := append(append([]byte(nil), fixture...), 8, 1, 0)
	if err := pluginsdk.ValidatePolicyV1WASM(withStart, 16*int64(pluginsdk.WASMPageSizeBytes)); err == nil {
		t.Fatal("accepted a WebAssembly start section")
	}
	importedMemory := append(append([]byte(nil), testWASMHeader...), 2, 8, 1, 1, 'x', 1, 'm', 2, 0, 1)
	if err := pluginsdk.ValidatePolicyV1WASM(importedMemory, 16*int64(pluginsdk.WASMPageSizeBytes)); err == nil {
		t.Fatal("accepted an imported memory")
	}

	forbiddenImport := bytes.ReplaceAll(fixture, []byte(pluginsdk.PolicyHostModule), []byte("wasi_snapshot"))
	if bytes.Equal(forbiddenImport, fixture) {
		t.Fatal("canonical fixture host module was not found")
	}
	digest := sha256.Sum256(forbiddenImport)
	artifact, err := AcceptVerifiedArtifact(forbiddenImport, hex.EncodeToString(digest[:]), true)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	runtime, err := NewRuntime(ctx, RuntimeOptions{MaxMemoryPages: 16})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runtime.Close(context.Background()) })
	if _, err := runtime.CompileGeneration(ctx, artifact, GenerationConfig{
		ID: "wasi-generation", InitRequest: compatfixture.CanonicalPolicyV1InitRequest(),
		Budget: Budget{MaxMemoryPages: 16},
	}); !IsCode(err, ErrorIncompatibleABI) {
		t.Fatalf("forbidden import error=%v, want incompatible ABI", err)
	}
	if _, err := runtime.CompileGeneration(ctx, verifiedFixture(t), GenerationConfig{
		ID: "memory-generation", InitRequest: compatfixture.CanonicalPolicyV1InitRequest(),
		Budget: Budget{MaxMemoryPages: 8},
	}); !IsCode(err, ErrorIncompatibleABI) {
		t.Fatalf("memory maximum error=%v, want incompatible ABI", err)
	}
}

func TestWASMAgentAcceptanceUsesCanonicalPolicyV1Declarations(t *testing.T) {
	fixture := compatfixture.PolicyV1GuestWASM()
	wrongMajorPattern := []byte{0x04, 0x00, 0x41, 0x01, 0x0b}
	if bytes.Count(fixture, wrongMajorPattern) != 1 {
		t.Fatal("canonical policy major body is not uniquely identifiable")
	}
	wrongMajor := bytes.Replace(fixture, wrongMajorPattern, []byte{0x04, 0x00, 0x41, 0x02, 0x0b}, 1)
	cases := map[string][]byte{
		"wrong major":      wrongMajor,
		"duplicate import": policyFixtureWithDuplicateFirstImport(t),
		"table":            policyFixtureWithSection(t, 4, []byte{0x01, 0x70, 0x00, 0x00}),
	}
	ctx := context.Background()
	runtime, err := NewRuntime(ctx, RuntimeOptions{MaxMemoryPages: 16})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runtime.Close(context.Background()) })
	for name, wasmBytes := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := runtime.CompileGeneration(ctx, verifiedArtifactFromBytes(t, wasmBytes), GenerationConfig{
				ID:          "invalid-" + name,
				InitRequest: compatfixture.CanonicalPolicyV1InitRequest(),
				Budget:      Budget{MaxMemoryPages: 16},
			}); !IsCode(err, ErrorIncompatibleABI) {
				t.Fatalf("compile error=%v, want incompatible ABI", err)
			}
		})
	}
}

func TestWASMOutputBudgetIsObservable(t *testing.T) {
	ctx := context.Background()
	events := make(chan Event, 4)
	runtime, err := NewRuntime(ctx, RuntimeOptions{MaxMemoryPages: 16, Observer: ObserverFunc(func(event Event) { events <- event })})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runtime.Close(context.Background()) })
	generation, err := runtime.CompileGeneration(ctx, verifiedFixture(t), GenerationConfig{
		ID: "output-generation", InitRequest: compatfixture.CanonicalPolicyV1InitRequest(),
		Budget: Budget{MaxInputBytes: 4096, MaxOutputBytes: 8, MaxMemoryPages: 16, MaxConcurrency: 1, Timeout: time.Second},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := generation.Evaluate(ctx, &testPolicyHost{}, compatfixture.CanonicalPolicyV1EvaluateRequest()); !IsCode(err, ErrorOutputBudget) {
		t.Fatalf("evaluate error=%v, want output budget", err)
	}
	found := false
	for len(events) > 0 {
		if (<-events).Code == ErrorOutputBudget {
			found = true
		}
	}
	if !found {
		t.Fatal("output budget failure was not observable")
	}
}

func TestWASMWireFrameBudgetsAcceptExactInitEvaluateAndHostBoundaries(t *testing.T) {
	ctx := context.Background()
	runtime, err := NewRuntime(ctx, RuntimeOptions{MaxMemoryPages: 16})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runtime.Close(context.Background()) })
	initFrame := compatfixture.CanonicalPolicyV1InitRequest()
	generation, err := runtime.CompileGeneration(ctx, verifiedFixture(t), GenerationConfig{
		ID:          "wire-boundaries",
		InitRequest: initFrame,
		Budget: Budget{
			MaxInputBytes:  uint32(len(initFrame)),
			MaxOutputBytes: uint32(pluginsdk.PolicyV1MaxOutputFrameBytes),
			MaxMemoryPages: 16,
			MaxConcurrency: 1,
		},
	})
	if err != nil {
		t.Fatalf("exact init frame boundary rejected: %v", err)
	}
	if _, err := runtime.CompileGeneration(ctx, verifiedFixture(t), GenerationConfig{
		ID:          "init-over-boundary",
		InitRequest: initFrame,
		Budget: Budget{
			MaxInputBytes:  uint32(len(initFrame) - 1),
			MaxOutputBytes: uint32(pluginsdk.PolicyV1MaxOutputFrameBytes),
			MaxMemoryPages: 16,
			MaxConcurrency: 1,
		},
	}); !IsCode(err, ErrorInputBudget) {
		t.Fatalf("oversized init frame error=%v, want input budget", err)
	}

	evaluateFrame := compatfixture.CanonicalPolicyV1EvaluateRequest()
	generation.budget.MaxInputBytes = uint32(len(evaluateFrame))
	response, err := generation.Evaluate(ctx, &testPolicyHost{}, evaluateFrame)
	if err != nil {
		t.Fatalf("exact evaluate frame boundary rejected: %v", err)
	}
	generation.budget.MaxOutputBytes = uint32(len(response))
	if _, err := generation.Evaluate(ctx, &testPolicyHost{}, evaluateFrame); err != nil {
		t.Fatalf("exact evaluate response frame boundary rejected: %v", err)
	}
	generation.budget.MaxInputBytes--
	if _, err := generation.Evaluate(ctx, &testPolicyHost{}, evaluateFrame); !IsCode(err, ErrorInputBudget) {
		t.Fatalf("oversized evaluate frame error=%v, want input budget", err)
	}
	generation.budget.MaxInputBytes++
	generation.budget.MaxOutputBytes--
	if _, err := generation.Evaluate(ctx, &testPolicyHost{}, evaluateFrame); !IsCode(err, ErrorOutputBudget) {
		t.Fatalf("oversized evaluate response frame error=%v, want output budget", err)
	}

	guest, err := generation.acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer generation.release(guest, true)
	request := marshalHostTestMessage(t, "ReadFieldRequest", func(message protoreflect.Message) {
		message.Set(policyField(message.Interface(), "name"), protoreflect.ValueOfString("method"))
	})
	hostResponse, status, _ := encodeBytesResponse([]byte("GET"), true, nil)
	if status != pluginsdk.PolicyStatusOK {
		t.Fatalf("encode host response status=%d", status)
	}
	hostBudget := Budget{MaxInputBytes: uint32(len(request)), MaxOutputBytes: uint32(len(hostResponse))}
	packed := callHostTestFrame(t, runtime, guest, &testPolicyHost{}, pluginsdk.PolicyHostReadField, request, uint32(len(hostResponse)), hostBudget)
	callStatus, written := pluginsdk.UnpackPolicyHostResult(packed)
	if callStatus != pluginsdk.PolicyStatusOK || written != uint32(len(hostResponse)) {
		t.Fatalf("exact host frame boundary status=%d written=%d, want OK/%d", callStatus, written, len(hostResponse))
	}
}

func TestWASMHostBudgetEventsPreserveInputOutputAndStateDimensions(t *testing.T) {
	events := make(chan Event, 16)
	ctx := context.Background()
	runtime, err := NewRuntime(ctx, RuntimeOptions{
		MaxMemoryPages: 16,
		Observer:       ObserverFunc(func(event Event) { events <- event }),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runtime.Close(context.Background()) })
	generation, err := runtime.CompileGeneration(ctx, verifiedFixture(t), GenerationConfig{
		ID:          "host-budget-dimensions",
		InitRequest: compatfixture.CanonicalPolicyV1InitRequest(),
		Budget:      Budget{MaxMemoryPages: 16, MaxConcurrency: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	guest, err := generation.acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer generation.release(guest, true)

	readRequest := marshalHostTestMessage(t, "ReadFieldRequest", func(message protoreflect.Message) {
		message.Set(policyField(message.Interface(), "name"), protoreflect.ValueOfString("method"))
	})
	readResponse, _, _ := encodeBytesResponse([]byte("GET"), true, nil)
	tests := []struct {
		name             string
		hostName         string
		request          []byte
		responseCapacity uint32
		budget           Budget
		host             pluginsdk.PolicyHost
		code             ErrorCode
		dimension        pluginsdk.BudgetDimension
	}{
		{
			name: "input frame", hostName: pluginsdk.PolicyHostReadField, request: readRequest,
			responseCapacity: uint32(len(readResponse)), budget: Budget{MaxInputBytes: uint32(len(readRequest) - 1), MaxOutputBytes: uint32(len(readResponse))},
			host: &testPolicyHost{}, code: ErrorInputBudget, dimension: pluginsdk.BudgetDimensionInput,
		},
		{
			name: "response capacity", hostName: pluginsdk.PolicyHostReadField, request: readRequest,
			responseCapacity: uint32(len(readResponse) + 1), budget: Budget{MaxInputBytes: uint32(len(readRequest)), MaxOutputBytes: uint32(len(readResponse))},
			host: &testPolicyHost{}, code: ErrorOutputBudget, dimension: pluginsdk.BudgetDimensionOutput,
		},
		{
			name: "response frame", hostName: pluginsdk.PolicyHostReadField, request: readRequest,
			responseCapacity: uint32(len(readResponse)), budget: Budget{MaxInputBytes: uint32(len(readRequest)), MaxOutputBytes: uint32(len(readResponse) - 1)},
			host: &testPolicyHost{}, code: ErrorOutputBudget, dimension: pluginsdk.BudgetDimensionOutput,
		},
	}
	for _, budgetCode := range []string{"state-key-budget", "state-value-budget", "state-capacity"} {
		stateRequest := marshalHostTestMessage(t, "StatePutRequest", func(message protoreflect.Message) {
			message.Set(policyField(message.Interface(), "key"), protoreflect.ValueOfString("key"))
			message.Set(policyField(message.Interface(), "value"), protoreflect.ValueOfBytes([]byte("value")))
		})
		tests = append(tests, struct {
			name             string
			hostName         string
			request          []byte
			responseCapacity uint32
			budget           Budget
			host             pluginsdk.PolicyHost
			code             ErrorCode
			dimension        pluginsdk.BudgetDimension
		}{
			name: budgetCode, hostName: pluginsdk.PolicyHostStatePut, request: stateRequest,
			budget: Budget{MaxInputBytes: uint32(len(stateRequest)), MaxOutputBytes: uint32(pluginsdk.PolicyV1MinOutputFrameBytes)},
			host: &dimensionPolicyHost{statePutError: &testBudgetDimensionError{
				dimension: pluginsdk.BudgetDimensionState,
				cause:     &pluginsdk.RuntimeError{Code: pluginsdk.ErrorResourceExhausted, Message: budgetCode},
			}},
			code: ErrorHost, dimension: pluginsdk.BudgetDimensionState,
		})
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			callHostTestFrame(t, runtime, guest, test.host, test.hostName, test.request, test.responseCapacity, test.budget)
			select {
			case event := <-events:
				if event.Code != test.code || event.Dimension != test.dimension {
					t.Fatalf("event=%+v, want code=%s dimension=%s", event, test.code, test.dimension)
				}
			default:
				t.Fatal("host budget event was not observed")
			}
		})
	}
}

func TestWASMHostReadFieldExactWireBoundaryAndOverflow(t *testing.T) {
	events := make(chan Event, 2)
	ctx := context.Background()
	runtime, err := NewRuntime(ctx, RuntimeOptions{
		MaxMemoryPages: 16,
		Observer:       ObserverFunc(func(event Event) { events <- event }),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runtime.Close(context.Background()) })
	generation, err := runtime.CompileGeneration(ctx, verifiedFixture(t), GenerationConfig{
		ID:          "host-read-field-wire-boundary",
		InitRequest: compatfixture.CanonicalPolicyV1InitRequest(),
		Budget:      Budget{MaxMemoryPages: 16, MaxConcurrency: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	guest, err := generation.acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer generation.release(guest, true)

	request := marshalHostTestMessage(t, "ReadFieldRequest", func(message protoreflect.Message) {
		message.Set(policyField(message.Interface(), "name"), protoreflect.ValueOfString("request.path"))
	})
	budget := Budget{
		MaxInputBytes:  uint32(len(request)),
		MaxOutputBytes: uint32(pluginsdk.PolicyV1MaxOutputFrameBytes),
	}
	exactHost := &readFieldBoundaryHost{value: bytes.Repeat([]byte("x"), int(policy.MaxPolicyReadFieldValueBytes))}
	packed := callHostTestFrame(t, runtime, guest, exactHost, pluginsdk.PolicyHostReadField, request, budget.MaxOutputBytes, budget)
	status, written := pluginsdk.UnpackPolicyHostResult(packed)
	if status != pluginsdk.PolicyStatusOK || written != budget.MaxOutputBytes {
		t.Fatalf("exact ReadField boundary status=%d written=%d, want OK/%d", status, written, budget.MaxOutputBytes)
	}

	overflowHost := &readFieldBoundaryHost{value: bytes.Repeat([]byte("x"), int(policy.MaxPolicyReadFieldValueBytes+1))}
	packed = callHostTestFrame(t, runtime, guest, overflowHost, pluginsdk.PolicyHostReadField, request, budget.MaxOutputBytes, budget)
	status, required := pluginsdk.UnpackPolicyHostResult(packed)
	if status != pluginsdk.PolicyStatusResourceExhausted || required != budget.MaxOutputBytes+1 {
		t.Fatalf("overflow ReadField status=%d required=%d, want resource-exhausted/%d", status, required, budget.MaxOutputBytes+1)
	}
	select {
	case event := <-events:
		if event.Code != ErrorOutputBudget || event.Dimension != pluginsdk.BudgetDimensionOutput {
			t.Fatalf("overflow event=%+v, want output budget dimension", event)
		}
	default:
		t.Fatal("overflow ReadField was not observed")
	}
}

func TestWASMHostReadFieldEncodesPresentEmptySeparatelyFromMissing(t *testing.T) {
	ctx := context.Background()
	runtime, err := NewRuntime(ctx, RuntimeOptions{MaxMemoryPages: 16})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runtime.Close(context.Background()) })
	generation, err := runtime.CompileGeneration(ctx, verifiedFixture(t), GenerationConfig{
		ID: "host-read-field-presence", InitRequest: compatfixture.CanonicalPolicyV1InitRequest(),
		Budget: Budget{MaxMemoryPages: 16, MaxConcurrency: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	guest, err := generation.acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer generation.release(guest, true)
	request := marshalHostTestMessage(t, "ReadFieldRequest", func(message protoreflect.Message) {
		message.Set(policyField(message.Interface(), "name"), protoreflect.ValueOfString("request.query"))
	})
	budget := Budget{MaxInputBytes: uint32(len(request)), MaxOutputBytes: uint32(pluginsdk.PolicyV1MaxOutputFrameBytes)}

	for name, test := range map[string]struct {
		value []byte
		found bool
	}{
		"present empty": {value: make([]byte, 0), found: true},
		"missing":       {value: nil, found: false},
	} {
		t.Run(name, func(t *testing.T) {
			packed := callHostTestFrame(t, runtime, guest, &readFieldPresenceHost{value: test.value}, pluginsdk.PolicyHostReadField, request, budget.MaxOutputBytes, budget)
			status, written := pluginsdk.UnpackPolicyHostResult(packed)
			if status != pluginsdk.PolicyStatusOK {
				t.Fatalf("ReadField status = %d", status)
			}
			response, ok := guest.module.Memory().Read(32<<10, written)
			if !ok {
				t.Fatal("read BytesResponse")
			}
			message, err := newPolicyMessage("BytesResponse")
			if err != nil {
				t.Fatal(err)
			}
			if err := proto.Unmarshal(response, message); err != nil {
				t.Fatalf("decode BytesResponse: %v", err)
			}
			found := message.ProtoReflect().Get(policyField(message, "found")).Bool()
			if found != test.found {
				t.Fatalf("BytesResponse found = %v, want %v", found, test.found)
			}
		})
	}
}

func marshalHostTestMessage(t *testing.T, name protoreflect.Name, populate func(protoreflect.Message)) []byte {
	t.Helper()
	message, err := newPolicyMessage(name)
	if err != nil {
		t.Fatal(err)
	}
	populate(message.ProtoReflect())
	encoded, err := (proto.MarshalOptions{Deterministic: true}).Marshal(message)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func callHostTestFrame(t *testing.T, runtime *Runtime, guest *instance, host pluginsdk.PolicyHost, name string, request []byte, responseCapacity uint32, budget Budget) uint64 {
	t.Helper()
	const requestPointer = uint32(16 << 10)
	const responsePointer = uint32(32 << 10)
	if !guest.module.Memory().Write(requestPointer, request) {
		t.Fatal("write host test request")
	}
	stack := []uint64{uint64(requestPointer), uint64(len(request)), uint64(responsePointer), uint64(responseCapacity)}
	return runtime.callHost(contextWithHost(context.Background(), "host-budget-dimensions", host, budget), guest.module, name, stack)
}

type dimensionPolicyHost struct {
	testPolicyHost
	statePutError error
}

type readFieldBoundaryHost struct {
	testPolicyHost
	value []byte
}

type readFieldPresenceHost struct {
	testPolicyHost
	value []byte
}

func (host *readFieldPresenceHost) ReadField(context.Context, string) ([]byte, error) {
	return host.value, nil
}

func (host *readFieldBoundaryHost) ReadField(context.Context, string) ([]byte, error) {
	return append([]byte(nil), host.value...), nil
}

func (host *dimensionPolicyHost) StatePut(context.Context, string, []byte) error {
	return host.statePutError
}

type testBudgetDimensionError struct {
	dimension pluginsdk.BudgetDimension
	cause     error
}

func (err *testBudgetDimensionError) Error() string { return "resource exhausted" }
func (err *testBudgetDimensionError) Unwrap() error { return err.cause }
func (err *testBudgetDimensionError) BudgetDimension() pluginsdk.BudgetDimension {
	return err.dimension
}

func verifiedFixture(t *testing.T) VerifiedArtifact {
	t.Helper()
	return verifiedArtifactFromBytes(t, compatfixture.PolicyV1GuestWASM())
}

func verifiedArtifactFromBytes(t *testing.T, wasmBytes []byte) VerifiedArtifact {
	t.Helper()
	digest := sha256.Sum256(wasmBytes)
	artifact, err := AcceptVerifiedArtifact(wasmBytes, hex.EncodeToString(digest[:]), true)
	if err != nil {
		t.Fatal(err)
	}
	return artifact
}

func policyFixtureWithResetBody(t *testing.T, resetBody []byte) []byte {
	t.Helper()
	module := compatfixture.PolicyV1GuestWASM()
	result := append([]byte(nil), module[:len(testWASMHeader)]...)
	remaining := module[len(testWASMHeader):]
	for len(remaining) > 0 {
		sectionID := remaining[0]
		sectionLength, consumed, ok := consumeTestULEB32(remaining[1:])
		if !ok || int(sectionLength) > len(remaining)-1-consumed {
			t.Fatal("malformed compatibility fixture section")
		}
		section := append([]byte(nil), remaining[1+consumed:1+consumed+int(sectionLength)]...)
		remaining = remaining[1+consumed+int(sectionLength):]
		if sectionID == 10 {
			section = replaceLastCodeBody(t, section, resetBody)
		}
		result = append(result, sectionID)
		result = appendTestULEB32(result, uint32(len(section)))
		result = append(result, section...)
	}
	return result
}

func replaceLastCodeBody(t *testing.T, section, replacement []byte) []byte {
	t.Helper()
	count, consumed, ok := consumeTestULEB32(section)
	if !ok || count == 0 {
		t.Fatal("compatibility fixture code vector is missing")
	}
	result := append([]byte(nil), section[:consumed]...)
	remaining := section[consumed:]
	for index := uint32(0); index < count; index++ {
		bodyLength, bodyPrefix, valid := consumeTestULEB32(remaining)
		if !valid || int(bodyLength) > len(remaining)-bodyPrefix {
			t.Fatal("malformed compatibility fixture function body")
		}
		body := remaining[bodyPrefix : bodyPrefix+int(bodyLength)]
		remaining = remaining[bodyPrefix+int(bodyLength):]
		if index == count-1 {
			body = replacement
		}
		result = appendTestULEB32(result, uint32(len(body)))
		result = append(result, body...)
	}
	if len(remaining) != 0 {
		t.Fatal("trailing compatibility fixture code data")
	}
	return result
}

func policyFixtureWithDuplicateFirstImport(t *testing.T) []byte {
	t.Helper()
	return rewritePolicyFixtureSection(t, compatfixture.PolicyV1GuestWASM(), 2, func(section []byte) []byte {
		count, consumed, ok := consumeTestULEB32(section)
		if !ok || count == 0 {
			t.Fatal("compatibility fixture import vector is missing")
		}
		entryLength := wasmImportEntryLength(t, section[consumed:])
		result := appendTestULEB32(nil, count+1)
		result = append(result, section[consumed:consumed+entryLength]...)
		result = append(result, section[consumed:]...)
		return result
	})
}

func wasmImportEntryLength(t *testing.T, entry []byte) int {
	t.Helper()
	remaining := entry
	for index := 0; index < 2; index++ {
		length, consumed, ok := consumeTestULEB32(remaining)
		if !ok || int(length) > len(remaining)-consumed {
			t.Fatal("malformed compatibility fixture import name")
		}
		remaining = remaining[consumed+int(length):]
	}
	if len(remaining) == 0 || remaining[0] != 0 {
		t.Fatal("compatibility fixture first import is not a function")
	}
	remaining = remaining[1:]
	_, consumed, ok := consumeTestULEB32(remaining)
	if !ok {
		t.Fatal("malformed compatibility fixture import type")
	}
	return len(entry) - len(remaining) + consumed
}

func policyFixtureWithSection(t *testing.T, sectionID byte, payload []byte) []byte {
	t.Helper()
	module := compatfixture.PolicyV1GuestWASM()
	result := append([]byte(nil), testWASMHeader...)
	remaining := module[len(testWASMHeader):]
	inserted := false
	for len(remaining) > 0 {
		currentID := remaining[0]
		length, consumed, ok := consumeTestULEB32(remaining[1:])
		if !ok || int(length) > len(remaining)-1-consumed {
			t.Fatal("malformed compatibility fixture section")
		}
		if !inserted && currentID > sectionID {
			result = append(result, sectionID)
			result = appendTestULEB32(result, uint32(len(payload)))
			result = append(result, payload...)
			inserted = true
		}
		fullLength := 1 + consumed + int(length)
		result = append(result, remaining[:fullLength]...)
		remaining = remaining[fullLength:]
	}
	if !inserted {
		result = append(result, sectionID)
		result = appendTestULEB32(result, uint32(len(payload)))
		result = append(result, payload...)
	}
	return result
}

func rewritePolicyFixtureSection(t *testing.T, module []byte, targetID byte, rewrite func([]byte) []byte) []byte {
	t.Helper()
	result := append([]byte(nil), testWASMHeader...)
	remaining := module[len(testWASMHeader):]
	found := false
	for len(remaining) > 0 {
		sectionID := remaining[0]
		length, consumed, ok := consumeTestULEB32(remaining[1:])
		if !ok || int(length) > len(remaining)-1-consumed {
			t.Fatal("malformed compatibility fixture section")
		}
		section := append([]byte(nil), remaining[1+consumed:1+consumed+int(length)]...)
		remaining = remaining[1+consumed+int(length):]
		if sectionID == targetID {
			section = rewrite(section)
			found = true
		}
		result = append(result, sectionID)
		result = appendTestULEB32(result, uint32(len(section)))
		result = append(result, section...)
	}
	if !found {
		t.Fatalf("compatibility fixture section %d is missing", targetID)
	}
	return result
}

func consumeTestULEB32(encoded []byte) (uint32, int, bool) {
	var result uint32
	for index := 0; index < len(encoded) && index < 5; index++ {
		current := encoded[index]
		if index == 4 && current&0xf0 != 0 {
			return 0, 0, false
		}
		result |= uint32(current&0x7f) << (7 * index)
		if current&0x80 == 0 {
			return result, index + 1, true
		}
	}
	return 0, 0, false
}

func appendTestULEB32(target []byte, value uint32) []byte {
	var encoded [binary.MaxVarintLen32]byte
	length := binary.PutUvarint(encoded[:], uint64(value))
	return append(target, encoded[:length]...)
}

type testPolicyHost struct {
	mu             sync.Mutex
	readFieldCalls int
	entered        chan struct{}
	release        chan struct{}
	once           sync.Once
}

type eventCapturePolicyHost struct {
	testPolicyHost
	event pluginsdk.PolicySecurityEvent
	calls int
}

type normalizedHTTPPolicyHost struct {
	testPolicyHost
	snapshot pluginsdk.PolicyNormalizedHTTP
	calls    int
}

func (host *normalizedHTTPPolicyHost) ReadNormalizedHTTP(context.Context) (pluginsdk.PolicyNormalizedHTTP, error) {
	host.calls++
	return host.snapshot, nil
}

func (host *eventCapturePolicyHost) EmitEvent(_ context.Context, event pluginsdk.PolicySecurityEvent) error {
	host.event = event
	host.calls++
	return nil
}

func (host *testPolicyHost) ReadField(context.Context, string) ([]byte, error) {
	host.mu.Lock()
	host.readFieldCalls++
	host.mu.Unlock()
	if host.entered != nil {
		host.once.Do(func() { close(host.entered) })
		<-host.release
	}
	return []byte("GET"), nil
}

func (*testPolicyHost) ReadBodyWindow(context.Context, uint32, uint32) ([]byte, error) {
	return nil, errors.New("unavailable")
}
func (*testPolicyHost) StateGet(context.Context, string) ([]byte, bool, error) {
	return nil, false, errors.New("unavailable")
}
func (*testPolicyHost) StatePut(context.Context, string, []byte) error {
	return errors.New("unavailable")
}
func (*testPolicyHost) EmitEvent(context.Context, pluginsdk.PolicySecurityEvent) error {
	return errors.New("unavailable")
}
func (*testPolicyHost) AddMetric(context.Context, string, int64) error {
	return errors.New("unavailable")
}
