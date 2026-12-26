package platform

import (
	"context"
	"fmt"
	"os/exec"
	"time"
)

// trash delegates to the desktop's GIO trash implementation. It never falls
// back to unlinking the item when the native trash is unavailable.
func trash(path string) error {
	gio, err := exec.LookPath("gio")
	if err != nil {
		return ErrTrashUnsupported
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, gio, "trash", "--", path).Run(); err != nil {
		return fmt.Errorf("move to trash: %w", err)
	}
	return nil
}
