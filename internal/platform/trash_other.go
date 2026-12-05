//go:build !darwin && !windows

package platform

func trash(path string) error { return ErrTrashUnsupported }
