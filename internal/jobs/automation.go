package jobs

import (
	"context"
	"fmt"
)

// AutomationRun exposes only the explicit offline tools permitted to workflows.
func (r *Registry) AutomationRun(ctx context.Context, id string, task *Task) (Result, error) {
	switch id {
	case "image.resize", "image.convert", "image.compress", "image.strip-exif", "image.watermark-text", "image.compress-target", "image.app-icon", "pdf.compress", "office.md-to-word", "data.convert":
	default:
		return Result{}, fmt.Errorf("tool not allowed: %s", id)
	}
	tool, ok := r.get(id)
	if !ok {
		return Result{}, fmt.Errorf("%w: %s", ErrUnknownTool, id)
	}
	return safeRun(ctx, tool.Run, task)
}
