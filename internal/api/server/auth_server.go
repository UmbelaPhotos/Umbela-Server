package server

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"sync"
	"time"

	"connectrpc.com/connect"

	pb "umbela-server/internal/api/pb"
	"umbela-server/internal/auth"
	"umbela-server/internal/autostart"
	"umbela-server/internal/config"
	"umbela-server/internal/crypto"
	"umbela-server/internal/tor"
)

// How long a challenge can be signed, and how many wait at once.
const (
	challengeTTL  = 2 * time.Minute
	maxChallenges = 1000
)

type AuthServer struct {
	sessions *auth.SessionStore
	cfg      *config.ServerConfig
	sk       []byte
	shutdown context.CancelFunc

	mu         sync.Mutex
	challenges map[string]time.Time // expiry by nonce
	// One wrong signature per second: passwords cannot be tried faster.
	failures sync.Mutex
}

func NewAuthServer(sessions *auth.SessionStore, cfg *config.ServerConfig, sk []byte, shutdown context.CancelFunc) *AuthServer {
	return &AuthServer{
		sessions:   sessions,
		cfg:        cfg,
		sk:         sk,
		shutdown:   shutdown,
		challenges: map[string]time.Time{},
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

func (s *AuthServer) Challenge(ctx context.Context, req *connect.Request[pb.ChallengeRequest]) (*connect.Response[pb.ChallengeResponse], error) {
	nonce, err := crypto.RandomBytes(32)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for old, expires := range s.challenges {
		// When full any of them makes room.
		if now.After(expires) || len(s.challenges) >= maxChallenges {
			delete(s.challenges, old)
		}
	}
	s.challenges[string(nonce)] = now.Add(challengeTTL)

	return connect.NewResponse(&pb.ChallengeResponse{Nonce: nonce}), nil
}

func (s *AuthServer) Login(ctx context.Context, req *connect.Request[pb.LoginRequest]) (*connect.Response[pb.LoginResponse], error) {
	nonce := req.Msg.GetNonce()

	// A challenge is good for one try.
	s.mu.Lock()
	expires, ok := s.challenges[string(nonce)]
	delete(s.challenges, string(nonce))
	s.mu.Unlock()
	if !ok || time.Now().After(expires) {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("reto no válido o expirado"))
	}

	if len(s.cfg.LoginKey) != ed25519.PublicKeySize ||
		!ed25519.Verify(s.cfg.LoginKey, crypto.LoginMessage(nonce, s.cfg.TLSCert), req.Msg.GetSignature()) {
		s.failures.Lock()
		time.Sleep(time.Second)
		s.failures.Unlock()
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("contraseña incorrecta"))
	}

	token, _, err := s.sessions.Create(auth.SessionTTL)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}

	return connect.NewResponse(&pb.LoginResponse{
		SessionToken:     token,
		ExpiresInSeconds: int64(auth.SessionTTL.Seconds()),
	}), nil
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
