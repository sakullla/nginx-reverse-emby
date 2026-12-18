package protoschema

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/plugin-sdk/go/internal/protogen"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestCanonicalDescriptorsMatchCheckedInIDL(t *testing.T) {
	sdkRoot := filepath.Join("..", "..")
	compiled, err := protogen.CompileDescriptorSet(context.Background(), sdkRoot)
	if err != nil {
		t.Fatal(err)
	}
	checkedIn, err := DescriptorSetBytes()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(compiled, checkedIn) {
		t.Fatal("checked-in descriptor set differs from canonical policy.proto/plugin.proto compilation")
	}
	digest := sha256.Sum256(checkedIn)
	if got := hex.EncodeToString(digest[:]); got != CanonicalDescriptorSetSHA256 {
		t.Fatalf("descriptor checksum = %s, want %s", got, CanonicalDescriptorSetSHA256)
	}
	generated, err := protogen.RenderGo(compiled)
	if err != nil {
		t.Fatal(err)
	}
	checkedSource, err := os.ReadFile("descriptors_gen.go")
	if err != nil {
		t.Fatal(err)
	}
	normalizeNewlines := func(value []byte) []byte {
		return bytes.ReplaceAll(value, []byte("\r\n"), []byte("\n"))
	}
	if !bytes.Equal(normalizeNewlines(generated), normalizeNewlines(checkedSource)) {
		t.Fatal("descriptor generator output is not reproducible")
	}
}

