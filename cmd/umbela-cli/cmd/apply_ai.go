package cmd

import (
	"fmt"
	"umbela-server/internal/config"
	"umbela-server/internal/crypto"
	"umbela-server/internal/vault"

	"github.com/spf13/cobra"
)

var applyAICmd = &cobra.Command{
	Use:   "apply-ai",
	Short: "Run the AI models over the photos that are missing them",
	Args:  cobra.NoArgs,
	RunE:  RequireAuth(ApplyAI),
}

func ApplyAI(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()
	userSecrets, err := GetContextSecrets(ctx)
	if err != nil {
		return err
	}
	defer crypto.CleanBytes(userSecrets.KEK)

	serverKeyCfg, err := config.LoadServerKeyConfig(userSecrets.VaultPath, userSecrets.KEK)
	if err != nil {
		return fmt.Errorf("reading server key configuration: %w", err)
	}
	defer crypto.CleanBytes(serverKeyCfg.SK, serverKeyCfg.PreSK)

	serverCfg, err := config.LoadServerConfig(serverKeyCfg.ServerPath, serverKeyCfg.SK, serverKeyCfg.PreSK)
	if err != nil {
		return fmt.Errorf("reading server configuration: %w", err)
	}

	return vault.ApplyAI(ctx, serverCfg.DBPath, serverCfg.FilesDir, userSecrets.KEK, serverCfg.OldFilesDirs...)
}

func init() {
	rootCmd.AddCommand(applyAICmd)
}
