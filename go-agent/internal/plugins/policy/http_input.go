package policy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

// HTTPProjection supplies IP event labels only when bodyLimit is zero.
// Positive limits request the canonical HTTP fields and bounded body.
// Each call transfers its newly allocated map and byte slices to the evaluator.
// The source, request ID and entry binding never come from the projection.
type HTTPProjection func(bodyLimit int) (map[string][]byte, BodyWindow, string)

func EvaluateHTTP(ctx context.Context, evaluator Evaluator, ref *model.PolicyRef, entryID, requestID string, metadata CanonicalMetadata, project HTTPProjection) Decision {
	if ref == nil {
		return Decision{Action: ActionAllow}
	}
	build := func(bodyLimit int) Input {
		fields, body, failure := project(bodyLimit)
		if failure == "" {
			input, err := inputFromOwnedFields(ExtensionHTTP, requestID, metadata, fields, body)
			if err == nil {
				return input.WithEntryID(entryID)
			}
			failure = "invalid-result"
		}
		return NewFailedAdmissionInput(ExtensionHTTP, "admission-failure", entryID, failure)
	}
	if generation, ok := evaluator.(*GenerationEvaluator); ok && generation != nil {
		return generation.evaluate(ctx, ref, Input{extensionPoint: ExtensionHTTP}, build)
	}
	input := build(MaxWAFHTTPBodyWindowBytes)
	if input.preflightFailure != "" {
		return AdmissionFailure(ctx, evaluator, ref, ExtensionHTTP, entryID, input.preflightFailure)
	}
	return evaluator.Evaluate(ctx, ref, input)
}

func integratedIP(first model.PolicyStage) bool {
	return first.Kind == model.PolicyKindIP && first.PluginID == "waf" &&
		first.SignatureVerified && first.PolicyID == first.InstanceID && first.PolicySettings != nil &&
		first.PolicySettings.Settings.Handling == sdk.PolicyModeHandlingRaw
}

// Only use the reduced read window for guests with verified defaults and bounds.
// Unknown packages and versions must retain the host's full 64 KiB contract.
func supportsWebBodyLimit(stage model.PolicyStage) bool {
	switch stage.PluginVersion {
	case "0.5.0", "0.5.1", "0.5.2", "0.5.3":
		return stage.Kind == model.PolicyKindWAF && stage.PluginID == "waf" &&
			stage.SignatureVerified && stage.PolicyID == stage.InstanceID &&
			stage.PolicySettings == nil && len(stage.Config) != 0
	default:
		return false
	}
}

// The generation parses the instance config once. An entry may raise or
// lower that limit. Use the same stage payload that is passed to the guest.
// The guest validates its full config and rejects duplicate or unknown keys.
func webBodyLimit(payload []byte, fallback int) int {
	if len(payload) == 0 {
		return fallback
	}
	var cfg struct {
		Limit json.RawMessage `json:"body_inspect_max_bytes"`
	}
	if json.Unmarshal(payload, &cfg) != nil {
		return MaxWAFHTTPBodyWindowBytes
	}
	if len(cfg.Limit) == 0 {
		return fallback
	}
	var limit int
	if json.Unmarshal(cfg.Limit, &limit) != nil || limit < 4096 || limit > MaxWAFHTTPBodyWindowBytes {
		return MaxWAFHTTPBodyWindowBytes
	}
	return limit
}

// ReadHTTPBodyWindow owns its bounded prefix. Both the policy window and the
// replay reader reference the same bytes. No mutable slice escapes to the
// caller or guest. A declared large upload needs no extra byte to determine
// truncation. For unknown lengths, replay the probe byte as well.
func ReadHTTPBodyWindow(source io.Reader, length int64, limit int) (BodyWindow, io.Reader, error) {
	if limit <= 0 || limit > MaxWAFHTTPBodyWindowBytes {
		return BodyWindow{}, nil, errors.New("HTTP body window outside host bounds")
	}
	var data []byte
	var err error
	if length < 0 {
		data, err = readStreamingPrefix(source, limit+1)
	} else {
		data = make([]byte, min(length, int64(limit)))
		_, err = io.ReadFull(source, data)
	}
	if err != nil {
		return BodyWindow{}, nil, err
	}
	window := BodyWindow{prefix: data[:min(len(data), limit)], complete: true}
	if length > int64(limit) {
		window.complete, window.skipReason = false, BodyLimitExceeded
	} else if len(data) > limit {
		window.complete, window.skipReason = false, BodyStreaming
	}
	return window, bytes.NewReader(data), nil
}

// Start small for short chunked forms. Larger uploads need at most two
// expansions, including the one-byte completeness probe. Do not treat a
// broken stream (io.ErrUnexpectedEOF) as a complete body.
func readStreamingPrefix(source io.Reader, size int) ([]byte, error) {
	data := make([]byte, 0, min(size, 1024))
	for empty := 0; len(data) < size; {
		if len(data) == cap(data) {
			next := size
			if len(data) < 4096 {
				next = min(size, 4096)
			}
			grown := make([]byte, len(data), next)
			copy(grown, data)
			data = grown
		}
		n, err := source.Read(data[len(data):cap(data)])
		data = data[:len(data)+n]
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if n > 0 {
			empty = 0
		} else if empty++; empty == 100 {
			return nil, io.ErrNoProgress
		}
	}
	return data, nil
}
