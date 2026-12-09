package server

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"

	"umbela-server/internal/config"
)

// tlsConfig only accepts the hybrid post-quantum key exchange.
func tlsConfig(cfg *config.ServerConfig) (*tls.Config, error) {
	if len(cfg.IdentitySecret) != 32 || len(cfg.TLSCert) == 0 {
		return nil, errors.New("this vault has no server identity: create it again")
	}
	key, err := x509.ParsePKCS8PrivateKey(cfg.TLSKey)
	if err != nil {
		return nil, fmt.Errorf("reading TLS key: %w", err)
	}
	return &tls.Config{
		Certificates:     []tls.Certificate{{Certificate: [][]byte{cfg.TLSCert}, PrivateKey: key}},
		MinVersion:       tls.VersionTLS13,
		CurvePreferences: []tls.CurveID{tls.X25519MLKEM768},
	}, nil
}
