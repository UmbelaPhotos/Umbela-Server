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

	// 1. Iniciar Almacenes en RAM
	sessionStore := auth.NewSessionStore()
	v := vault.NewVault(cfg.DataDir, nil) // locked until Unlock
	lock := &autolock{v: v, sessions: sessionStore}

	// 2. Configurar Interceptor (requiere Bearer token en RAM)
	authInterceptor := interceptors.NewAuthInterceptor(sessionStore)
	// Phone uploads are whole photos: the default 4 MB cap is too small.
	connectOpts := connect.WithHandlerOptions(
		connect.WithInterceptors(authInterceptor),
		connect.WithReadMaxBytes(64<<20),
	)

	// 3. Crear los Servidores (handlers) inyectando dependencias
	authHandlerImpl := NewAuthServer(v, sessionStore, lock, cfg, sk, shutdown)
	photoHandlerImpl := NewPhotoServer(v)

	// 4. Montar Enrutador (Mux)
	mux := http.NewServeMux()

	authPath, authHandler := pbconnect.NewAuthServiceHandler(authHandlerImpl, connectOpts)
	photoPath, photoHandler := pbconnect.NewPhotoServiceHandler(photoHandlerImpl, connectOpts)

	mux.Handle(authPath, authHandler)
	mux.Handle(photoPath, photoHandler)

	// 5. HTTP/1.1 sobre TLS poscuántico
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

	// 6. Arrancar Tor
	if err := torCtrl.Start(ctx); err != nil {
		return err
	}
	defer torCtrl.Stop()

	// Start with bine's listener
	listener := tls.NewListener(torCtrl.LocalListener(), tlsCfg)
	fmt.Printf("Tor service listening on: %s\n", torCtrl.OnionAddress())

	// 8. Apagado Limpio y Destrucción de Claves
	stopChan := make(chan os.Signal, 1)
	signal.Notify(stopChan, os.Interrupt, syscall.SIGTERM)

	go func() {
		if err := httpServer.Serve(listener); err != nil && err != http.ErrServerClosed {
			fmt.Printf("http error: %v\n", err)
		}
	}()

	// The background worker starts when the vault is unlocked.
	v.AttachBackgroundWorker(ctx)
	go lock.run(ctx)

	// A cancelled ctx stops the server too (the background process uses it on Windows).
	select {
	case <-stopChan:
	case <-ctx.Done():
	}
	fmt.Println("\nShutting down server and removing RAM...")

	sessionStore.DestroyAll()
	if err := v.Lock(); err != nil {
		fmt.Printf("locking the vault: %v\n", err)
	}
	if err := v.ShutDown(); err != nil {
		fmt.Printf("closing the vault: %v\n", err)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return httpServer.Shutdown(shutdownCtx)
}
