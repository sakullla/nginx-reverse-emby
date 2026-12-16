package http

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/secrets"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestAlertHandlersCRUDTestDeliveryAndRedaction(t *testing.T) {
	store, err := storage.NewSQLiteStore(t.TempDir(), "local")
	if err != nil {
		t.Fatalf("NewSQLiteStore failed: %v", err)
	}
	defer func() { _ = store.Close() }()

	key := bytes.Repeat([]byte{0x42}, 32)
	vault, err := secrets.NewVault(store, secrets.Keyring{
		CurrentKeyID: "k1",
		Keys:         map[string][]byte{"k1": key},
	})
	if err != nil {
		t.Fatalf("NewVault failed: %v", err)
	}

	webhookHit := false
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		webhookHit = true
		w.WriteHeader(http.StatusOK)
	}))
	defer targetSrv.Close()

	alertSvc := service.NewAlertService(store, vault, service.AlertServiceOptions{
		AllowPrivateTargets: true,
	})
	defer func() { _ = alertSvc.Close() }()

	cfg := config.Default()
	cfg.DataDir = newWritableTestDataDir(t)
	cfg.PanelToken = "panel-secret-token"
	handler, err := NewRouter(Dependencies{
		Config:       cfg,
		AlertService: alertSvc,
		SecretVault:  vault,
	})
	if err != nil {
		t.Fatalf("NewRouter failed: %v", err)
	}
	if closer, ok := handler.(interface{ Close() error }); ok {
		defer func() { _ = closer.Close() }()
	}

	doReq := func(method, path string, body any, authed bool) *httptest.ResponseRecorder {
		var reader *bytes.Reader
		if body != nil {
			encoded, _ := json.Marshal(body)
			reader = bytes.NewReader(encoded)
		} else {
			reader = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, reader)
		req.Header.Set("Content-Type", "application/json")
		if authed {
			req.Header.Set("X-Panel-Token", cfg.PanelToken)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// Unauthenticated request is rejected
	if rec := doReq(http.MethodGet, "/api/alerts/channels", nil, false); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}

	// Create channel with Vault secret
	createRec := doReq(http.MethodPost, "/api/alerts/channels", map[string]any{
		"name":   "Primary Hook",
		"type":   "webhook",
		"events": []string{"node.offline", "cert.renewal_failed"},
		"config": map[string]any{"url": targetSrv.URL},
		"secrets": map[string]string{
			"secret": "super-secret-hmac",
		},
	}, true)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 on create, got %d: %s", createRec.Code, createRec.Body.String())
	}
	if strings.Contains(createRec.Body.String(), "super-secret-hmac") {
		t.Fatalf("create response leaked secret: %s", createRec.Body.String())
	}
	var createResp struct {
		OK      bool                 `json:"ok"`
		Channel service.AlertChannel `json:"channel"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &createResp); err != nil || !createResp.OK || createResp.Channel.ID == "" {
		t.Fatalf("unexpected create response: %s", createRec.Body.String())
	}
	chID := createResp.Channel.ID

	// List channels redacts secret
	listRec := doReq(http.MethodGet, "/api/alerts/channels", nil, true)
	if listRec.Code != http.StatusOK || strings.Contains(listRec.Body.String(), "super-secret-hmac") {
		t.Fatalf("unexpected list response: code=%d body=%s", listRec.Code, listRec.Body.String())
	}

	// Test delivery endpoint
	testRec := doReq(http.MethodPost, "/api/alerts/channels/"+chID+"/test", nil, true)
	if testRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on test send, got %d: %s", testRec.Code, testRec.Body.String())
	}
	if !webhookHit {
		t.Fatalf("expected webhook target to receive test request")
	}

	// List deliveries shows the test delivery
	delRec := doReq(http.MethodGet, "/api/alerts/deliveries?channel_id="+chID+"&limit=10", nil, true)
	if delRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on deliveries, got %d: %s", delRec.Code, delRec.Body.String())
	}
	var delResp struct {
		OK         bool                    `json:"ok"`
		Deliveries []service.AlertDelivery `json:"deliveries"`
	}
	if err := json.Unmarshal(delRec.Body.Bytes(), &delResp); err != nil || len(delResp.Deliveries) != 1 || delResp.Deliveries[0].Status != "sent" {
		t.Fatalf("unexpected deliveries response: %s", delRec.Body.String())
	}

	// Delete channel
	if delChRec := doReq(http.MethodDelete, "/api/alerts/channels/"+chID, nil, true); delChRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on delete, got %d: %s", delChRec.Code, delChRec.Body.String())
	}

	// Subsequent get returns 404
	if getRec := doReq(http.MethodGet, "/api/alerts/channels/"+chID, nil, true); getRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after delete, got %d", getRec.Code)
	}
}
