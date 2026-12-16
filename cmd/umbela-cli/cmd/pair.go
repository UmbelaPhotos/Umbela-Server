package cmd

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base32"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"maps"
	mrand "math/rand/v2"
	"os"
	"slices"
	"strings"

	"umbela-server/internal/config"
	"umbela-server/internal/crypto"
	"umbela-server/internal/tor"

	"github.com/cretz/bine/torutil"
	"github.com/mdp/qrterminal/v3"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

const (
	altScreenOn  = "\033[?1049h"
	altScreenOff = "\033[?1049l"
	clearScreen  = "\033[2J\033[3J\033[H"
	keyCtrlC     = 0x03
	keyIgnore    = 0xFF // secuencia de escape (flechas, Esc, F1...) o varias teclas a la vez
)

var pairCmd = &cobra.Command{
	Use:   "pair",
	Short: "Generate a QR code to pair your mobile app",
	Args:  cobra.ExactArgs(0),
	RunE:  RequireAuth(Pair),
}

func Pair(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()
	userSecrets, err := GetContextSecrets(ctx)
	if err != nil {
		return err
	}
	defer func() {
		crypto.CleanBytes(userSecrets.KEK)
	}()

	serverKeyCfg, err :=config.LoadServerKeyConfig(userSecrets.VaultPath, userSecrets.KEK)
	if err != nil{
		return fmt.Errorf("reading server key configuration: %w", err)
	}

	serverCfg, err :=config.LoadServerConfig(serverKeyCfg.ServerPath, serverKeyCfg.SK, serverKeyCfg.PreSK)
	if err != nil{
		return fmt.Errorf("reading server configuration: %w", err)
	}

	torController, err := tor.NewController(serverCfg)
	if err != nil {
		return fmt.Errorf("new tor controller: %w", err)
	}

	if len(serverCfg.IdentitySecret) != 32 {
		return errors.New("this vault has no server identity: create it again")
	}

	key, err := torController.CreateOrRecoverKey()
	if err != nil {
		return fmt.Errorf("retrieving tor key: %w", err)
	}

	pubKey := key.PublicKey()
	identity := base64.RawURLEncoding.EncodeToString(serverCfg.IdentitySecret)
	saltHex := base64.RawURLEncoding.EncodeToString(userSecrets.Salt)
	onion := torutil.OnionServiceIDFromPublicKey(pubKey) + ".onion"

	// Par x25519 del cliente. Tor lo quiere en base32 mayúsculas, sin padding.
	b32 := base32.StdEncoding.WithPadding(base32.NoPadding)
	clientKey, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return fmt.Errorf("generating client auth key: %w", err)
	}
	privBytes := clientKey.Bytes()
	defer crypto.CleanBytes(privBytes)
	clientPriv := b32.EncodeToString(privBytes)
	clientPub := b32.EncodeToString(clientKey.PublicKey().Bytes())

	pairURI := fmt.Sprintf(
		"umbela://pair?onion=%s&port=%d&salt=%s&id=%s&auth=%s",
		onion, 80, saltHex, identity, clientPriv,
	)

	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return errors.New("pair needs an interactive terminal")
	}

	// Pantalla alterna: el QR (con la clave privada) nunca entra al scrollback.
	fmt.Print(altScreenOn)

	save := false
	for {
		fmt.Print(clearScreen)
		fmt.Println("Scan this code in your Umbela App:")
		fmt.Println("--------------------------------------------------")
		qrterminal.Generate(pairURI, qrterminal.L, os.Stdout)
		fmt.Println("--------------------------------------------------")
		fmt.Printf("URI raw: %s\n\n", pairURI)
		fmt.Println("Press ENTER once the app has scanned it to authorize this device.")
		fmt.Println("Press q or Ctrl+C to cancel; nothing will be saved.")

		k, err := waitKey()
		if err != nil || k == keyCtrlC || k == 'q' || k == 'Q' {
			break // cancelado: no se guarda
		}
		if k != '\r' && k != '\n' {
			continue // solo Enter guarda
		}
		save = true
		break
	}

	// Borrar QR y URI de la pantalla y del scrollback.
	fmt.Print(clearScreen, altScreenOff)

	if !save {
		fmt.Println("Pairing cancelled. The device was NOT authorized.")
		return nil
	}

	name, err := readLine("Name for this phone (Enter for a random one): ")
	if err != nil {
		fmt.Println("\nPairing cancelled. The device was NOT authorized.")
		return nil
	}
	if name = strings.TrimSpace(name); name == "" {
		name = randomName(serverCfg.ClientNames)
	}

	if serverCfg.ClientNames == nil {
		serverCfg.ClientNames = map[string]string{}
	}
	serverCfg.ClientNames[clientPub] = name
	serverCfg.AuthorizedClients = append(serverCfg.AuthorizedClients, clientPub)
	if err := serverCfg.Save(serverKeyCfg.SK); err != nil {
		return fmt.Errorf("saving authorized client: %w", err)
	}
	fmt.Printf("%s authorized. Restart the server for the change to take effect.\n", name)
	return nil
}

var phoneNames = []string{
	"ajolote", "armadillo", "colibri", "coyote", "iguana", "jaguar", "lince", "manati",
	"mapache", "ocelote", "quetzal", "tapir", "tlacuache", "tucan", "venado", "zorro",
}

// randomName picks a name that no other phone has.
func randomName(taken map[string]string) string {
	used := slices.Collect(maps.Values(taken))
	for n := 1; ; n++ {
		for _, i := range mrand.Perm(len(phoneNames)) {
			name := phoneNames[i]
			if n > 1 {
				name = fmt.Sprintf("%s %d", name, n)
			}
			if !slices.Contains(used, name) {
				return name
			}
		}
	}
}

// readLine reads a line from the terminal. Ctrl+C returns io.EOF.
func readLine(prompt string) (string, error) {
	fd := int(os.Stdin.Fd())
	old, err := term.MakeRaw(fd)
	if err != nil {
		return "", err
	}
	defer term.Restore(fd, old)

	rw := struct {
		io.Reader
		io.Writer
	}{os.Stdin, os.Stdout}
	return term.NewTerminal(rw, prompt).ReadLine()
}

func waitKey() (byte, error) {
	fd := int(os.Stdin.Fd())
	old, err := term.MakeRaw(fd)
	if err != nil {
		return 0, err
	}
	defer term.Restore(fd, old)

	buf := make([]byte, 32)
	n, err := os.Stdin.Read(buf)
	if err != nil {
		return 0, err
	}
	if buf[0] == 0x1b || n > 1 {
		return keyIgnore, nil
	}
	return buf[0], nil
}

func init() {
	rootCmd.AddCommand(pairCmd)
}