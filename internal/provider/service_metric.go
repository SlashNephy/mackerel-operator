package provider

import (
	mackerel "github.com/mackerelio/mackerel-client-go"

	"github.com/SlashNephy/mackerel-operator/internal/monitor"
)

// ServiceMetricMonitors returns the provider for service metric monitors.
func (p *MackerelProvider) ServiceMetricMonitors() MonitorProvider[monitor.ServiceMetricSettings] {
	return &typedProvider[*mackerel.MonitorServiceMetric, monitor.ServiceMetricSettings]{
		client:     p.client,
		newMonitor: func() *mackerel.MonitorServiceMetric { return &mackerel.MonitorServiceMetric{Type: "service"} },
		decode: func(m *mackerel.MonitorServiceMetric) (monitor.ServiceMetricSettings, string) {
			return monitor.ServiceMetricSettings{
				CommonSettings:          commonSettings(m.Name, m.IsMute, m.NotificationInterval),
				Operator:                m.Operator,
				Warning:                 m.Warning,
				Critical:                m.Critical,
				Service:                 m.Service,
				Metric:                  m.Metric,
				Duration:                intFromUint64(m.Duration),
				MaxCheckAttempts:        intFromUint64(m.MaxCheckAttempts),
				MissingDurationWarning:  intPtrFromUint64(m.MissingDurationWarning),
				MissingDurationCritical: intPtrFromUint64(m.MissingDurationCritical),
			}, m.Memo
		},
		encode: func(m *mackerel.MonitorServiceMetric, s monitor.ServiceMetricSettings, memo string) error {
			var c uintConverter
			m.Name = s.Name
			m.Memo = memo
			m.IsMute = s.IsMute
			m.NotificationInterval = c.optional(s.NotificationInterval)
			m.Operator = s.Operator
			m.Warning = s.Warning
			m.Critical = s.Critical
			m.Service = s.Service
			m.Metric = s.Metric
			m.Duration = c.value(s.Duration)
			m.MaxCheckAttempts = c.value(s.MaxCheckAttempts)
			m.MissingDurationWarning = c.optional(s.MissingDurationWarning)
			m.MissingDurationCritical = c.optional(s.MissingDurationCritical)
			return c.err
		},
	}
}
