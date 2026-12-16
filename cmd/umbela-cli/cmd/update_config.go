package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"umbela-server/internal/config"
	"umbela-server/internal/crypto"
	"umbela-server/internal/daemon"

	"github.com/spf13/cobra"
)

var updateConfigCmd = &cobra.Command{
	Use:   "update-config [key value]",
	Short: "Show or change the settings of your server",
	Long: `Without arguments it shows the current values. The keys are:
  one-hop    true or false: faster connection, but the server's IP is not hidden
  files-dir  folder for new encrypted photos; the ones you have stay where they are
  api-port   local port of the server; if it is taken, the next free one is used`,
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 0 && len(args) != 2 {
			return fmt.Errorf("expected a key and a value, or nothing")
		}
		return nil
	},
	RunE: RequireAuth(UpdateConfig),
}

func UpdateConfig(cmd *cobra.Command, args []string) error {
	userSecrets, err := GetContextSecrets(cmd.Context())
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

	if len(args) == 0 {
		fmt.Printf("one-hop    %t\nfiles-dir  %s\napi-port   %d\n", serverCfg.OneHopTor, serverCfg.FilesDir, serverCfg.APIPort)
		for _, dir := range serverCfg.OldFilesDirs {
			fmt.Printf("older photos are also read from %s\n", dir)
		}
		return nil
	}

	if pid, ok := daemon.Running(userSecrets.VaultPath); ok {
		return fmt.Errorf("server is running (pid %d), stop it first", pid)
	}

	key, value := args[0], args[1]
	switch key {
	case "one-hop":
		if serverCfg.OneHopTor, err = strconv.ParseBool(value); err != nil {
			return fmt.Errorf("one-hop has to be true or false")
		}
	case "api-port":
		if serverCfg.APIPort, err = strconv.Atoi(value); err != nil || serverCfg.APIPort < 1 || serverCfg.APIPort > 65535 {
			return fmt.Errorf("api-port has to be a number between 1 and 65535")
		}
	case "files-dir":
		if value == "" {
			return fmt.Errorf("files-dir cannot be empty")
		}
		dir, err := filepath.Abs(value)
		if err != nil {
			return fmt.Errorf("converting to absolute path: %w", err)
		}
		if err := os.MkdirAll(dir, 0700); err != nil {
			return fmt.Errorf("creating files dir: %w", err)
		}
		old := append(serverCfg.OldFilesDirs, serverCfg.FilesDir)
		serverCfg.OldFilesDirs = slices.DeleteFunc(old, func(d string) bool { return d == dir })
		serverCfg.FilesDir = dir
	default:
		return fmt.Errorf("unknown key %q: use one-hop, files-dir or api-port", key)
	}

	if err := serverCfg.Save(serverKeyCfg.SK); err != nil {
		return fmt.Errorf("saving server configuration: %w", err)
	}
	fmt.Println("Saved")
	return nil
}

func init() {
	rootCmd.AddCommand(updateConfigCmd)
}
