package pluginsdk

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"testing"
)

func TestManagedTCPStreamPartialWriteEOFAndHalfClose(t *testing.T) {
	var delivered []byte
	var reads int
	var halfClosed bool
	client := managedTestClient(t, func(_ *http.Request, call HostRuntimeCall) HostRuntimeResponse {
		request, err := DecodeManagedNetworkRequest(call.Payload)
		if err != nil {
			t.Fatal(err)
		}
		response := ManagedNetworkResponse{}
		switch request.Action {
		case ManagedNetworkWrite:
			if halfClosed {
				t.Fatal("write after half-close reached Host")
			}
			// Simulate a bounded Host buffer taking only part of each chunk.
			response.Written = min(4096, len(request.Data))
			delivered = append(delivered, request.Data[:response.Written]...)
		case ManagedNetworkRead:
			reads++
			response.Data, response.EOF = []byte("final"), true
		case ManagedNetworkHalfClose:
			halfClosed = true
			response.Done = true
		case ManagedNetworkClose:
			response.Done = true
		default:
			t.Fatal("unexpected action")
		}
		payload, _ := json.Marshal(response)
		return HostRuntimeResponse{Payload: payload}
	})
	stream, err := NewManagedTCPStream(t.Context(), client, managedTestHandle("stream", "tcp"))
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	value := bytes.Repeat([]byte("payload"), 20000)
	if n, err := stream.Write(value); err != nil || n != len(value) || !bytes.Equal(delivered, value) {
		t.Fatalf("write n=%d err=%v received=%d", n, err, len(delivered))
	}
	if err := stream.CloseWrite(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := stream.Write([]byte("x")); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("write after half-close = %v", err)
	}
	buffer := make([]byte, 10)
	if n, err := stream.Read(buffer); n != 5 || !errors.Is(err, io.EOF) || string(buffer[:n]) != "final" {
		t.Fatalf("final read n=%d err=%v", n, err)
	}
	if n, err := stream.Read(buffer); n != 0 || !errors.Is(err, io.EOF) || reads != 1 {
		t.Fatalf("cached EOF n=%d err=%v reads=%d", n, err, reads)
	}
}
