package autostart

import (
	"fmt"
	"os/exec"
	"strings"
)

func taskName(id string) string { return "umbela-server-" + id }

// register creates a scheduled task that runs at logon.
func register(id, exe, userFolder string) error {
	command := fmt.Sprintf(`"%s" startup --boot "%s"`, exe, userFolder)
	out, err := exec.Command("schtasks", "/Create", "/TN", taskName(id), "/TR", command, "/SC", "ONLOGON", "/F").CombinedOutput()
	if err != nil {
		return fmt.Errorf("schtasks: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func registered(id string) bool {
	return exec.Command("schtasks", "/Query", "/TN", taskName(id)).Run() == nil
}

func unregister(id string) error {
	out, err := exec.Command("schtasks", "/Delete", "/TN", taskName(id), "/F").CombinedOutput()
	if err != nil {
		return fmt.Errorf("schtasks: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
