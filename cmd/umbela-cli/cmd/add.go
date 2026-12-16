package cmd

import (
	"fmt"
	"path/filepath"
	"umbela-server/internal/config"
	"umbela-server/internal/crypto"
	"umbela-server/internal/vault"

	"github.com/spf13/cobra"
)

var noAlbums bool

var addCmd = &cobra.Command{
	Use:   "add",
	Short: "Add photos to your personal library",
	Args:  cobra.ExactArgs(1),
	RunE:  RequireAuth(AddImages),
}

func AddImages(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()
	userSecrets, err := GetContextSecrets(ctx)
	if err != nil {
		return err
	}
	defer func() {
    	crypto.CleanBytes(userSecrets.KEK)
	}()

	addImagesPath, err := filepath.Abs(args[0])
	if err != nil {
		return fmt.Errorf("converting to absolute path: %w\n", err)
	}
	fmt.Printf("Processing images in path: %v\n", addImagesPath)

	serverKeyCfg, err := config.LoadServerKeyConfig(userSecrets.VaultPath, userSecrets.KEK)
	if err != nil {
		return fmt.Errorf("reading server key configuration: %w", err)
	}
	defer crypto.CleanBytes(serverKeyCfg.SK, serverKeyCfg.PreSK)

	serverCfg, err := config.LoadServerConfig(serverKeyCfg.ServerPath, serverKeyCfg.SK, serverKeyCfg.PreSK)
	if err != nil {
		return fmt.Errorf("reading server configuration: %w", err)
	}

	err = vault.AddPhotos(ctx, serverCfg.DBPath, serverCfg.FilesDir, addImagesPath, !noAlbums, userSecrets.KEK, serverCfg.OldFilesDirs...)
	if err != nil {
		return err
	}

	return nil
}

func init() {
	addCmd.Flags().BoolVar(
		&noAlbums,
		"no-albums",
		false,
		"Won't create albums",
	)

	rootCmd.AddCommand(addCmd)
}
