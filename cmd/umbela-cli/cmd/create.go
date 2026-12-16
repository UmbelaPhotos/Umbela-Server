package cmd

import (
	"bufio"
	"crypto/ed25519"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"umbela-server/internal/config"
	"umbela-server/internal/crypto"
	"umbela-server/internal/tor"
	"umbela-server/internal/vault"
	"uuid"

	"github.com/spf13/cobra"
)

var createCmd = &cobra.Command{
	Use:   "create",
	Short: "Create your own profile to start Umbela",
	Args:  cobra.ExactArgs(0),
	RunE:  CreateProfile,
}

func CreateProfile(cmd *cobra.Command, args []string) error {
	// Authentication
	reader := bufio.NewReader(os.Stdin)

	fmt.Print("Insert username: ")
	text, _ := reader.ReadString('\n')
	username := strings.TrimSpace(text)
	fmt.Print("\033[1A\033[2K\r")

	passwordBytes, err := ReadPasswordClean("Create a password:")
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

	KEK := crypto.DeriveKEK(username, passwordBytes, salt)
	defer crypto.CleanBytes(passwordBytes, confirmPasswordBytes, KEK, salt)

	// Check if there is already a user with that username and password combination
	_, err = vault.FindUser(KEK)
	if err == nil {
		return vault.ErrUserAlreadyExists
	}

	baseDir, err := config.UmbelaDir()
	if err != nil {
		return err
	}

	userPath := filepath.Join(baseDir, uuid.NewV4().String())

	serverKeyCfg, err := config.DefaultServerKeyConfig(userPath)
	if err!=nil{
		return err
	}

	serverCfg, err := config.DefaultServerConfig(userPath)
	if err!=nil{
		return err
	}
	serverCfg.Path = serverKeyCfg.ServerPath
	serverCfg.LoginKey = crypto.LoginKey(KEK).Public().(ed25519.PublicKey)

	torController, err := tor.NewController(serverCfg)
	if err != nil {
		return err
	}
	_, err = torController.CreateOrRecoverKey()
	if err != nil {
		return err
	}

	// The database, empty until the first photo.
	userVault := vault.NewVault(serverCfg.DBPath, serverCfg.FilesDir)
	if err := userVault.SetUp(); err != nil {
		return err
	}
	if err := userVault.ShutDown(); err != nil {
		return err
	}

	err = serverKeyCfg.Save(KEK)
	if err != nil{
		return err
	}

	err = serverCfg.Save(serverKeyCfg.SK)
	if err!=nil{
		return err
	}

	if err := showRecoveryKey(KEK); err != nil {
		return err
	}

	fmt.Println("User saved correctly")
	return nil
}

func init() {
	rootCmd.AddCommand(createCmd)
}
