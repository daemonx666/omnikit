//go:build !darwin && !windows

package aisystools

import "errors"

func newSystem() system {
	return system{goos: "other", ax: noAX{}, pb: noPB{}, kb: noKB{}}
}

type noAX struct{}

func (noAX) Trusted() bool                 { return true }
func (noAX) SelectedText() (string, error) { return "", errNoAccessibility }

type noPB struct{}

func (noPB) ChangeCount() int { return 0 }
func (noPB) Text() string     { return "" }
func (noPB) Snapshot() any    { return nil }
func (noPB) Restore(any)      {}
func (noPB) Release(any)      {}

type noKB struct{}

func (noKB) ModifiersHeld() bool { return false }
func (noKB) Copy() error         { return errors.New("selection translate is not supported on this system") }
