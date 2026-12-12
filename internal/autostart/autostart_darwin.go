package autostart

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func label(id string) string { return "com.umbela.server." + id }

func plistPath(id string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", label(id)+".plist"), nil
}

func escape(s string) string {
	var b bytes.Buffer
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

// register creates a launch agent that runs at login. AbandonProcessGroup keeps
// the background server alive after the agent, which only launches it, exits.
func register(id, exe, userFolder string) error {
	path, err := plistPath(id)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}

	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key><string>%s</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
		<string>startup</string>
		<string>--boot</string>
		<string>%s</string>
	</array>
	<key>RunAtLoad</key><true/>
	<key>AbandonProcessGroup</key><true/>
</dict>
</plist>
`, escape(label(id)), escape(exe), escape(userFolder))
	return os.WriteFile(path, []byte(plist), 0600)
}

func registered(id string) bool {
	path, err := plistPath(id)
	if err != nil {
		return false
	}
	_, err = os.Stat(path)
	return err == nil
}

func unregister(id string) error {
	path, err := plistPath(id)
	if err != nil {
		return err
	}
	exec.Command("launchctl", "bootout", fmt.Sprintf("gui/%d/%s", os.Getuid(), label(id))).Run() // fails if it is not loaded
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
