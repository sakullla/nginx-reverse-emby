package main

import (
	"fmt"
	"os"
)

// configureSampleSnapshots sets only the requested segment. The mock master
// publishes the same material to a baseline binary and a candidate binary.
func configureSampleSnapshots(snaps map[string]snapshot) error {
	clientAcceleration := os.Getenv("HARNESS_CLIENT_ACCELERATION") == "1"
	hop := os.Getenv("HARNESS_ACCELERATED_HOP")
	if hop != "" && hop != "first" && hop != "second" && hop != "both" {
		return fmt.Errorf("unknown HARNESS_ACCELERATED_HOP %q", hop)
	}
	for id, node := range snaps {
		for i := range node.Rules {
			node.Rules[i].RillightAcceleration = clientAcceleration
		}
		for i := range node.RelayListeners {
			listener := &node.RelayListeners[i]
			listener.RelayAcceleration = hop == "both" || (hop == "first" && listener.ID == 1) || (hop == "second" && listener.ID == 2)
			if os.Getenv("HARNESS_RELAY_PKI") == "1" {
				listener.TLSMode = "pki_mtls"
				listener.CertificateID = nil
				listener.PinSet = nil
				listener.AllowSelfSigned = false
				listener.PKIIdentityID = fmt.Sprintf("%s-listener-%d", listener.AgentID, listener.ID)
				listener.PKIIdentityState = "active"
			}
		}
		if os.Getenv("HARNESS_RELAY_PKI") == "1" {
			node.Certificates = nil
			node.CertificatePolicies = nil
		}
		if id == "agent-a" && os.Getenv("HARNESS_FRONTEND_CERT") != "" {
			cert, err := os.ReadFile(os.Getenv("HARNESS_FRONTEND_CERT"))
			if err != nil {
				return err
			}
			key, err := os.ReadFile(os.Getenv("HARNESS_FRONTEND_KEY"))
			if err != nil {
				return err
			}
			const domain = "media.nre.test"
			node.Certificates = append(node.Certificates, certificateBundle{ID: 20, Domain: domain, Revision: 1, CertPEM: string(cert), KeyPEM: string(key)})
			node.CertificatePolicies = append(node.CertificatePolicies, certificatePolicy{ID: 20, Domain: domain, Enabled: true, Scope: "domain", Usage: "https", CertificateType: "uploaded", Revision: 1, Status: "active"})
		}
		snaps[id] = node
	}
	return nil
}
