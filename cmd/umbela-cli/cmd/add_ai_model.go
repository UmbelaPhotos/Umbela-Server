package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"umbela-server/internal/ai"
	"umbela-server/internal/config"
	"umbela-server/internal/crypto"
	"umbela-server/internal/models"
	"umbela-server/internal/vault"

	"github.com/spf13/cobra"
)

var (
	modelType      string
	modelName      string
	modelDefault   bool
	modelThreshold float64
	setDefaults    bool
)

var addAIModelCmd = &cobra.Command{
	Use:   "add-ai-model <model.onnx>",
	Short: "Add an ONNX model to your library",
	Args: func(cmd *cobra.Command, args []string) error {
		if setDefaults {
			return cobra.NoArgs(cmd, args)
		}
		return cobra.ExactArgs(1)(cmd, args)
	},
	RunE: RequireAuth(AddAIModel),
}

func AddAIModel(cmd *cobra.Command, args []string) error {
	if cmd.Flags().Changed("threshold") && (modelThreshold <= 0 || modelThreshold > 1) {
		return fmt.Errorf("the threshold must be greater than 0 and at most 1")
	}

	ctx := cmd.Context()
	userSecrets, err := GetContextSecrets(ctx)
	if err != nil {
		return err
	}
	defer crypto.CleanBytes(userSecrets.KEK)

	vaultCfg, err := config.LoadVaultConfig(userSecrets.VaultPath, userSecrets.KEK)
	if err != nil {
		return err
	}
	userVault := vault.NewVault(userSecrets.VaultPath, vaultCfg)

	if setDefaults {
		reset, err := userVault.ResetFaceModels(ctx, confirmDeletePeople)
		switch {
		case errors.Is(err, ai.ErrCancelled):
			fmt.Println("Nothing changed")
		case err != nil:
			return err
		case reset:
			fmt.Println("Using the bundled face models")
		default:
			fmt.Println("The bundled face models were already in use")
		}
		return nil
	}

	path, err := filepath.Abs(args[0])
	if err != nil {
		return fmt.Errorf("converting to absolute path: %w", err)
	}
	name := modelName
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}

	model := &models.AIModel{
		Name:      name,
		Path:      path,
		Type:      models.ModelType(modelType),
		IsDefault: modelDefault,
		Threshold: modelThreshold,
	}
	err = userVault.AddModel(ctx, model, confirmDeletePeople)
	if errors.Is(err, ai.ErrCancelled) {
		fmt.Println("Nothing changed")
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Printf("Model %q added\nSHA-256: %s\n", model.Name, model.Hash)
	return nil
}

// confirmDeletePeople asks before replacing a face model.
func confirmDeletePeople(people int) bool {
	fmt.Printf("This deletes %d people and their names, and the photos are scanned again.\nContinue? [y/N]: ", people)
	answer, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	return strings.EqualFold(strings.TrimSpace(answer), "y")
}

func init() {
	flags := addAIModelCmd.Flags()
	flags.StringVar(&modelType, "type", "", "face_detection, face_embedding, search, detection or classification")
	flags.StringVar(&modelName, "name", "", "Name of the model (default: the file name)")
	flags.BoolVar(&modelDefault, "default", false, "Use it instead of the bundled search model")
	flags.Float64VarP(&modelThreshold, "threshold", "t", 0, "Replace the threshold of the model, greater than 0 and at most 1")
	flags.BoolVar(&setDefaults, "set-defaults", false, "Go back to the bundled face models")
	addAIModelCmd.MarkFlagsOneRequired("type", "set-defaults")
	for _, flag := range []string{"type", "name", "default", "threshold"} {
		addAIModelCmd.MarkFlagsMutuallyExclusive("set-defaults", flag)
	}

	rootCmd.AddCommand(addAIModelCmd)
}
