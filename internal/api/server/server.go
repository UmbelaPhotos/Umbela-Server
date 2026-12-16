package server

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"connectrpc.com/connect"

	"umbela-server/internal/api/interceptors"
	"umbela-server/internal/api/pb/pbconnect"
	"umbela-server/internal/auth"
	"umbela-server/internal/config"
	"umbela-server/internal/tor"
	"umbela-server/internal/vault"
)

// Run arranca el servidor HTTP, Tor y expone los RPCs
func Run(ctx context.Context, cfg *config.ServerConfig, sk []byte, torCtrl *tor.Controller) error {
	// El RPC Shutdown cancela este ctx
	ctx, shutdown := context.WithCancel(ctx)
	defer shutdown()

	// 1. La base de datos: todo lo privado va cifrado en ella
	userVault := vault.NewVault(cfg.DBPath, cfg.FilesDir, cfg.OldFilesDirs...)
	if err := userVault.SetUp(); err != nil {
		return fmt.Errorf("opening the database: %w", err)
	}
	defer func() {
		if err := userVault.ShutDown(); err != nil {
			fmt.Printf("closing the database: %v\n", err)
		}
	}()

	// 2. Los handlers
	mux := newMux(cfg, sk, userVault, shutdown)

	// 3. HTTP/1.1 sobre TLS poscuántico
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)

	tlsCfg, err := tlsConfig(cfg)
	if err != nil {
		return err
	}

	httpServer := &http.Server{
		Handler:   mux,
		Protocols: protocols,
	}

	// 4. Arrancar Tor
	if err := torCtrl.Start(ctx); err != nil {
		return err
	}
	defer torCtrl.Stop()

	// Start with bine's listener
	listener := tls.NewListener(torCtrl.LocalListener(), tlsCfg)
	fmt.Printf("Tor service listening on: %s\n", torCtrl.OnionAddress())

	// 5. Apagado limpio
	stopChan := make(chan os.Signal, 1)
	signal.Notify(stopChan, os.Interrupt, syscall.SIGTERM)

	go func() {
		if err := httpServer.Serve(listener); err != nil && err != http.ErrServerClosed {
			fmt.Printf("http error: %v\n", err)
		}
	}()

	// A cancelled ctx stops the server too (the background process uses it on Windows).
	select {
	case <-stopChan:
	case <-ctx.Done():
	}
	fmt.Println("\nShutting down server and removing RAM...")

	// The server goes first, so no request is using the database when it closes.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return httpServer.Shutdown(shutdownCtx)
}

// newMux wires the services: all of them but the login need its token.
func newMux(cfg *config.ServerConfig, sk []byte, userVault *vault.Vault, shutdown context.CancelFunc) *http.ServeMux {
	sessionStore := auth.NewSessionStore() // en RAM
	connectOpts := connect.WithHandlerOptions(
		connect.WithInterceptors(interceptors.NewAuthInterceptor(sessionStore)),
		// Phone uploads are whole photos: the default 4 MB cap is too small.
		connect.WithReadMaxBytes(64<<20),
	)

	mux := http.NewServeMux()
	mux.Handle(pbconnect.NewAuthServiceHandler(NewAuthServer(sessionStore, cfg, sk, shutdown), connectOpts))
	mux.Handle(pbconnect.NewSyncServiceHandler(NewSyncServer(userVault), connectOpts))
	return mux
}
