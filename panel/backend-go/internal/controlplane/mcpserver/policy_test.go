package mcpserver

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestGrantNarrowingAndTargetPolicy(t *testing.T) {
	g := Grant{Name: "client", ServiceIDs: []int{7, 8}, ResourceGroups: []string{"home"}, AgentIDs: []string{"local"}, Domains: []string{"*.example.com"}, Ports: []string{"8000-8010"}, Destinations: []string{"127.0.0.1:3000-8096", "[::1]:443", "10.1.0.0/16:80", "media.example:443"}}
	if err := g.normalize(time.Now()); err != nil {
		t.Fatal(err)
	}
	c := Client{Grant: g}
	if len(g.Actions) != 1 || !c.Allows(Read) || c.Allows(Update) || !c.AllowsService(7, "home") || c.AllowsService(7, "other") || c.AllowsService(9, "home") {
		t.Fatal("scope intersection")
	}
	if !c.AllowsDomain("media.example.com") || c.AllowsDomain("evil-example.com") || c.AllowsDomain("example.com") || c.AllowsDomain("example.com.invalid") {
		t.Fatal("wildcard boundary")
	}
	if !c.AllowsPorts(8000, 8010) || c.AllowsPorts(8001, 8011) || c.AllowsPorts(8001, 8000) {
		t.Fatal("port limits")
	}
	for _, target := range []Target{{URL: "http://127.0.0.1:8096/"}, {URL: "https://[::1]"}, {Host: "10.1.1.1", Port: 80}, {URL: "https://media.example"}} {
		if !c.AllowsTarget(target) {
			t.Fatalf("unexpected rejection %+v", target)
		}
	}
	for _, target := range []Target{{URL: "https://media.example:80"}, {URL: "https://a@media.example"}, {URL: "https://media.example?secret=marked"}, {URL: "http://127.0.0.1:8097/"}, {Host: "10.2.1.1", Port: 80}, {URL: "file:///etc/passwd"}, {URL: "https://media.example", Host: "other"}} {
		if c.AllowsTarget(target) {
			t.Fatalf("unexpected target %+v", target)
		}
	}
	next := g
	next.ServiceIDs = []int{7}
	if !next.narrows(g) {
		t.Fatal("narrow rejected")
	}
	next.ServiceIDs = nil
	if next.narrows(g) {
		t.Fatal("dropping a constraint allowed")
	}
	next = g
	next.Actions = []string{Read, Update}
	if next.narrows(g) {
		t.Fatal("privilege escalation")
	}
}

