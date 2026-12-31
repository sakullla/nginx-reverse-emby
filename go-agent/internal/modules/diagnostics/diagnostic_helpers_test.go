package diagnostics

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"sync"
	"sync/atomic"
)

type diagnosticTLSMaterialProvider struct {
	mu          sync.RWMutex
	serverCerts map[int]tls.Certificate
	caCerts     map[int][]*x509.Certificate
	serverCalls atomic.Int64
	caCalls     atomic.Int64
}

func newDiagnosticTLSMaterialProvider() *diagnosticTLSMaterialProvider {
	return &diagnosticTLSMaterialProvider{
		serverCerts: make(map[int]tls.Certificate),
		caCerts:     make(map[int][]*x509.Certificate),
	}
}

func (p *diagnosticTLSMaterialProvider) ServerCertificate(_ context.Context, certificateID int) (*tls.Certificate, error) {
	p.serverCalls.Add(1)
	p.mu.RLock()
	defer p.mu.RUnlock()

	cert, ok := p.serverCerts[certificateID]
	if !ok {
		return nil, fmt.Errorf("missing server certificate %d", certificateID)
	}
	copyCert := cert
	return &copyCert, nil
}

func (p *diagnosticTLSMaterialProvider) TrustedCAPool(_ context.Context, certificateIDs []int) (*x509.CertPool, error) {
	p.caCalls.Add(1)
	p.mu.RLock()
	defer p.mu.RUnlock()

	if len(certificateIDs) == 0 {
		return nil, nil
	}

	pool := x509.NewCertPool()
	for _, id := range certificateIDs {
		existing, ok := p.caCerts[id]
		if !ok {
			continue
		}
		for _, cert := range existing {
			pool.AddCert(cert)
		}
	}
	if len(pool.Subjects()) == 0 {
		return nil, nil
	}
	return pool, nil
}

func (p *diagnosticTLSMaterialProvider) TrustedCAPoolCalls() int64 {
	return p.caCalls.Load()
}
