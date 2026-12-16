package cmd

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"
	"time"
	"umbela-server/internal/config"
	"umbela-server/internal/crypto"
	"umbela-server/internal/daemon"
	"umbela-server/internal/vault"

	"github.com/spf13/cobra"
)

var changePasswordCmd = &cobra.Command{
	Use:   "change-password",
	Short: "Change your username and password",
	Args:  cobra.ExactArgs(0),
	RunE:  RequireAuth(ChangePassword),
}

var recoverCmd = &cobra.Command{
	Use:   "recover",
	Short: "Set a new username and password with your recovery key",
	Args:  cobra.ExactArgs(0),
	RunE:  Recover,
}

func ChangePassword(cmd *cobra.Command, args []string) error {
	secrets, err := GetContextSecrets(cmd.Context())
	if err != nil {
		return err
	}
	defer crypto.CleanBytes(secrets.KEK)

	if pid, ok := daemon.Running(secrets.VaultPath); ok {
		return fmt.Errorf("server is running (pid %d), stop it first", pid)
	}
	return changeCredentials(cmd.Context(), secrets.VaultPath, secrets.KEK, secrets.Salt)
}

func Recover(cmd *cobra.Command, args []string) error {
	text, err := ReadPasswordClean("Recovery key: ")
	if err != nil {
		return err
	}
	KEK, err := crypto.DecodeBase58(strings.Join(strings.Fields(string(text)), ""))
	crypto.CleanBytes(text)
	if err != nil || len(KEK) != 32 {
		return fmt.Errorf("that is not a recovery key")
	}
	defer crypto.CleanBytes(KEK)

	vaultPath, err := vault.FindUser(KEK)
	if err != nil {
		return err
	}
	salt, err := config.GetSalt()
	if err != nil {
		return err
	}

	// stop asks for the password, which is what was forgotten.
	if pid, ok := daemon.Running(vaultPath); ok {
		fmt.Println("Stopping your server...")
		if err := daemon.Terminate(vaultPath, pid); err != nil {
			return fmt.Errorf("stopping server: %w", err)
		}
		if !daemon.WaitStopped(vaultPath, 20*time.Second) {
			return fmt.Errorf("server did not stop after 20 seconds (pid %d)", pid)
		}
	}
	return changeCredentials(cmd.Context(), vaultPath, KEK, salt)
}

// changeCredentials asks for the new username and password, unless a change was
// cut short and only has to finish, and encrypts the vault with them.
func changeCredentials(ctx context.Context, vaultPath string, oldKEK, salt []byte) error {
	// The lock of the server, so it cannot start in the middle.
	if err := daemon.Acquire(vaultPath); err != nil {
		return err
	}
	defer daemon.Release(vaultPath)

	newKEK, err := vault.PendingKEK(vaultPath, oldKEK)
	if err != nil {
		return err
	}
	if newKEK != nil {
		fmt.Println("Finishing the password change that was left halfway, with the new credentials you chose then")
	} else if newKEK, err = readNewKEK(salt); err != nil {
		return err
	}
	defer crypto.CleanBytes(newKEK)

	fmt.Println("This can take a while. If it is interrupted, run this command again to finish.")
	if err := vault.ChangeKEK(ctx, vaultPath, oldKEK, newKEK); err != nil {
		return err
	}

	if err := showRecoveryKey(newKEK); err != nil {
		return err
	}
	fmt.Println("Password changed. Your phones will ask for the new one.")
	return nil
}

func readNewKEK(salt []byte) ([]byte, error) {
	reader := bufio.NewReader(os.Stdin)
	fmt.Print("New username: ")
	text, _ := reader.ReadString('\n')
	username := strings.TrimSpace(text)
	fmt.Print("\033[1A\033[2K\r")

	password, err := ReadPasswordClean("New password: ")
	if err != nil {
		return nil, err
	}
	defer crypto.CleanBytes(password)
	confirm, err := ReadPasswordClean("Confirm password: ")
	if err != nil {
		return nil, err
	}
	defer crypto.CleanBytes(confirm)
	if string(password) != string(confirm) {
		return nil, fmt.Errorf("Passwords didn't match")
	}

	KEK := crypto.DeriveKEK(username, password, salt)
	if _, err := vault.FindUser(KEK); err == nil {
		crypto.CleanBytes(KEK)
		return nil, vault.ErrUserAlreadyExists
	}
	return KEK, nil
}

// showRecoveryKey shows the KEK in base58 until Enter is pressed. It uses the
// alternate screen, so it does not stay in the scrollback.
func showRecoveryKey(KEK []byte) error {
	fmt.Print(altScreenOn, clearScreen)
	defer fmt.Print(clearScreen, altScreenOff)

	fmt.Println("Apunta esta clave para recuperar tus fotos si olvidas tu contraseña:")
	fmt.Printf("\n    %s\n\n", crypto.EncodeBase58(KEK))
	fmt.Println("Presiona Enter cuando la hayas apuntado.")
	for {
		key, err := waitKey()
		if err != nil {
			return fmt.Errorf("waiting for Enter: %w", err)
		}
		if key == '\r' || key == '\n' {
			return nil
		}
	}
}

func init() {
	rootCmd.AddCommand(changePasswordCmd, recoverCmd)
}
