//go:build linux

package vulkan

import (
	"log/slog"
	"time"
)

// startupTrace records discovery stages when engine startup logging is enabled.
type startupTrace struct {
	log *slog.Logger
}

func (t startupTrace) start() time.Time {
	if t.log == nil {
		return time.Time{}
	}
	return time.Now()
}

func (t startupTrace) finish(stage string, start time.Time) {
	if !start.IsZero() {
		t.log.Info("startup", "stage", stage, "renderer", "vulkan", "took", time.Since(start))
	}
}
