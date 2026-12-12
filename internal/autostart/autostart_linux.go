package autostart

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func unitName(id string) string { return "umbela-server-" + id + ".service" }

func unitPath(id string) (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "systemd", "user", unitName(id)), nil
}

// quote makes s one argument of ExecStart.
func quote(s string) string {
	s = strings.NewReplacer(`\`, `\\`, `"`, `\"`, `%`, `%%`).Replace(s)
	return `"` + s + `"`
}

func systemctl(args ...string) error {
	out, err := exec.Command("systemctl", append([]string{"--user"}, args...)...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemctl %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

// register creates a systemd user unit. KillMode=process keeps the background
// server alive after the unit, which only launches it, is done.
func register(id, exe, userFolder string) error {
	path, err := unitPath(id)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}

	unit := fmt.Sprintf(`[Unit]
Description=Umbela server

[Service]
Type=oneshot
RemainAfterExit=yes
KillMode=process
ExecStart=%s startup --boot %s

[Install]
WantedBy=default.target
`, quote(exe), quote(userFolder))
	if err := os.WriteFile(path, []byte(unit), 0600); err != nil {
		return err
	}

	if err := systemctl("daemon-reload"); err != nil {
		return err
	}
	return systemctl("enable", unitName(id))
}

func registered(id string) bool {
	path, err := unitPath(id)
	if err != nil {
		return false
	}
	_, err = os.Stat(path)
	return err == nil
}

func unregister(id string) error {
	path, err := unitPath(id)
	if err != nil {
		return err
	}
	disableErr := systemctl("disable", unitName(id))
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	systemctl("daemon-reload")
	return disableErr
}
