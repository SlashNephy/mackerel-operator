package provider

import (
	mackerel "github.com/mackerelio/mackerel-client-go"

	"github.com/SlashNephy/mackerel-operator/internal/monitor"
)

// HostMetricMonitors returns the provider for host metric monitors.
func (p *MackerelProvider) HostMetricMonitors() MonitorProvider[monitor.HostMetricSettings] {
	return &typedProvider[*mackerel.MonitorHostMetric, monitor.HostMetricSettings]{
		client:     p.client,
		newMonitor: func() *mackerel.MonitorHostMetric { return &mackerel.MonitorHostMetric{Type: "host"} },
		decode: func(m *mackerel.MonitorHostMetric) (monitor.HostMetricSettings, string) {
			return monitor.HostMetricSettings{
				CommonSettings:   commonSettings(m.Name, m.IsMute, m.NotificationInterval),
				Operator:         m.Operator,
				Warning:          m.Warning,
				Critical:         m.Critical,
				Scopes:           monitor.NormalizeScopes(m.Scopes),
				ExcludeScopes:    monitor.NormalizeScopes(m.ExcludeScopes),
				Metric:           m.Metric,
				Duration:         intFromUint64(m.Duration),
				MaxCheckAttempts: intFromUint64(m.MaxCheckAttempts),
			}, m.Memo
		},
		encode: func(m *mackerel.MonitorHostMetric, s monitor.HostMetricSettings, memo string) error {
			var c uintConverter
			m.Name = s.Name
			m.Memo = memo
			m.IsMute = s.IsMute
			m.NotificationInterval = c.optional(s.NotificationInterval)
			m.Operator = s.Operator
			m.Warning = s.Warning
			m.Critical = s.Critical
			m.Scopes = s.Scopes
			m.ExcludeScopes = s.ExcludeScopes
			m.Metric = s.Metric
			m.Duration = c.value(s.Duration)
			m.MaxCheckAttempts = c.value(s.MaxCheckAttempts)
			return c.err
		},
	}
}
