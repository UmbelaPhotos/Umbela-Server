package server

import (
	"context"
	"errors"
	"time"

	"connectrpc.com/connect"

	pb "umbela-server/internal/api/pb"
	"umbela-server/internal/auth"
	"umbela-server/internal/config"
	"umbela-server/internal/crypto"
	"umbela-server/internal/vault"
)

type AuthServer struct {
	v        *vault.Vault
	sessions *auth.SessionStore
	keyAgent *auth.KeyAgent
	cfg      *config.ServerConfig
	shutdown context.CancelFunc
}

func NewAuthServer(v *vault.Vault, sessions *auth.SessionStore, keyAgent *auth.KeyAgent, cfg *config.ServerConfig, shutdown context.CancelFunc) *AuthServer {
	return &AuthServer{
		v:        v,
		sessions: sessions,
		keyAgent: keyAgent,
		cfg:      cfg,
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

	// Validar la KEK descifrando la config del vault (da la DEK) y, si el
	// vault estaba bloqueado, reabrir la base de datos.
	if err := s.v.Unlock(kek); err != nil {
		if errors.Is(err, vault.ErrInvalidPassword) {
			return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("KEK incorrecta"))
		}
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	s.keyAgent.SetKey(kek)

	// Emitir token de sesión para la app móvil
	token, expiresAt, err := s.sessions.Create(24 * time.Hour)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}

	return connect.NewResponse(&pb.UnlockResponse{
		SessionToken:  token,
		ExpiresAtUnix: expiresAt.Unix(),
	}), nil
}

func (s *AuthServer) GetStatus(ctx context.Context, req *connect.Request[pb.GetStatusRequest]) (*connect.Response[pb.GetStatusResponse], error) {
	unlocked := s.keyAgent.IsUnlocked()
	return connect.NewResponse(&pb.GetStatusResponse{IsUnlocked: unlocked}), nil
}

func (s *AuthServer) Lock(ctx context.Context, req *connect.Request[pb.LockRequest]) (*connect.Response[pb.LockResponse], error) {
	s.keyAgent.ClearKey()
	s.sessions.DestroyAll()
	if err := s.v.Lock(); err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return connect.NewResponse(&pb.LockResponse{Success: true}), nil
}

func (s *AuthServer) Shutdown(ctx context.Context, req *connect.Request[pb.ShutdownRequest]) (*connect.Response[pb.ShutdownResponse], error) {
	// Un segundo para que la respuesta salga por Tor antes de apagar
	time.AfterFunc(time.Second, s.shutdown)
	return connect.NewResponse(&pb.ShutdownResponse{}), nil
}
