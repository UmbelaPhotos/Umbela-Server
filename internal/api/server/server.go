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
func Run(ctx context.Context, cfg *config.ServerConfig, v *vault.Vault, torCtrl *tor.Controller) error {
	// El RPC Shutdown cancela este ctx
	ctx, shutdown := context.WithCancel(ctx)
	defer shutdown()

	// 1. Iniciar Almacenes en RAM
	sessionStore := auth.NewSessionStore()
	keyAgent := auth.NewKeyAgent()

	// 2. Configurar Interceptor (requiere Bearer token en RAM)
	authInterceptor := interceptors.NewAuthInterceptor(sessionStore)
	// Phone uploads are whole photos: the default 4 MB cap is too small.
	connectOpts := connect.WithHandlerOptions(
		connect.WithInterceptors(authInterceptor),
		connect.WithReadMaxBytes(64<<20),
	)

	// 3. Crear los Servidores (handlers) inyectando dependencias
	authHandlerImpl := NewAuthServer(v, sessionStore, keyAgent, cfg, shutdown)
	photoHandlerImpl := NewPhotoServer(v, keyAgent)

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

	// The AI models run in the background while the vault is unlocked. If one
	// cannot start (for example the ONNX Runtime library is missing) the rest
	// of the server keeps working.
	v.StartAIWorker(ctx)

	// A cancelled ctx stops the server too (the background process uses it on Windows).
	select {
	case <-stopChan:
	case <-ctx.Done():
	}
	fmt.Println("\nShutting down server and removing RAM...")

	v.StopAIWorker()

	keyAgent.ClearKey()
	sessionStore.DestroyAll()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return httpServer.Shutdown(shutdownCtx)
}
