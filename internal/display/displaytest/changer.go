package displaytest

import (
	"context"
	"encoding/json"
	"sync"

	"github.com/nycholasmarques/screenops/internal/display"
)

// Changer is an in-memory display.Changer over a Provider: Apply rewrites the
// provider's snapshot as the plan requests, Restore puts a captured one back.
// Error fields inject failures. Test-only.
type Changer struct {
	P *Provider

	ValidateErr, ApplyErr, RestoreErr, PersistErr error
	// ApplyIgnored makes Apply succeed without changing anything, simulating a
	// driver that reports a different state than requested.
	ApplyIgnored bool

	mu                                                sync.Mutex
	Validated, Applied, Restored, Persisted, Captured int
}

var _ display.Changer = (*Changer)(nil)

func (c *Changer) Capture(context.Context) (display.NativeConfig, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Captured++
	data, err := json.Marshal(c.P.Snap.Monitors)
	return display.NativeConfig{Platform: "fake", Data: data}, err
}

func (c *Changer) Validate(context.Context, display.Plan) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Validated++
	return c.ValidateErr
}

func (c *Changer) Apply(_ context.Context, p display.Plan) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Applied++
	if c.ApplyErr != nil || c.ApplyIgnored {
		return c.ApplyErr
	}
	ms := append([]display.Monitor(nil), c.P.Snap.Monitors...)
	ids := append([]display.Monitor(nil), ms...)
	display.AssignIDs(ids)
	byID := map[string]display.TargetState{}
	for _, t := range p.Targets {
		byID[t.ID] = t
	}
	for i := range ms {
		t, ok := byID[ids[i].ID]
		if !ok {
			continue
		}
		m := &ms[i]
		if !t.Enabled {
			m.State, m.Primary = display.StateDetectedDisabled, false
			m.Bounds, m.Resolution, m.Orientation, m.Refresh = nil, nil, nil, nil
			continue
		}
		b, res, o := t.Bounds(), t.Resolution, t.Orientation
		m.State, m.Primary = display.StateActive, t.Primary
		m.Bounds, m.Resolution, m.Orientation = &b, &res, &o
		if t.Refresh != nil {
			r := *t.Refresh
			m.Refresh, m.RefreshHz = &r, r.Hz()
		}
	}
	c.P.Snap.Monitors = ms
	return nil
}

func (c *Changer) Restore(_ context.Context, n display.NativeConfig) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Restored++
	if c.RestoreErr != nil {
		return c.RestoreErr
	}
	var ms []display.Monitor
	if err := json.Unmarshal(n.Data, &ms); err != nil {
		return err
	}
	c.P.Snap.Monitors = ms
	return nil
}

func (c *Changer) Persist(context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Persisted++
	return c.PersistErr
}
