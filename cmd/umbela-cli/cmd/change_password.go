package cmd

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"umbela-server/internal/config"
	"umbela-server/internal/crypto"
	"umbela-server/internal/daemon"
	"umbela-server/internal/vault"

	"github.com/spf13/cobra"
)

var changeCredentialsCmd = &cobra.Command{
	Use: 	"change-credentials",
	Short: 	"Command to change the credentials of an already existing profile",
	Args:	cobra.ExactArgs(0),
	RunE:	RequireAuth(ChangeCredentials),
}

func ChangeCredentials(cmd *cobra.Command, args []string) error{
	ctx := cmd.Context()
	userSecrets, err := GetContextSecrets(ctx)
	if err != nil{
		return err
	}
	defer func() {
		crypto.CleanBytes(userSecrets.KEK)
	}()

	if pid, ok := daemon.Running(userSecrets.VaultPath); ok {
		return fmt.Errorf("Stop server first (pid %d)", pid)
	}

	vaultCfg, err :=config.LoadVaultConfig(userSecrets.VaultPath, userSecrets.KEK)
	if err != nil{
		return fmt.Errorf("reading vault configuration: %w", err)
	}
	
	serverKeyCfg, err := config.LoadServerKeyConfig(userSecrets.VaultPath, userSecrets.KEK)
	if err != nil{
		return fmt.Errorf("reading server key configuration: %w", err)
	}

	// Get new KEK
	reader := bufio.NewReader(os.Stdin)

	fmt.Print("Insert new username: ")
	text, _ := reader.ReadString('\n')
	username := strings.TrimSpace(text)
	fmt.Print("\033[1A\033[2K\r")

	passwordBytes, err := ReadPasswordClean("Insert new password:")
	if err != nil {
		return fmt.Errorf("Couldn't read password")
	}

	confirmPasswordBytes, err := ReadPasswordClean("Confirm password: ")
	if err != nil {
		return fmt.Errorf("Couldn't read the confirmation")
	}

	if string(passwordBytes) != string(confirmPasswordBytes) {
		return fmt.Errorf("Passwords didn't match")
	}

	salt, err := config.GetSalt()
	if err != nil {
		return err
	}

	NewKEK := crypto.DeriveKEK(username, passwordBytes, salt)
	defer crypto.CleanBytes(passwordBytes, confirmPasswordBytes, NewKEK, salt)

	// Check if there is already a user with that username and password combination
	_, err = vault.FindUserFolder(NewKEK)
	if err == nil {
		return vault.ErrUserAlreadyExists
	}

	err = vaultCfg.Save(NewKEK)
	if err != nil{
		return err
	}

	err = serverKeyCfg.Save(NewKEK)
	if err!=nil{
		return err
	}

	fmt.Println("Credentials changed.")
	return nil
}

func init(){
	rootCmd.AddCommand(changeCredentialsCmd)
}