func TestPolicyV1DescriptorSurfaceIsStable(t *testing.T) {
	files, err := Files()
	if err != nil {
		t.Fatal(err)
	}
	file, err := files.FindFileByPath(PolicyV1File)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(file.Package()); got != "nre.plugin.policy.v1" {
		t.Fatalf("policy package = %q", got)
	}
	if file.Syntax() != protoreflect.Proto3 || file.Services().Len() != 0 || file.Extensions().Len() != 0 || file.Enums().Len() != 2 {
		t.Fatalf("policy file surface changed: syntax=%s services=%d extensions=%d enums=%d", file.Syntax(), file.Services().Len(), file.Extensions().Len(), file.Enums().Len())
	}
	if got := file.Options().(*descriptorpb.FileOptions).GetGoPackage(); got != "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go/policyv1" {
		t.Fatalf("policy go_package = %q", got)
	}
	assertMessages(t, file.Messages(), []messageExpectation{
		{"InitRequest", []fieldExpectation{{"config", 1, protoreflect.BytesKind, false, ""}, {"granted_scopes", 2, protoreflect.StringKind, true, ""}, {"generation", 3, protoreflect.StringKind, false, ""}}},
		{"EvaluateRequest", []fieldExpectation{{"extension_point", 1, protoreflect.StringKind, false, ""}, {"request_id", 2, protoreflect.StringKind, false, ""}, {"payload", 3, protoreflect.BytesKind, false, ""}, {"normalized_http", 4, protoreflect.BytesKind, false, ""}}},
		{"EvaluateResponse", []fieldExpectation{{"success", 1, protoreflect.MessageKind, false, "nre.plugin.policy.v1.EvaluateSuccess"}, {"error", 2, protoreflect.MessageKind, false, "nre.plugin.policy.v1.RuntimeError"}}},
		{"EvaluateSuccess", []fieldExpectation{{"action", 1, protoreflect.EnumKind, false, "nre.plugin.policy.v1.EvaluateSuccess.Action"}, {"payload", 2, protoreflect.BytesKind, false, ""}}},
		{"RuntimeError", []fieldExpectation{{"code", 1, protoreflect.EnumKind, false, "nre.plugin.policy.v1.RuntimeErrorCode"}, {"message", 2, protoreflect.StringKind, false, ""}, {"retryable", 3, protoreflect.BoolKind, false, ""}}},
		{"ReadFieldRequest", []fieldExpectation{{"name", 1, protoreflect.StringKind, false, ""}}},
		{"ReadNormalizedHTTPRequest", []fieldExpectation{}},
		{"NormalizedHTTPResponse", []fieldExpectation{{"path", 1, protoreflect.BytesKind, false, ""}, {"query", 2, protoreflect.BytesKind, false, ""}, {"headers", 3, protoreflect.BytesKind, false, ""}, {"trusted_source", 4, protoreflect.BytesKind, false, ""}, {"trusted_source_authenticated", 5, protoreflect.BoolKind, false, ""}, {"body_window_complete", 6, protoreflect.BoolKind, false, ""}, {"body_window_length", 7, protoreflect.Uint32Kind, false, ""}, {"method", 8, protoreflect.BytesKind, false, ""}}},
		{"ReadBodyWindowRequest", []fieldExpectation{{"offset", 1, protoreflect.Uint32Kind, false, ""}, {"length", 2, protoreflect.Uint32Kind, false, ""}}},
		{"StateGetRequest", []fieldExpectation{{"key", 1, protoreflect.StringKind, false, ""}}},
		{"StatePutRequest", []fieldExpectation{{"key", 1, protoreflect.StringKind, false, ""}, {"value", 2, protoreflect.BytesKind, false, ""}}},
		{"EmitEventRequest", []fieldExpectation{{"code", 1, protoreflect.EnumKind, false, "nre.plugin.policy.v1.EmitEventRequest.Code"}, {"action", 2, protoreflect.EnumKind, false, "nre.plugin.policy.v1.EmitEventRequest.Action"}, {"rule_index", 3, protoreflect.Uint32Kind, false, ""}, {"dataset_index", 4, protoreflect.Uint32Kind, false, ""}, {"classification_index", 5, protoreflect.Uint32Kind, false, ""}, {"outbound_index", 6, protoreflect.Uint32Kind, false, ""}, {"reason", 7, protoreflect.EnumKind, false, "nre.plugin.policy.v1.EmitEventRequest.Reason"}, {"domain_source", 8, protoreflect.EnumKind, false, "nre.plugin.policy.v1.EmitEventRequest.DomainSource"}}},
		{"AddMetricRequest", []fieldExpectation{{"name", 1, protoreflect.StringKind, false, ""}, {"delta", 2, protoreflect.Sint64Kind, false, ""}}},
		{"BytesResponse", []fieldExpectation{{"value", 1, protoreflect.BytesKind, false, ""}, {"found", 2, protoreflect.BoolKind, false, ""}}},
		{"ReadTrustedSourceRequest", []fieldExpectation{}},
		{"TrustedSource", []fieldExpectation{{"instance_id", 1, protoreflect.StringKind, false, ""}, {"generation", 2, protoreflect.StringKind, false, ""}, {"entry_id", 3, protoreflect.StringKind, false, ""}, {"peer_address", 4, protoreflect.BytesKind, false, ""}, {"source_address", 5, protoreflect.BytesKind, false, ""}, {"authority", 6, protoreflect.EnumKind, false, "nre.plugin.policy.v1.TrustedSource.Authority"}}},
		{"TrustedSourceResponse", []fieldExpectation{{"source", 1, protoreflect.MessageKind, false, "nre.plugin.policy.v1.TrustedSource"}, {"error", 2, protoreflect.MessageKind, false, "nre.plugin.policy.v1.RuntimeError"}}},
		{"DatasetReference", []fieldExpectation{{"handle", 1, protoreflect.StringKind, false, ""}, {"instance_id", 2, protoreflect.StringKind, false, ""}, {"generation", 3, protoreflect.StringKind, false, ""}, {"source_id", 4, protoreflect.StringKind, false, ""}, {"version_digest", 5, protoreflect.StringKind, false, ""}}},
		{"DatasetResolveRequest", []fieldExpectation{{"source_id", 1, protoreflect.StringKind, false, ""}, {"max_duration_micros", 2, protoreflect.Uint32Kind, false, ""}, {"max_response_bytes", 3, protoreflect.Uint32Kind, false, ""}}},
		{"DatasetResolveResponse", []fieldExpectation{{"reference", 1, protoreflect.MessageKind, false, "nre.plugin.policy.v1.DatasetReference"}, {"error", 2, protoreflect.MessageKind, false, "nre.plugin.policy.v1.RuntimeError"}}},
		{"DatasetClassification", []fieldExpectation{{"name", 1, protoreflect.StringKind, false, ""}, {"kind", 2, protoreflect.EnumKind, false, "nre.plugin.policy.v1.DatasetClassification.Kind"}}},
		{"DatasetQueryRequest", []fieldExpectation{{"reference", 1, protoreflect.MessageKind, false, "nre.plugin.policy.v1.DatasetReference"}, {"classifications", 2, protoreflect.MessageKind, true, "nre.plugin.policy.v1.DatasetClassification"}, {"max_duration_micros", 3, protoreflect.Uint32Kind, false, ""}, {"max_response_bytes", 4, protoreflect.Uint32Kind, false, ""}}},
		{"DatasetMatch", []fieldExpectation{{"index", 1, protoreflect.Uint32Kind, false, ""}, {"matched", 2, protoreflect.BoolKind, false, ""}, {"coverage", 3, protoreflect.EnumKind, false, "nre.plugin.policy.v1.DatasetMatch.Coverage"}}},
		{"DatasetQueryResponse", []fieldExpectation{{"reference", 1, protoreflect.MessageKind, false, "nre.plugin.policy.v1.DatasetReference"}, {"status", 2, protoreflect.EnumKind, false, "nre.plugin.policy.v1.DatasetQueryResponse.Status"}, {"matches", 3, protoreflect.MessageKind, true, "nre.plugin.policy.v1.DatasetMatch"}}},
		{"MonotonicNowRequest", []fieldExpectation{}},
		{"MonotonicNowResponse", []fieldExpectation{{"nanoseconds", 1, protoreflect.Uint64Kind, false, ""}}},
		{"StateCompareAndSwapRequest", []fieldExpectation{{"key", 1, protoreflect.StringKind, false, ""}, {"expected_present", 2, protoreflect.BoolKind, false, ""}, {"expected_value", 3, protoreflect.BytesKind, false, ""}, {"new_value", 4, protoreflect.BytesKind, false, ""}, {"ttl_ms", 5, protoreflect.Uint64Kind, false, ""}}},
		{"StateCompareAndSwapResponse", []fieldExpectation{{"swapped", 1, protoreflect.BoolKind, false, ""}, {"current_present", 2, protoreflect.BoolKind, false, ""}, {"current_value", 3, protoreflect.BytesKind, false, ""}}},
	})
	assertEnum(t, file.Enums().ByName("ABIStatus"), []enumValueExpectation{{"ABI_STATUS_OK", 0}, {"ABI_STATUS_INVALID_ARGUMENT", 1}, {"ABI_STATUS_PERMISSION_DENIED", 2}, {"ABI_STATUS_RESOURCE_EXHAUSTED", 3}, {"ABI_STATUS_DEADLINE_EXCEEDED", 4}, {"ABI_STATUS_UNAVAILABLE", 5}, {"ABI_STATUS_INCOMPATIBLE_ABI", 6}, {"ABI_STATUS_INTERNAL", 7}})
	assertRuntimeErrorEnum(t, file.Enums().ByName("RuntimeErrorCode"))
	assertExclusiveResult(t, file.Messages().ByName("EvaluateResponse"), 2, nil)
	action := file.Messages().ByName("EvaluateSuccess").Enums().ByName("Action")
	assertEnum(t, action, []enumValueExpectation{{"ACTION_UNSPECIFIED", 0}, {"ALLOW", 1}, {"DENY", 2}, {"OBSERVE", 3}})
	emitEvent := file.Messages().ByName("EmitEventRequest")
	assertEnum(t, emitEvent.Enums().ByName("Code"), []enumValueExpectation{{"SECURITY_EVENT_CODE_UNSPECIFIED", 0}, {"SECURITY_EVENT_CODE_WAF_RULE_MATCH", 1}, {"SECURITY_EVENT_CODE_IP_RULE_MATCH", 2}, {"SECURITY_EVENT_CODE_IP_CHECK_FAILURE", 3}, {"SECURITY_EVENT_CODE_ROUTING_RULE_MATCH", 4}, {"SECURITY_EVENT_CODE_ROUTING_FAILURE", 5}})
	assertEnum(t, emitEvent.Enums().ByName("Action"), []enumValueExpectation{{"SECURITY_EVENT_ACTION_UNSPECIFIED", 0}, {"SECURITY_EVENT_ACTION_OBSERVE", 1}, {"SECURITY_EVENT_ACTION_DENY", 2}, {"SECURITY_EVENT_ACTION_ALLOW", 3}, {"SECURITY_EVENT_ACTION_DIRECT", 4}, {"SECURITY_EVENT_ACTION_UPSTREAM", 5}})
	assertEnum(t, emitEvent.Enums().ByName("Reason"), []enumValueExpectation{{"SECURITY_EVENT_REASON_NONE", 0}, {"SECURITY_EVENT_REASON_SOURCE_UNAUTHENTICATED", 1}, {"SECURITY_EVENT_REASON_DATASET_UNAVAILABLE", 2}, {"SECURITY_EVENT_REASON_CLASSIFICATION_MISSING", 3}, {"SECURITY_EVENT_REASON_BUDGET_EXCEEDED", 4}, {"SECURITY_EVENT_REASON_UPSTREAM_UNAVAILABLE", 5}, {"SECURITY_EVENT_REASON_UPSTREAM_AUTHENTICATION", 6}, {"SECURITY_EVENT_REASON_PROTOCOL_UNSUPPORTED", 7}, {"SECURITY_EVENT_REASON_DATA_INVALID", 8}, {"SECURITY_EVENT_REASON_COVERAGE_UNKNOWN", 9}, {"SECURITY_EVENT_REASON_REVOKED", 10}})
	assertEnum(t, emitEvent.Enums().ByName("DomainSource"), []enumValueExpectation{{"SECURITY_EVENT_DOMAIN_SOURCE_UNSPECIFIED", 0}, {"SECURITY_EVENT_DOMAIN_SOURCE_ORIGINAL", 1}, {"SECURITY_EVENT_DOMAIN_SOURCE_HTTP_HOST", 2}, {"SECURITY_EVENT_DOMAIN_SOURCE_TLS_SNI", 3}, {"SECURITY_EVENT_DOMAIN_SOURCE_IP_ONLY", 4}, {"SECURITY_EVENT_DOMAIN_SOURCE_UNAVAILABLE", 5}})
	assertExclusiveResult(t, file.Messages().ByName("TrustedSourceResponse"), 2, nil)
	assertExclusiveResult(t, file.Messages().ByName("DatasetResolveResponse"), 2, nil)
	assertEnum(t, file.Messages().ByName("TrustedSource").Enums().ByName("Authority"), []enumValueExpectation{{"AUTHORITY_UNSPECIFIED", 0}, {"AUTHORITY_SOCKET", 1}, {"AUTHORITY_XFF", 2}, {"AUTHORITY_PROXY", 3}, {"AUTHORITY_RELAY", 4}})
	assertEnum(t, file.Messages().ByName("DatasetClassification").Enums().ByName("Kind"), []enumValueExpectation{{"KIND_UNSPECIFIED", 0}, {"KIND_COUNTRY", 1}, {"KIND_REGION", 2}, {"KIND_CIDR", 3}})
	assertEnum(t, file.Messages().ByName("DatasetMatch").Enums().ByName("Coverage"), []enumValueExpectation{{"COVERAGE_UNSPECIFIED", 0}, {"COVERAGE_COVERED", 1}, {"COVERAGE_UNKNOWN", 2}, {"COVERAGE_UNSUPPORTED_FAMILY", 3}})
	assertEnum(t, file.Messages().ByName("DatasetQueryResponse").Enums().ByName("Status"), []enumValueExpectation{{"STATUS_UNSPECIFIED", 0}, {"STATUS_OK", 1}, {"STATUS_UNAVAILABLE", 2}, {"STATUS_MISSING_CLASSIFICATION", 3}, {"STATUS_BUDGET_EXCEEDED", 4}, {"STATUS_UNAUTHORIZED", 5}, {"STATUS_STALE_REFERENCE", 6}, {"STATUS_INVALID_DATA", 7}})
}

