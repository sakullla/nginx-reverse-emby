package http

import (
	"net/http"
	"testing"
)

func TestBackendTransportsUseLongHaulHTTP2Windows(t *testing.T) {
	check := func(name string, tr *http.Transport) {
		t.Helper()
		if tr.HTTP2 == nil || tr.HTTP2.MaxReceiveBufferPerStream < backendHTTP2StreamWindow || tr.HTTP2.MaxReceiveBufferPerConnection < backendHTTP2ConnectionWindow {
			t.Fatalf("%s: HTTP/2 windows %+v", name, tr.HTTP2)
		}
	}
	shared := NewSharedTransport()
	check("shared", shared)
	interactive, bulk := NewClassedDirectTransports(shared)
	check("interactive", interactive)
	check("bulk", bulk)
	check("relay", NewRelayTransport(nil, nil))
	check("plain clone", cloneTransport(&http.Transport{}))
}
