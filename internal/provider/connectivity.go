package provider

import (
	mackerel "github.com/mackerelio/mackerel-client-go"

	"github.com/SlashNephy/mackerel-operator/internal/monitor"
)

// ConnectivityMonitors returns the provider for connectivity monitors.
func (p *MackerelProvider) ConnectivityMonitors() MonitorProvider[monitor.ConnectivitySettings] {
	return &typedProvider[*mackerel.MonitorConnectivity, monitor.ConnectivitySettings]{
		client:     p.client,
		newMonitor: func() *mackerel.MonitorConnectivity { return &mackerel.MonitorConnectivity{Type: "connectivity"} },
		decode: func(m *mackerel.MonitorConnectivity) (monitor.ConnectivitySettings, string) {
			return monitor.ConnectivitySettings{
				CommonSettings:    commonSettings(m.Name, m.IsMute, m.NotificationInterval),
				Scopes:            monitor.NormalizeScopes(m.Scopes),
				ExcludeScopes:     monitor.NormalizeScopes(m.ExcludeScopes),
				AlertStatusOnGone: m.AlertStatusOnGone,
			}, m.Memo
		},
		encode: func(m *mackerel.MonitorConnectivity, s monitor.ConnectivitySettings, memo string) error {
			var c uintConverter
			m.Name = s.Name
			m.Memo = memo
			m.IsMute = s.IsMute
			m.NotificationInterval = c.optional(s.NotificationInterval)
			m.Scopes = s.Scopes
			m.ExcludeScopes = s.ExcludeScopes
			m.AlertStatusOnGone = s.AlertStatusOnGone
			return c.err
		},
	}
}