func TestRPCV1ServiceAndMessageSurfaceIsStable(t *testing.T) {
	files, err := Files()
	if err != nil {
		t.Fatal(err)
	}
	file, err := files.FindFileByPath(RPCV1File)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(file.Package()); got != "nre.plugin.rpc.v1" {
		t.Fatalf("RPC package = %q", got)
	}
	if file.Syntax() != protoreflect.Proto3 || file.Services().Len() != 1 || file.Extensions().Len() != 0 || file.Enums().Len() != 2 {
		t.Fatalf("RPC file surface changed: syntax=%s services=%d extensions=%d enums=%d", file.Syntax(), file.Services().Len(), file.Extensions().Len(), file.Enums().Len())
	}
	if got := file.Options().(*descriptorpb.FileOptions).GetGoPackage(); got != "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go/rpcv1" {
		t.Fatalf("RPC go_package = %q", got)
	}
	assertMessages(t, file.Messages(), []messageExpectation{
		{"HandshakeRequest", []fieldExpectation{{"abi", 1, protoreflect.StringKind, false, ""}, {"plugin_id", 2, protoreflect.StringKind, false, ""}, {"plugin_version", 3, protoreflect.StringKind, false, ""}, {"package_digest", 4, protoreflect.StringKind, false, ""}, {"artifact_digest", 5, protoreflect.StringKind, false, ""}, {"granted_scopes", 6, protoreflect.StringKind, true, ""}, {"generation", 7, protoreflect.StringKind, false, ""}, {"required_features", 8, protoreflect.StringKind, true, ""}}},
		{"HandshakeResponse", []fieldExpectation{{"abi", 1, protoreflect.StringKind, false, ""}, {"capabilities", 2, protoreflect.StringKind, true, ""}, {"features", 3, protoreflect.StringKind, true, ""}}},
		{"LifecycleRequest", []fieldExpectation{{"generation", 1, protoreflect.StringKind, false, ""}, {"config", 2, protoreflect.BytesKind, false, ""}}},
		{"LifecycleResponse", []fieldExpectation{{"success", 1, protoreflect.MessageKind, false, "nre.plugin.rpc.v1.LifecycleSuccess"}, {"error", 2, protoreflect.MessageKind, false, "nre.plugin.rpc.v1.RuntimeError"}}},
		{"LifecycleSuccess", []fieldExpectation{{"ready", 1, protoreflect.BoolKind, false, ""}}},
		{"ActionRequest", []fieldExpectation{{"generation", 1, protoreflect.StringKind, false, ""}, {"action_id", 2, protoreflect.StringKind, false, ""}, {"target_kind", 3, protoreflect.StringKind, false, ""}, {"target_id", 4, protoreflect.StringKind, false, ""}, {"operation_id", 5, protoreflect.StringKind, false, ""}, {"resource_handle", 6, protoreflect.StringKind, false, ""}, {"resource_results", 7, protoreflect.MessageKind, true, "nre.plugin.rpc.v1.ResourceResult"}}},
		{"ResourceCall", []fieldExpectation{{"request_id", 1, protoreflect.StringKind, false, ""}, {"resource_handle", 2, protoreflect.StringKind, false, ""}, {"operation", 3, protoreflect.EnumKind, false, "nre.plugin.rpc.v1.ResourceOperation"}, {"input", 4, protoreflect.BytesKind, false, ""}}},
		{"ResourceResult", []fieldExpectation{{"request_id", 1, protoreflect.StringKind, false, ""}, {"value", 2, protoreflect.BytesKind, false, ""}, {"error", 3, protoreflect.MessageKind, false, "nre.plugin.rpc.v1.RuntimeError"}}},
		{"ActionPlanResponse", []fieldExpectation{{"calls", 1, protoreflect.MessageKind, true, "nre.plugin.rpc.v1.ResourceCall"}, {"error", 2, protoreflect.MessageKind, false, "nre.plugin.rpc.v1.RuntimeError"}}},
		{"ActionResponse", []fieldExpectation{{"operation_id", 3, protoreflect.StringKind, false, ""}, {"success", 1, protoreflect.MessageKind, false, "nre.plugin.rpc.v1.ActionSuccess"}, {"error", 2, protoreflect.MessageKind, false, "nre.plugin.rpc.v1.RuntimeError"}, {"pending", 4, protoreflect.MessageKind, false, "nre.plugin.rpc.v1.ActionPending"}, {"missing", 5, protoreflect.MessageKind, false, "nre.plugin.rpc.v1.ActionMissing"}}},
		{"ActionSuccess", []fieldExpectation{{"accepted", 1, protoreflect.BoolKind, false, ""}}},
		{"ActionPending", []fieldExpectation{}},
		{"ActionMissing", []fieldExpectation{}},
		{"ActionQueryRequest", []fieldExpectation{{"generation", 1, protoreflect.StringKind, false, ""}, {"operation_id", 2, protoreflect.StringKind, false, ""}}},
		{"PluginCallRequest", []fieldExpectation{{"generation", 1, protoreflect.StringKind, false, ""}, {"name", 2, protoreflect.StringKind, false, ""}, {"payload", 3, protoreflect.BytesKind, false, ""}}},
		{"PluginCallResponse", []fieldExpectation{{"payload", 1, protoreflect.BytesKind, false, ""}, {"error", 2, protoreflect.MessageKind, false, "nre.plugin.rpc.v1.RuntimeError"}}},
		{"RuntimeError", []fieldExpectation{{"code", 1, protoreflect.EnumKind, false, "nre.plugin.rpc.v1.RuntimeErrorCode"}, {"message", 2, protoreflect.StringKind, false, ""}, {"retryable", 3, protoreflect.BoolKind, false, ""}}},
	})
	assertRuntimeErrorEnum(t, file.Enums().ByName("RuntimeErrorCode"))
	resourceOperation := file.Enums().ByName("ResourceOperation")
	assertEnum(t, resourceOperation, []enumValueExpectation{{"RESOURCE_OPERATION_UNSPECIFIED", 0}, {"RESOURCE_OPERATION_INSPECT", 1}, {"RESOURCE_OPERATION_PROBE", 2}, {"RESOURCE_OPERATION_TRAFFIC_SUMMARY", 3}, {"RESOURCE_OPERATION_DNS_APPLY", 4}})
	if resourceOperation.Values().ByName("RESOURCE_OPERATION_DOCKER_REQUEST") != nil {
		t.Fatal("RESOURCE_OPERATION_DOCKER_REQUEST remains in the canonical catalog")
	}
	assertExclusiveResult(t, file.Messages().ByName("LifecycleResponse"), 2, nil)
	assertExclusiveResult(t, file.Messages().ByName("ActionResponse"), 4, map[protoreflect.Name]struct{}{"operation_id": {}})
	assertExclusiveResult(t, file.Messages().ByName("ResourceResult"), 2, map[protoreflect.Name]struct{}{"request_id": {}})
	assertExclusiveResult(t, file.Messages().ByName("PluginCallResponse"), 2, nil)
	services := file.Services()
	if services.Len() != 1 || services.Get(0).Name() != "PluginRuntime" {
		t.Fatalf("RPC services changed: %v", services.Len())
	}
	methods := services.Get(0).Methods()
	wantMethods := []struct{ name, input, output string }{
		{"Handshake", "nre.plugin.rpc.v1.HandshakeRequest", "nre.plugin.rpc.v1.HandshakeResponse"},
		{"Prepare", "nre.plugin.rpc.v1.LifecycleRequest", "nre.plugin.rpc.v1.LifecycleResponse"},
		{"Activate", "nre.plugin.rpc.v1.LifecycleRequest", "nre.plugin.rpc.v1.LifecycleResponse"},
		{"PlanAction", "nre.plugin.rpc.v1.ActionRequest", "nre.plugin.rpc.v1.ActionPlanResponse"},
		{"InvokeAction", "nre.plugin.rpc.v1.ActionRequest", "nre.plugin.rpc.v1.ActionResponse"},
		{"QueryAction", "nre.plugin.rpc.v1.ActionQueryRequest", "nre.plugin.rpc.v1.ActionResponse"},
		{"Stop", "nre.plugin.rpc.v1.LifecycleRequest", "nre.plugin.rpc.v1.LifecycleResponse"},
		{"Call", "nre.plugin.rpc.v1.PluginCallRequest", "nre.plugin.rpc.v1.PluginCallResponse"},
	}
	if methods.Len() != len(wantMethods) {
		t.Fatalf("RPC method count = %d", methods.Len())
	}
	for index, want := range wantMethods {
		method := methods.Get(index)
		if string(method.Name()) != want.name || string(method.Input().FullName()) != want.input || string(method.Output().FullName()) != want.output || method.IsStreamingClient() || method.IsStreamingServer() {
			t.Fatalf("RPC method %d changed: %s(%s) returns (%s), client_stream=%t server_stream=%t", index, method.Name(), method.Input().FullName(), method.Output().FullName(), method.IsStreamingClient(), method.IsStreamingServer())
		}
	}
}

