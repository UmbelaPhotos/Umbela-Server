package cmd

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	"umbela-server/internal/api/server"
	"umbela-server/internal/config"
	"umbela-server/internal/crypto"
	"umbela-server/internal/daemon"
	"umbela-server/internal/tor"
	"umbela-server/internal/vault"

	"github.com/briandowns/spinner"
	"github.com/spf13/cobra"
)

// readyMarker is the line server.Run prints once the onion service is up.
const readyMarker = "Tor service listening on:"

// daemonMode is only true when the program launches itself in the background.
var daemonMode bool

var startCmd = &cobra.Command{
	Use:   "start",
	Short: "Start your photos server in the background over Tor",
	Args:  cobra.ExactArgs(0),
	RunE: func(cmd *cobra.Command, args []string) error {
		if daemonMode {
			cmd.SilenceUsage = true // the parent prints our error, no usage text
			return runDaemon(cmd)
		}
		return RequireAuth(StartServer)(cmd, args)
	},
}

// StartServer launches the server in the background and waits until the onion service is running.
func StartServer(cmd *cobra.Command, args []string) error {
	secrets, err := GetContextSecrets(cmd.Context())
	if err != nil {
		return err
	}
	defer crypto.CleanBytes(secrets.KEK)

	if pid, ok := daemon.Running(secrets.VaultPath); ok {
		return fmt.Errorf("server is already running (pid %d)", pid)
	}

	serverKeyCfg, err := config.LoadServerKeyConfig(secrets.VaultPath, secrets.KEK)
	if err != nil {
		return fmt.Errorf("reading server key configuration: %w", err)
	}
	defer crypto.CleanBytes(serverKeyCfg.SK, serverKeyCfg.PreSK)

	serverCfg, err := config.LoadServerConfig(serverKeyCfg.ServerPath, serverKeyCfg.SK, serverKeyCfg.PreSK)
	if err != nil {
		return fmt.Errorf("reading server configuration: %w", err)
	}
	if err := serverCfg.RotateSK(secrets.KEK, serverKeyCfg); err != nil {
		fmt.Fprintf(os.Stderr, "warning: could not rotate server key: %v\n", err)
	}
	crypto.CleanBytes(secrets.KEK)

	boot := encodeBoot(serverKeyCfg.SK, serverKeyCfg.PreSK, serverCfg.Path)
	defer crypto.CleanBytes(boot)

	child, err := daemon.Spawn(boot, "start", "--daemon")
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	s := spinner.New(spinner.CharSets[43], 100*time.Millisecond)
	s.Color("magenta")
	s.Suffix = " Connecting to the Tor Network..."
	s.Start()
	defer s.Stop()

	var output []string
	for {
		select {
		case <-ctx.Done():
			s.Suffix = " Cancelling..."
			child.Stop(secrets.VaultPath)
			s.Stop()
			return fmt.Errorf("start cancelled")
		case line, open := <-child.Lines:
			if !open { // the child died before the onion service was up
				s.Stop()
				return fmt.Errorf("server stopped while starting:\n%s", strings.Join(output, "\n"))
			}
			output = append(output, line)
			if strings.Contains(line, readyMarker) {
				s.Stop()
				fmt.Println("Onion service running in the background")
				return nil
			}
		}
	}
}

// encodeBoot packs what the background server needs: len(SK) SK len(PreSK) PreSK and
// the path of server.bin.
func encodeBoot(sk, preSK []byte, serverPath string) []byte {
	boot := []byte{byte(len(sk))}
	boot = append(boot, sk...)
	boot = append(boot, byte(len(preSK)))
	boot = append(boot, preSK...)
	return append(boot, serverPath...)
}

// decodeBoot is the inverse of encodeBoot. It copies the keys, so boot can be wiped afterwards.
func decodeBoot(boot []byte) (sk, preSK []byte, serverPath string, err error) {
	take := func() ([]byte, bool) {
		if len(boot) == 0 || len(boot) < 1+int(boot[0]) {
			return nil, false
		}
		n := int(boot[0])
		part := append([]byte(nil), boot[1:1+n]...)
		boot = boot[1+n:]
		return part, true
	}
	var ok1, ok2 bool
	sk, ok1 = take()
	preSK, ok2 = take()
	if !ok1 || !ok2 || len(boot) == 0 {
		crypto.CleanBytes(sk, preSK)
		return nil, nil, "", fmt.Errorf("malformed data from parent")
	}
	return sk, preSK, string(boot), nil
}

// runDaemon is the background process: it reads the server key from stdin and runs the server until it is stopped.
func runDaemon(cmd *cobra.Command) error {
	daemon.Init()

	boot, err := io.ReadAll(os.Stdin)
	if err != nil || len(boot) == 0 {
		return fmt.Errorf("reading key from parent: %v", err)
	}
	sk, preSK, serverPath, err := decodeBoot(boot)
	crypto.CleanBytes(boot)
	if err != nil {
		return err
	}
	defer crypto.CleanBytes(sk, preSK)

	serverCfg, err := config.LoadServerConfig(serverPath, sk, preSK)
	if err != nil {
		return fmt.Errorf("reading config file: %w", err)
	}
	vaultPath := serverCfg.DataDir

	if err := daemon.Acquire(vaultPath); err != nil {
		return err
	}
	defer daemon.Release(vaultPath)
	if vault.Rekeying(vaultPath) {
		return fmt.Errorf("a password change was left halfway, run umbela-cli change-password to finish it")
	}

	ctx, cancel := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	go daemon.WatchStop(vaultPath, ctx.Done(), cancel)

	// A rotation left half done keeps the old key: the panic button looks for this one.
	if err := serverCfg.Save(sk); err != nil {
		return fmt.Errorf("saving config file: %w", err)
	}

	torController, err := tor.NewController(serverCfg)
	if err != nil {
		return fmt.Errorf("creating new tor controller: %w", err)
	}

	return server.Run(ctx, serverCfg, sk, torController)
}

func init() {
	startCmd.Flags().BoolVar(&daemonMode, "daemon", false, "internal: run as the background process")
	startCmd.Flags().MarkHidden("daemon")
	rootCmd.AddCommand(startCmd)
}
