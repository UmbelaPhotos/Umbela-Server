//go:build !linux && !darwin && !windows

package autostart

import "errors"

var errUnsupported = errors.New("startup is not supported on this system")

func register(id, exe, userFolder string) error { return errUnsupported }

func registered(id string) bool { return false }

func unregister(id string) error { return errUnsupported }
