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
	for _, test := range []struct{ tool, input string }{
		{"service_get", `{"service_id":0}`},
		{"service_update", `{"service_id":1,"config":{"name":"media"}}`},
		{"service_update", `{"version":"1","request_id":"a","service_id":1,"config":{"enabled":true}}`},
		{"service_migrate", `{"version":"1","request_id":"a","service_id":1,"config":{"entry_agent_id":"local","cutover_mode":"parallel","name":"bad"}}`},
		{"service_diagnose", `{"service_id":1,"url":"https://other"}`},
		{"operation_get", `{}`},
		{"service_logs", `{"service_id":1,"from":"2026-01-02T00:00:00Z","to":"2026-01-01T00:00:00Z"}`},
		{"services_list", `{"page_size":10000}`},
	} {
		if _, err := catalog[test.tool].parse([]byte(test.input)); err == nil {
			t.Errorf("accepted %s", test.input)
		}
	}
	call, err := catalog["service_create"].parse([]byte(`{"request_id":"create-1","config":{"kind":"web","resource_group_id":"home","entry_agent_id":"local","frontend_url":"https://site.example","backends":[{"url":"http://media:8096"}]}}`))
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
		"items": []any{map[string]any{"id": 1, "name": "https://example.invalid?a=marked", "raw": "marked", "summary": "-----BEGIN PRIVATE KEY-----marked"}},
	}})
	buf, _ := json.Marshal(r)
	if strings.Contains(string(buf), "marked") || !strings.Contains(string(buf), `"id":1`) {
		t.Fatalf("projection %s", buf)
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
