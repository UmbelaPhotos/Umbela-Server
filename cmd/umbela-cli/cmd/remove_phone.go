package cmd

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"umbela-server/internal/config"
	"umbela-server/internal/crypto"
	"umbela-server/internal/daemon"

	"github.com/spf13/cobra"
)

var removePhoneCmd = &cobra.Command{
	Use:   "remove-phone",
	Short: "Remove a paired phone, so it cannot reach your server anymore",
	Args:  cobra.ExactArgs(0),
	RunE:  RequireAuth(RemovePhone),
}

func RemovePhone(cmd *cobra.Command, args []string) error {
	secrets, err := GetContextSecrets(cmd.Context())
	if err != nil {
		return err
	}
	defer crypto.CleanBytes(secrets.KEK)

	serverKeyCfg, err := config.LoadServerKeyConfig(secrets.VaultPath, secrets.KEK)
	if err != nil {
		return fmt.Errorf("reading server key configuration: %w", err)
	}
	defer crypto.CleanBytes(serverKeyCfg.SK, serverKeyCfg.PreSK)
	crypto.CleanBytes(secrets.KEK)

	serverCfg, err := config.LoadServerConfig(serverKeyCfg.ServerPath, serverKeyCfg.SK, serverKeyCfg.PreSK)
	if err != nil {
		return fmt.Errorf("reading server configuration: %w", err)
	}

	phones := serverCfg.AuthorizedClients
	if len(phones) == 0 {
		fmt.Println("You have no paired phones")
		return nil
	}
	for i, key := range phones {
		fmt.Printf("%d. %s\n", i+1, serverCfg.ClientNames[key])
	}

	text, err := readLine("\nWhich one do you want to remove? ")
	if err != nil {
		fmt.Println("\nCancelled. Nothing was removed.")
		return nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || n < 1 || n > len(phones) {
		return fmt.Errorf("type a number between 1 and %d", len(phones))
	}
	key := phones[n-1]
	name := serverCfg.ClientNames[key]

	fmt.Printf("Remove %s? Press ENTER to confirm or Ctrl+C to cancel.\n", name)
	for {
		k, err := waitKey()
		if err != nil || k == keyCtrlC {
			fmt.Println("Cancelled. Nothing was removed.")
			return nil
		}
		if k == '\r' || k == '\n' {
			break
		}
	}

	serverCfg.AuthorizedClients = slices.Delete(phones, n-1, n)
	delete(serverCfg.ClientNames, key)
	if err := serverCfg.Save(serverKeyCfg.SK); err != nil {
		return fmt.Errorf("saving server configuration: %w", err)
	}
	fmt.Printf("%s removed\n", name)

	// Tor reads the phones when the server starts.
	pid, ok := daemon.Running(secrets.VaultPath)
	if !ok {
		return nil
	}
	fmt.Println("Restarting your server...")
	if err := daemon.Terminate(secrets.VaultPath, pid); err != nil {
		return fmt.Errorf("the phone can connect until the server restarts, and it could not be stopped: %w", err)
	}
	if !daemon.WaitStopped(secrets.VaultPath, 20*time.Second) {
		return fmt.Errorf("the phone can connect until the server restarts, and it did not stop after 20 seconds (pid %d)", pid)
	}
	if len(serverCfg.AuthorizedClients) == 0 {
		fmt.Println("That was your last phone, so the server is stopped. Pair another one and run umbela-cli start.")
		return nil
	}

	// Not through start: it makes a new SK, and startup has this one in the keyring.
	boot := encodeBoot(serverKeyCfg.SK, serverKeyCfg.PreSK, serverCfg.Path)
	defer crypto.CleanBytes(boot)
	return launchServer(cmd.Context(), secrets.VaultPath, boot)
}

func init() {
	rootCmd.AddCommand(removePhoneCmd)
}
