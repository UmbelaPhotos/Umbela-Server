package cmd

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"umbela-server/internal/config"
	"umbela-server/internal/crypto"
	"umbela-server/internal/vault"

	"github.com/spf13/cobra"
	"golang.org/x/term"
)

type contextKey string

const (
	CtxKeyKEK       contextKey = "KEK"
	CtxKeyVaultPath contextKey = "vaultPath"
	CtxKeySalt      contextKey = "salt"
)

type CommandRun func(cmd *cobra.Command, args []string) error

type Middleware func(CommandRun) CommandRun

func Chain(finalFunc CommandRun, middlewares ...Middleware) CommandRun {
	for _, middleware := range slices.Backward(middlewares) {
		// First one in the list is the first one to check
		finalFunc = middleware(finalFunc)
	}
	return finalFunc
}

func RequireAuth(next CommandRun) CommandRun {
    return func(cmd *cobra.Command, args []string) error {
        reader := bufio.NewReader(os.Stdin)

        fmt.Print("Username: ")
        text, _ := reader.ReadString('\n')
        username := strings.TrimSpace(text)
		fmt.Print("\033[1A\033[2K\r")

        passwordBytes, err := ReadPasswordClean("Enter your password: ")
        if err != nil {
            return err
        }
        defer func() {
            crypto.CleanBytes(passwordBytes)
        }()

		salt, err := config.GetSalt()


		KEK := crypto.DeriveKEK(username, passwordBytes, salt)

        userFolder, err := vault.FindUser(KEK)
        if err!=nil{
			return err
		}

        fmt.Println("Logged in")

		if cmd.Name() != "change-password" {
			pending, err := vault.PendingKEK(userFolder, KEK)
			if err != nil {
				return err
			}
			if pending != nil {
				crypto.CleanBytes(pending)
				return fmt.Errorf("a password change was left halfway, run umbela-cli change-password to finish it")
			}
		}

        ctx := cmd.Context()
        ctx = context.WithValue(ctx, CtxKeyKEK, KEK)
        ctx = context.WithValue(ctx, CtxKeyVaultPath, userFolder)
        ctx = context.WithValue(ctx, CtxKeySalt, salt)

        cmd.SetContext(ctx)

        return next(cmd, args)
    }
}

func ReadPasswordClean(textPrompt string) ([]byte, error) {
	fd := int(os.Stdin.Fd())

	if !term.IsTerminal(fd) {
		return nil, fmt.Errorf("input is not a terminal TTY")
	}

	fmt.Print(textPrompt)

	passwordBytes, err := term.ReadPassword(fd)
	if err != nil {
		return nil, fmt.Errorf("reading password: %w", err)
	}
	fmt.Print("\033[2K\r")

	return passwordBytes, nil
}

func RequireServerNotRunning(next CommandRun) CommandRun {
	return func(cmd *cobra.Command, args []string) error {
		isRunning := false // TODO: checar si el puerto gRPC ya está en uso

		if isRunning {
			return fmt.Errorf("el servidor ya está corriendo")
		}

		return next(cmd, args)
	}
}

type ContextSecrets struct {
	KEK       []byte
	VaultPath string
	Salt      []byte
}

func GetContextSecrets(ctx context.Context) (ContextSecrets, error) {
	KEK, ok := ctx.Value(CtxKeyKEK).([]byte)
	if !ok || len(KEK) == 0 {
		return ContextSecrets{}, fmt.Errorf("master key no encontrada en el contexto")
	}

	vaultPath, ok := ctx.Value(CtxKeyVaultPath).(string)
	if !ok || vaultPath == "" {
		return ContextSecrets{}, fmt.Errorf("vault path no encontrado en el contexto")
	}

	salt, ok := ctx.Value(CtxKeySalt).([]byte)
	if !ok || len(salt) == 0 {
		return ContextSecrets{}, fmt.Errorf("salt no encontrado en el contexto")
	}

	return ContextSecrets{
		KEK:       KEK,
		VaultPath: vaultPath,
		Salt:      salt,
	}, nil
}
