//go:build !integration

package wasm

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/policy"
	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
	"github.com/sakullla/nginx-reverse-emby/plugin-sdk/go/protoschema"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

func TestPolicyWireMatchesSDK(t *testing.T) {
	descriptor, err := protoschema.Message("nre.plugin.policy.v1.EvaluateRequest")
	if err != nil {
		t.Fatal(err)
	}
	http := appendNormalizedHTTPResponse(nil, sdk.PolicyNormalizedHTTP{
		Method:                     make([]byte, policy.MaxWAFHTTPMethodBytes),
		Path:                       make([]byte, policy.MaxWAFHTTPFieldValueBytes),
		Query:                      make([]byte, policy.MaxWAFHTTPFieldValueBytes),
		Headers:                    make([]byte, policy.MaxWAFHTTPHeadersBytes),
		TrustedSource:              make([]byte, policy.MaxWAFHTTPTrustedSourceBytes),
		TrustedSourceAuthenticated: true, BodyWindowComplete: true, BodyWindowLength: policy.MaxWAFHTTPBodyWindowBytes,
	})
	for _, size := range []int{0, 1, 127, 128, 16383, 16384, int(policy.MaxPolicyInputBytes)} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			t.Parallel()
			for _, normalized := range [][]byte{nil, bytes.Clone(http)} {
				payload := bytes.Repeat([]byte{0xff}, size)
				id := "节点-" + strings.Repeat("r", policy.MaxPolicyRequestIDBytes-len("节点-"))
				expected := dynamicpb.NewMessage(descriptor)
				fields := descriptor.Fields()
				expected.Set(fields.ByName("extension_point"), protoreflect.ValueOfString(policy.ExtensionHTTP))
				expected.Set(fields.ByName("request_id"), protoreflect.ValueOfString(id))
				expected.Set(fields.ByName("payload"), protoreflect.ValueOfBytes(payload))
				expected.Set(fields.ByName("normalized_http"), protoreflect.ValueOfBytes(normalized))
				want, err := (proto.MarshalOptions{Deterministic: true}).Marshal(expected)
				if err != nil {
					t.Fatal(err)
				}
				got, err := marshalEvaluateRequest(policy.ExtensionHTTP, id, payload, normalized)
				if err != nil {
					t.Fatal(err)
				}
				sizeFor := policy.PolicyWAFEvaluateRequestFrameBytes
				if normalized == nil {
					sizeFor = policy.PolicyEvaluateRequestFrameBytes
					n, err := sdk.PolicyV1EvaluateRequestFrameBytes(policy.ExtensionHTTP, id, payload)
					if err != nil || n != len(want) {
						t.Fatalf("SDK bytes=%d, expected %d: %v", n, len(want), err)
					}
				}
				n, err := sizeFor(policy.ExtensionHTTP, id, payload)
				if err != nil || n != len(got) {
					t.Fatalf("admission bytes=%d, wire=%d: %v", n, len(got), err)
				}
				clear(payload)
				clear(normalized)
				if !bytes.Equal(got, want) {
					t.Fatal("encoding differs from SDK or retains borrowed input")
				}
			}
		})
	}
	bad := string([]byte{0xff})
	if _, err := marshalEvaluateRequest(policy.ExtensionHTTP, bad, nil, nil); err == nil {
		t.Fatal("invalid UTF-8 request id accepted")
	}
	if _, err := policy.PolicyWAFEvaluateRequestFrameBytes(bad, "id", nil); err == nil {
		t.Fatal("invalid UTF-8 extension accepted")
	}
}

func TestPolicyWireIsolatesMessages(t *testing.T) {
	for _, name := range []protoreflect.Name{"NotAMessage", "Action", "HandshakeRequest", "EvaluateRequest.payload"} {
		if _, err := newPolicyMessage(name); err == nil {
			t.Fatalf("unexpected descriptor for %q", name)
		}
	}
	first, err := newPolicyMessage("EvaluateRequest")
	if err != nil {
		t.Fatal(err)
	}
	id := first.Descriptor().Fields().ByName("request_id")
	first.Set(id, protoreflect.ValueOfString("private"))
	for i := range 16 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			message, err := newPolicyMessage("EvaluateRequest")
			if err != nil {
				t.Fatal(err)
			}
			if message == first || message.Descriptor() != first.Descriptor() || message.Has(id) {
				t.Fatal("mutable message shared or schema relinked")
			}
			message.Set(id, protoreflect.ValueOfString(t.Name()))
			if first.Get(id).String() != "private" {
				t.Fatal("request mutated another message")
			}
		})
	}
	for _, reply := range [][]byte{nil, {0x0a, 0x02, 0x08, 0x01, 0x0a, 0x02, 0x08, 0x02}, {0x0a, 0x02, 0x08, 0x7f}, {0x0a, 0x01}} {
		if _, err := decodeEvaluateResponse(reply); err == nil {
			t.Fatal("invalid response accepted")
		}
	}
}

func BenchmarkEvaluateRoundTrip(b *testing.B) {
	for _, tc := range []struct {
		name string
		size int
	}{{"IP", 0}, {"Web", 8192}} {
		b.Run(tc.name, func(b *testing.B) {
			normalized := make([]byte, tc.size)
			reply := []byte{0x0a, 0x02, 0x08, 0x01}
			b.ReportAllocs()
			for b.Loop() {
				request, err := marshalEvaluateRequest(policy.ExtensionHTTP, "probe", nil, normalized)
				if err != nil || len(request) == 0 {
					b.Fatal(err)
				}
				result, err := decodeEvaluateResponse(reply)
				if err != nil || result.Action != policy.ActionAllow {
					b.Fatal(err)
				}
			}
		})
	}
}