type fieldExpectation struct {
	name     protoreflect.Name
	number   protoreflect.FieldNumber
	kind     protoreflect.Kind
	repeated bool
	typeName protoreflect.FullName
}

type messageExpectation struct {
	name   protoreflect.Name
	fields []fieldExpectation
}

func assertMessages(t *testing.T, messages protoreflect.MessageDescriptors, want []messageExpectation) {
	t.Helper()
	if messages.Len() != len(want) {
		t.Fatalf("message count = %d, want %d", messages.Len(), len(want))
	}
	for messageIndex, expectedMessage := range want {
		message := messages.Get(messageIndex)
		if message.Name() != expectedMessage.name {
			t.Fatalf("message %d = %q, want %q", messageIndex, message.Name(), expectedMessage.name)
		}
		fields := message.Fields()
		if fields.Len() != len(expectedMessage.fields) {
			t.Fatalf("message %s field count = %d, want %d", message.Name(), fields.Len(), len(expectedMessage.fields))
		}
		for fieldIndex, expectedField := range expectedMessage.fields {
			field := fields.Get(fieldIndex)
			var typeName protoreflect.FullName
			if field.Message() != nil {
				typeName = field.Message().FullName()
			} else if field.Enum() != nil {
				typeName = field.Enum().FullName()
			}
			if field.Name() != expectedField.name || field.Number() != expectedField.number || field.Kind() != expectedField.kind || (field.Cardinality() == protoreflect.Repeated) != expectedField.repeated || typeName != expectedField.typeName {
				t.Fatalf("message %s field %d changed: name=%s number=%d kind=%s repeated=%t type=%s", message.Name(), fieldIndex, field.Name(), field.Number(), field.Kind(), field.Cardinality() == protoreflect.Repeated, typeName)
			}
		}
	}
}

