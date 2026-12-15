package config

import (
	"path/filepath"
	"testing"
)

// The panic button and fresh-start replace server.bin: the database stays.
func TestDefaultConfigReplacesServerBin(t *testing.T) {
	t.Setenv("UMBELA_HOME", t.TempDir())
	dir := t.TempDir()
	userPath, kek := filepath.Join(dir, "user"), make([]byte, 32)

	keyCfg, err := DefaultServerKeyConfig(userPath)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := DefaultServerConfig(userPath)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Path = keyCfg.ServerPath
	cfg.LoginKey = []byte("public key")
	if err := cfg.Save(keyCfg.SK); err != nil {
		t.Fatal(err)
	}
	if err := keyCfg.Save(kek); err != nil {
		t.Fatal(err)
	}

	database := cfg.DBPath

	// Shutdown: a new config saved with the SK.
	panicked, err := DefaultServerConfig(userPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := panicked.Save(keyCfg.SK); err != nil || panicked.Path != keyCfg.ServerPath || panicked.DBPath != database || string(panicked.LoginKey) != "public key" {
		t.Fatalf("saved at %q, database %q: %v", panicked.Path, panicked.DBPath, err)
	}

	// Fresh start: a new config and a new SK.
	fresh, err := DefaultServerConfig(userPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := fresh.RotateSK(kek, keyCfg); err != nil {
		t.Fatal(err)
	}

	loaded, err := LoadServerKeyConfig(userPath, kek)
	if err != nil {
		t.Fatal(err)
	}
	got, err := LoadServerConfig(loaded.ServerPath, loaded.SK, loaded.PreSK)
	if err != nil || string(got.IdentitySecret) != string(fresh.IdentitySecret) || got.DBPath != database || string(got.LoginKey) != "public key" {
		t.Fatalf("server.bin after a fresh start: %v", err)
	}
	keys, _ := filepath.Glob(filepath.Join(dir, "*.bin"))
	servers, _ := filepath.Glob(filepath.Join(dir, "server", "*.bin"))
	if len(keys) != 1 || len(servers) != 1 {
		t.Fatalf("want one key file and one server.bin, got %v and %v", keys, servers)
	}
}
