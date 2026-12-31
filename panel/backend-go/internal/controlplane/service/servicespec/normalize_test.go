package servicespec

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func webService() storage.Service {
	return storage.Service{
		ID: 1, Kind: storage.ServiceKindWeb, EntryAgentID: "edge-a", Enabled: true,
		Entry:    storage.ServiceEntryPoint{FrontendURL: "https://media.example.com"},
		Backends: []storage.ServiceBackend{{URL: "http://127.0.0.1:8096"}},
		Options:  NewWebOptions(),
		Routing:  storage.ServiceRouting{PathMode: storage.ServicePathDirect},
	}
}

func portService() storage.Service {
	return storage.Service{
		ID: 2, Kind: storage.ServiceKindPort, EntryAgentID: "edge-a", Enabled: true,
		Entry:    storage.ServiceEntryPoint{Protocol: "tcp", ListenPort: 2222},
		Backends: []storage.ServiceBackend{{Host: "10.0.0.4", Port: 22}},
		Routing:  storage.ServiceRouting{PathMode: storage.ServicePathDirect},
	}
}

func boolPtr(value bool) *bool { return &value }

func expectField(t *testing.T, err error, field, contains string) {
	t.Helper()
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v, want ErrInvalid", err)
	}
	for _, fieldErr := range FieldErrors(err) {
		if fieldErr.Field == field && strings.Contains(fieldErr.Message, contains) {
			return
		}
	}
	t.Fatalf("field errors = %+v, want %s containing %q", FieldErrors(err), field, contains)
}

func TestNormalizePortReportsAllErrorsBeforePublishingCorrectedRange(t *testing.T) {
	service := portService()
	service.Entry.ListenPort = 0
	service.Entry.Protocol = "sctp"
	service.Backends = nil
	_, err := Normalize(service, nil)
	expectField(t, err, "entry.listen_port", "valid port")
	expectField(t, err, "entry.protocol", "tcp")
	expectField(t, err, "backends", "at least one")

	service.Entry.ListenPort = 2222
	service.Backends = []storage.ServiceBackend{{Host: "10.0.0.4", Port: 22}}
	service.Entry.Protocol = "TCP"
	service.Entry.ListenPortEnd = 3221 // exactly 1000 ports
	service.Options.Tuning = &storage.L4Tuning{ProxyProtocol: storage.L4ProxyProtocolTuning{Decode: true, Send: true, TrustedPeers: []string{"10.1.2.3/8", "192.168.1.1", "10.0.0.0/8"}}}
	service.Routing = storage.ServiceRouting{PathMode: storage.ServicePathCustom, RelayLayers: [][]int{{3}}, RelayObfs: true}
	normalized, err := Normalize(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	if normalized.Entry.Protocol != "tcp" || normalized.Entry.ListenHost != "0.0.0.0" || normalized.Entry.ListenMode != "tcp" || normalized.Entry.BackendPortMode != "offset" {
		t.Fatalf("entry = %+v", normalized.Entry)
	}
	if normalized.Name != "TCP 2222-3221" || normalized.LoadBalancing.Strategy != "adaptive" {
		t.Fatalf("name/lb = %q %+v", normalized.Name, normalized.LoadBalancing)
	}
	if got := normalized.Options.Tuning.ProxyProtocol.TrustedPeers; !reflect.DeepEqual(got, []string{"10.0.0.0/8", "192.168.1.1/32"}) {
		t.Fatalf("trusted peers = %v", got)
	}
	if !normalized.Routing.RelayObfs {
		t.Fatalf("tcp relay keeps obfs")
	}

	service.Entry.ListenPortEnd++
	_, err = Normalize(service, nil)
	expectField(t, err, "entry.listen_port_end", "1000")
}

func TestNormalizeWebAndCheckRelayBeforePublish(t *testing.T) {
	service := webService()
	service.Routing = storage.ServiceRouting{PathMode: storage.ServicePathCustom, RelayLayers: [][]int{{7}, {7}}}
	service.Options.CORS = &storage.HTTPCORSConfig{Enabled: true, AllowCredentials: true, AllowOrigins: []string{"*"}}
	_, err := Normalize(service, nil)
	expectField(t, err, "options.cors", "wildcard")
	expectField(t, err, "routing.relay_layers", "across layers")

	service.Options.CORS.AllowOrigins = []string{"https://client.example.com"}
	service.Routing.RelayLayers = [][]int{{7}}
	service.Entry.RedirectHTTPToHTTPS = true
	service.Entry.HTTP3Enabled = boolPtr(true)
	service.Entry.ListenPort = 99 // port-only fields are dropped
	service.Backends = []storage.ServiceBackend{{URL: " http://10.0.0.2 "}, {URL: ""}, {Kind: "url", URL: "http://10.0.0.3"}}
	service.Options.SecurityHeaders = &storage.HTTPSecurityHeaders{HSTS: true}
	service.Options.Timeouts = &storage.HTTPTimeouts{}
	service.Options.Tuning = &storage.L4Tuning{ProxyProtocol: storage.L4ProxyProtocolTuning{Decode: true}}
	service.LoadBalancing.Strategy = "ROUND_ROBIN"
	normalized, err := Normalize(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	if normalized.Entry.RedirectHTTPStatus != 301 || normalized.Entry.ListenPort != 0 || normalized.Entry.HTTP3Enabled == nil {
		t.Fatalf("entry = %+v", normalized.Entry)
	}
	if !reflect.DeepEqual(normalized.Backends, []storage.ServiceBackend{{URL: "http://10.0.0.2"}, {URL: "http://10.0.0.3"}}) {
		t.Fatalf("backends = %+v", normalized.Backends)
	}
	if normalized.Options.SecurityHeaders == nil || normalized.Options.SecurityHeaders.HSTSMaxAge != 31536000 || normalized.Options.Timeouts != nil || normalized.Options.Tuning != nil {
		t.Fatalf("options = %+v", normalized.Options)
	}
	if normalized.Name != "media.example.com" || normalized.LoadBalancing.Strategy != "round_robin" || !normalized.Options.ProxyRedirect {
		t.Fatalf("name/lb/options = %q %+v %+v", normalized.Name, normalized.LoadBalancing, normalized.Options)
	}

	catalog := Catalog{
		AgentIDs:       []string{"edge-a", "edge-b"},
		RelayListeners: []storage.RelayListenerRow{{ID: 7, AgentID: "edge-b", Enabled: false}},
	}
	expectField(t, ValidateReferences(normalized, catalog), "routing.relay_layers", "disabled: 7")
	catalog.RelayListeners[0].Enabled = true
	if err := ValidateReferences(normalized, catalog); err != nil {
		t.Fatal(err)
	}
}
