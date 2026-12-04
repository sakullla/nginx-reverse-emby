package service

import (
	"errors"
	"io"
	"net"
	"testing"
	"time"
)

func TestAgentControlFencesOnlyCompatibilityConnections(t *testing.T) {
	control := &AgentControlTLS{}
	compat, compatPeer := net.Pipe()
	defer compat.Close()
	defer compatPeer.Close()
	strict, strictPeer := net.Pipe()
	defer strict.Close()
	defer strictPeer.Close()

	compatibility := &agentControlTLSConnection{}
	compatibility.proof.Store(&AgentControlHandshake{})
	verified := &agentControlTLSConnection{}
	verified.proof.Store(&AgentControlHandshake{StrictChain: true, Strict: true})
	control.connections.Store(compat, compatibility)
	control.connections.Store(strict, verified)

	control.FenceCompatibility()
	_ = compatPeer.SetReadDeadline(time.Now().Add(time.Second))
	_ = strictPeer.SetReadDeadline(time.Now().Add(time.Second))
	var read [1]byte
	if _, err := compatPeer.Read(read[:]); !errors.Is(err, io.EOF) {
		t.Fatalf("compatibility connection after strict commit: %v", err)
	}
	written := make(chan error, 1)
	go func() {
		_, err := strict.Write([]byte{'s'})
		written <- err
	}()
	if _, err := strictPeer.Read(read[:]); err != nil || read[0] != 's' {
		t.Fatalf("strict connection was interrupted: data=%q error=%v", read, err)
	}
	if err := <-written; err != nil {
		t.Fatal(err)
	}
}