func TestToolInputBoundaries(t *testing.T) {
	if len(catalog) != 55 {
		t.Fatalf("expected 36 operations and 19 previews, got %d", len(catalog))
	}
	for _, name := range []string{"alerts_list", "alert_channels_list", "telegram_bots_list", "nodes_list", "certificates_list"} {
		spec, ok := catalog[name]
		if !ok {
			t.Fatalf("missing tool %s", name)
		}
		if spec.action != Read || spec.write || spec.network {
			t.Fatalf("unexpected spec flags for %s: %+v", name, spec)
		}
	}
	if tgTest, ok := catalog["telegram_bot_test"]; !ok || tgTest.action != Diagnose || tgTest.write || !tgTest.network {
		t.Fatalf("unexpected spec for telegram_bot_test: %+v %v", tgTest, ok)
	}
	summary := toolCatalogSummary()
	if len(summary) != 8 {
		t.Fatalf("incomplete tool summaries: %d", len(summary))
	}
	for i := 1; i < len(summary); i++ {
		if summary[i-1].Name >= summary[i].Name {
			t.Fatalf("tool summaries not sorted: %s >= %s", summary[i-1].Name, summary[i].Name)
		}
	}
	for _, test := range []struct{ tool, input string }{
		{"service_get", `{"service_id":0}`},
		{"preview:service_delete", `{"service_id":1,"version":"1"}`},
		{"preview:service_delete", `{"service_id":1,"request_id":"a"}`},
		{"service_delete", `{"service_id":1,"request_id":"a","version":"1","confirm":true}`},
		{"service_delete", `{"service_id":1,"request_id":"a","plan_token":"plan","confirm":true}`},
		{"service_update", `{"service_id":1,"config":{"name":"media"}}`},
		{"service_update", `{"version":"1","request_id":"a","service_id":1,"config":{"enabled":true}}`},
		{"service_migrate", `{"version":"1","request_id":"a","service_id":1,"config":{"entry_agent_id":"local","cutover_mode":"parallel","name":"bad"}}`},
		{"service_diagnose", `{"service_id":1,"url":"https://other"}`},
		{"operation_get", `{}`},
		{"service_logs", `{"service_id":1,"from":"2026-01-02T00:00:00Z","to":"2026-01-01T00:00:00Z"}`},
		{"services_list", `{"page_size":10000}`},
		{"alerts_list", `{"service_id":0}`},
		{"alerts_list", `{"event_type":"bad event type"}`},
		{"alerts_list", `{"channel_id":"ch1"}`},
		{"nodes_list", `{"agent_url":"http://internal"}`},
		{"certificates_list", `{"private_key_pem":"bad"}`},
		{"certificates_list", `{"page_size":101}`},
		{"telegram_bots_list", `{"bot_token":"secret"}`},
		{"telegram_bots_list", `{"mode":"grpc"}`},
		{"telegram_bots_list", `{"page_size":101}`},
		{"alert_channels_list", `{"channel_type":"sms"}`},
		{"alert_channels_list", `{"secrets":{"bot_token":"x"}}`},
		{"alert_channels_list", `{"page_size":101}`},
		{"telegram_bot_test", `{}`},
		{"telegram_bot_test", `{"bot_id":""}`},
		{"telegram_bot_test", `{"bot_id":"bad id"}`},
		{"telegram_bot_test", `{"bot_id":"tgbot_1","bot_token":"secret"}`},
	} {
		if _, err := catalog[test.tool].parse([]byte(test.input)); err == nil {
			t.Errorf("accepted %s %s", test.tool, test.input)
		}
	}
	if call, err := catalog["telegram_bots_list"].parse([]byte(`{"query":"ops","status":"running","mode":"polling","page":2,"page_size":10}`)); err != nil || call.Mode != "polling" || call.Status != "running" || call.Page != 2 || call.PageSize != 10 {
		t.Fatalf("valid telegram_bots_list parse failed: %+v %v", call, err)
	}
	if call, err := catalog["alert_channels_list"].parse([]byte(`{"query":"ops","channel_type":"telegram","status":"enabled","page":1,"page_size":25}`)); err != nil || call.ChannelType != "telegram" || call.Status != "enabled" || call.PageSize != 25 {
		t.Fatalf("valid alert_channels_list parse failed: %+v %v", call, err)
	}
	if call, err := catalog["telegram_bot_test"].parse([]byte(`{"bot_id":"tgbot_abc123"}`)); err != nil || call.BotID != "tgbot_abc123" {
		t.Fatalf("valid telegram_bot_test parse failed: %+v %v", call, err)
	}
	if call, err := catalog["alerts_list"].parse([]byte(`{"status":"failed","event_type":"node.offline","service_id":7,"query":"edge","page":2,"page_size":10}`)); err != nil || call.EventType != "node.offline" || call.ServiceID != 7 || call.Page != 2 || call.PageSize != 10 {
		t.Fatalf("valid alerts_list parse failed: %+v %v", call, err)
	}
	if call, err := catalog["nodes_list"].parse([]byte(`{"status":"online","tag":"prod","query":"edge"}`)); err != nil || call.Status != "online" || call.Tag != "prod" {
		t.Fatalf("valid nodes_list parse failed: %+v %v", call, err)
	}
	if call, err := catalog["certificates_list"].parse([]byte(`{"status":"active","tag":"edge","service_id":7,"query":"example.com"}`)); err != nil || call.ServiceID != 7 {
		t.Fatalf("valid certificates_list parse failed: %+v %v", call, err)
	}
	call, err := catalog["service_create"].parse([]byte(`{"request_id":"create-1","config":{"kind":"web","entry_agent_id":"local","frontend_url":"https://site.example","backends":[{"url":"http://media:8096"}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	c := Client{Grant: Grant{Actions: []string{Create}, ResourceGroups: []string{"home"}, AgentIDs: []string{"local"}, Domains: []string{"site.example"}, Destinations: []string{"media:8096"}}}
	if err := c.permitInput(call); err != nil {
		t.Fatal(err)
	}
	call.Config.Backends[0].URL = "http://elsewhere:8096"
	if c.permitInput(call) == nil {
		t.Fatal("accepted backend outside grant")
	}
}

func TestProjectionOmitsSensitiveMaterial(t *testing.T) {
	r := safeResult(Result{Summary: "Authorization: Bearer marked", Version: "nre_mcp_marked", NextStep: "cookie: marked", Data: map[string]any{
		"headers": []string{"marked"}, "notes": "marked", "private_key": "marked",
		"agent_url": "https://agent.marked", "outbound_proxy_url": "http://proxy.marked",
		"ddns_config": map[string]any{"api_token": "marked"}, "last_apply_message": "marked",
		"certificate_pem":  "-----BEGIN CERTIFICATE-----\nmarked\n-----END CERTIFICATE-----",
		"private_key_pem":  "-----BEGIN PRIVATE KEY-----\nmarked\n-----END PRIVATE KEY-----",
		"channel_config":   map[string]any{"url": "https://hook.marked"},
		"error_message":    "marked-error",
		"bot_token":        "123456:marked-bot-token",
		"webhook_secret":   "marked-webhook-secret",
		"proxy_url":        "http://user:marked@proxy.internal:8080",
		"proxy_summary":    "http://proxy.marked:8080",
		"secret_ref":       "sec_marked",
		"secret_fields":    []string{"marked"},
		"secrets":          map[string]any{"bot_token": "marked"},
		"chat_id":          "marked-chat-id",
		"allowed_user_ids": []string{"marked-user"},
		"items": []any{
			map[string]any{
				"id": 1, "name": "https://example.invalid?a=marked", "raw": "marked",
				"summary":  "-----BEGIN PRIVATE KEY-----marked",
				"title":    "-----BEGIN CERTIFICATE-----\nmarked\n-----END CERTIFICATE-----",
				"agent_id": "edge-1", "platform": "linux-amd64", "capabilities": []string{"http_rules"},
				"current_revision": 3, "desired_revision": 3, "last_apply_status": "applied", "last_seen_at": "2026-12-22T00:00:00Z",
				"certificate_id": 9, "issuer_mode": "acme", "scope": "domain", "self_signed": false, "days_remaining": 45,
				"target_agent_ids": []string{"edge-1"},
				"used_by_services": []any{map[string]any{"id": 7, "name": "media", "kind": "web", "entry_agent_id": "edge-1"}},
				"event_type":       "node.offline", "target_id": "edge-1", "attempts": 1, "channel_type": "webhook",
				"affected_services": []any{map[string]any{"id": 7, "name": "media", "kind": "web", "entry_agent_id": "edge-1"}},
				"bot_id":            "tgbot_1", "bot_user_id": 9001, "bot_username": "ops_bot", "bot_display_name": "Ops Bot",
				"binding_count": 2, "pending_pairings": 1, "alert_channel_count": 3, "has_proxy": true,
				"webhook_active": false, "error_code": "conflict_409", "last_error": "polling conflict",
				"diagnostic_hint": "check duplicate instance", "last_activity_at": "2026-12-23T00:00:00Z",
				"channel_id": "ch_1", "uses_managed_bot": true, "target_summary": "chat:**1234",
				"cooldown_seconds": 300, "event_count": 2, "events": []string{"mcp.service_changed"},
				"delivery_health": "healthy", "last_delivery_status": "sent", "last_delivery_at": "2026-12-23T00:00:00Z",
				"reachable": true,
			},
		},
	}})
	buf, _ := json.Marshal(r)
	raw := string(buf)
	if strings.Contains(raw, "marked") {
		t.Fatalf("leaked sensitive material in projection: %s", raw)
	}
	for _, want := range []string{
		`"id":1`, `"platform":"linux-amd64"`, `"capabilities":["http_rules"]`,
		`"current_revision":3`, `"last_apply_status":"applied"`, `"last_seen_at":"2026-12-22T00:00:00Z"`,
		`"certificate_id":9`, `"issuer_mode":"acme"`, `"scope":"domain"`, `"self_signed":false`,
		`"days_remaining":45`, `"target_agent_ids":["edge-1"]`, `"used_by_services":[`,
		`"event_type":"node.offline"`, `"target_id":"edge-1"`, `"attempts":1`, `"channel_type":"webhook"`,
		`"affected_services":[`,
		`"bot_id":"tgbot_1"`, `"bot_user_id":9001`, `"bot_username":"ops_bot"`, `"bot_display_name":"Ops Bot"`,
		`"binding_count":2`, `"pending_pairings":1`, `"alert_channel_count":3`, `"has_proxy":true`,
		`"webhook_active":false`, `"error_code":"conflict_409"`, `"last_error":"polling conflict"`,
		`"diagnostic_hint":"check duplicate instance"`, `"last_activity_at":"2026-12-23T00:00:00Z"`,
		`"channel_id":"ch_1"`, `"uses_managed_bot":true`, `"target_summary":"chat:**1234"`,
		`"cooldown_seconds":300`, `"event_count":2`, `"events":["mcp.service_changed"]`,
		`"delivery_health":"healthy"`, `"last_delivery_status":"sent"`, `"last_delivery_at":"2026-12-23T00:00:00Z"`,
		`"reachable":true`,
	} {
		if !strings.Contains(raw, want) {
			t.Fatalf("missing expected projected field %s in %s", want, raw)
		}
	}
	for _, forbidden := range []string{
		"agent_url", "outbound_proxy_url", "ddns_config", "last_apply_message",
		"certificate_pem", "private_key_pem", "channel_config", "error_message",
		"bot_token", "webhook_secret", "proxy_url", "proxy_summary",
		"secret_ref", "secret_fields", "secrets", "chat_id", "allowed_user_ids",
	} {
		if strings.Contains(raw, forbidden) {
			t.Fatalf("disallowed field %s penetrated output firewall: %s", forbidden, raw)
		}
	}
}

func TestClientLimits(t *testing.T) {
	s := Server{limits: make(map[string]*usage)}
	c := Client{ID: "one", Grant: Grant{RequestsPerMinute: 2, MaxDiagnostics: 1}}
	release, err := s.limit(c, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.limit(c, true); err != ErrLimited {
		t.Fatal("concurrency")
	}
	release()
	release, err = s.limit(c, true)
	if err != nil {
		t.Fatal(err)
	}
	release()
	if _, err = s.limit(c, false); err != ErrLimited {
		t.Fatal("rate")
	}
	c.ID = "two"
	if _, err = s.limit(c, false); err != nil {
		t.Fatal("unrelated client throttled")
	}
}

func TestExplicitResourceScope(t *testing.T) {
	full := Grant{Name: "all", ResourceScope: ResourceScopeAll, Actions: actions}
	if err := full.normalize(time.Now()); err != nil {
		t.Fatal(err)
	}
	c := Client{Grant: full}
	if !c.AllowsService(12, "visible") || !c.AllowsAgent("new") || !c.AllowsDestination("edge.local", 443) || !c.AllowsFrontend("https://media.example:8443") || !c.AllowsFrontend("http://[::1]:8096") {
		t.Fatal("dynamic resources were not available")
	}
	if c.AllowsAgent("*") || c.AllowsAgent("") || c.AllowsDestination("localhost", 0) || c.AllowsPorts(8443, 443) || c.AllowsTarget(Target{URL: "https://secret@edge.local"}) || c.AllowsTarget(Target{URL: "file:///tmp"}) {
		t.Fatal("malformed target accepted")
	}
	selected := full
	selected.Actions = serviceActions
	selected.ResourceScope = ResourceScopeSelected
	selected.AgentIDs = []string{"edge"}
	if err := selected.normalize(time.Now()); err != nil || !selected.narrows(full) || full.narrows(selected) {
		t.Fatal("node restriction", err)
	}
	pinned := selected
	pinned.ServiceIDs = []int{12}
	if pinned.normalize(time.Now()) == nil {
		t.Fatal("pinned grant allows create")
	}
	pinned.Actions = []string{Read}
	if err := pinned.normalize(time.Now()); err != nil || !pinned.narrows(selected) || selected.narrows(pinned) {
		t.Fatal("pinned restriction", err)
	}
	for _, invalid := range []Grant{
		{Name: "missing", Actions: actions},
		{Name: "no actions", ResourceScope: ResourceScopeAll},
		{Name: "delete without preview", ResourceScope: ResourceScopeAll, Actions: []string{Read, Delete}},
		{Name: "delete without read", ResourceScope: ResourceScopeAll, Actions: []string{Preview, Delete}},
		{Name: "empty", ResourceScope: ResourceScopeSelected, Actions: actions},
		{Name: "mixed", ResourceScope: ResourceScopeAll, Actions: actions, AgentIDs: []string{"edge"}},
		{Name: "ambiguous", ResourceScope: ResourceScopeAll, Actions: actions, Ports: []string{"443"}},
		{Name: "invalid", ResourceScope: "*", Actions: actions},
	} {
		if invalid.normalize(time.Now()) == nil {
			t.Errorf("accepted %s", invalid.Name)
		}
	}
}
