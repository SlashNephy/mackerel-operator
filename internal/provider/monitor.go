package provider

import (
	"context"
	"fmt"

	mackerel "github.com/mackerelio/mackerel-client-go"

	"github.com/SlashNephy/mackerel-operator/internal/monitor"
)

// MonitorProvider accesses the monitors of one type, whose settings are S.
// Monitors of other types are neither listed nor returned.
type MonitorProvider[S monitor.Settings[S]] interface {
	Get(ctx context.Context, id string) (*monitor.LiveMonitor[S], error)
	List(ctx context.Context) ([]monitor.LiveMonitor[S], error)
	Create(ctx context.Context, settings S, memo string) (*monitor.LiveMonitor[S], error)
	Update(ctx context.Context, id string, settings S, memo string) (*monitor.LiveMonitor[S], error)
	Delete(ctx context.Context, id string) error
}

// typedProvider implements MonitorProvider for the Mackerel monitor type M,
// which is a pointer to a struct of mackerel-client-go.
type typedProvider[M mackerel.Monitor, S monitor.Settings[S]] struct {
	client     *mackerel.Client
	newMonitor func() M
	// decode returns the settings in the same normalized form as the source
	// package, and the memo.
	decode func(m M) (S, string)
	// encode writes the settings and the memo to m, which is the live monitor on
	// update. A field that encode does not touch therefore keeps its value.
	encode func(m M, settings S, memo string) error
}

func (p *typedProvider[M, S]) Get(ctx context.Context, id string) (*monitor.LiveMonitor[S], error) {
	m, err := p.client.GetMonitorContext(ctx, id)
	if err != nil {
		return nil, mapMackerelError(err)
	}

	return p.live(m)
}

func (p *typedProvider[M, S]) List(ctx context.Context) ([]monitor.LiveMonitor[S], error) {
	monitors, err := p.client.FindMonitorsContext(ctx)
	if err != nil {
		return nil, mapMackerelError(err)
	}

	lives := make([]monitor.LiveMonitor[S], 0, len(monitors))
	for _, m := range monitors {
		if typed, ok := m.(M); ok {
			lives = append(lives, p.liveFrom(typed))
		}
	}

	return lives, nil
}

func (p *typedProvider[M, S]) Create(ctx context.Context, settings S, memo string) (*monitor.LiveMonitor[S], error) {
	payload := p.newMonitor()
	if err := p.encode(payload, settings, memo); err != nil {
		return nil, err
	}

	created, err := p.client.CreateMonitorContext(ctx, payload)
	if err != nil {
		return nil, mapMackerelError(err)
	}

	return p.live(created)
}

func (p *typedProvider[M, S]) Update(ctx context.Context, id string, settings S, memo string) (*monitor.LiveMonitor[S], error) {
	current, err := p.client.GetMonitorContext(ctx, id)
	if err != nil {
		return nil, mapMackerelError(err)
	}

	payload, err := p.typed(current)
	if err != nil {
		return nil, err
	}
	if err := p.encode(payload, settings, memo); err != nil {
		return nil, err
	}

	updated, err := p.client.UpdateMonitorContext(ctx, id, payload)
	if err != nil {
		return nil, mapMackerelError(err)
	}

	return p.live(updated)
}

func (p *typedProvider[M, S]) Delete(ctx context.Context, id string) error {
	if _, err := p.client.DeleteMonitorContext(ctx, id); err != nil {
		return mapMackerelError(err)
	}

	return nil
}

func (p *typedProvider[M, S]) typed(m mackerel.Monitor) (M, error) {
	typed, ok := m.(M)
	if !ok {
		return typed, fmt.Errorf("%w: expected %s monitor, got %s", ErrInvalid, p.newMonitor().MonitorType(), m.MonitorType())
	}

	return typed, nil
}

func (p *typedProvider[M, S]) live(m mackerel.Monitor) (*monitor.LiveMonitor[S], error) {
	typed, err := p.typed(m)
	if err != nil {
		return nil, err
	}

	live := p.liveFrom(typed)
	return &live, nil
}

func (p *typedProvider[M, S]) liveFrom(m M) monitor.LiveMonitor[S] {
	settings, memo := p.decode(m)
	return monitor.LiveMonitor[S]{ID: m.MonitorID(), Settings: settings, Memo: memo}
}

// intOrDefault reads a field that Mackerel omits from its response when it was
// never set.
func intOrDefault(v *uint64, defaultValue int) int {
	if v == nil {
		return defaultValue
	}

	return intFromUint64(*v)
}

// uintConverter converts integers for the unsigned fields of mackerel-client-go
// and keeps the first error, so that encode can check once at the end.
type uintConverter struct {
	err error
}

func (c *uintConverter) value(v int) uint64 {
	return c.optional(&v)
}

// optional converts nil to 0, which mackerel-client-go omits from the request.
func (c *uintConverter) optional(v *int) uint64 {
	converted, err := uint64FromIntPtr(v)
	if c.err == nil {
		c.err = err
	}
	return converted
}
