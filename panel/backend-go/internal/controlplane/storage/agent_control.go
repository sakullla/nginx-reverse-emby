package storage

import (
	"context"
	"time"
)

// ListAgentControlAuthorities provides the trust candidates for each new
// handshake without loading enrollment replays or audit history.
func (s *GormStore) ListAgentControlAuthorities(ctx context.Context) ([]PKIAuthorityRow, error) {
	var rows []PKIAuthorityRow
	err := s.db.WithContext(ctx).Model(&PKIAuthorityRow{}).
		Where("status IN ?", []string{"active", "prepared", "retiring"}).
		Where("pki_domain_id = (?)", s.db.Model(&PKISettingsRow{}).Select("pki_domain_id").Where("id = ?", PKISettingsSingletonID)).
		Order("generation DESC").Find(&rows).Error
	return rows, err
}

type AgentControlCertificate struct {
	PKICertificateRow
	AgentID            string     `gorm:"column:agent_id"`
	PKIDomainID        string     `gorm:"column:pki_domain_id"`
	CurrentCertificate string     `gorm:"column:current_certificate"`
	Acknowledgement    string     `gorm:"column:acknowledgement"`
	AuthorityStatus    string     `gorm:"column:authority_status"`
	AuthoritySHA256    string     `gorm:"column:authority_sha256"`
	AuthorityDeadline  *time.Time `gorm:"column:authority_deadline"`
}

func (s *GormStore) LoadAgentControlCertificate(ctx context.Context, serial string) (AgentControlCertificate, error) {
	var certificate AgentControlCertificate
	err := s.db.WithContext(ctx).Table("pki_certificates AS cert").
		Select(`cert.*, identity.agent_id, identity.pki_domain_id, identity.current_certificate_id AS current_certificate,
			agents.pki_security_ack AS acknowledgement, authority.status AS authority_status,
			authority.fingerprint_sha256 AS authority_sha256, authority.retire_deadline AS authority_deadline`).
		Joins("JOIN pki_identities AS identity ON identity.id = cert.identity_id").
		Joins("JOIN pki_authorities AS authority ON authority.id = cert.authority_id AND authority.generation = cert.ca_generation AND authority.pki_domain_id = identity.pki_domain_id").
		Joins("JOIN pki_settings AS settings ON settings.id = ? AND settings.pki_domain_id = identity.pki_domain_id", PKISettingsSingletonID).
		Joins("JOIN agents ON agents.id = identity.agent_id").
		Where("cert.serial_hex = ? AND cert.purpose = ? AND identity.kind = ? AND identity.state = ? AND agents.is_local = ?",
			serial, PKICertificatePurposeClient, PKIIdentityKindAgent, PKIIdentityStateActive, false).
		Take(&certificate).Error
	return certificate, err
}
