package cmd

import (
	"fmt"
	"os"
	"umbela-server/internal/autostart"
	"umbela-server/internal/config"
	"umbela-server/internal/crypto"
	"umbela-server/internal/daemon"
	"umbela-server/internal/tor"

	"github.com/spf13/cobra"
)

var freshStartCmd = &cobra.Command{
	Use:   "fresh-start",
	Short: "To rotate and create new TOR credentials",
	Args:  cobra.ExactArgs(0),
	RunE:  RequireAuth(FreshCredentials),
}

func FreshCredentials(cmd *cobra.Command, args []string) error {
	userSecrets, err := GetContextSecrets(cmd.Context())
	if err != nil {
		return err
	}
	defer crypto.CleanBytes(userSecrets.KEK)

	if pid, ok := daemon.Running(userSecrets.VaultPath); ok {
		return fmt.Errorf("server is running (pid %d), stop it first", pid)
	}
	if err := autostart.Disable(userSecrets.VaultPath); err != nil {
		fmt.Fprintf(os.Stderr, "warning: could not remove startup: %v\n", err)
	}

	serverKeyCfg, err := config.LoadServerKeyConfig(userSecrets.VaultPath, userSecrets.KEK)
	if err != nil {
		return fmt.Errorf("reading server key configuration: %w", err)
	}
	defer func() { crypto.CleanBytes(serverKeyCfg.SK, serverKeyCfg.PreSK) }()

	newServerCfg, err := config.DefaultServerConfig(userSecrets.VaultPath)
	if err != nil {
		return err
	}

	torController, err := tor.NewController(newServerCfg)
	if err != nil {
		return err
	}
	defer torController.Stop()
	if _, err := torController.CreateOrRecoverKey(); err != nil {
		return err
	}

	if err := newServerCfg.RotateSK(userSecrets.KEK, serverKeyCfg); err != nil {
		return err
	}

	fmt.Println("New server credentials created. Pair your devices again.")
	return nil
}

func init() {
	rootCmd.AddCommand(freshStartCmd)
}
