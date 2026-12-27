package provider

import (
	mackerel "github.com/mackerelio/mackerel-client-go"

	"github.com/SlashNephy/mackerel-operator/internal/monitor"
)

// AnomalyDetectionMonitors returns the provider for anomaly detection monitors.
func (p *MackerelProvider) AnomalyDetectionMonitors() MonitorProvider[monitor.AnomalyDetectionSettings] {
	return &typedProvider[*mackerel.MonitorAnomalyDetection, monitor.AnomalyDetectionSettings]{
		client: p.client,
		newMonitor: func() *mackerel.MonitorAnomalyDetection {
			return &mackerel.MonitorAnomalyDetection{Type: "anomalyDetection"}
		},
		decode: func(m *mackerel.MonitorAnomalyDetection) (monitor.AnomalyDetectionSettings, string) {
			return monitor.AnomalyDetectionSettings{
				CommonSettings:      commonSettings(m.Name, m.IsMute, m.NotificationInterval),
				Scopes:              monitor.NormalizeScopes(m.Scopes),
				WarningSensitivity:  m.WarningSensitivity,
				CriticalSensitivity: m.CriticalSensitivity,
				MaxCheckAttempts:    intFromUint64(m.MaxCheckAttempts),
				TrainingPeriodFrom:  intPtrFromUint64(m.TrainingPeriodFrom),
			}, m.Memo
		},
		encode: func(m *mackerel.MonitorAnomalyDetection, s monitor.AnomalyDetectionSettings, memo string) error {
			var c uintConverter
			m.Name = s.Name
			m.Memo = memo
			m.IsMute = s.IsMute
			m.NotificationInterval = c.optional(s.NotificationInterval)
			m.Scopes = s.Scopes
			m.WarningSensitivity = s.WarningSensitivity
			m.CriticalSensitivity = s.CriticalSensitivity
			m.MaxCheckAttempts = c.value(s.MaxCheckAttempts)
			// Mackerel clears the value when it is absent from an update, so the
			// live one is sent back unless the resource sets it.
			if s.TrainingPeriodFrom != nil {
				m.TrainingPeriodFrom = c.optional(s.TrainingPeriodFrom)
			}
			return c.err
		},
	}
}
