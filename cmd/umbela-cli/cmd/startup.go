package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	"umbela-server/internal/autostart"
	"umbela-server/internal/config"
	"umbela-server/internal/crypto"
	"umbela-server/internal/daemon"

	"github.com/spf13/cobra"
)

// bootTimeout is how long the startup program waits for the onion service.
const bootTimeout = 5 * time.Minute

// bootFolder is only set when the operating system runs the startup program.
var bootFolder string

var startupCmd = &cobra.Command{
	Use:   "startup",
	Short: "Start your photos server every time you log in",
	Args:  cobra.ExactArgs(0),
	RunE: func(cmd *cobra.Command, args []string) error {
		if bootFolder != "" {
			cmd.SilenceUsage = true
			return bootServer(cmd.Context(), bootFolder)
		}
		return RequireAuth(EnableStartup)(cmd, args)
	},
}

// EnableStartup generates a new server key, saves it in the keyring, registers the
// startup program and runs it now. The server must not be running; stop removes the startup.
func EnableStartup(cmd *cobra.Command, args []string) error {
	secrets, err := GetContextSecrets(cmd.Context())
	if err != nil {
		return err
	}
	defer crypto.CleanBytes(secrets.KEK)

	if pid, ok := daemon.Running(secrets.VaultPath); ok {
		return fmt.Errorf("server is already running (pid %d), stop it first", pid)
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

	if err := autostart.Enable(secrets.VaultPath, boot); err != nil {
		return err
	}
	fmt.Println("Startup enabled: the server will start every time you log in")

	return bootServer(cmd.Context(), secrets.VaultPath)
}

// bootServer is the startup program: it reads the key from the keyring and launches the
// background server, the same way start does.
func bootServer(ctx context.Context, vaultPath string) error {
	if _, ok := daemon.Running(vaultPath); ok {
		return nil
	}

	boot, err := autostart.Secret(vaultPath)
	if err != nil {
		return fmt.Errorf("reading startup key (run umbela-cli startup again): %w", err)
	}
	defer crypto.CleanBytes(boot)

	return launchServer(ctx, vaultPath, boot)
}

// launchServer starts the background server with what encodeBoot packed and waits
// until the onion service is running.
func launchServer(ctx context.Context, vaultPath string, boot []byte) error {
	child, err := daemon.Spawn(boot, "start", "--daemon")
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	timeout := time.After(bootTimeout)

	var output []string
	for {
		select {
		case <-ctx.Done():
			child.Stop(vaultPath)
			return fmt.Errorf("startup cancelled")
		case <-timeout:
			child.Stop(vaultPath)
			return fmt.Errorf("server did not start in %s:\n%s", bootTimeout, strings.Join(output, "\n"))
		case line, open := <-child.Lines:
			if !open {
				return fmt.Errorf("server stopped while starting:\n%s", strings.Join(output, "\n"))
			}
			output = append(output, line)
			if strings.Contains(line, readyMarker) {
				fmt.Println("Onion service running in the background")
				return nil
			}
		}
	}
}

func init() {
	startupCmd.Flags().StringVar(&bootFolder, "boot", "", "internal: run the startup program of this user folder")
	startupCmd.Flags().MarkHidden("boot")
	rootCmd.AddCommand(startupCmd)
}
