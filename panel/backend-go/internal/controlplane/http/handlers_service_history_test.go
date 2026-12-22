package http

import (
	"net/http"
	"strconv"
	"testing"
)

func TestServiceHistoryHTTPBatchChecksEachPreview(t *testing.T) {
	h := newServiceRouterHarness(t)
	versions := make(map[int]string)
	var ids []int
	for _, name := range []string{"alpha", "beta", "gamma"} {
		code, body := h.do(http.MethodPost, "/panel-api/services", webServiceBody(name, "edge-v", "http://"+name+".example.com"), nil)
		if code != http.StatusAccepted {
			t.Fatalf("create: %d %v", code, body)
		}
		row := body["service"].(map[string]any)
		id := int(row["id"].(float64))
		ids = append(ids, id)
		versions[id] = row["version"].(string)
	}
	code, body := h.do(http.MethodPost, "/panel-api/services/preview?id="+strconv.Itoa(ids[0])+"&action=disable", map[string]any{}, map[string]string{"If-Match": versions[ids[0]]})
	if code != http.StatusOK {
		t.Fatalf("preview: %d %v", code, body)
	}
	token := body["preview"].(map[string]any)["plan_token"].(string)
	request := map[string]any{"action": "disable", "ids": ids, "versions": versions, "plan_tokens": map[int]string{ids[0]: token, ids[1]: token}}
	code, body = h.do(http.MethodPost, "/panel-api/services/batch", request, nil)
	if code != http.StatusOK {
		t.Fatalf("batch: %d %v", code, body)
	}
	items := body["batch"].(map[string]any)["items"].([]any)
	for i, id := range ids {
		row, found, err := h.store.GetService(t.Context(), id)
		if err != nil || !found || row.Enabled != (i != 0) || items[i].(map[string]any)["ok"] != (i == 0) || (i != 0 && row.ConfigVersion != versions[id]) {
			t.Fatalf("item %d: enabled=%t err=%v item=%v", i, row.Enabled, err, items[i])
		}
	}
}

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

func TestServiceHistoryHTTPDeleteReplayChecksReplacementVisibility(t *testing.T) {
	h := newServiceRouterHarness(t)
	code, body := h.do(http.MethodPost, "/panel-api/services", webServiceBody("original", "edge-v", "http://visible.example"), nil)
	if code != http.StatusAccepted {
		t.Fatalf("create: %d %v", code, body)
	}
	id := int(body["service"].(map[string]any)["id"].(float64))
	original, found, err := h.store.GetService(t.Context(), id)
	if err != nil || !found {
		t.Fatal("missing original")
	}
	headers := h.restricted()
	headers["Idempotency-Key"] = "delete-restricted"
	request := map[string]any{"action": "delete", "ids": []int{id}, "versions": map[int]string{id: original.ConfigVersion}}
	code, body = h.do(http.MethodPost, "/panel-api/services/batch", request, headers)
	if code != http.StatusOK || body["batch"].(map[string]any)["items"].([]any)[0].(map[string]any)["ok"] != true {
		t.Fatalf("delete: %d %v", code, body)
	}
	if err := h.store.DeleteService(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	replacement := original
	replacement.EntryAgentID = "edge-r"
	replacement.Name = "hidden"
	if err := h.store.SaveService(t.Context(), replacement); err != nil {
		t.Fatal(err)
	}
	code, body = h.do(http.MethodPost, "/panel-api/services/batch", request, headers)
	if code != http.StatusForbidden || body["batch"] != nil {
		t.Fatalf("replay bypassed visibility: %d %v", code, body)
	}
}

func TestServiceHistoryHTTPActionPreviewAndBatchIdentity(t *testing.T) {
	h := newServiceRouterHarness(t)
	create := func(name string) (int, string) {
		t.Helper()
		code, body := h.do(http.MethodPost, "/panel-api/services", webServiceBody(name, "edge-v", "http://"+name+".example.com"), nil)
		if code != http.StatusAccepted {
			t.Fatalf("create: %d %v", code, body)
		}
		row := body["service"].(map[string]any)
		return int(row["id"].(float64)), row["version"].(string)
	}
	a, va := create("first")
	b, vb := create("second")
	path := "/panel-api/services/batch"
	headers := map[string]string{"Idempotency-Key": "batch-whole-request"}
	versions := map[int]string{a: va, b: vb}
	batch := func(ids []int, status int) {
		t.Helper()
		code, body := h.do(http.MethodPost, path, map[string]any{"action": "disable", "ids": ids, "versions": versions}, headers)
		if code != status {
			t.Fatalf("batch %v: %d %v", ids, code, body)
		}
		if code == http.StatusOK {
			items := body["batch"].(map[string]any)["items"].([]any)
			if len(items) != 1 || items[0].(map[string]any)["ok"] != true {
				t.Fatalf("batch failed: %v", items)
			}
		}
	}
	batch([]int{a}, http.StatusOK)
	batch([]int{b}, http.StatusConflict)
	batch([]int{a, b}, http.StatusConflict)
	batch([]int{a}, http.StatusOK)
	current, _, err := h.store.GetService(t.Context(), b)
	if err != nil || !current.Enabled || current.ConfigVersion != vb {
		t.Fatal("batch extension changed B")
	}
	headers = map[string]string{"If-Match": vb}
	code, body := h.do(http.MethodPost, "/panel-api/services/preview?id="+strconv.Itoa(b)+"&action=disable", map[string]any{}, headers)
	if code != http.StatusOK {
		t.Fatalf("action preview: %d %v", code, body)
	}
	token := body["preview"].(map[string]any)["plan_token"].(string)
	for _, trial := range []struct {
		token  string
		status int
	}{{"wrong", http.StatusConflict}, {token, http.StatusAccepted}} {
		headers["If-Service-Plan"] = trial.token
		code, body = h.do(http.MethodPatch, "/panel-api/services/"+strconv.Itoa(b), map[string]any{"enabled": false}, headers)
		if code != trial.status {
			t.Fatalf("conditional action: %d %v", code, body)
		}
	}
}
