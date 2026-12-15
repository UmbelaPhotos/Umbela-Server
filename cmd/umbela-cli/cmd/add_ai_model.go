package cmd

import (
	"fmt"
	"path/filepath"
	"strings"
	"umbela-server/internal/config"
	"umbela-server/internal/crypto"
	"umbela-server/internal/vault"

	"github.com/spf13/cobra"
)

var (
	modelType      string
	modelName      string
	modelThreshold float32
)

var addAIModelCmd = &cobra.Command{
	Use:   "add-ai-model <model.onnx>",
	Short: "Add a detection or classification model to your library",
	Args:  cobra.ExactArgs(1),
	RunE:  RequireAuth(AddAIModel),
}

func AddAIModel(cmd *cobra.Command, args []string) error {
	if modelType != "detection" && modelType != "classification" {
		return fmt.Errorf("the type must be detection or classification")
	}
	if cmd.Flags().Changed("threshold") && (modelThreshold <= 0 || modelThreshold > 1) {
		return fmt.Errorf("the threshold must be greater than 0 and at most 1")
	}

	ctx := cmd.Context()
	userSecrets, err := GetContextSecrets(ctx)
	if err != nil {
		return err
	}
	defer crypto.CleanBytes(userSecrets.KEK)

	path, err := filepath.Abs(args[0])
	if err != nil {
		return fmt.Errorf("converting to absolute path: %w", err)
	}
	name := modelName
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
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

	model, err := vault.AddModel(ctx, serverCfg.DBPath, serverCfg.FilesDir, path, name,
		modelType == "detection", modelThreshold, userSecrets.KEK)
	if err != nil {
		return err
	}
	fmt.Printf("Model %q added\nSHA-256: %s\n", model.Name, model.Sha256)
	return nil
}

func init() {
	flags := addAIModelCmd.Flags()
	flags.StringVar(&modelType, "type", "", "detection or classification")
	flags.StringVar(&modelName, "name", "", "Name of the model (default: the file name)")
	flags.Float32VarP(&modelThreshold, "threshold", "t", 0, "Replace the threshold of the model, greater than 0 and at most 1")
	_ = addAIModelCmd.MarkFlagRequired("type")

	rootCmd.AddCommand(addAIModelCmd)
}
