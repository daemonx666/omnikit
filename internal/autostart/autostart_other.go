//go:build !darwin && !windows && !linux

package autostart

func enabled() (bool, error) { return false, nil }
func enable(string) error    { return ErrUnsupported }
func disable() error         { return nil }
