package http

import (
	"net/http"
	"strconv"
	"testing"
)

func TestServiceHistoryHTTPConditionalRestore(t *testing.T) {
	h := newServiceRouterHarness(t)
	code, body := h.do(http.MethodPost, "/panel-api/services", webServiceBody("Original", "edge-v", "http://restore.example.com"), nil)
	if code != http.StatusAccepted {
		t.Fatalf("create: %d %v", code, body)
	}
	created := body["service"].(map[string]any)
	id := strconv.Itoa(int(created["id"].(float64)))
	version := created["version"].(string)
	path := "/panel-api/services/" + id
	patch := map[string]any{"name": "Changed"}
	if code, _ := h.do(http.MethodPatch, path, patch, nil); code != http.StatusPreconditionRequired {
		t.Fatalf("unprotected write: %d", code)
	}
	headers := map[string]string{"If-Match": strconv.Quote(version), "Idempotency-Key": "metadata-1"}
	code, body = h.do(http.MethodPatch, path, patch, headers)
	if code != http.StatusOK || body["change_id"] == nil {
		t.Fatalf("metadata: %d %v", code, body)
	}
	current := body["service"].(map[string]any)["version"].(string)
	if current == version {
		t.Fatal("metadata did not advance version")
	}
	if code, replay := h.do(http.MethodPatch, path, patch, headers); code != http.StatusOK || replay["replayed"] != true || replay["change_id"] != body["change_id"] {
		t.Fatalf("replay: %d %v", code, replay)
	}
	if code, _ := h.do(http.MethodPatch, path, map[string]string{"name": "another"}, headers); code != http.StatusConflict {
		t.Fatalf("changed replay input: %d", code)
	}
	if code, res := h.do(http.MethodPatch, path, patch, map[string]string{"If-Match": version}); code != http.StatusConflict || res["code"] != "service_version_conflict" {
		t.Fatalf("stale: %d %v", code, res)
	}
	code, body = h.do(http.MethodGet, path+"/history", nil, nil)
	if code != http.StatusOK || body["can_restore"] != true {
		t.Fatalf("history: %d %v", code, body)
	}
	history := body["history"].(map[string]any)
	if history["current_version"] != current || len(history["items"].([]any)) != 2 {
		t.Fatalf("versions: %v", history)
	}
	restricted := h.restricted()
	restricted["If-Match"] = current
	restore := map[string]any{"version": version}
	if code, _ := h.do(http.MethodPost, path+"/restore", restore, restricted); code != http.StatusForbidden {
		t.Fatalf("restricted restore: %d", code)
	}
	headers = map[string]string{"If-Match": current}
	code, body = h.do(http.MethodPost, path+"/restore", map[string]any{"version": version, "preview": true}, headers)
	if code != http.StatusOK {
		t.Fatalf("preview: %d %v", code, body)
	}
	headers["If-Service-Plan"] = body["preview"].(map[string]any)["plan_token"].(string)
	code, body = h.do(http.MethodPost, path+"/restore", restore, headers)
	if code != http.StatusOK || body["service"].(map[string]any)["name"] != "Original" {
		t.Fatalf("restore: %d %v", code, body)
	}
}
