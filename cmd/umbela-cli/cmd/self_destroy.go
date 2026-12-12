package cmd

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"umbela-server/internal/autostart"
	"umbela-server/internal/config"
	"umbela-server/internal/crypto"
	"umbela-server/internal/daemon"

	"github.com/spf13/cobra"
)

var selfDestroyCmd = &cobra.Command{
	Use:   "self-destroy",
	Short: "Destroy the keys of your vault, the photos cannot be recovered",
	Args:  cobra.ExactArgs(0),
	RunE:  RequireAuth(SelfDestroy),
}

func SelfDestroy(cmd *cobra.Command, args []string) error {
	userSecrets, err := GetContextSecrets(cmd.Context())
	if err != nil {
		return err
	}
	crypto.CleanBytes(userSecrets.KEK)

	if pid, ok := daemon.Running(userSecrets.VaultPath); ok {
		return fmt.Errorf("server is running (pid %d), stop it first", pid)
	}

	fmt.Print("This cannot be undone, your photos will be lost. Type 'destroy' to continue: ")
	answer, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	if strings.TrimSpace(answer) != "destroy" {
		return fmt.Errorf("cancelled, nothing was destroyed")
	}

	if err := autostart.Disable(userSecrets.VaultPath); err != nil {
		fmt.Fprintf(os.Stderr, "warning: could not remove startup: %v\n", err)
	}
	if err := config.DestroyKeys(userSecrets.VaultPath); err != nil {
		return err
	}

	fmt.Println("Keys destroyed.")
	return nil
}

func init() {
	rootCmd.AddCommand(selfDestroyCmd)
}
