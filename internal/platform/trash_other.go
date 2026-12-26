//go:build !darwin && !windows && !linux

package platform

func trash(path string) error { return ErrTrashUnsupported }
