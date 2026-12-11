package server

import (
	"errors"
	"testing"

	"umbela-server/internal/auth"
	"umbela-server/internal/config"
	"umbela-server/internal/vault"
)

func TestAutolock(t *testing.T) {
	dir := t.TempDir()
	cfg, err := config.DefaultVaultConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	kek := []byte("0123456789abcdef0123456789abcdef")
	if err := cfg.Save(kek); err != nil {
		t.Fatal(err)
	}

	v := vault.NewVault(dir, nil)
	defer v.ShutDown()
	sessions := auth.NewSessionStore()
	a := &autolock{v: v, sessions: sessions}

	if _, _, err := a.unlock([]byte("wrong key wrong key wrong key 12")); !errors.Is(err, vault.ErrInvalidPassword) {
		t.Fatalf("wrong KEK: got %v", err)
	}
	if v.Unlocked() {
		t.Fatal("a wrong KEK opened the vault")
	}

	token, _, err := a.unlock(append([]byte(nil), kek...))
	if err != nil {
		t.Fatal(err)
	}
	if !v.Unlocked() || !sessions.IsValid(token) {
		t.Fatal("unlock should open the vault and give a session")
	}

	a.check()
	if !v.Unlocked() {
		t.Fatal("locked while a session was valid")
	}

	sessions.Revoke(token)
	a.check()
	if v.Unlocked() {
		t.Fatal("should lock without sessions and without work")
	}
}
