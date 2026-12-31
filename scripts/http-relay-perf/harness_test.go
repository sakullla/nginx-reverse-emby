package main

import (
	"reflect"
	"testing"
)

func TestTwoHopSnapshotAcceleratesOnlyTheSelectedSegment(t *testing.T) {
	cfg := config{
		directAddress:    "http://172.31.1.10:8081",
		relayAddress:     "http://172.31.1.10:8082",
		relay2Address:    "http://172.31.1.10:8083",
		backendURL:       "http://172.31.3.13:9002",
		relayPublicHost:  "172.31.2.11",
		relayPublicPort:  9443,
		relay2PublicHost: "172.31.2.12",
		relay2PublicPort: 9444,
		relayLayers:      [][]int{{1}},
		relay2Layers:     [][]int{{1}, {2}},
	}

	snapshots := buildSnapshots(cfg, "cert", "key", "pin")
	agent := snapshots["agent-a"]

	var found bool
	for _, rule := range agent.Rules {
		if rule.FrontendURL != cfg.relay2Address {
			continue
		}
		found = true
		if !reflect.DeepEqual(rule.RelayLayers, [][]int{{1}, {2}}) {
			t.Fatalf("relay2 layers = %#v, want [[1] [2]]", rule.RelayLayers)
		}
	}
	if !found {
		t.Fatal("two-hop relay HTTP rule not found")
	}
	if len(agent.RelayListeners) != 2 {
		t.Fatalf("agent-a relay listeners = %d, want 2", len(agent.RelayListeners))
	}
	if !snapshotHasRelayListener(snapshots["relay-b"], 1) {
		t.Fatalf("relay-b snapshot missing listener 1: %+v", snapshots["relay-b"].RelayListeners)
	}
	if !snapshotHasRelayListener(snapshots["relay-c"], 2) {
		t.Fatalf("relay-c snapshot missing listener 2: %+v", snapshots["relay-c"].RelayListeners)
	}

	t.Setenv("HARNESS_CLIENT_ACCELERATION", "1")
	t.Setenv("HARNESS_ACCELERATED_HOP", "second")
	t.Setenv("HARNESS_RELAY_PKI", "1")
	if err := configureSampleSnapshots(snapshots); err != nil {
		t.Fatal(err)
	}
	for _, rule := range snapshots["agent-a"].Rules {
		if !rule.RillightAcceleration {
			t.Fatalf("rule %d disabled", rule.ID)
		}
	}
	for agent, snap := range snapshots {
		for _, l := range snap.RelayListeners {
			if l.RelayAcceleration != (l.ID == 2) || l.TLSMode != "pki_mtls" ||
				l.PKIIdentityID == "" || l.CertificateID != nil || len(l.PinSet) != 0 || l.AllowSelfSigned {
				t.Fatalf("%s listener %+v", agent, l)
			}
		}
	}
}

func snapshotHasRelayListener(snap snapshot, id int) bool {
	for _, listener := range snap.RelayListeners {
		if listener.ID == id {
			return true
		}
	}
	return false
}
