package server

import (
	"context"
	"errors"
	"fmt"
	"time"

	"connectrpc.com/connect"

	pb "umbela-server/internal/api/pb"
	"umbela-server/internal/auth"
	"umbela-server/internal/autostart"
	"umbela-server/internal/config"
	"umbela-server/internal/crypto"
	"umbela-server/internal/tor"
	"umbela-server/internal/vault"
)

type AuthServer struct {
	v        *vault.Vault
	sessions *auth.SessionStore
	lock     *autolock
	cfg      *config.ServerConfig
	sk       []byte
	shutdown context.CancelFunc
}

func NewAuthServer(v *vault.Vault, sessions *auth.SessionStore, lock *autolock, cfg *config.ServerConfig, sk []byte, shutdown context.CancelFunc) *AuthServer {
	return &AuthServer{
		v:        v,
		sessions: sessions,
		lock:     lock,
		cfg:      cfg,
		sk:       sk,
		shutdown: shutdown,
	}
}

func (s *AuthServer) Identify(ctx context.Context, req *connect.Request[pb.IdentifyRequest]) (*connect.Response[pb.IdentifyResponse], error) {
	nonce := req.Msg.GetNonce()
	if len(nonce) != 32 {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("nonce inválido"))
	}

	proof := crypto.IdentityProof(s.cfg.IdentitySecret, nonce, s.cfg.TLSCert)

	return connect.NewResponse(&pb.IdentifyResponse{Signature: proof}), nil
}

func (s *AuthServer) Unlock(ctx context.Context, req *connect.Request[pb.UnlockRequest]) (*connect.Response[pb.UnlockResponse], error) {
	kek := req.Msg.GetKek()
	if len(kek) == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("KEK vacía"))
	}

	// The KEK is wiped right after opening the vault.
	token, expiresAt, err := s.lock.unlock(kek)
	crypto.CleanBytes(kek)
	if err != nil {
		if errors.Is(err, vault.ErrInvalidPassword) {
			return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("KEK incorrecta"))
		}
		return nil, connect.NewError(connect.CodeInternal, err)
	}

	return connect.NewResponse(&pb.UnlockResponse{
		SessionToken:  token,
		ExpiresAtUnix: expiresAt.Unix(),
	}), nil
}

func (s *AuthServer) GetStatus(ctx context.Context, req *connect.Request[pb.GetStatusRequest]) (*connect.Response[pb.GetStatusResponse], error) {
	unlocked := s.v.Unlocked()
	return connect.NewResponse(&pb.GetStatusResponse{IsUnlocked: unlocked}), nil
}

func (s *AuthServer) Lock(ctx context.Context, req *connect.Request[pb.LockRequest]) (*connect.Response[pb.LockResponse], error) {
	s.sessions.DestroyAll()
	if err := s.v.Lock(); err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return connect.NewResponse(&pb.LockResponse{Success: true}), nil
}

func (s *AuthServer) SelfDestruct(ctx context.Context, req *connect.Request[pb.SelfDestructRequest]) (*connect.Response[pb.SelfDestructResponse], error) {
	// Solo quien sabe la contraseña puede destruir, no basta con el token.
	kek := req.Msg.GetKek()
	serverKeyCfg, err := config.LoadServerKeyConfig(s.cfg.DataDir, kek)
	crypto.CleanBytes(kek)
	if err != nil {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("KEK incorrecta"))
	}
	crypto.CleanBytes(serverKeyCfg.SK, serverKeyCfg.PreSK)

	defer time.AfterFunc(time.Second, s.shutdown)

	if err := autostart.Disable(s.cfg.DataDir); err != nil {
		fmt.Printf("removing startup: %v\n", err)
	}
	s.sessions.DestroyAll()
	if err := s.v.Lock(); err != nil {
		fmt.Printf("locking the vault: %v\n", err)
	}
	if err := config.DestroyKeys(s.cfg.DataDir); err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}

	return connect.NewResponse(&pb.SelfDestructResponse{}), nil
}

func (s *AuthServer) Shutdown(ctx context.Context, req *connect.Request[pb.ShutdownRequest]) (*connect.Response[pb.ShutdownResponse], error) {
	// Un segundo para que la respuesta salga por Tor antes de apagar.
	// Se apaga aunque fallen las credenciales nuevas.
	defer time.AfterFunc(time.Second, s.shutdown)

	if err := autostart.Disable(s.cfg.DataDir); err != nil {
		fmt.Printf("removing startup: %v\n", err)
	}

	newServerCfg, err := config.DefaultServerConfig(s.cfg.DataDir)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}

	torController, err := tor.NewController(newServerCfg)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	defer torController.Stop()
	if _, err := torController.CreateOrRecoverKey(); err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}

	// Sin la KEK no se puede rotar la SK; la rota el siguiente start.
	if err := newServerCfg.Save(s.sk); err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}

	return connect.NewResponse(&pb.ShutdownResponse{}), nil
}
