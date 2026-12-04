package model

import (
	"encoding/json"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
)

// AgentControlMigrationReport describes locally persisted migration state.
// The receiver independently validates the current authenticated handshake
// before using the report as readiness evidence.
type AgentControlMigrationReport struct {
	Version          int                     `json:"version"`
	Carrier          string                  `json:"carrier"`
	Adopted          bool                    `json:"adopted"`
	OperationID      string                  `json:"operation_id,omitempty"`
	Mode             pkicrypto.TransportMode `json:"mode"`
	Blocker          string                  `json:"blocker,omitempty"`
	PKIDomainID      string                  `json:"pki_domain_id,omitempty"`
	PKIEpoch         int64                   `json:"pki_epoch,omitempty"`
	SecurityRevision int64                   `json:"security_revision"`
	SignerGeneration int64                   `json:"signer_generation,omitempty"`
	CertificateID    string                  `json:"certificate_id,omitempty"`
	CAGeneration     int64                   `json:"ca_generation,omitempty"`
	Generation       string                  `json:"generation,omitempty"`
	Relay            json.RawMessage         `json:"relay,omitempty"`
	Channel          json.RawMessage         `json:"channel,omitempty"`
	RPC              json.RawMessage         `json:"rpc,omitempty"`
}
