package config

import (
	"fmt"
	"os"
	"path/filepath"
	"umbela-server/internal/crypto"
)

const serverConfigName = "server.bin"

type ServerConfig struct {
	DataDir			  string   `json:"data_dir"`
	APIPort           int      `json:"api_port"`
	TorPort           int      `json:"tor_port"`
	TorEnabled        bool     `json:"tor_enabled"`
	OneHopTor         bool     `json:"one_hop_enabled"`
	TorEd25519        []byte   `json:"tor_ed25519,omitempty"`
	AuthorizedClients []string `json:"authorized_clients,omitempty"`
	IdentitySecret    []byte   `json:"identity_secret"`
	TLSCert           []byte   `json:"tls_cert"`
	TLSKey            []byte   `json:"tls_key"`
	WorkerCount       int      `json:"worker_count"`
}


// DefaultConfig returns the configuration with the user home paths.
func DefaultServerConfig(userPath string) (*ServerConfig, error) {
	if err := os.MkdirAll(userPath, 0700); err != nil {
		return nil, fmt.Errorf("creating user dir: %w", err)
	}

	info, err := os.Stat(userPath)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("path: %s exists but is not valid", userPath)
	}

	identitySecret, err := crypto.RandomBytes(32)
	if err != nil {
		return nil, fmt.Errorf("creating identity secret: %w", err)
	}

	tlsCert, tlsKey, err := crypto.NewTLSCert()
	if err != nil {
		return nil, err
	}

	return &ServerConfig{
			DataDir:	 userPath,
			APIPort:     41110,
			TorPort:     41111,
			TorEnabled:  true,
			OneHopTor:   true,
			TorEd25519:  nil,
			WorkerCount: 4,

			IdentitySecret: identitySecret,
			TLSCert:        tlsCert,
			TLSKey:         tlsKey,
	}, nil
}

func (s *ServerConfig) Save(KEK []byte) error {
	path := filepath.Join(s.DataDir, serverConfigName)
	return saveEncrypted(path, s, KEK)
}

func LoadServerConfig(dataDir string, KEK []byte) (*ServerConfig, error) {
	return readHelper[ServerConfig](dataDir, serverConfigName, KEK)
}