type enumValueExpectation struct {
	name   protoreflect.Name
	number protoreflect.EnumNumber
}

func assertEnum(t *testing.T, enum protoreflect.EnumDescriptor, want []enumValueExpectation) {
	t.Helper()
	if enum == nil {
		t.Fatal("enum surface changed: descriptor is missing")
	}
	if enum.Values().Len() != len(want) {
		t.Fatalf("enum surface changed: descriptor=%v values=%d", enum, enum.Values().Len())
	}
	for index, expected := range want {
		value := enum.Values().Get(index)
		if value.Name() != expected.name || value.Number() != expected.number {
			t.Fatalf("enum value %d changed: %s=%d", index, value.Name(), value.Number())
		}
	}
}

func assertRuntimeErrorEnum(t *testing.T, enum protoreflect.EnumDescriptor) {
	t.Helper()
	assertEnum(t, enum, []enumValueExpectation{
		{"RUNTIME_ERROR_CODE_UNSPECIFIED", 0},
		{"RUNTIME_ERROR_CODE_INVALID_ARGUMENT", 1},
		{"RUNTIME_ERROR_CODE_PERMISSION_DENIED", 2},
		{"RUNTIME_ERROR_CODE_RESOURCE_EXHAUSTED", 3},
		{"RUNTIME_ERROR_CODE_DEADLINE_EXCEEDED", 4},
		{"RUNTIME_ERROR_CODE_UNAVAILABLE", 5},
		{"RUNTIME_ERROR_CODE_INCOMPATIBLE_ABI", 6},
		{"RUNTIME_ERROR_CODE_INTERNAL", 7},
	})
}

func assertExclusiveResult(t *testing.T, message protoreflect.MessageDescriptor, resultFields int, envelopeFields map[protoreflect.Name]struct{}) {
	t.Helper()
	if message == nil || message.Oneofs().Len() != 1 || message.Oneofs().Get(0).Name() != "result" || message.Oneofs().Get(0).Fields().Len() != resultFields {
		t.Fatalf("%v does not define the canonical exclusive result oneof", message)
	}
	for index := 0; index < message.Fields().Len(); index++ {
		field := message.Fields().Get(index)
		if _, ok := envelopeFields[field.Name()]; ok {
			if field.ContainingOneof() != nil {
				t.Fatalf("%s.%s must remain outside the result oneof", message.FullName(), field.Name())
			}
			continue
		}
		if field.ContainingOneof() != message.Oneofs().Get(0) {
			t.Fatalf("%s.%s is outside the result oneof", message.FullName(), field.Name())
		}
	}
}
