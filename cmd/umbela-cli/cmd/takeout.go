package cmd

import (
	"fmt"
	"path/filepath"
	"umbela-server/internal/config"
	"umbela-server/internal/crypto"
	"umbela-server/internal/vault"

	"github.com/spf13/cobra"
)

var takeoutCmd = &cobra.Command{
	Use:   "takeout <folder>",
	Short: "Export your original photos, decrypted, with their metadata",
	Args:  cobra.ExactArgs(1),
	RunE:  RequireAuth(Takeout),
}

func Takeout(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()
	userSecrets, err := GetContextSecrets(ctx)
	if err != nil {
		return err
	}
	defer crypto.CleanBytes(userSecrets.KEK)

	outDir, err := filepath.Abs(args[0])
	if err != nil {
		return fmt.Errorf("converting to absolute path: %w", err)
	}

	serverKeyCfg, err := config.LoadServerKeyConfig(userSecrets.VaultPath, userSecrets.KEK)
	if err != nil {
		return fmt.Errorf("reading server key configuration: %w", err)
	}
	defer crypto.CleanBytes(serverKeyCfg.SK, serverKeyCfg.PreSK)

	serverCfg, err := config.LoadServerConfig(serverKeyCfg.ServerPath, serverKeyCfg.SK, serverKeyCfg.PreSK)
	if err != nil {
		return fmt.Errorf("reading server configuration: %w", err)
	}

	return vault.Takeout(ctx, serverCfg.DBPath, serverCfg.FilesDir, outDir, userSecrets.KEK, serverCfg.OldFilesDirs...)
}

func init() {
	rootCmd.AddCommand(takeoutCmd)
}
