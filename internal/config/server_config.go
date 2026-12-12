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


func (s *ServerConfig) Save(SK []byte) error {
	path := filepath.Join(s.DataDir, serverConfigName)
	return saveEncrypted(path, s, SK)
}

func (s *ServerConfig) RotateSK(KEK []byte, serverKeyCfg *ServerKeyConfig) error {
	if serverKeyCfg.PreSK != nil {
		if err := s.Save(serverKeyCfg.SK); err != nil {
			return err
		}
		crypto.CleanBytes(serverKeyCfg.PreSK)
		serverKeyCfg.PreSK = nil
		serverKeyCfg.Save(KEK) 
	}
	
	newSK, err := crypto.RandomBytes(32)
	if err != nil{
		return err
	}
	
	serverKeyCfg.PreSK = serverKeyCfg.SK
	serverKeyCfg.SK = newSK

	err = serverKeyCfg.Save(KEK)
	if err != nil {
		serverKeyCfg.SK, serverKeyCfg.PreSK = serverKeyCfg.PreSK, nil
		crypto.CleanBytes(newSK)
		return err
	}

	err = s.Save(newSK)
	if err != nil{
		return err
	}

	crypto.CleanBytes(serverKeyCfg.PreSK)
	serverKeyCfg.PreSK = nil
	serverKeyCfg.Save(KEK)

	return nil
}


func LoadServerConfig(dataDir string, SK []byte, PreSK []byte) (*ServerConfig, error) {
	serverCfg, err := readHelper[ServerConfig](dataDir, serverConfigName, SK)
	if err != nil && len(PreSK) != 0{
		serverCfg, err = readHelper[ServerConfig](dataDir, serverConfigName, PreSK)
	}
	return serverCfg, err 
}