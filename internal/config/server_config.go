package config

import (
	"fmt"
	"os"
	"path/filepath"
	"uuid"
	"umbela-server/internal/crypto"
)

type ServerConfig struct {
	// Path of the user files without extension: ~/.umbela/<uuid>.
	DataDir			  string   `json:"data_dir"`
	// Where this config is saved: a UUID, written down in the server key file.
	Path              string   `json:"path"`
	DBPath            string   `json:"db_path"`
	FilesDir          string   `json:"files_dir"`
	// Previous FilesDir values: their files stay there and are still read.
	OldFilesDirs      []string `json:"old_files_dirs,omitempty"`
	APIPort           int      `json:"api_port"`
	TorPort           int      `json:"tor_port"`
	TorEnabled        bool     `json:"tor_enabled"`
	OneHopTor         bool     `json:"one_hop_enabled"`
	TorEd25519        []byte   `json:"tor_ed25519,omitempty"`
	AuthorizedClients []string `json:"authorized_clients,omitempty"`
	// Name of each phone, by its key in AuthorizedClients.
	ClientNames       map[string]string `json:"client_names,omitempty"`
	IdentitySecret    []byte   `json:"identity_secret"`
	// Public key that proves who knows the password.
	LoginKey          []byte   `json:"login_key"`
	TLSCert           []byte   `json:"tls_cert"`
	TLSKey            []byte   `json:"tls_key"`
	WorkerCount       int      `json:"worker_count"`
}


// serverDir is the folder of every server.bin, apart from the key files so they
// are not tried with the KEK.
func serverDir(userPath string) string {
	return filepath.Join(filepath.Dir(userPath), "server")
}

// DefaultConfig returns the configuration with the user home paths.
func DefaultServerConfig(userPath string) (*ServerConfig, error) {
	if err := os.MkdirAll(serverDir(userPath), 0700); err != nil {
		return nil, fmt.Errorf("creating user dir: %w", err)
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
			DBPath:      filepath.Join(filepath.Dir(userPath), uuid.NewV4().String()+".db"),
			FilesDir:    filepath.Join(filepath.Dir(userPath), "files"),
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
	// A default config replaces the one of the user, which it has to look for.
	if s.Path == "" {
		old, err := findServerConfig(s.DataDir, SK)
		if err != nil {
			return err
		}
		s.replace(old)
	}
	return saveEncrypted(s.Path, s, SK)
}

// replace takes the place of old: same file, same database, same password.
func (s *ServerConfig) replace(old *ServerConfig) {
	s.Path, s.DBPath, s.LoginKey = old.Path, old.DBPath, old.LoginKey
	s.FilesDir, s.OldFilesDirs = old.FilesDir, old.OldFilesDirs
}

// findServerConfig looks for the server.bin of a user: the one its SK opens.
func findServerConfig(userPath string, SK []byte) (*ServerConfig, error) {
	paths, err := filepath.Glob(filepath.Join(serverDir(userPath), "*.bin"))
	if err != nil {
		return nil, err
	}
	for _, path := range paths {
		cfg, err := LoadServerConfig(path, SK, nil)
		if err == nil && cfg.DataDir == userPath {
			return cfg, nil
		}
	}
	return nil, fmt.Errorf("server config not found")
}

func (s *ServerConfig) RotateSK(KEK []byte, serverKeyCfg *ServerKeyConfig) error {
	if s.Path == "" {
		old, err := LoadServerConfig(serverKeyCfg.ServerPath, serverKeyCfg.SK, serverKeyCfg.PreSK)
		if err != nil {
			return err
		}
		s.replace(old)
	}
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


func LoadServerConfig(path string, SK []byte, PreSK []byte) (*ServerConfig, error) {
	serverCfg, err := readHelper[ServerConfig](path, SK)
	if err != nil && len(PreSK) != 0{
		serverCfg, err = readHelper[ServerConfig](path, PreSK)
	}
	if err == nil {
		serverCfg.Path = path
	}
	return serverCfg, err 
}