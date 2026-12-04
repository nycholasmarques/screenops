package display

import (
	"context"
	"errors"
)

// ErrTopologyChanged: the physical topology changed between planning and
// applying; nothing was applied.
var ErrTopologyChanged = errors.New("display topology changed while preparing the change")

// NativeConfig is an opaque, platform-specific copy of the complete display
// configuration, used to roll back. It is persisted in the recovery file.
type NativeConfig struct {
	Platform string `json:"platform"`
	Data     []byte `json:"data"`
}

// Changer is implemented by providers that can change the display
// configuration. Only the recovery pipeline (internal/recovery) may
// call it; it never confirms or persists on its own.
type Changer interface {
	// Capture returns the current configuration for rollback.
	Capture(ctx context.Context) (NativeConfig, error)
	// Validate asks the OS whether the plan could be applied, without applying.
	Validate(ctx context.Context, p Plan) error
	// Apply applies the plan temporarily (not saved for the next boot).
	Apply(ctx context.Context, p Plan) error
	// Restore applies a captured configuration temporarily.
	Restore(ctx context.Context, c NativeConfig) error
	// Persist saves the configuration currently in effect so it survives a reboot.
	Persist(ctx context.Context) error
}
