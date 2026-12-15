package server

import (
	"context"
	"crypto/ed25519"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"uuid"

	"connectrpc.com/connect"

	pb "umbela-server/internal/api/pb"
	"umbela-server/internal/api/pb/pbconnect"
	"umbela-server/internal/config"
	"umbela-server/internal/crypto"
	"umbela-server/internal/vault"
)

// Knowing the address is not enough: everything needs a signature made with the
// password.
func TestLogin(t *testing.T) {
	dir := t.TempDir()
	v := vault.NewVault(filepath.Join(dir, "user.db"), filepath.Join(dir, "files"))
	if err := v.SetUp(); err != nil {
		t.Fatal(err)
	}
	defer v.ShutDown()

	key := crypto.LoginKey(make([]byte, 32))
	cfg := &config.ServerConfig{LoginKey: key.Public().(ed25519.PublicKey), TLSCert: []byte("cert")}
	stopped := false
	web := httptest.NewServer(newMux(cfg, nil, v, func() { stopped = true }))
	defer web.Close()
	auth := pbconnect.NewAuthServiceClient(web.Client(), web.URL)
	sync := pbconnect.NewSyncServiceClient(web.Client(), web.URL)
	ctx := context.Background()

	// without tries every method that needs a session.
	without := func(token string) {
		t.Helper()
		header := func(h http.Header) {
			if token != "" {
				h.Set("Authorization", "Bearer "+token)
			}
		}
		changes := connect.NewRequest(&pb.ChangesRequest{})
		put := connect.NewRequest(&pb.PutRequest{})
		file := connect.NewRequest(&pb.PutFileRequest{Name: uuid.NewV4().String(), Data: []byte("x")})
		get := connect.NewRequest(&pb.GetFileRequest{Name: uuid.NewV4().String()})
		stop := connect.NewRequest(&pb.ShutdownRequest{})
		for _, h := range []http.Header{changes.Header(), put.Header(), file.Header(), get.Header(), stop.Header()} {
			header(h)
		}
		_, e1 := sync.Changes(ctx, changes)
		_, e2 := sync.Put(ctx, put)
		_, e3 := sync.PutFile(ctx, file)
		stream, e4 := sync.GetFile(ctx, get)
		if e4 == nil {
			stream.Receive()
			e4 = stream.Err()
		}
		_, e5 := auth.Shutdown(ctx, stop)
		for i, err := range []error{e1, e2, e3, e4, e5} {
			if connect.CodeOf(err) != connect.CodeUnauthenticated {
				t.Fatalf("call %d was let in: %v", i, err)
			}
		}
	}
	without("")
	without("made up")
	if stopped {
		t.Fatal("stopped without a session")
	}

	login := func(nonce []byte, signer ed25519.PrivateKey, cert string) (*connect.Response[pb.LoginResponse], error) {
		signature := ed25519.Sign(signer, crypto.LoginMessage(nonce, []byte(cert)))
		return auth.Login(ctx, connect.NewRequest(&pb.LoginRequest{Nonce: nonce, Signature: signature}))
	}
	challenge := func() []byte {
		res, err := auth.Challenge(ctx, connect.NewRequest(&pb.ChallengeRequest{}))
		if err != nil {
			t.Fatal(err)
		}
		return res.Msg.Nonce
	}

	other := crypto.LoginKey([]byte("another password"))
	if _, err := login(challenge(), other, "cert"); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("wrong password: %v", err)
	}
	if _, err := login(challenge(), key, "another server"); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("signature for another server: %v", err)
	}
	if _, err := login(make([]byte, 32), key, "cert"); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("made up challenge: %v", err)
	}

	nonce := challenge()
	res, err := login(nonce, key, "cert")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := login(nonce, key, "cert"); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("a challenge was used twice: %v", err)
	}

	changes := connect.NewRequest(&pb.ChangesRequest{})
	changes.Header().Set("Authorization", "Bearer "+res.Msg.SessionToken)
	if _, err := sync.Changes(ctx, changes); err != nil {
		t.Fatal(err)
	}
}
