package app

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/control"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/module"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay/relayroute"
)

// A download can precede the first runtime activation. The Agent's own tunnel
// credential is already available, while managed certificates may not be.
type downloadRelayMaterial struct {
	appRelayTunnelCredentialProvider
	registry *module.Registry
}

func (p downloadRelayMaterial) ServerCertificate(context.Context, int) (*tls.Certificate, error) {
	return nil, errors.New("download relay is client-only")
}

func (p downloadRelayMaterial) TrustedCAPool(ctx context.Context, ids []int) (*x509.CertPool, error) {
	material, _ := p.registry.Resolve(module.ProviderTLSMaterial)
	if provider, ok := material.(relay.TLSMaterialProvider); ok {
		return provider.TrustedCAPool(ctx, ids)
	}
	return nil, errors.New("managed trust roots are unavailable for the download relay")
}

func downloadRelayDialer(provider relay.TLSMaterialProvider) control.DownloadRelayDialer {
	return func(ctx context.Context, listener model.RelayListener, address string) (net.Conn, error) {
		paths, err := relayroute.ResolvePaths("panel download", nil, [][]int{{listener.ID}}, []model.RelayListener{listener}, address)
		if err != nil {
			return nil, err
		}
		if len(paths) != 1 || len(paths[0].Hops) != 1 {
			return nil, errors.New("download relay requires one listener")
		}
		return relay.Dial(ctx, "tcp", address, paths[0].Hops, provider, relay.DialOptions{TrafficClass: model.TrafficClassBulk})
	}
}
